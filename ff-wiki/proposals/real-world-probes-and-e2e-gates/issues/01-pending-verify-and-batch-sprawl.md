---
flowforge:
  schema: 1
  role: ticket
  consumes:
    design:
      pending-verify-and-batch-design: 1
---

# 01: `pending-verify` 合法中间态与渐进切票预算告警

**Blocked by:** None
**Status:** open
**Mode:** lightweight

## Delivery

新增受限环境合法中间态 `pending-verify`（不派发给编码 Agent、在 `frontier`/`status` 独立呈现、默认阻断下游硬依赖与 `proposal close` 归档、免除静态收敛误报）以及渐进式切票预算配置与 `ticket-batch-sprawl` 活跃提案告警。

## Design context

本票实现 [合法中间态与渐进切票预算](../design.md#pending-verify-and-batch-design)（design rev 1）：
- `internal/tracker/model.go` 新增 `StatusPendingVerify = "pending-verify"`（非可执行、非终态）及 `FrontierResult.PendingVerify`。
- `internal/tracker/dag.go` 将 `pending-verify` 票独立路由到 `res.PendingVerify` 并按 `(Feature, ID)` 稳定排序，依赖它的下游票自动保持 `Blocked`。
- `internal/tracker/catalog_convergence.go` 与 `catalog.go` 对 `pending-verify` 跳过 `review-round-cap` / `fix-change-sprawl`，并新增 `DiagnosticTicketBatchSprawl = "ticket-batch-sprawl"`（默认预算 `DefaultMaxActiveTickets = 6`，跳过 `closed/`，按提案目录排序输出 `warning`）。
- `internal/config/config.go` 新增 `PlanConfig{ MaxActiveTickets int }`（含 `Save()` 往返保留），`internal/command/catalog_discovery.go` 透传至 `tracker.Options.MaxActiveTickets`。
- `internal/command/frontier.go`（文本分组 + JSON `pending_verify` + `--feature` 过滤 + 非空守卫）、`internal/command/status.go`（汇总行按需展示 `Pending Verify` + `⏸` 图标）与 `internal/command/proposal.go`（阻断归档回归锁）同步对齐。

## Touch points

- `internal/tracker/model.go` — `StatusPendingVerify`、`FrontierResult.PendingVerify`
- `internal/tracker/dag.go` — `IssueGraph.ComputeFrontier`
- `internal/tracker/catalog.go` — `DiagnosticTicketBatchSprawl`、`DiscoverArtifactsWithConfig`
- `internal/tracker/catalog_evidence.go` — `Options.MaxActiveTickets`
- `internal/tracker/catalog_convergence.go` — `DefaultMaxActiveTickets`、`discoverConvergenceDiagnostics`、`discoverBatchSprawlDiagnostics`
- `internal/config/config.go` — `PlanConfig`、`Config.Plan`、`Config.Save`
- `internal/command/catalog_discovery.go` — `discoverProposalCatalog`
- `internal/command/frontier.go` — `newFrontierCmd`（`pending_verify` 路由、JSON 输出、`--feature` 过滤、文本渲染与空队列条件）
- `internal/command/status.go` — `newStatusCmd`（顶部摘要与 `⏸` 图标）
- `internal/config/config_test.go`、`internal/tracker/catalog_convergence_test.go`、`internal/tracker/dag_test.go`、`internal/command/catalog_discovery_test.go`、`internal/command/frontier_test.go`、`internal/command/proposal_test.go`

## Changes

- [ ] 1. 更新 `internal/tracker/model.go` 与 `internal/tracker/dag.go`：新增 `StatusPendingVerify Status = "pending-verify"`（保持 `IsTerminal() == false`、`IsExecutable() == false`），在 `FrontierResult` 新增 `PendingVerify []*Issue`（`json:"pending_verify"`），在 `ComputeFrontier()` 中独立收集并按 `(Feature, ID)` 稳定排序。
- [ ] 2. 更新 `internal/config/config.go`、`internal/tracker/catalog_evidence.go`、`internal/command/catalog_discovery.go`：新增 `PlanConfig{ MaxActiveTickets int }` 挂入 `Config` 与 `Config.Save()`；在 `tracker.Options` 新增 `MaxActiveTickets int` 并经 `discoverProposalCatalog` 透传。
- [ ] 3. 更新 `internal/tracker/catalog.go` 与 `internal/tracker/catalog_convergence.go`：新增 `DiagnosticTicketBatchSprawl = "ticket-batch-sprawl"` 与 `DefaultMaxActiveTickets = 6`；调整 `discoverConvergenceDiagnostics` 接收 `status Status` 并对 `status.IsTerminal() || status == StatusPendingVerify` 返回 `nil`；新增 `discoverBatchSprawlDiagnostics(root, catalog, opts)` 统计活跃提案非终态票数，超预算时发出 `SeverityWarning`（跳过 `closed/` 路径），并在 `DiscoverArtifactsWithConfig` 中追加。
- [ ] 4. 更新 `internal/command/frontier.go` 与 `internal/command/status.go`：`frontier` 支持 `--feature` 过滤 `frontier.PendingVerify`、在紧凑与 `--full` JSON 中输出 `"pending_verify"`、在文本空队列判断中纳入 `len(frontier.PendingVerify) == 0` 并新增 `=== PENDING VERIFY (Static-Reviewed, Awaiting Real-Env Check) ===` 分组；`status` 在 `len(frontier.PendingVerify) > 0` 时于摘要行展示 `Pending Verify: N` 并对 `pending-verify` 票显示 `⏸`。
- [ ] 5. 补充单元测试并执行真实 CLI 验收：在 `internal/config/config_test.go`、`internal/tracker/dag_test.go`、`internal/tracker/catalog_convergence_test.go`、`internal/command/catalog_discovery_test.go`、`internal/command/frontier_test.go`、`internal/command/proposal_test.go` 中覆盖 `pending-verify` 路由/阻断下游/阻断 `proposal close`/免除 `review-round-cap`、`plan.max_active_tickets` 往返与 `ticket-batch-sprawl` 活跃告警及 `closed/` 静默。

## Constraints

- must 保持未配置 `.flowforge/config.yaml` 的零值默认行为（`max_active_tickets` 默认 `6`），不得破坏已有配置字段的 `Load`/`Save` 往返 — [AGENTS.md](../../../../AGENTS.md)
- must 严守 stdout/stderr 分离与 16KB 输出预算：`frontier` 结构化输出走 stdout，诊断告警走 stderr — [AGENTS.md](../../../../AGENTS.md)
- must 不修改历史归档目录 `ff-wiki/proposals/closed/` 与已有其他提案
- Write set: `internal/tracker/model.go`, `internal/tracker/dag.go`, `internal/tracker/dag_test.go`, `internal/tracker/catalog.go`, `internal/tracker/catalog_evidence.go`, `internal/tracker/catalog_convergence.go`, `internal/tracker/catalog_convergence_test.go`, `internal/config/config.go`, `internal/config/config_test.go`, `internal/command/catalog_discovery.go`, `internal/command/catalog_discovery_test.go`, `internal/command/frontier.go`, `internal/command/frontier_test.go`, `internal/command/status.go`, `internal/command/proposal_test.go`

## Done and verify

- 配置、状态机、DAG 与目录诊断单元测试通过：`go test -count=1 ./internal/config ./internal/tracker ./internal/command` — 全部通过，0 失败
- 静态检查通过：`go vet ./cmd/... ./internal/...` — exit 0
- 真实 CLI 扫描全仓提案无误报：`go run ./cmd/flowforge check --dir ff-wiki/proposals --full` — 0 条 `ticket-batch-sprawl` 误报，且 `closed/` 归档提案保持静默

### Verification schedule

本票 Changes 1–5 组成单一连续实现组：按序完成全部代码与单测变更后，统一执行一次 `go test -count=1 ./internal/config ./internal/tracker ./internal/command`、`go vet ./cmd/... ./internal/...` 与全仓 `go run ./cmd/flowforge check --dir ff-wiki/proposals --full`，结果通过 `flowforge verify` 写入各 Change 四元组并存盘于 `.flowforge/verify-logs/real-world-probes-and-e2e-gates/`。

---

## Execution detail

### Verified contracts

- `internal/tracker/model.go:8-29`：`Status` 枚举常量及 `IsTerminal()`（`StatusResolved || StatusClosed || StatusWontfix`）、`IsExecutable()`（`StatusOpen || StatusReadyForAgent`）；`FrontierResult` 位于 `model.go:69-73`。
- `internal/tracker/dag.go:141-200`：`ComputeFrontier()` 在 `StatusClaimed` 处分流非终态票，并按 `!blocker.Status.IsTerminal()` 判定下游阻塞。
- `internal/tracker/catalog.go:239-241`：调用 `discoverConvergenceDiagnostics(path, artifact.Body, artifact.Ticket.Status.IsTerminal(), opts)`；第 `261` 行调用 `discoverProposalBloatDiagnostics(root, opts)`。
- `internal/tracker/catalog_evidence.go:13-35`：`Options` 结构体已携带 `MaxReviewRounds`、`MaxFixChanges`、`MaxArtifactBytes`。
- `internal/tracker/catalog_convergence.go:51-99`：`discoverConvergenceDiagnostics`；`hasPathSegment(path, "closed")` 已存在（`catalog_convergence.go:154-161`）。
- `internal/config/config.go:22-33,110-140`：`Config` 与 `Config.Save` 内的 `fileConfig` 均按字段显式拷贝，新增 `Plan PlanConfig` 时两处必须同步添加。
- `internal/command/catalog_discovery.go:18-33`：`discoverProposalCatalog` 从 `cfg` 拷贝阈值到 `tracker.Options`。
- `internal/command/frontier.go:65-181`：`--feature` 过滤（66-76）、`--json` 输出（83-113）、空队列守卫（127-130）、文本输出（132-178）。
- `internal/command/status.go:70-103`：第 71 行打印顶部摘要行，第 81-101 行映射图标。
- `internal/command/proposal.go:193-214`：`requireAllTicketsTerminal` 已对所有 `!issue.Status.IsTerminal()` 返回 `proposal %q has %d non-terminal ticket(s): %s`。

### Execution scenarios

1. 提案中票 01 为 `**Status:** pending-verify`，票 02 为 `**Status:** open` 且 `**Blocked by:** 01`：
   - `ComputeFrontier()` 将票 01 放入 `PendingVerify`，票 02 放入 `Blocked`（`WaitingOn: ["01"]`），`Ready` 为空；
   - `frontier` 文本输出包含 `PENDING VERIFY` 且不输出 `All tasks ... are resolved/closed.`；
   - `frontier --json` 包含 `"pending_verify"`（紧凑模式为 ticketRef，含 `--feature` 过滤）；
   - `frontier --quiet` 与 `--pi-workflow` 不输出票 01；
   - `proposal close` 拒绝归档并在错误中包含 `01-...md (pending-verify)`。
2. `pending-verify` 票携带 3 轮 `Review rounds` 和未勾 Fix 时，`DiscoverArtifactsWithConfig` 不触发 `review-round-cap` 与 `fix-change-sprawl`。
3. 活跃提案有 7 张 `open`/`pending-verify` 非终态票（默认预算 6）时，报出 1 条 `SeverityWarning` 的 `ticket-batch-sprawl`；若有 6 张或已将部分票设为 `closed` 使非终态 ≤ 6，则不报；自定义 `plan.max_active_tickets: 8` 提高阈值；`closed/2026/...` 下即使有 10 张非终态票也永不报。
4. `.flowforge/config.yaml` 配置 `plan.max_active_tickets: 8` 经 `Load` → `Save` → `Load` 往返无损，且未配置时默认零值按 6 生效。

### Expected tests

- `internal/tracker/dag_test.go`：`TestComputeFrontierPendingVerifyIsolatesAndBlocksDownstream`
- `internal/tracker/catalog_convergence_test.go`：`TestConvergenceSkipsPendingVerify`、`TestBatchSprawlActiveProposalWarnsAndClosedSkipped`
- `internal/config/config_test.go`：`TestPlanConfigRoundTrip`
- `internal/command/catalog_discovery_test.go`：`TestDiscoverProposalCatalogPassesMaxActiveTickets`
- `internal/command/frontier_test.go`：`TestFrontierPendingVerifyJSONAndTextAndFeatureFilter`
- `internal/command/proposal_test.go`：`TestProposalCloseRejectsPendingVerifyTicket`

### Generated artifacts

- 无代码生成产物；仅运行期 `.flowforge/verify-logs/real-world-probes-and-e2e-gates/` 日志（已由 `.gitignore` 忽略）。

### Conventions

- must 复用 `internal/tracker`、`internal/config`、`internal/command` 现有接缝（`discoverProposalCatalog`、`hasPathSegment`、`warning`、`ticketRefs`），不引入多余子命令 — [standards.md](../../../agents/standards.md)
- 所有测试使用 `t.TempDir()`，不在真实工作区残留临时文件。
