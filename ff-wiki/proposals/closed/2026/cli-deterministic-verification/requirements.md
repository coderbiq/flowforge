---
flowforge:
  schema: 1
  role: requirement
  id: cli-deterministic-verification-requirements
  revision: 1
---
<a id="cli-deterministic-verification-requirements"></a>
# CLI 确定性验收与编排下沉

来源方向：[FlowForge 自治工程](../../../../roadmap/flowforge-self.md) — **CLI 确定性验收与编排下沉**

## 问题与证据

在双机实战（含 `bytes-ai-space`、`giis`、`tangram-v2` 与本仓 `v5.15.1` NUC 交接实录）中，以下三类高频机械工作仍由昂贵主会话或执行 LLM 手工抄写完成，反复引发格式损坏、静默漏检与无谓往返：

1. **手工运行与抄写验证证据易错且无法运行期熔断**：
   - LLM 手工拼写证据四元组屡次把 `output:` 写成多行子列表触发 `evidence-incomplete`、或错漏退出码与产物路径；
   - 弱模型遇到持续失败命令时缺乏宿主无关的运行期熔断（现有 `evidence-repeat-failure` 仅为事后 `check` warning，且 PI/Codex/Claude 均无 `steps` 预算）；
   - 只读 Reviewer 没有 shell 权限，导致每次核实命令输出都要由主会话代跑再逐次转述，拉长串行耗时。
2. **手工追加 `journal.md` 屡次写坏 YAML 结构**：
   - 现有 `flowforge journal` 仅提供 `init`，各阶段 Skill 靠手工编辑追加 YAML 行；本仓 `cli-foundation-hardening` NUC 实跑中，主会话将 6 条事件全部追加在 frontmatter 闭合符 `---` 之外且重复写入 `ts:` 键，导致 `flowforge check` 静默漏检全部审查记录。
3. **Plan 骨架票与 Implement 预检之间存在“必撞墙”往返**：
   - `frontier` 将仅因 `execution-contract-incomplete` 未 Refine 的骨架票与通用 `GAPS` 混放，编排者常先派给 `flowforge-implementer` 撞预检墙退回，再转 `flowforge-refine-ticket`，平白多消耗一轮子代理调用。

## 可观察目标与验收行为

### 1. `flowforge verify` 确定性验收执行、取证落盘与连续失败熔断

- **显式命令驱动（不修改 Issue Schema 头规范）**：
  - 提供子命令 `flowforge verify <ticket-path> --changes <spec> --artifact <repo-rel-path> [--check] [--reset-breaker] [--max-failures N] -- <cmd...>`（不要求在票面新增 YAML 必填头字段，兼容全部既有票据）。
  - CLI 在仓库根真实执行 `--` 后的命令，捕获真实退出码与合并输出（`stdout` + `stderr`）。
- **双层日志与规范化四元组回写**：
  - 完整原始命令输出落盘到 `.flowforge/verify-logs/<feature>/<ticket-id>-<timestamp>.log`（该目录由 `init`/`upgrade` 自动纳入托管 `.gitignore`），供只读 Reviewer 直接查阅，减少主会话代跑复验。
  - CLI 将输出压缩为保证单行安全的摘要（去除换行并截断至定长，同时附带日志路径提示），在目标票据 `## Changes` 中覆盖的每一条 Change 下规范写入或更新四元组（`cmd` / `exit` / `output` / `artifact`），确保生成结果满足 `flowforge check` 证据校验规则且不破坏票面其他章节标题（如 `## Constraints`）。
  - 仅当真实退出码为 `0` 且显式指定 `--check` 时，CLI 将所覆盖 Changes 的 `- [ ]` 勾选为 `- [x]`；退出码非 `0` 时严禁勾选（即使传入 `--check` 也保持未勾选），并把非零四元组写为合法中间态以便追溯。
  - `--artifact` 指向的路径在仓库中不存在时，拒绝勾选并返回清晰错误提示。
- **宿主无关的连续失败熔断（Circuit Breaker）**：
  - CLI 在 `.flowforge/verify-state.json`（自动纳入托管 `.gitignore`）按 `(ticket-path, normalized-cmd)` 持久化连续非零失败计数；任意一次退出码为 `0` 时自动清零该键计数。
  - 默认阈值为 `3`（可通过 `--max-failures` 覆盖）。当同一规范化命令在该票上连续失败达到阈值时：
    - 若本次达到阈值：执行完并记录失败后触发熔断，自动在票尾追加或更新结构化 `## Blocked evidence`（包含触发命令、退出码、连续失败次数、摘要输出与完整日志路径），返回专门的非零熔断退出码；
    - 若已处于熔断态且未重置：后续再次调用同命令直接拒绝执行（不实际运行子命令）并输出明确熔断提示。
  - 支持两种恢复途径：显式传入 `--reset-breaker` 重置该票对应命令的熔断计数，或当检测到工作区代码变更（相对上次失败快照变化）时自动解除计数重新计次。
- **结构化输出**：支持 `--json` 将本次验证结果（退出码、覆盖编号、摘要、日志路径、是否触发熔断、是否已勾选）输出至 `stdout`；常规文本输出写往 `stdout`，告警与错误写往 `stderr`。

### 2. `flowforge journal record` 确定性流水追加

- 提供子命令 `flowforge journal record`（接收 `--proposal <slug>` 或 `--dir <proposal-dir>`、阶段/动作/来源/原因/执行者/产物等短参数，不接收大段长文本），安全解析并在 `<docs_dir>/proposals/<slug>/journal.md` 的 YAML frontmatter `events` 列表末尾追加一条合法单行事件。
- 若目标 `journal.md` 尚不存在，自动以标准 schema v1 骨架（`role: journal`, `id: <slug>-journal`）创建并写入该事件。
- 写入前复用与 `flowforge check` 同源的事件合法性白名单校验（`stage`、`action`、`source`、`reason` 必填规则等），非法组合直接报错拒绝写入；自动填充 UTC RFC3339 `ts`，自动推断当前活跃 `round`（亦支持 `--round` 显式指定），保证永不写到 `---` 之外、永不产生重复 YAML 键、永不篡改或删除历史事件。
- 写入后文件可被 `flowforge check --dir <proposal-dir> --strict` 无告警解析。

### 3. `flowforge frontier` 骨架票显式分流（`NEEDS REFINE`）

- 当一张无 DAG 阻塞的票据不存在 blocker、也不存在其他 `gap`，**仅**带有未豁免的 `execution-contract-incomplete` 诊断时，`frontier` 将其从通用 `GAPS` 中独立分流为 **`NEEDS REFINE`** 队列：
  - 文本模式输出独立的 `=== NEEDS REFINE (Run flowforge-refine-ticket) ===` 段落；
  - `--json` 模式（默认紧凑态与 `--full` 态）增加 `"needs_refine"` 字段，与 `"gaps"` 并列且互不重复；
  - 保持 `--include-gaps` 既有兼容语义不变，且默认输出仍严格遵守 `MaxAgentOutputBytes`（16KB）上下文预算。
- 同时带有其他 `gap`（如 `verification-unselected`、`design-decision-missing`）的票据仍保留在 `GAPS`，避免掩盖未决设计/验证缺口。

### 4. 受管 Skill 与文档契约同步

- 更新受管资产中的阶段 Skill（`flowforge-align`、`flowforge-solution-design`、`flowforge-plan`、`flowforge-implement`、`flowforge-review`）与 `assets/agents/issue-tracker.md`：
  - 流水记录统一改用 `flowforge journal record`，取代手写编辑 `journal.md`；
  - `flowforge-implement` 验收与证据回写优先改用 `flowforge verify`，`flowforge-review` 说明可直接读取 `.flowforge/verify-logs/` 完整日志核验；
  - 同步更新 `assets/AGENTS.md` / 调度指引，提示编排者对 `frontier` 的 `NEEDS REFINE` 队列直接派发 `flowforge-refine-ticket`。
- 更新托管 `.gitignore` 清单，自动纳入 `.flowforge/verify-logs/` 与 `.flowforge/verify-state.json`（仍遵守 ADR 0002 单文件/精确路径忽略约束）。

## 范围边界（Out of Scope）

- **基于 `git diff` 的历史验证复用与自动失效分析**（留待后续节点，不在本提案实现）。
- **修改 Issue Schema 头规范或新增票面机器可读验证命令区块**（本提案 `verify` 采用显式命令驱动，兼容既有全部票面）。
- **审查收敛轮次上限、Low 发现批量延期（defer）与人机去黑话规范**（归属兄弟节点「审查收敛闸门与防验证膨胀」，将在本提案底座之上推进）。
- **多宿主会话观测与 `realModel` 度量管道**（归属「数据驱动观测与验证闭环」方向）。

## 代表性与边界场景

1. **连续组验收一键取证与勾选**：执行 `flowforge verify ff-wiki/proposals/demo/issues/01.md --changes 1-3 --artifact internal/foo.go --check -- go test ./internal/...`，测试退出码 `0` 时，Changes 1–3 均写入含同一日志引用的合法单行四元组且全部勾选为 `[x]`，`.flowforge/verify-logs/` 下落盘完整日志，`flowforge check` 0 告警。
2. **失败拒绝勾选与 3 次连续失败熔断**：同一命令连续 3 次返回非零退出码——前 2 次写非零四元组且保持 `[ ]` 未勾选；第 3 次触发熔断、返回专用退出码并在票尾自动追加 `## Blocked evidence`；第 4 次在未改代码且未传 `--reset-breaker` 时直接拒绝运行命令；修改代码或传 `--reset-breaker` 后恢复执行，成功后计数归零。
3. **嘈杂多行输出安全单行化**：验证命令输出含换行、反引号、超过 10KB 文本时，票面 `output:` 仍严格为安全单行摘要（`flowforge check` 不报 `evidence-incomplete`），完整输出可在日志文件中逐字读取。
4. **流水写入防错**：对无 `journal.md` 的新提案执行 `flowforge journal record --proposal demo --stage align --action done --by flowforge-align --artifacts requirements.md` 自动建骨架；随后连续追加 `design`、`plan`、`review` 与 `round-close`，全部落在 `---` 内部且零重复键；传入非法 `stage=foo` 或 `action=skipped` 缺 `--reason` 时拒绝写入且原文件不被改动。
5. **骨架票精准分流**：提案内 1 张完整票、1 张仅缺 `Execution detail` 的骨架票、1 张缺 `verification-unselected` 的票，运行 `flowforge frontier` 时分别落入 `READY`、`NEEDS REFINE`、`GAPS` 三组，互不混淆。

## 识别到的适用项目规范（供 Solution Design 转换）

经核查 `ff-wiki/agents/standards.md`（当前默认模板）与仓库长期约束，本提案适用以下规范来源：

- `AGENTS.md#核心设计原则` 与 `AGENTS.md#boundaries`：文件负责大段内容、CLI 严禁引入传大段长文本的接口；不修改 Issue Schema 头规范、不破坏既有 CLI 参数签名；严禁向 `assets/` 写入本仓专用双机拓扑或本机路径；修改 `assets/` 后必须同步 `internal/command/assets/`（`make sync-assets`）并保证 `go test ./internal/...` 全绿。
- `ff-wiki/adr/0002-deploy-artifact-localization-and-model-chain.md`：新增 per-machine 产物（`.flowforge/verify-logs/`、`.flowforge/verify-state.json`）必须按精确路径加入托管 `.gitignore`，禁止整目录忽略 `.flowforge/`。
- `internal/command/output_budget.go`：`frontier` 默认输出（文本与 JSON）必须继续满足 `MaxAgentOutputBytes = 16KB` 预算锁定约束。
- CLI 流分离规范（`v5.15.1` 既定行为）：主输出（含 `--json`）写往 `cmd.OutOrStdout()` / `stdout`，告警与错误写往 `cmd.ErrOrStderr()` / `stderr`。
