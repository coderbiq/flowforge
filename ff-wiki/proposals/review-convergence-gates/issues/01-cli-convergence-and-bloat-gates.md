---
flowforge:
  schema: 1
  role: ticket
  consumes:
    requirements:
      review-convergence-gates-requirements: 1
    design:
      cli-convergence-gates: 1
---

# 01: CLI 审查收敛上限、Fix 蔓延与证据膨胀诊断门禁

**Blocked by:** None
**Status:** open
**Mode:** lightweight

## Delivery

新增 `ReviewConfig` 配置与 3 项 CLI 确定性诊断门禁：`review-round-cap`（`gap` 级，默认 2 轮，非终态票达第 3 轮或第 2 轮仍有未勾选 `Fix:` 时由 `frontier` 自动移入 `GAPS`）、`fix-change-sprawl`（`warning` 级，默认 >5 条 `Fix:`）与 `verification-artifact-bloat`（`warning` 级，默认活跃提案内任意文件 >256 KiB，跳过 `closed/`），并透传配置至 `check` 与 `frontier`。

## Design context

全部阈值与诊断逻辑收敛在 `internal/config` 与 `internal/tracker/catalog_convergence.go`，经 `internal/command/catalog_discovery.go` 单点透传给 `check` 和 `frontier`；复用 `frontier.go` 现有 `classifyReady` 语义（非 `execution-contract-incomplete` 的 `gap` 自动落入 `GAPS`）。本票纯 Go 实现，不修改 `assets/`。

See the design authority at [cli-convergence-gates](../design.md#cli-convergence-gates) and requirements at [requirements.md](../requirements.md#review-convergence-gates-requirements).

## Touch points

- `internal/config/config.go` — `ReviewConfig` 结构体、`Config.Review` 字段及 `Config.Save()` `fileConfig` 透传
- `internal/config/config_test.go` — `ReviewConfig` 往返保存与零值默认测试
- `internal/tracker/catalog.go` — 新增 `DiagnosticReviewRoundCap`、`DiagnosticFixChangeSprawl`、`DiagnosticVerificationArtifactBloat` 常量，并在 `DiscoverArtifactsWithConfig` 中调用收敛与膨胀检查
- `internal/tracker/catalog_evidence.go` — `Options` 新增 `MaxReviewRounds`、`MaxFixChanges`、`MaxArtifactBytes`
- `internal/tracker/catalog_convergence.go` — 实现 `discoverConvergenceDiagnostics` 与 `discoverProposalBloatDiagnostics` 及默认常量
- `internal/tracker/catalog_convergence_test.go` — 全面单测（Round 0 忽略、Round 2 无未勾选 Fix 放行、Round 2 有未勾选 Fix 报 gap、Round 3 报 gap、终态跳过、waiver 生效、>5 Fix warning、活跃提案 >256KiB warning、`closed/` 跳过、自定义阈值）
- `internal/command/catalog_discovery.go` — `discoverProposalCatalog` 透传 `cfg.Review` 三项阈值到 `tracker.Options`
- `internal/command/frontier_test.go` — 新增 `review-round-cap` 票被移入 `GAPS`（不进 `READY` 或 `NEEDS REFINE`）且 16KB 预算不破的测试
- `internal/command/catalog_discovery_test.go` — 新增配置中 `review.*` 自定义阈值经 `discoverProposalCatalog` 生效的测试

## Changes

- [ ] 1. 在 `internal/config/config.go` 中新增 `ReviewConfig`（`MaxRounds int`、`MaxFixChanges int`、`MaxArtifactBytes int64`，含 `yaml` 与 `mapstructure` 标签），挂载到 `Config.Review` 并同步加入 `Config.Save()` 的 `fileConfig`；在 `internal/config/config_test.go` 新增 `TestReviewConfigLoadSave` 覆盖往返保存与未配置零值行为。
- [ ] 2. 在 `internal/tracker/catalog.go` 新增 `DiagnosticReviewRoundCap = "review-round-cap"`、`DiagnosticFixChangeSprawl = "fix-change-sprawl"`、`DiagnosticVerificationArtifactBloat = "verification-artifact-bloat"`，在 `internal/tracker/catalog_evidence.go` 的 `Options` 新增 `MaxReviewRounds`、`MaxFixChanges`、`MaxArtifactBytes`；新增 `internal/tracker/catalog_convergence.go` 实现默认常量（`2`、`5`、`256*1024`）、`discoverConvergenceDiagnostics`（跳过终态票；忽略 `### Round 0`；正整数 `### Round N` 去重计数；`roundCount > maxRounds || (roundCount >= maxRounds && uncheckedFixCount > 0)` 报 `SeverityGap`；`totalFixCount > maxFixChanges` 报 `SeverityWarning`）与 `discoverProposalBloatDiagnostics`（跳过 `closed/`，扫描活跃提案内全部常规文件，超过 `maxArtifactBytes` 报 `SeverityWarning`），并在 `DiscoverArtifactsWithConfig` 中接入调用。
- [ ] 3. 在 `internal/command/catalog_discovery.go` 的 `discoverProposalCatalog` 中透传 `cfg.Review.MaxRounds`、`cfg.Review.MaxFixChanges`、`cfg.Review.MaxArtifactBytes` 至 `tracker.Options`。
- [ ] 4. 编写 `internal/tracker/catalog_convergence_test.go`、在 `internal/command/catalog_discovery_test.go` 与 `internal/command/frontier_test.go` 补充集成回归测试（覆盖 `review-round-cap` 落入 `GAPS` 不进 `READY`/`NEEDS REFINE`、精确 `waiver` 豁免、自定义 `review.*` 配置生效、活跃提案大体积非 `.md` 文件告警与 `closed/` 跳过、以及 `MaxAgentOutputBytes = 16KB` 预算不破）。

## Constraints

- must not 修改 Issue Schema 头规范或破坏现有 CLI 参数签名 — [AGENTS.md](../../../../AGENTS.md#boundaries)
- must not 在 `assets/` 中写入本仓库专用的双机拓扑、本机路径或 Repo ID — [AGENTS.md](../../../../AGENTS.md#boundaries)
- must 修改 `assets/` 后同步 `internal/command/assets/`（`make sync-assets`）并保证 `go test ./internal/...` 全绿 — [AGENTS.md](../../../../AGENTS.md#commands)
- must 保持 `check` 与 `frontier` 默认输出满足 `MaxAgentOutputBytes = 16KB` 预算锁定约束 — [output_budget.go](../../../../internal/command/output_budget.go)
- `discoverProposalBloatDiagnostics` 必须跳过 `closed/` 目录，`discoverConvergenceDiagnostics` 必须跳过终态票（`closed`/`resolved`/`wontfix`），确保全部既有历史归档提案零新增诊断。
- Write set: `internal/config/config.go`, `internal/config/config_test.go`, `internal/tracker/catalog.go`, `internal/tracker/catalog_evidence.go`, `internal/tracker/catalog_convergence.go`, `internal/tracker/catalog_convergence_test.go`, `internal/command/catalog_discovery.go`, `internal/command/catalog_discovery_test.go`, `internal/command/frontier_test.go`

## Done and verify

- 配置往返保存与零值默认通过：`GOPROXY=https://goproxy.cn,direct go test -v ./internal/config -run TestReviewConfig` — 全部通过。
- 收敛上限、Fix 蔓延与膨胀诊断单测通过：`GOPROXY=https://goproxy.cn,direct go test -v ./internal/tracker -run "TestConvergence|TestProposalBloat"` — 全部通过，含终态跳过、`Round 0` 不计入、waiver 豁免与 `closed/` 跳过断言。
- `frontier` 分流、配置透传与 16KB 预算回归通过：`GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run "TestFrontier|TestCatalogDiscovery|TestAgentFacingChannelsWithinBudget|TestMaxAgentOutputBytesLocked"` — 全部通过。
- 本仓真实 `check` 零新增噪音与全量回归：`GOPROXY=https://goproxy.cn,direct go test ./internal/... && go vet ./cmd/... ./internal/...` — 0 失败，且对本仓 `ff-wiki/proposals` 运行 `go run ./cmd/flowforge check --dir ff-wiki/proposals --full` 不含任何 `review-round-cap`、`fix-change-sprawl` 或 `verification-artifact-bloat` 诊断。

### Verification schedule

本票 4 项 Changes 组成 1 个连续实现组：按序完成 Changes 1–4 后，在组末集中执行上述 `config`/`tracker`/`command` 针对性测试、本仓 `check --full` 零新增收敛/膨胀诊断核查以及全量 `GOPROXY=https://goproxy.cn,direct go test ./internal/... && go vet ./cmd/... ./internal/...`；全部结果记录在本票 Implementation note 与最终 Completion evidence 中。

---

## Execution detail

### Verified contracts

- `internal/config/config.go:22-33,99-122` 定义 `Config` 与 `Save()` 的 `fileConfig` 镜像结构，新增 `Review ReviewConfig` 需同时加入两处否则 `Save()` 会丢失字段。
- `internal/tracker/catalog.go:36-69,203-256` 集中声明全部 `DiagnosticCode` 并在 `DiscoverArtifactsWithConfig` 中对可执行票据依次调用 `discoverEvidenceDiagnostics`、`discoverStandardsDiagnostics`；`buildSemanticDiagnostics` 会自动将票据 frontmatter 中的精确 `waivers` 匹配应用到该票的 `Diagnostic`（只要 `d.Artifact == ticket.Path` 且 `d.Code == waiver.Diagnostic`）。
- `internal/tracker/catalog_evidence.go:13-24,122-132` 定义 `Options` 与 `sectionBetween(body, heading)` 辅助函数，可直接复用截取 `## Review rounds` 与 `## Changes` 区块。
- `internal/command/catalog_discovery.go:18-30` 是 `check.go:43` 与 `frontier.go:44` 共同调用的唯一配置透传点。
- `internal/command/frontier.go:208-247` 的 `classifyReady` 仅把「只含 `execution-contract-incomplete`」的票放入 `needsRefine`，其余任何未豁免 `SeverityGap`（包括新的 `review-round-cap`）自动落入 `gaps`。
- 验证调度：1 个连续组（Changes 1–4），组末集中执行全部单测、本仓实测与全量回归。

### Execution scenarios

- **Success — Round 2 无未勾选 Fix 正常放行**：非终态票含 `### Round 0`、`### Round 1`、`### Round 2` 且 `## Changes` 中所有 Fix 均已 `[x]`，`discoverConvergenceDiagnostics` 返回 0 条 `review-round-cap`。
- **Failure / Counterexample — Round 2 仍有未勾选 Fix 被 CLI 拦截**：同上票面若存在 1 条未勾选 `- [ ] 6. Fix: ...`，`check` 报 `gap: review-round-cap`，`frontier` 将该票归入 `GAPS`（不在 `READY`，也不在 `NEEDS REFINE`）；添加对应 `waiver` 或置为 `Status: closed` 后诊断消除。
- **Failure / Counterexample — Fix 蔓延与大体积非 `.md` 文件告警**：非终态票含 6 条 `Fix:`（不论勾选与否）触发 `warning: fix-change-sprawl`；活跃提案下放入 300 KiB 的 `evidence/dump.json` 触发 `warning: verification-artifact-bloat`；同一 300 KiB 文件放在 `closed/2026/old/` 下不触发告警。
- **Success — 自定义配置阈值生效**：项目 `.flowforge/config.yaml` 配置 `review.max_rounds: 3` 后，含 `### Round 2` + 未勾选 Fix 的票不再触发 `review-round-cap`，直到 Round 3 仍有未勾选 Fix 才触发。

### Expected tests

- `GOPROXY=https://goproxy.cn,direct go test -v ./internal/config -run TestReviewConfig` — 覆盖 Done item 1。
- `GOPROXY=https://goproxy.cn,direct go test -v ./internal/tracker -run "TestConvergence|TestProposalBloat"` — 覆盖 Done item 2。
- `GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run "TestFrontier|TestCatalogDiscovery|TestAgentFacingChannelsWithinBudget|TestMaxAgentOutputBytesLocked"` — 覆盖 Done item 3。
- `GOPROXY=https://goproxy.cn,direct go test ./internal/... && go vet ./cmd/... ./internal/...` 与本仓 `check --full` grep 验证零新增收敛/膨胀诊断 — 覆盖 Done item 4。

### Generated artifacts

Not applicable — 本票不修改 `assets/`，不触发 `internal/command/assets/` 同步。

### Conventions

- must 主输出写往 `cmd.OutOrStdout()` / `stdout`，告警与错误写往 `cmd.ErrOrStderr()` / `stderr` — [root.go](../../../../internal/command/root.go)
- 所有测试使用 `t.TempDir()` 与 `withWorkingDir` 隔离，不修改仓库内历史提案。
