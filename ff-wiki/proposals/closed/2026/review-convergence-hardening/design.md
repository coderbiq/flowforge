---
flowforge:
  schema: 1
  role: design
  id: review-convergence-hardening-design
  revision: 1
  consumes:
    requirements:
      review-convergence-hardening-requirements: 1
  areas:
    cli-convergence-hardening:
      revision: 1
      anchor: cli-convergence-hardening
    review-anti-drift-assets:
      revision: 1
      anchor: review-anti-drift-assets
---
<a id="review-convergence-hardening-design"></a>
# 审查收敛硬加固与防目标漂移 — 方案设计

上游需求：[requirements.md](requirements.md#review-convergence-hardening-requirements) (rev 1)

**运行边界分类：`internal-only`** — 全部改动均属于 Go CLI 内部解析/诊断/校验包（`internal/config`、`internal/tracker`、`internal/command`）与内嵌受管 Markdown 资产（`assets/` → `internal/command/assets/`），无外部数据库、网络服务、长驻进程或渲染 UI，豁免外部运行探针与真机阶段门，全部行为在本地单测、命令集成测试与本仓 `flowforge check` 中完整证明。

<a id="cli-convergence-hardening"></a>
## 1. CLI 收敛解析加固、双轨/两级硬上限与 `verify` 前置联动（`cli-convergence-hardening`）

### 1.1 配置模型与默认值（`internal/config/config.go`、`internal/tracker/catalog_evidence.go`、`internal/command/catalog_discovery.go`）

- 扩展 `ReviewConfig`（结构体已整体挂载在 `Config.Review` 并由 `Config.Save()` 的 `fileConfig` 镜像序列化，新增字段自动往返保真）：
  - `MaxRound0Rechecks int`（`yaml:"max_round0_rechecks,omitempty" mapstructure:"max_round0_rechecks"`，零值回退默认 `2`）
  - `MaxFixChangesHard int`（`yaml:"max_fix_changes_hard,omitempty" mapstructure:"max_fix_changes_hard"`，零值回退默认 `10`；若配置了 `max_fix_changes > 10` 且未配置 `max_fix_changes_hard`，则硬上限默认抬升至等于 `max_fix_changes`，避免出现警告线高于硬上限的倒挂）
  - `MaxTicketBytes int64`（`yaml:"max_ticket_bytes,omitempty" mapstructure:"max_ticket_bytes"`，零值回退默认 `64 * 1024` 即 `64 KiB`）
  - 保留既有三字段：`MaxRounds`（默认 `2`）、`MaxFixChanges`（默认 `5`）、`MaxArtifactBytes`（默认 `256 * 1024`）。
- 在 `internal/tracker/catalog_evidence.go` 的 `Options` 中同步新增 `MaxRound0Rechecks int`、`MaxFixChangesHard int`、`MaxTicketBytes int64`。
- 在 `internal/command/catalog_discovery.go` 提取公共 helper `trackerOptionsFromConfig(cfg *config.Config) tracker.Options`（供 `discoverProposalCatalog` 与 `runVerify` 共用，确保 `check`、`frontier`、`verify` 三条命令使用完全一致的配置解析与零值回退语义）。

### 1.2 抗截断轮次扫描与双轨/两级诊断（`internal/tracker/catalog.go`、`internal/tracker/catalog_convergence.go`）

- 在 `internal/tracker/catalog.go` 新增 2 个诊断码常量（沿用 `convergenceArea = "cli-convergence-gates"` 进入既有精确 waiver 匹配链）：
  - `DiagnosticRound0RecheckCap DiagnosticCode = "round0-recheck-cap"`（`SeverityGap`）
  - `DiagnosticFixChangeCap DiagnosticCode = "fix-change-cap"`（`SeverityGap`）
- 在 `internal/tracker/catalog_convergence.go` 新增默认常量：
  - `DefaultMaxRound0Rechecks = 2`
  - `DefaultMaxFixChangesHard = 10`
  - `DefaultMaxTicketBytes int64 = 64 * 1024`
- **抗截断扫描接缝 `reviewRoundsTail(body string) string`**：
  - 定位首个 `## Review rounds`（`reviewRoundsSectionRe`）之后的全部正文，**不再调用会在首个任意 `## ` 处截断的 `sectionBetween`**；仅在后续出现 `## Completion evidence`（`completionEvidenceSectionRe = (?mi)^##\s+Completion evidence\s*$`）时于该处截断。
  - 遍历行时跟踪围栏代码块状态（```` ``` ```` / `~~~`），跳过代码块内示例文本，仅在非代码行上匹配轮次标题。
  - **被否决方案**：继续依赖 `sectionBetween(body, reviewRoundsSectionRe)` 并仅靠 Skill 文本约束实现者不写二级标题——单点脆弱，一旦任意弱模型或手工编辑在文末追加 `## Implementation note ...`，CLI 再次完全失明。
- **双轨计数规则（在 `discoverConvergenceDiagnostics` 内，继续跳过 `status.IsTerminal() || status == StatusPendingVerify`）**：
  1. **双轴正轮次轨道（`review-round-cap`，`SeverityGap`）**：
     - 在 `reviewRoundsTail(body)` 非代码行匹配 `(?mi)^###\s+Round\s+([1-9][0-9]*)\b`，按整数去重得到 `roundCount`。
     - 触发条件不变：`roundCount > maxRounds || (roundCount >= maxRounds && uncheckedFixChanges > 0)`。
  2. **Round 0 复验轨道（`round0-recheck-cap`，`SeverityGap`）**：
     - 在 `reviewRoundsTail(body)` 非代码行匹配 `(?mi)^###\s+Round\s+0\b`，统计标题次数 `round0Count`；首次 `### Round 0` 为初查，复验次数 `round0Rechecks = max(0, round0Count - 1)`。
     - 触发条件：`round0Rechecks > maxRound0Rechecks || (round0Rechecks >= maxRound0Rechecks && uncheckedFixChanges > 0 && roundCount == 0)`。
     - **`roundCount == 0` 守卫的意义**：若票面在完成 2 次 Round 0 复验后成功清零并推进至 `### Round 1`，随后 Round 1 新增了未勾选 `Fix:`，此时未勾选 Fix 属于 Round 1（由 `review-round-cap` 管辖），不得反过来误报 `round0-recheck-cap`；而若强行出现第 3 次 Round 0 复验（`round0Rechecks > maxRound0Rechecks`），则无论 `roundCount` 如何一律触发。
  3. **Fix 数量两级阶梯**：
     - 软警告层不变：`totalFixChanges > maxFixChanges` → `DiagnosticFixChangeSprawl`（`SeverityWarning`，`Area: convergenceArea`）。
     - 硬阻断层新增：`totalFixChanges > maxFixChangesHard` → `DiagnosticFixChangeCap`（`SeverityGap`，`Area: convergenceArea`）。
- **单票 vs 非票面体积分轨（`discoverProposalBloatDiagnostics`）**：
  - 保持跳过 `closed/` 目录及非常规文件。
  - 若 `filepath.Base(filepath.Dir(path)) == "issues" && strings.HasSuffix(strings.ToLower(info.Name()), ".md")`，采用 `maxTicketBytes`（默认 `64 KiB`）检查，并在 `verification-artifact-bloat` 消息中明确提示票面体积预算与单节 `Implementation note` 压缩要求；其余常规文件继续采用 `maxArtifactBytes`（默认 `256 KiB`）。
- **`frontier` 集成边界**：
  - `internal/command/frontier.go` 的 `classifyReady` 既有规则为“含任何非 `execution-contract-incomplete` 的未豁免 `gap` 即移出 `READY`/`NEEDS REFINE` 归入 `GAPS`”。`round0-recheck-cap` 与 `fix-change-cap` 均为 `SeverityGap` 且 `Area: convergenceArea`，无需改写 `classifyReady` 即可自动生效，并在 `frontier_test.go` 补充回归测试与 16 KB 输出预算验证。

### 1.3 单票收敛硬上限校验与 `flowforge verify` 前置联动（`internal/tracker/catalog_convergence.go`、`internal/command/exit_error.go`、`internal/command/verify.go`）

- **单点校验接缝 `tracker.CheckTicketConvergenceCaps(ticketPath string, opts Options) ([]Diagnostic, error)`**：
  - 复用 `discoverArtifact(ticketPath)` 读取单张票面（同一套 frontmatter、waiver 与票面解析），若非可执行票或处于终态/`pending-verify` 则返回 `nil, nil`。
  - 调用 `discoverConvergenceDiagnostics(ticketPath, artifact.Ticket.Body, artifact.Ticket.Status, opts)`，筛选 `Severity == SeverityGap` 的收敛硬上限诊断（`review-round-cap`、`round0-recheck-cap`、`fix-change-cap`）。
  - 使用与 `Catalog.applyWaiver` 等价的精确匹配逻辑（`w.Target != "*" && strings.TrimSpace(w.Reason) != "" && w.Diagnostic == d.Code && w.Target == d.Area`）过滤已获精确豁免的诊断，仅返回**未豁免**的收敛硬上限列表。
  - **被否决方案**：(a) 在 `verify.go` 重写正则解析——会与 `tracker` 逻辑漂移且漏掉 waiver 校验；(b) 触发全目录 `DiscoverArtifactsWithConfig`——会把同仓库其他无关提案的错误带入单票 `verify`，且破坏使用临时目录单票文件的测试契约。
- **`flowforge verify` 前置门禁与退出码契约**：
  - 在 `internal/command/exit_error.go` 新增退出码常量 **`exitCodeConvergenceCap = 5`**（保留既有 `0/1/2/3/4` 语义完全不变）。
  - 在 `internal/command/verify.go` 的 `verifyOutput` 新增可选字段 `ConvergenceGaps []string`（`json:"convergence_gaps,omitempty"`），普通执行时为空且不改变既有 JSON 输出。
  - 在 `runVerify` 中，完成参数与 Change 编号校验之后、**`InspectWorkspace` / `breaker.Check` / `verify.RunCommand` 之前**，加载项目 `ReviewConfig` 并调用 `tracker.CheckTicketConvergenceCaps(ticketPath, opts)`：
    - 若返回非空未豁免硬上限：设置 `result.Refused = true`、`result.ExitCode = exitCodeConvergenceCap`、`result.Reason = "convergence-cap"`、`result.ConvergenceGaps = <sorted codes>`；在 `stderr` 逐条打印诊断与解除路径（用户裁决、拆 repair 票、回流设计或添加精确 `waiver`）；调用 `emitVerifyOutput(cmd, result, opts.JSON)` 后返回 `newExitError(exitCodeConvergenceCap, ...)`。
    - 全过程**不执行外部命令、不修改票面、不读写熔断器状态**；不新增 CLI flag（豁免走既有票面 `waivers:` 审计通道，防止实现者用临时 flag 绕过）。

<a id="review-anti-drift-assets"></a>
## 2. 受管资产反目标漂移、复验范围锁与单节纪律（`review-anti-drift-assets`）

- **`assets/skills/flowforge-review/SKILL.md`**：
  - **§3b Round 0**：
    1. **Round 0 复验范围锁（Recheck scope lock）**：明确第 2 次及以后 Round 0 复验（使用 `### Round 0 (recheck N)` 标题）仅核对上一轮列出的缺口是否关闭及是否引入回归，严禁在已验证通过的组件上逐轮升格新的词法或范围标准；
    2. **原文条款锚定（Spec-clause anchoring）**：明确超出 `requirements.md`/`design.md`/票面原文条款的外部标准细节（如 RFC/协议边角语法），除非提供明确的安全漏洞、数据损坏或真实运行故障反例，否则不得标为 Round 0 `partial` 打回循环，应转入 `[Low]` / `- Deferred:`；
    3. **Round 0 复验硬上限**：默认 2 次复验（`review.max_round0_rechecks`，对接 CLI `round0-recheck-cap` gap），超限必须停机交由用户裁决、`needs-repair` 或回流设计。
  - **§5 Aggregate**：
    - 收窄 `[Medium]` 定义为“影响已声明验收场景或契约边界的明确功能/边界缺陷（functional or boundary defect affecting a declared acceptance scenario or contract boundary）”；未在规格中要求且无明确故障触发路径的外部标准/RFC 边角与防御性偏好显式归入 `[Low]`。
  - **§6 Fix planning & Review rounds 模板**：
    - 同步双轨上限（`round0-recheck-cap` + `review-round-cap`）、Fix 两级阶梯（`fix-change-sprawl` >5 警告、`fix-change-cap` >10 阻断）以及 `flowforge verify` 退出码 `5` 拦截说明；在 Review rounds 模板中标注 `### Round 0 (recheck N)` 规范；完整保留 `TestConvergenceAndPlainCommsContracts` 锁定的全部既有条款。
- **`assets/subagents/flowforge-reviewer.md` 与 `assets/subagents/flowforge-reviewer-lite.md`**：
  - 同步 `## Severity labels` 中收窄后的 `[Medium]` 定义与原文条款锚定禁令（不得将规格外外部标准/RFC 边角细节在无具体安全/数据损坏/故障反例时标为 `[Medium]`/`[High]`，一律标 `[Low]` 交主会话延期）。
- **`assets/skills/flowforge-implement/SKILL.md`**：
  - **§3b**：补充 `flowforge verify` 退出码 `5`（命中未豁免收敛硬上限 `review-round-cap` / `round0-recheck-cap` / `fix-change-cap`，立即停止并返回 `STATUS: BLOCKED` 交主会话升级裁决）与新阈值说明（票面 `64 KiB` / 非票面 `256 KiB`、`fix-change-cap` >10）。
  - **§3d**：确立 **`## Implementation note` 单节纪律**——整张票仅维护一个位于 `## Review rounds` 之前的 `## Implementation note`；后续 Fix 回验只能更新或追加紧凑的 `###` 子节于该节内，严禁在 `## Review rounds` 下方新建 `## Implementation note ...` 二级标题。
- **`assets/skills/_shared/ARTIFACT-CONTRACT.md` 与 `assets/agents/issue-tracker.md`**：
  - 同步更新收敛诊断清单（`review-round-cap`、`round0-recheck-cap`、`fix-change-sprawl`、`fix-change-cap`、`verification-artifact-bloat` 的 64 KiB / 256 KiB 分轨阈值、`flowforge verify` 退出码 `5`）、`pending-verify` 豁免说明及单节 `## Implementation note` 结构约束。
- **同步与资产契约测试**：
  - 执行 `make sync-assets` 保持 `assets/` 与 `internal/command/assets/` 字节一致。
  - 在 `internal/command/assets_deploy_test.go` 新增子句级契约测试（保留既有 `TestConvergenceAndPlainCommsContracts` 全部断言），锁定 Round 0 复验范围锁、原文条款锚定、收窄 `[Medium]` 定义、`round0-recheck-cap`、`fix-change-cap`、`64 KiB`、退出码 `5` 与单节 `## Implementation note` 纪律。

## Standards clauses

- must not 修改 Issue Schema 头规范或破坏现有 CLI 参数签名与既有 `0/1/2/3/4` 退出码语义 — [AGENTS.md](../../../../../AGENTS.md#boundaries) [Constraints]
- must not 在 `assets/` 中写入本仓库专用的双机拓扑、本机路径或 Repo ID — [AGENTS.md](../../../../../AGENTS.md#boundaries) [Constraints]
- must 修改 `assets/` 后同步 `internal/command/assets/`（`make sync-assets`）并保证 `go test ./internal/...` 全绿 — [AGENTS.md](../../../../../AGENTS.md#commands) [Constraints]
- must 保持 `check` 与 `frontier` 默认紧凑输出满足 `MaxAgentOutputBytes = 16KB` 预算锁定约束 — [output_budget.go](../../../../../internal/command/output_budget.go) [Constraints]
- must 保留 `TestConvergenceAndPlainCommsContracts`、`TestCostAwareContinuousDeliveryContracts` 与 `TestPackagedSkillPointersResolve` 锁定的既有受管资产条款与锚点指针 — [assets_deploy_test.go](../../../../../internal/command/assets_deploy_test.go) [Constraints]
- must 主输出写往 `cmd.OutOrStdout()` / `stdout`，诊断、警告与错误写往 `cmd.ErrOrStderr()` / `stderr` — [root.go](../../../../../internal/command/root.go) [Conventions]

## 验证策略

| 风险 / 行为 | 本地证明（单票自验） | 阶段证明与触发条件 | 失效条件 |
|---|---|---|---|
| 抗截断轮次扫描、双轨上限（`review-round-cap` / `round0-recheck-cap`）、Fix 两级阶梯（`fix-change-sprawl` / `fix-change-cap`）、64 KiB/256 KiB 分轨体积告警、`ReviewConfig` 往返与 `frontier` 摘出、`flowforge verify` 退出码 `5` 前置拦截 | `go test -v ./internal/config ./internal/tracker ./internal/command -run "TestReviewConfig|TestConvergence|TestProposalBloat|TestCheckTicketConvergence|TestDiscoverProposalCatalog|TestFrontier|TestVerifyConvergence|TestAgentFacingChannelsWithinBudget"` 覆盖：交错 `## Implementation note` 穿插 `### Round 2..6` 触发 `review-round-cap`、代码块内示例不误判、Round 0 初查+2 次复验清零放行 vs 仍有未勾选 Fix 报 `round0-recheck-cap`、Round 0 完成后进入 Round 1 新增 Fix 不误报 `round0-recheck-cap`、Fix 6 仅 warning vs Fix 11 报 `fix-change-cap`、精确 waiver 放行与泛通配 `*` 拒绝、70 KiB 票面告警 vs 100 KiB 非票面放行 vs `closed/` 跳过、`verify` 命中未豁免硬上限退出码 `5` 且零执行/零写票/零动熔断器、加精确 waiver 后 `verify` 放行 | 本仓全量 `flowforge check` 确认活跃与归档提案零新增告警；`go test ./internal/... && go vet ./cmd/... ./internal/...` | `config.go`、`catalog*.go`、`catalog_discovery.go`、`exit_error.go`、`verify.go` 变更 |
| 受管资产反漂移、Round 0 范围锁、收窄 `[Medium]`、单节 `Implementation note` 纪律与 `assets/` 同步 | `make sync-assets && diff -rq assets internal/command/assets && go test -v ./internal/command -run "TestConvergence|TestPackagedSkill|TestCostAware|TestAgentRules"` + 全量 `go test ./internal/... && go vet ./cmd/... ./internal/...` | 全量回归 0 失败 | 任一受管 `assets/` 文件变更 |
