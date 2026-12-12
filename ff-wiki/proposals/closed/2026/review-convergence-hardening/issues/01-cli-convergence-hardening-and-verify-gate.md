---
flowforge:
  schema: 1
  role: ticket
  consumes:
    requirements:
      review-convergence-hardening-requirements: 1
    design:
      cli-convergence-hardening: 1
---

# 01: CLI 收敛解析加固、双轨/两级硬上限与 `verify` 前置拦截

**Blocked by:** None
**Status:** closed
**Mode:** lightweight

## Delivery

修复 `review-round-cap` 被交错 `## Implementation note` 截断的解析漏洞，新增 Round 0 复验硬上限（`round0-recheck-cap`，默认 2 次）、Fix 数量硬上限（`fix-change-cap`，默认 >10）与单票 `64 KiB` 体积预警，透传 `ReviewConfig` 新阈值至 `check`/`frontier`/`verify`，并在 `flowforge verify` 执行外部命令前以退出码 `5` 拦截已触发未豁免收敛硬上限的票面。

## Design context

全部配置阈值扩展集中在 `internal/config/config.go`（`ReviewConfig`）并经 `internal/command/catalog_discovery.go` 的共享转换函数单点透传给 `check`/`frontier`/`verify`。`internal/tracker/catalog_convergence.go` 改用 `reviewRoundsTail`（跳过围栏代码块、止于 `## Completion evidence`）实现抗截断双轨轮次计数，并新增 `CheckTicketConvergenceCaps` 供 `internal/command/verify.go` 在 `InspectWorkspace`/熔断器/命令执行之前做单票硬上限拦截（退出码 `5`），复用既有精确 waiver 匹配链且不改 `frontier.go` 核心分流逻辑。

See the design authority at [cli-convergence-hardening](../design.md#cli-convergence-hardening) and requirements at [requirements.md](../requirements.md#review-convergence-hardening-requirements).

## Touch points

- `internal/config/config.go` — `ReviewConfig` 新增 `MaxRound0Rechecks`、`MaxFixChangesHard`、`MaxTicketBytes`
- `internal/config/config_test.go` — `TestReviewConfigLoadSave` 覆盖新字段往返保真与零值默认
- `internal/tracker/catalog.go` — 新增 `DiagnosticRound0RecheckCap`、`DiagnosticFixChangeCap` 常量
- `internal/tracker/catalog_evidence.go` — `Options` 新增 `MaxRound0Rechecks`、`MaxFixChangesHard`、`MaxTicketBytes`
- `internal/tracker/catalog_convergence.go` — `DefaultMaxRound0Rechecks`/`DefaultMaxFixChangesHard`/`DefaultMaxTicketBytes`、`reviewRoundsTail`、双轨与两级 `discoverConvergenceDiagnostics`、分轨 `discoverProposalBloatDiagnostics`、`CheckTicketConvergenceCaps`
- `internal/tracker/catalog_convergence_test.go` — 抗截断、围栏代码块豁免、Round 0 双轨守卫、Fix 两级阶梯、精确 waiver、64 KiB/256 KiB 分轨体积、`CheckTicketConvergenceCaps` 单测
- `internal/command/catalog_discovery.go` — 提取 `trackerOptionsFromConfig` 透传全部 `cfg.Review` 字段
- `internal/command/catalog_discovery_test.go` — 覆盖新 `review.*` 配置经 `discoverProposalCatalog` 生效
- `internal/command/exit_error.go` — 新增 `exitCodeConvergenceCap = 5`
- `internal/command/verify.go` — `verifyOutput.ConvergenceGaps` 字段、`runVerify` 前置收敛硬上限检查与退出码 `5` 拒绝路径、命令帮助更新
- `internal/command/verify_test.go` — 新增 `TestVerifyConvergenceCapGate` 覆盖未豁免拦截（退出码 `5`、零命令执行、零改票、零动熔断器、JSON/stderr）与精确 waiver 放行
- `internal/command/frontier_test.go` — 覆盖 `round0-recheck-cap` 与 `fix-change-cap` 票被移入 `GAPS`（不进 `READY`/`NEEDS REFINE`）且 16KB 输出预算不破

## Changes

- [x] 1. 在 `internal/config/config.go` 的 `ReviewConfig` 新增 `MaxRound0Rechecks int`（`yaml:"max_round0_rechecks,omitempty" mapstructure:"max_round0_rechecks"`）、`MaxFixChangesHard int`（`yaml:"max_fix_changes_hard,omitempty" mapstructure:"max_fix_changes_hard"`）与 `MaxTicketBytes int64`（`yaml:"max_ticket_bytes,omitempty" mapstructure:"max_ticket_bytes"`）；在 `internal/config/config_test.go` 扩展 `TestReviewConfigLoadSave` 覆盖新字段的 `Load`/`Save` 往返保真与未配置零值行为。
  - cmd: env GOPROXY=https://goproxy.cn,direct go test -v ./internal/config -run TestReviewConfig
  - exit: 0
  - output: ok flowforge/internal/config 0.467s [head=0a2c44c] (log: .flowforge/verify-logs/review-convergence-hardening/01-cli-convergence-hardening-and-verify-gate-20261212-004546.log)
  - artifact: internal/config/config.go
- [x] 2. 在 `internal/tracker/catalog.go` 新增 `DiagnosticRound0RecheckCap DiagnosticCode = "round0-recheck-cap"` 与 `DiagnosticFixChangeCap DiagnosticCode = "fix-change-cap"`；在 `internal/tracker/catalog_evidence.go` 的 `Options` 新增 `MaxRound0Rechecks int`、`MaxFixChangesHard int` 与 `MaxTicketBytes int64`。
  - cmd: env GOPROXY=https://goproxy.cn,direct go test -v ./internal/tracker -run TestConvergence|TestProposalBloat|TestCheckTicketConvergence
  - exit: 0
  - output: ok flowforge/internal/tracker 0.450s [head=0a2c44c] (log: .flowforge/verify-logs/review-convergence-hardening/01-cli-convergence-hardening-and-verify-gate-20261212-004554.log)
  - artifact: internal/tracker/catalog_convergence.go
- [x] 3. 在 `internal/tracker/catalog_convergence.go` 新增默认常量 `DefaultMaxRound0Rechecks = 2`、`DefaultMaxFixChangesHard = 10`、`DefaultMaxTicketBytes int64 = 64 * 1024`，实现 `reviewRoundsTail`（自首个 `## Review rounds` 至 `## Completion evidence` 或 EOF，并过滤围栏代码块行），改造 `discoverConvergenceDiagnostics` 为双轨轮次（`review-round-cap` + `round0-recheck-cap` 含 `roundCount == 0` 守卫）与两级 Fix 门禁（`fix-change-sprawl` warning + `fix-change-cap` gap，当仅配置 `max_fix_changes > 10` 时默认硬上限自动对齐为不低于 `max_fix_changes`），改造 `discoverProposalBloatDiagnostics` 对 `issues/*.md` 应用 `maxTicketBytes`、对其余活跃文件应用 `maxArtifactBytes`，并新增 `CheckTicketConvergenceCaps(ticketPath string, opts Options) ([]Diagnostic, error)` 复用 `discoverArtifact` 与精确 waiver 过滤逻辑。
  - cmd: env GOPROXY=https://goproxy.cn,direct go test -v ./internal/tracker -run TestConvergence|TestProposalBloat|TestCheckTicketConvergence
  - exit: 0
  - output: ok flowforge/internal/tracker 0.450s [head=0a2c44c] (log: .flowforge/verify-logs/review-convergence-hardening/01-cli-convergence-hardening-and-verify-gate-20261212-004554.log)
  - artifact: internal/tracker/catalog_convergence.go
- [x] 4. 在 `internal/command/catalog_discovery.go` 提取 `trackerOptionsFromConfig(cfg *config.Config) tracker.Options` 透传全部 `cfg.Review` 字段；在 `internal/command/exit_error.go` 新增 `exitCodeConvergenceCap = 5`；在 `internal/command/verify.go` 的 `verifyOutput` 新增 `ConvergenceGaps []string`（`json:"convergence_gaps,omitempty"`），在 `runVerify` 完成参数与 Change 编号校验之后、`InspectWorkspace` 与熔断器读写之前加载配置并调用 `tracker.CheckTicketConvergenceCaps`，命中未豁免硬上限时拒绝执行外部命令、不修改票面、不触碰熔断器、输出 stderr 解除指引与 JSON 结构化拒绝并返回退出码 `5`，同步更新 `newVerifyCmd` 的 `Long` 退出码说明。
  - cmd: env GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run TestCatalogDiscovery|TestFrontier|TestVerify|TestAgentFacingChannelsWithinBudget|TestMaxAgentOutputBytesLocked
  - exit: 0
  - output: ok flowforge/internal/command 6.240s [head=0a2c44c] (log: .flowforge/verify-logs/review-convergence-hardening/01-cli-convergence-hardening-and-verify-gate-20261212-004605.log)
  - artifact: internal/command/verify.go
- [x] 5. 补充并通过全部单元与集成测试：`internal/tracker/catalog_convergence_test.go`（交错 `## Implementation note` 抗截断、代码块不误判、`round0-recheck-cap` 含 `roundCount == 0` 守卫、`fix-change-cap` 与警告分离、精确 waiver 与 `*` 拒绝、64 KiB/256 KiB 分轨与 `closed/` 跳过、`CheckTicketConvergenceCaps`）、`internal/command/catalog_discovery_test.go`、`internal/command/frontier_test.go`（两项新 `gap` 归入 `GAPS` 且不破 16KB 预算）与 `internal/command/verify_test.go`（未豁免硬上限退出码 `5` 且零执行/零写票/零动熔断器、精确 waiver 放行）。
  - cmd: sh -c GOPROXY=https://goproxy.cn,direct go test ./internal/... && go vet ./cmd/... ./internal/...
  - exit: 0
  - output: ? flowforge/internal/version [no test files] [head=0a2c44c] (log: .flowforge/verify-logs/review-convergence-hardening/01-cli-convergence-hardening-and-verify-gate-20261212-004626.log)
  - artifact: internal/command/verify_test.go

## Constraints

- must not 修改 Issue Schema 头规范或破坏现有 CLI 参数签名与既有 `0/1/2/3/4` 退出码语义 — [AGENTS.md](../../../../../../AGENTS.md#boundaries)
- must not 在 `assets/` 中写入本仓库专用的双机拓扑、本机路径或 Repo ID — [AGENTS.md](../../../../../../AGENTS.md#boundaries)
- must 修改 `assets/` 后同步 `internal/command/assets/`（`make sync-assets`）并保证 `go test ./internal/...` 全绿 — [AGENTS.md](../../../../../../AGENTS.md#commands)
- must 保持 `check` 与 `frontier` 默认紧凑输出满足 `MaxAgentOutputBytes = 16KB` 预算锁定约束 — [output_budget.go](../../../../../../internal/command/output_budget.go)
- must 保留 `TestConvergenceAndPlainCommsContracts`、`TestCostAwareContinuousDeliveryContracts` 与 `TestPackagedSkillPointersResolve` 锁定的既有受管资产条款与锚点指针 — [assets_deploy_test.go](../../../../../../internal/command/assets_deploy_test.go)
- `discoverConvergenceDiagnostics` 与 `CheckTicketConvergenceCaps` 必须跳过终态票（`closed`/`resolved`/`wontfix`）与 `pending-verify` 票；`discoverProposalBloatDiagnostics` 必须跳过 `closed/` 归档目录。
- Write set: `internal/config/config.go`, `internal/config/config_test.go`, `internal/tracker/catalog.go`, `internal/tracker/catalog_evidence.go`, `internal/tracker/catalog_convergence.go`, `internal/tracker/catalog_convergence_test.go`, `internal/command/catalog_discovery.go`, `internal/command/catalog_discovery_test.go`, `internal/command/exit_error.go`, `internal/command/verify.go`, `internal/command/verify_test.go`, `internal/command/frontier_test.go`

## Done and verify

- 配置新字段往返与零值默认通过：`GOPROXY=https://goproxy.cn,direct go test -v ./internal/config -run TestReviewConfig` — 0 失败。
- 抗截断扫描、双轨轮次、两级 Fix、64 KiB/256 KiB 分轨与单票硬上限校验通过：`GOPROXY=https://goproxy.cn,direct go test -v ./internal/tracker -run "TestConvergence|TestProposalBloat|TestCheckTicketConvergence"` — 0 失败。
- 配置透传、`frontier` 分流、`verify` 退出码 `5` 前置拦截与 16KB 预算回归通过：`GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run "TestCatalogDiscovery|TestFrontier|TestVerify|TestAgentFacingChannelsWithinBudget|TestMaxAgentOutputBytesLocked"` — 0 失败。
- 全量包回归、静态检查与本仓零新增噪音核验：`GOPROXY=https://goproxy.cn,direct go test ./internal/... && go vet ./cmd/... ./internal/...` — 0 失败，且 `go run ./cmd/flowforge check --dir ff-wiki/proposals --full` 不报任何 `review-round-cap`、`round0-recheck-cap`、`fix-change-cap`、`fix-change-sprawl` 或 `verification-artifact-bloat` 诊断。

### Verification schedule

本票 5 项 Changes 组成 1 个连续实现组：按序完成 Changes 1–5 后，在组末集中执行上述四条验证命令（其中 `go test`/`go vet` 经 `flowforge verify` 留痕，本仓 `check --full` 零新增噪音核验可紧随执行并记录输出），结果一并写入 `## Implementation note`。

---

## Execution detail

### Verified contracts

- `internal/config/config.go:57-61`：`ReviewConfig` 当前含 `MaxRounds int`、`MaxFixChanges int`、`MaxArtifactBytes int64`；`Config.Save()`（`config.go:124-150`）已镜像序列化 `Review ReviewConfig`，因此向 `ReviewConfig` 新增字段后自动支持 `Load`/`Save` 往返。
- `internal/tracker/catalog.go:69-72`：收敛与膨胀诊断码常量定义于此（`DiagnosticReviewRoundCap`、`DiagnosticFixChangeSprawl`、`DiagnosticVerificationArtifactBloat`）；`DiscoverArtifactsWithConfig`（`catalog.go:258-266`）依次调用单票诊断与目录级 `discoverProposalBloatDiagnostics`。
- `internal/tracker/catalog_evidence.go:13-39`：`Options` 结构体承接全部收敛与计划阈值（`MaxReviewRounds`、`MaxFixChanges`、`MaxArtifactBytes`、`MaxActiveTickets`）；`sectionBetween`（`catalog_evidence.go:137-147`）遇首个 `^##\s+`（`nextSectionRe`）即截断，因此不能用于跨交错二级标题的 `## Review rounds` 扫描。
- `internal/tracker/catalog_convergence.go:17-165`：`DefaultReviewRoundCap = 2`、`DefaultMaxFixChanges = 5`、`DefaultMaxArtifactBytes = 256 * 1024`、`convergenceArea = "cli-convergence-gates"`；`discoverConvergenceDiagnostics(path, body string, status Status, opts Options) []Diagnostic` 跳过 `status.IsTerminal() || status == StatusPendingVerify`。
- `internal/tracker/catalog_semantics.go:108-125`：`applyWaiver` 精确匹配条件为 `w.Diagnostic != "" && w.Target != "" && strings.TrimSpace(w.Reason) != "" && w.Target != "*"` 且 `d.Code == w.Diagnostic && d.Area == w.Target`。
- `internal/command/catalog_discovery.go:18-34`：`discoverProposalCatalog` 当前逐字段拷贝 `cfg.Review.*` 至 `tracker.Options`，适合提取 `trackerOptionsFromConfig(cfg *config.Config) tracker.Options` 供 `discoverProposalCatalog` 与 `runVerify` 共享。
- `internal/command/exit_error.go:9-29`：`verify` 既有退出码为 `exitCodeOK = 0`、`exitCodeUsage = 1`、`exitCodeCommandFailed = 2`、`exitCodeBreakerTripped = 3`、`exitCodeWriteSetViolation = 4`，`ExitCode(err)` 原样返回正数 `ExitError.Code`。
- `internal/command/verify.go:21-36, 132-228`：`verifyOutput` 序列化 `--json` 输出；`runVerify` 在 L173-179 完成 `MissingChangeNumbers` 校验，L190 调用 `InspectWorkspace`，L197-217 读写熔断器，L219 调用 `verify.RunCommand`；前置收敛拦截点位于 L179 之后、L190 之前。
- `internal/command/frontier.go`：`classifyReady` 将任何含非 `execution-contract-incomplete` 未豁免 `gap` 的票自动归入 `GAPS`（不进 `READY` 或 `NEEDS REFINE`）。

### Execution scenarios

- **正常放行（单次 Round 0 + 双轴 Round 1–2 收敛）**：非终态票含 `### Round 0`、`### Round 1`、`### Round 2` 且无未勾选 Fix、累计 `Fix:` ≤ 5、单票 ≤ 64 KiB → `check`/`frontier` 零收敛诊断，`verify` 正常执行返回 `0`。
- **交错 `## Implementation note` 抗截断**：非终态票在 `## Review rounds` 后穿插 `## Implementation note — Fix 11–14` 再跟 `### Round 2`、`### Round 3` → `discoverConvergenceDiagnostics` 识别 `roundCount == 3 > 2`，报 `gap: review-round-cap`，`frontier` 移入 `GAPS`；围栏代码块（```` ``` ```` / `~~~`）内写的 `### Round 9` 不计入。
- **Round 0 双轨上限与 `roundCount == 0` 守卫**：
  - 含 `### Round 0` + `### Round 0 (recheck 1)` + `### Round 0 (recheck 2)` 且无未勾选 Fix → 复验 2 次已清零，不报 `round0-recheck-cap`；
  - 同上但存在未勾选 Fix 且 `roundCount == 0` → 报 `gap: round0-recheck-cap`；
  - 同上但已进入 `### Round 1`（`roundCount == 1`）且 Round 1 新增未勾选 Fix → 不误报 `round0-recheck-cap`；
  - 出现第 3 次复验（4 个 `### Round 0` 标题）→ 无论 `roundCount` 如何一律报 `gap: round0-recheck-cap`。
- **Fix 两级阶梯**：累计 6 个 `Fix:` 仅报 `warning: fix-change-sprawl`（保留在 `READY WITH WARNINGS`）；累计 11 个 `Fix:` 同时报 `gap: fix-change-cap`（移入 `GAPS`）；当仅配置 `review.max_fix_changes: 12` 而未配 `max_fix_changes_hard` 时，11 个 `Fix:` 不触发倒挂硬阻断，13 个 `Fix:` 同时触发警告与硬阻断。
- **单票 64 KiB vs 非票面 256 KiB**：活跃提案下 `issues/01.md` 为 70 KiB 报 `warning: verification-artifact-bloat`；同提案 `evidence/dump.json` 为 100 KiB 不报、300 KiB 报；`closed/` 下 100 KiB 票面不报。
- **`flowforge verify` 前置收敛拦截与豁免**：对命中未豁免 `review-round-cap` / `round0-recheck-cap` / `fix-change-cap` 的开放票运行 `flowforge verify`，返回退出码 `5`，目标命令零执行（不创建哨兵文件）、票面字节不变、熔断器文件未创建/未递增、stderr 打印原因与精确 waiver 指引、`--json` 输出 `refused: true`、`exit_code: 5`、`convergence_gaps: [...]`；添加精确 `waivers: [{diagnostic: ..., target: cli-convergence-gates, reason: "..."}]` 后同一 `verify` 放行返回 `0`；泛通配 `target: "*"` 不放行。

### Expected tests

- `internal/config/config_test.go`：`TestReviewConfigLoadSave` 断言 `max_round0_rechecks`、`max_fix_changes_hard`、`max_ticket_bytes` 往返保存与未配置零值。
- `internal/tracker/catalog_convergence_test.go`：
  - 扩展 `TestConvergenceReviewRoundCap` 与新增抗截断/围栏代码块测试（`TestConvergenceInterleavedImplementationNoteAndCodeFence`）；
  - 新增 `TestConvergenceRound0RecheckCap`（覆盖 0/1/2 次复验清零、2 次复验+未勾选 Fix、`roundCount > 0` 守卫、3 次复验无条件阻断、自定义 `MaxRound0Rechecks`、终态/`pending-verify` 跳过）；
  - 新增 `TestConvergenceFixChangeCap`（覆盖 5/6/10/11 个 Fix 两级阶梯、`MaxFixChanges > DefaultMaxFixChangesHard` 防倒挂、自定义 `MaxFixChangesHard`）；
  - 扩展 `TestConvergenceWaiverReleasesRoundCap` 覆盖 `round0-recheck-cap` 与 `fix-change-cap` 的精确 waiver 与 `*` 拒绝；
  - 扩展 `TestProposalBloatActiveProposalWarnsAndClosedSkipped` 覆盖 `issues/*.md` 64 KiB vs 非票面 256 KiB 与自定义 `MaxTicketBytes`；
  - 新增 `TestCheckTicketConvergenceCaps`（覆盖三类硬上限、精确 waiver、泛通配 `*`、终态与 `pending-verify` 跳过）。
- `internal/command/catalog_discovery_test.go`：扩展 `TestCatalogDiscoveryReviewThresholdsFromConfig` 覆盖 `max_round0_rechecks`、`max_fix_changes_hard`、`max_ticket_bytes` 透传生效。
- `internal/command/frontier_test.go`：扩展 `TestFrontierRoutesReviewRoundCapTicketsToGaps`（或新增 `TestFrontierRoutesConvergenceHardCapsToGaps`）覆盖 `round0-recheck-cap` 与 `fix-change-cap` 归入 `GAPS` 且不破 16KB 预算。
- `internal/command/verify_test.go`：新增 `TestVerifyConvergenceCapGate` 覆盖未豁免硬上限退出码 `5`（含命令未执行哨兵验证、票面未变更、熔断器未变更、JSON `convergence_gaps` 与 stderr 输出）与精确 waiver 放行；扩展 `TestExitCodeMapsErrors` 覆盖 `exitCodeConvergenceCap`（5）。

### Generated artifacts

- Not applicable — 本票纯 Go 源码与测试，不修改 `assets/`，不触发 `make sync-assets` 或其他代码生成物。

### Conventions

- must 主输出写往 `cmd.OutOrStdout()` / `stdout`，诊断、警告与错误写往 `cmd.ErrOrStderr()` / `stderr` — [root.go](../../../../../../internal/command/root.go)
- `discoverProposalBloatDiagnostics` 复用 `internal/tracker/catalog.go` 的 `warning(code, path, msg)` helper 构造无 Area 警告；票级收敛诊断（`review-round-cap`、`round0-recheck-cap`、`fix-change-sprawl`、`fix-change-cap`）统一携带 `Area: convergenceArea`（`"cli-convergence-gates"`）以接入精确 waiver 匹配链。
- 测试中运行 Go 命令统一使用 `GOPROXY=https://goproxy.cn,direct`，避免直接 `go build ./...` 触发历史归档目录内的 `.throwaway.go` 样本编译。

## Implementation note

### Execution confirmation

- **Group & verification entry**: 单一连续实现组覆盖 Changes 1–5（`Verification schedule`）；组末依次执行 4 条 `flowforge verify` 验收命令（对应 `Done and verify` 第 1–4 项：`internal/config`、`internal/tracker`、`internal/command`、全量 `go test ./internal/... && go vet ./cmd/... ./internal/...`），紧随运行 `go run ./cmd/flowforge check --dir ff-wiki/proposals --full` 核验零新增收敛/膨胀噪音。
- **Write set & constraints**: 严格限定修改 `Constraints` 声明的 12 个 Go 文件及本票面；不修改 `assets/`、Issue Schema 头规范、现有 CLI 参数签名及既有 `0/1/2/3/4` 退出码语义；保持 `check`/`frontier` 16KB 输出预算与既有测试契约；预设测试仅扩展/新增，不弱化既有断言；遇未定义命令、契约冲突或需设计裁决时即刻停止并记录 `## Blocked evidence` 返回 `STATUS: BLOCKED`。
- **Exceptions**: 无（全部 5 项 Changes 均在本轮覆盖，无复用历史证据）。

### Delivery summary

- **Completed Changes**: 1, 2, 3, 4, 5（全部完成并经 `flowforge verify` 勾选留痕；无未完成项）。
- **Files modified (12 Go files + ticket)**:
  - `internal/config/config.go`, `internal/config/config_test.go`
  - `internal/tracker/catalog.go`, `internal/tracker/catalog_evidence.go`, `internal/tracker/catalog_convergence.go`, `internal/tracker/catalog_convergence_test.go`
  - `internal/command/catalog_discovery.go`, `internal/command/catalog_discovery_test.go`, `internal/command/exit_error.go`, `internal/command/verify.go`, `internal/command/verify_test.go`, `internal/command/frontier_test.go`
  - `ff-wiki/proposals/review-convergence-hardening/issues/01-cli-convergence-hardening-and-verify-gate.md`
- **Write-set compliance**: All modifications within write set（未触碰 `assets/` 或其他任何文件）。
- **Verification runs (group 1, baseline `head=0a2c44c`)**:
  1. Change 1 — `env GOPROXY=https://goproxy.cn,direct go test -v ./internal/config -run TestReviewConfig`: exit `0` (`ok flowforge/internal/config 0.467s`, log `.flowforge/verify-logs/review-convergence-hardening/01-cli-convergence-hardening-and-verify-gate-20261212-004546.log`).
  2. Changes 2, 3 (shared run) — `env GOPROXY=https://goproxy.cn,direct go test -v ./internal/tracker -run TestConvergence|TestProposalBloat|TestCheckTicketConvergence`: exit `0` (`ok flowforge/internal/tracker 0.450s`, log `.flowforge/verify-logs/review-convergence-hardening/01-cli-convergence-hardening-and-verify-gate-20261212-004554.log`).
  3. Change 4 — `env GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run TestCatalogDiscovery|TestFrontier|TestVerify|TestAgentFacingChannelsWithinBudget|TestMaxAgentOutputBytesLocked`: exit `0` (`ok flowforge/internal/command 6.240s`, log `.flowforge/verify-logs/review-convergence-hardening/01-cli-convergence-hardening-and-verify-gate-20261212-004605.log`).
  4. Change 5 — `sh -c GOPROXY=https://goproxy.cn,direct go test ./internal/... && go vet ./cmd/... ./internal/...`: exit `0` (all `./internal/...` packages pass & `go vet` clean, log `.flowforge/verify-logs/review-convergence-hardening/01-cli-convergence-hardening-and-verify-gate-20261212-004626.log`).
  5. 本仓真实零新增噪音核验 — `go run ./cmd/flowforge check --dir ff-wiki/proposals --full`: exit `0`（`Checked 127 issues in ff-wiki/proposals`，`✓ Dependency graph is healthy. No cycles or dangling references found.`；全仓 0 条 `review-round-cap`、`round0-recheck-cap`、`fix-change-cap`、`fix-change-sprawl`、`verification-artifact-bloat` 诊断，`review-convergence-hardening` 提案 0 条诊断）。

## Review rounds

### Round 0

- Gaps: none（missing 0 / partial 0 / contradicts 0 / unrequested 0；4 份 `.flowforge/verify-logs/` 实跑日志与本仓 `check --full` 零新增噪音均核实吻合）
- Disposition: none
- Escalated to dual axes: yes

### Round 1

- Fixed point: `7849346b6a1aa74744fb4636fae72edf3fb4e284`（diff base `0a2c44c981ccdfddc034784c119976c68c0a41e3`）
- Fix verification: none, no Fix this round
- Standards: 0 hard violations; 3 `[Low]` judgement-call smells（均非阻塞，转入 Deferred）
- Spec: none（0 findings，全部需求与设计条款逐项吻合）
- Fix changes: none
- Design returns: none
- Repair: none
- Deferred:
  - `[Low]` `internal/tracker/catalog_convergence.go:256-266`（Duplicated Code：`hasExactConvergenceWaiver` 与 `catalog_semantics.go:109,116` 校验条件重复）— 理由：`catalog_semantics.go` 不在本票 Write set 内且两处逻辑语义完全等价、均有单测锁定，无缺陷风险，留待后续重构共享 helper。
  - `[Low]` `internal/command/verify.go:434`（Primitive Obsession：`reportConvergenceCapRefusal` 中硬编码 `"target: cli-convergence-gates"` 而非读取 `gaps[0].Area`）— 理由：所有收敛诊断均使用同一稳定锚点 `cli-convergence-gates` 且输出完全准确，属样式偏好而非功能缺陷。
  - `[Low]` `internal/command/frontier_test.go:1420-1449`（Duplicated Code：测试内联 `runJSON` 与 `runReviewRoundCapFrontier` 相似）— 理由：仅限测试文件内小段辅助函数，不影响生产代码或断言覆盖，按 Round 1 纯 `[Low]` 规则延期收口。
- Counts: 3 review invocations (Round 0 + Standards + Spec) / 0 Fix batches dispatched / 0 recurrences

## Completion evidence

- **Delivered behavior**: 修复 `review-round-cap` 被交错 `## Implementation note` 截断的解析缺陷（`reviewRoundsTail` + 围栏代码块跳过），新增 Round 0 复验硬上限（`round0-recheck-cap`，默认 2 次，含 `roundCount == 0` 守卫）、Fix 两级硬上限（`fix-change-cap`，默认 >10，含 `MaxFixChanges > 10` 防倒挂抬升）、单票 `64 KiB` / 非票面 `256 KiB` 体积分轨、`ReviewConfig` 配置往返与 `trackerOptionsFromConfig` 共享透传，以及 `flowforge verify` 退出码 `5`（`exitCodeConvergenceCap`）前置收敛拦截（拒绝执行外部命令、不写票、不动熔断器，精确 waiver 放行）。
- **Commands run & observed results**:
  - `env GOPROXY=https://goproxy.cn,direct go test -v ./internal/config -run TestReviewConfig` — exit `0` (`ok flowforge/internal/config 0.467s`, log `.flowforge/verify-logs/review-convergence-hardening/01-cli-convergence-hardening-and-verify-gate-20261212-004546.log`)
  - `env GOPROXY=https://goproxy.cn,direct go test -v ./internal/tracker -run "TestConvergence|TestProposalBloat|TestCheckTicketConvergence"` — exit `0` (`ok flowforge/internal/tracker 0.450s`, 9 top-level tests pass, log `.flowforge/verify-logs/review-convergence-hardening/01-cli-convergence-hardening-and-verify-gate-20261212-004554.log`)
  - `env GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run "TestCatalogDiscovery|TestFrontier|TestVerify|TestAgentFacingChannelsWithinBudget|TestMaxAgentOutputBytesLocked"` — exit `0` (`ok flowforge/internal/command 6.240s`, 16KB budget & exit-5 gate pass, log `.flowforge/verify-logs/review-convergence-hardening/01-cli-convergence-hardening-and-verify-gate-20261212-004605.log`)
  - `sh -c "GOPROXY=https://goproxy.cn,direct go test ./internal/... && go vet ./cmd/... ./internal/..."` — exit `0` (all `./internal/...` packages pass, `go vet` clean, log `.flowforge/verify-logs/review-convergence-hardening/01-cli-convergence-hardening-and-verify-gate-20261212-004626.log`)
  - `go run ./cmd/flowforge check --dir ff-wiki/proposals --full` — exit `0` (`Checked 127 issues in ff-wiki/proposals`, 0 convergence/bloat diagnostics across all active and closed proposals)
- **Review axes & dispositions**: Round 0 审计 `ROUND_0_GAPS=0`；Round 1 Standards 轴 0 项硬违规 / 3 项 `[Low]` 异味（全部带单行理由记入 `- Deferred:`），Spec 轴 0 项发现；零阻塞项直接收敛关票。
- **Deviations**: 无设计或规格偏差。
- **Implementation reference**: commit `7849346b6a1aa74744fb4636fae72edf3fb4e284`（diff `0a2c44c..7849346`，12 个 Write set Go 文件 + 本票）。
