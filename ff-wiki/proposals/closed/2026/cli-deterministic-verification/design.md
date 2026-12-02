---
flowforge:
  schema: 1
  role: design
  id: cli-deterministic-verification-design
  revision: 1
  consumes:
    requirements:
      cli-deterministic-verification-requirements: 1
  areas:
    verify-and-breaker:
      revision: 1
      anchor: verify-and-breaker
    journal-record:
      revision: 1
      anchor: journal-record
    frontier-refine-routing:
      revision: 1
      anchor: frontier-refine-routing
---
<a id="cli-deterministic-verification-design"></a>
# CLI 确定性验收与编排下沉 — 方案设计

上游需求：[requirements.md](requirements.md#cli-deterministic-verification-requirements) (rev 1)

<a id="verify-and-breaker"></a>
## 1. 确定性验收执行、取证回写与连续失败熔断（`verify-and-breaker`）

### 1.1 模块划分与职责边界
- 新增独立核心包 `internal/verify` 承载与 CLI 壳解耦的确定性验收引擎；`internal/command/verify.go` 仅负责 Cobra 参数解析、项目根解析、JSON/文本呈现与退出码映射。
- **被否决方案**：将命令执行、日志落盘、Markdown 改写与熔断状态全部塞进 `internal/command/verify.go`——导致逻辑难以单测且与 Cobra 命令耦合过紧。

### 1.2 CLI 接口签名与退出码契约
```text
flowforge verify <ticket-path> --changes <spec> --artifact <repo-rel-path> [--check] [--reset-breaker] [--max-failures 3] [--json] -- <cmd...>
```
- `<cmd...>` 经 `exec.CommandContext(ctx, args[0], args[1:]...)` 在项目根直接执行（不额外套 shell 解释层，避免注入与转义歧义；需管道时调用方显式传 `-- sh -c "..."`）。
- 引入类型化退出码错误 `ExitError`（`internal/command/exit_error.go`），在 `cmd/flowforge/main.go` 统一解包：
  - `0`：验证命令退出码为 `0` 且证据/勾选写入成功；
  - `1`：参数非法、票据/产物路径不存在、Change 编号不存在或文件 I/O 失败；
  - `2`：验证命令返回非零退出码（未达熔断阈值）；
  - `3`：连续失败达到阈值触发熔断（含本次刚触发并自动写 `## Blocked evidence`，以及已熔断后直接拒绝执行）。

### 1.3 双层日志落盘与安全单行摘要
- 原始合并输出（`stdout` + `stderr`，上限 1MB 防失控输出 OOM）写入 `.flowforge/verify-logs/<feature>/<ticket-stem>-<YYYYMMDD-HHMMSS>.log`，首部附 `cmd`、`cwd`、`ts`、`exit`、`duration` 元信息。
- `FormatSummary(raw, logRelPath, maxLen)`：提取尾部有效非空行，剔除所有换行/制表符/反引号并折叠空白，截断至 ≤ 200 字符后附加 ` (log: <logRelPath>)`，保证生成的 `output:` 恒为 `internal/tracker/catalog_evidence.go` 的 `evidenceKeyRe` 可安全解析的非空单行值。

### 1.4 票据四元组安全回写与勾选门禁
- `--changes` 解析支持单号、逗号与区间（如 `1`, `1,3`, `1-5`, `1-3,6`），升序去重；所有请求编号在修改文件前必须全部命中 `## Changes` 区块（严格止于下一个 `## ` 标题之前，绝不触碰 `## Constraints` 或其他章节）。
- 对每个命中 Change：若其下方已紧跟四元组行则原地替换，否则紧跟该行插入 2 空格缩进的 4 行四元组（`cmd`/`exit`/`output`/`artifact`）。
- `--check` 门禁：仅当 `exit == 0` 且 `--artifact` 指向的仓库相对路径 `os.Stat` 存在时，才将对应 Change 的 `- [ ]` 转为 `- [x]`；`exit != 0` 时即便传入 `--check` 也严格保持 `- [ ]` 并写入非零四元组作为合法中间态。

### 1.5 连续失败熔断与自动 `Blocked evidence`
- 状态文件：`.flowforge/verify-state.json`（JSON map，键为 `<ticket-rel-path>\x00<normalized-cmd>`，规范化复用 `strings.Join(strings.Fields(cmd), " ")` 语义），每项记录 `count`、`last_exit`、`last_ts`、`last_log`、`tree_fingerprint`。
- `tree_fingerprint`：在 git 仓库内对 `git status --porcelain` 与 `git diff HEAD` 计算 SHA-256 摘要（非 git 目录退化为空串）。
- 运行前检查：若 `--reset-breaker` 则清除该键；否则若 `count >= maxFailures`（默认 `3`），先比较 `tree_fingerprint`——若源码已发生实质变化则自动归零放行，未变化则直接拒绝执行并返回退出码 `3`。
- 运行后更新：`exit == 0` 清除该键；`exit != 0` 递增计数并落盘，若新计数 `>= maxFailures`，自动在票尾追加或更新 `## Blocked evidence`（写明命令、退出码、连续失败次数、单行摘要与完整日志路径）并返回退出码 `3`。
- `.gitignore` 托管：在 `internal/command/assets_deploy.go` 的 `managedDeployArtifactEntries`（及 `internal/command/init_test.go` 的 `wantManagedGitignoreEntries`）新增 `.flowforge/verify-logs/` 与 `.flowforge/verify-state.json`（遵守 ADR 0002，不整目录忽略 `.flowforge/`）。

<a id="journal-record"></a>
## 2. `flowforge journal record` 确定性流水追加（`journal-record`）

### 2.1 共享白名单校验接缝
- 将 `internal/tracker/catalog_journal.go` 中的单条事件校验逻辑抽离并导出为 `ValidateJournalEvent(path string, event JournalEvent) []Diagnostic`，由 `discoverJournalDiagnostics` 与 `flowforge journal record` 共同调用，避免维护两套白名单。

### 2.2 泛化安全追加器与 CLI 签名
```text
flowforge journal record (--proposal <slug> | --dir <proposal-dir>) --action <done|skipped|round-open|round-close> [--stage <align|design|plan|review>] [--round <N>] [--by <actor>] [--source <user|review|verification>] [--reason <text>] [--artifacts <a,b>] [--json]
```
- 泛化 `internal/command/journal.go` 既有的 `appendForceInitEvent` 为 `appendJournalEvent(path, proposalName string, event tracker.JournalEvent) error`：
  - 文件不存在时：调用现有 `writeJournalFile` 创建标准 schema v1 骨架（`role: journal`, `id: <proposal>-journal`）并写入该首条事件；
  - 文件已存在时：在 YAML frontmatter 闭合符 `---` 之前的 `events:` 块尾安全插入 `journalEventLine(indent, event)`，永不写到 `---` 之外、永不改动历史行、永不产生重复 YAML 键；
  - `--round` 省略时自动读取已有事件并按 `tracker.FoldJournal` 推断：`round-open` 默认取 `activeRound + 1`（无历史时取 `1`），其余动作默认取 `max(1, activeRound)`；
  - 自动生成 UTC RFC3339 `ts`；`--reason` 限制 ≤ 500 字节（遵守 CLI 不传大段长文本原则）；
  - 写入前经 `tracker.ValidateJournalEvent` 校验，非法组合直接报错拒绝写入；写入后回读校验确保 frontmatter YAML 可被 `yaml.Unmarshal` 正常解析。

<a id="frontier-refine-routing"></a>
## 3. `frontier` 骨架票显式分流与受管资产同步（`frontier-refine-routing`）

### 3.1 `NEEDS REFINE` 分流语义
- 扩展 `internal/command/frontier.go` 的 `classifyReady` 返回五元组 `(clean, warnings, needsRefine, gaps, blocked []*tracker.Issue)`：
  - 当一张票无 blocker（且无 `standards-pending`）、带有至少一条未豁免的 `execution-contract-incomplete`、且**不带任何其他未豁免 `gap`** 时，归入 `needsRefine`；
  - 同时带有其他 `gap`（如 `verification-unselected`、`design-decision-missing`）的票仍归入 `gaps`，防止掩盖前置设计/验证缺口。
- `effectiveReady` 在 `includeGaps == true` 时继续同时纳入 `needsRefine` 与 `gaps`，保证既有 `--include-gaps` 行为与全部回归测试 100% 兼容。
- 文本模式输出独立段落 `=== NEEDS REFINE (Run flowforge-refine-ticket) ===`（位于 `=== GAPS ===` 之前）；`--json`（默认紧凑态与 `--full` 态）增加 `"needs_refine"` 字段；`--feature` 同步过滤 `needsRefine`；默认紧凑态输出保持在 `MaxAgentOutputBytes = 16KB` 预算内。

### 3.2 受管 Skill 与文档契约更新
- 更新 `assets/skills/flowforge-{align,solution-design,plan,review}/SKILL.md` 与 `assets/agents/issue-tracker.md`：将“手写追加 `journal.md`”替换为调用 `flowforge journal record`（保留格式说明作为参考）。
- 更新 `assets/skills/flowforge-implement/SKILL.md` 与 `flowforge-review/SKILL.md`：指导执行者优先通过 `flowforge verify` 运行验收命令并写入规范四元组，审查者直接读取 `.flowforge/verify-logs/` 完整日志核验。
- 更新 `assets/AGENTS.md`：提示编排者在 `flowforge frontier` 出现 `NEEDS REFINE` 队列时直接派发 `flowforge-refine-ticket`，避免先派 `flowforge-implementer` 撞墙。
- 执行 `make sync-assets` 同步 `internal/command/assets/`，保证 `assets_deploy_test.go` 与 `cost_aware_assets_test.go` 全绿。

## Standards clauses

- must not 引入通过 CLI 传大段长文本的接口（`journal record --reason` 与 `verify` 参数均保持短参数，长内容由文件承载） — [AGENTS.md](../../../../../AGENTS.md#核心设计原则) [Constraints]
- must not 修改 Issue Schema 头规范或破坏现有 CLI 命令的参数签名与兼容语义 — [AGENTS.md](../../../../../AGENTS.md#boundaries) [Constraints]
- must not 在 `assets/` 中写入本仓库专用的双机拓扑、本机路径或 Repo ID — [AGENTS.md](../../../../../AGENTS.md#boundaries) [Constraints]
- must 修改 `assets/` 后同步 `internal/command/assets/`（`make sync-assets`）并保证 `go test ./internal/...` 全绿 — [AGENTS.md](../../../../../AGENTS.md#commands) [Constraints]
- must 保持托管 `.gitignore` 对 `.flowforge/verify-logs/`、`.flowforge/verify-state.json` 与 `.flowforge/config.yaml` 的精确路径忽略，禁止整目录忽略 `.flowforge/` — [ADR 0002](../../../../adr/0002-deploy-artifact-localization-and-model-chain.md) [Constraints]
- must 保持 `frontier` 默认输出满足 `MaxAgentOutputBytes = 16KB` 预算锁定约束 — [output_budget.go](../../../../../internal/command/output_budget.go) [Constraints]
- must 主输出（含 `--json`）写往 `cmd.OutOrStdout()` / `stdout`，告警与错误写往 `cmd.ErrOrStderr()` / `stderr` — [root.go](../../../../../internal/command/root.go) [Conventions]

## 验证策略

| 风险 / 行为 | 本地证明（单票自验） | 阶段证明与触发条件 | 失效条件 |
|---|---|---|---|
| `flowforge verify` 真实执行、四元组单行化、拒绝错误勾选与 3 次连续失败熔断 | `go test -v ./internal/verify ./internal/command -run "TestVerify"` 覆盖：成功勾选 + 日志落盘、嘈杂多行输出单行化并通过 `tracker.DiscoverCatalog` 零告警、失败保持未勾选、连续 3 次失败自动写 `## Blocked evidence` 且返回退出码 3、第 4 次拒绝执行、源码变更或 `--reset-breaker` 恢复 | 在真实临时 git 目录编译真实二进制运行一次完整 `verify` 端到端命令（含退出码 `0` / `2` / `3` 与 `stdout`/`stderr` 分离） | `internal/verify` 或 `internal/command/verify.go` / `cmd/flowforge/main.go` 变更 |
| `flowforge journal record` 确定性写入与白名单校验 | `go test -v ./internal/tracker -run TestJournal` + `go test -v ./internal/command -run TestJournal` 覆盖：无文件自动建骨架、连续追加多轮事件均在 `---` 内且可被 `DiscoverCatalog` 零告警解析、非法 stage/action/缺 reason/超长 reason 拒绝写入且不改原文件 | 全量 `go test ./internal/...` | `catalog_journal.go` 或 `command/journal.go` 变更 |
| `frontier` `NEEDS REFINE` 分流、预算锁定与受管资产指针一致 | `go test -v ./internal/command -run "TestFrontier|TestAgentFacingChannelsWithinBudget|TestPackagedSkill|TestUpgradeSyncManagesGitignore"` + `make sync-assets` + `diff -rq assets internal/command/assets` | 全量 `go test ./internal/...` + `go vet ./cmd/... ./internal/...` | `frontier.go`、`assets_deploy.go` 或 `assets/` 变更 |
