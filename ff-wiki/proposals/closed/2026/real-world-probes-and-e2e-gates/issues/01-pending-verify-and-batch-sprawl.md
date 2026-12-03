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
**Status:** closed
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

- [x] 1. 更新 `internal/tracker/model.go` 与 `internal/tracker/dag.go`：新增 `StatusPendingVerify Status = "pending-verify"`（保持 `IsTerminal() == false`、`IsExecutable() == false`），在 `FrontierResult` 新增 `PendingVerify []*Issue`（`json:"pending_verify"`），在 `ComputeFrontier()` 中独立收集并按 `(Feature, ID)` 稳定排序。
  - cmd: go test -count=1 ./internal/config ./internal/tracker ./internal/command
  - exit: 0
  - output: ok flowforge/internal/command 3.040s (log: .flowforge/verify-logs/real-world-probes-and-e2e-gates/01-pending-verify-and-batch-sprawl-20261203-152639.log)
  - artifact: internal/tracker/catalog_convergence_test.go
- [x] 2. 更新 `internal/config/config.go`、`internal/tracker/catalog_evidence.go`、`internal/command/catalog_discovery.go`：新增 `PlanConfig{ MaxActiveTickets int }` 挂入 `Config` 与 `Config.Save()`；在 `tracker.Options` 新增 `MaxActiveTickets int` 并经 `discoverProposalCatalog` 透传。
  - cmd: go test -count=1 ./internal/config ./internal/tracker ./internal/command
  - exit: 0
  - output: ok flowforge/internal/command 3.040s (log: .flowforge/verify-logs/real-world-probes-and-e2e-gates/01-pending-verify-and-batch-sprawl-20261203-152639.log)
  - artifact: internal/tracker/catalog_convergence_test.go
- [x] 3. 更新 `internal/tracker/catalog.go` 与 `internal/tracker/catalog_convergence.go`：新增 `DiagnosticTicketBatchSprawl = "ticket-batch-sprawl"` 与 `DefaultMaxActiveTickets = 6`；调整 `discoverConvergenceDiagnostics` 接收 `status Status` 并对 `status.IsTerminal() || status == StatusPendingVerify` 返回 `nil`；新增 `discoverBatchSprawlDiagnostics(root, catalog, opts)` 统计活跃提案非终态票数，超预算时发出 `SeverityWarning`（跳过 `closed/` 路径），并在 `DiscoverArtifactsWithConfig` 中追加。
  - cmd: go test -count=1 ./internal/config ./internal/tracker ./internal/command
  - exit: 0
  - output: ok flowforge/internal/command 3.040s (log: .flowforge/verify-logs/real-world-probes-and-e2e-gates/01-pending-verify-and-batch-sprawl-20261203-152639.log)
  - artifact: internal/tracker/catalog_convergence_test.go
- [x] 4. 更新 `internal/command/frontier.go` 与 `internal/command/status.go`：`frontier` 支持 `--feature` 过滤 `frontier.PendingVerify`、在紧凑与 `--full` JSON 中输出 `"pending_verify"`、在文本空队列判断中纳入 `len(frontier.PendingVerify) == 0` 并新增 `=== PENDING VERIFY (Static-Reviewed, Awaiting Real-Env Check) ===` 分组；`status` 在 `len(frontier.PendingVerify) > 0` 时于摘要行展示 `Pending Verify: N` 并对 `pending-verify` 票显示 `⏸`。
  - cmd: go test -count=1 ./internal/config ./internal/tracker ./internal/command
  - exit: 0
  - output: ok flowforge/internal/command 3.040s (log: .flowforge/verify-logs/real-world-probes-and-e2e-gates/01-pending-verify-and-batch-sprawl-20261203-152639.log)
  - artifact: internal/tracker/catalog_convergence_test.go
- [x] 5. 补充单元测试并执行真实 CLI 验收：在 `internal/config/config_test.go`、`internal/tracker/dag_test.go`、`internal/tracker/catalog_convergence_test.go`、`internal/command/catalog_discovery_test.go`、`internal/command/frontier_test.go`、`internal/command/proposal_test.go` 中覆盖 `pending-verify` 路由/阻断下游/阻断 `proposal close`/免除 `review-round-cap`、`plan.max_active_tickets` 往返与 `ticket-batch-sprawl` 活跃告警及 `closed/` 静默。
  - cmd: go test -count=1 ./internal/config ./internal/tracker ./internal/command
  - exit: 0
  - output: ok flowforge/internal/command 3.040s (log: .flowforge/verify-logs/real-world-probes-and-e2e-gates/01-pending-verify-and-batch-sprawl-20261203-152639.log)
  - artifact: internal/tracker/catalog_convergence_test.go
- [x] 6. Fix: 为 Change 5 的真 CLI 验收补齐可复核证据：编译 `cmd/flowforge` 为临时二进制，在临时提案库分别执行 `frontier --json`、`status` 与预期拒绝的 `proposal close`；将精确命令、预期/实际退出码和关键输出记录到本票 Implementation note，完整原始输出存入 `.flowforge/verify-logs/real-world-probes-and-e2e-gates/`，并引用编译时固定提交 `8e8aab1`。不改源码、预置测试或验收语义。
  - cmd: /tmp/flowforge-ticket01-e2e/flowforge status --dir /tmp/flowforge-ticket01-e2e/proposals
  - exit: 0
  - output: ⛔ #02 fixture downstream ticket (open) (log: .flowforge/verify-logs/real-world-probes-and-e2e-gates/01-pending-verify-and-batch-sprawl-20261203-153455.log)
  - artifact: ff-wiki/proposals/real-world-probes-and-e2e-gates/issues/01-pending-verify-and-batch-sprawl.md
- [x] 7. Fix: 限制 `internal/command/frontier.go` 新增的默认文本 `PENDING VERIFY` 预览：最多显示前 6 张，单项标题和路径各限制到 160 字节安全的 UTF-8 边界，其余票输出明确的剩余数量及 `--full` 提示；`--full` 保留全部票，`--json`、`--quiet`、`--pi-workflow` 语义不变。由独立 Plan 测试作者在既有写集 `internal/command/frontier_test.go` 增加 100 张 `pending-verify` 长标题票的默认输出 ≤ 16384 字节、截断提示和 `--full` 完整列表回归测试。
  - cmd: go test -count=1 ./internal/config ./internal/tracker ./internal/command
  - exit: 0
  - output: ok flowforge/internal/command 3.061s (log: .flowforge/verify-logs/real-world-probes-and-e2e-gates/01-pending-verify-and-batch-sprawl-20261203-154952.log)
  - artifact: internal/command/frontier.go

## Constraints

- must 保持未配置 `.flowforge/config.yaml` 的零值默认行为（`max_active_tickets` 默认 `6`），不得破坏已有配置字段的 `Load`/`Save` 往返 — [AGENTS.md](../../../../../../AGENTS.md)
- must 严守 stdout/stderr 分离与 16KB 输出预算：`frontier` 结构化输出走 stdout，诊断告警走 stderr — [AGENTS.md](../../../../../../AGENTS.md)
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

- must 复用 `internal/tracker`、`internal/config`、`internal/command` 现有接缝（`discoverProposalCatalog`、`hasPathSegment`、`warning`、`ticketRefs`），不引入多余子命令 — [standards.md](../../../../../agents/standards.md)
- 所有测试使用 `t.TempDir()`，不在真实工作区残留临时文件。

---

## Implementation note

### Round confirmation (lightweight round 2, Group 1 = Changes 1–5)

- **Effective verification entry**: unchanged from round 1 — this ticket's own `### Verification schedule`, whose single group is "Changes 1–5 组成单一连续实现组". This round executes that one group once: `go test -count=1 ./internal/config ./internal/tracker ./internal/command` → 全部通过、0 失败; `go vet ./cmd/... ./internal/...` → exit 0; `go run ./cmd/flowforge check --dir ff-wiki/proposals --full` → 0 条 `ticket-batch-sprawl` 误报且 `closed/` 归档提案保持静默. No Change is left uncovered and no earlier result is proposed for reuse, so nothing is re-run under a second step.
- **Fixed point this round**: base commit `03d5321` plus the uncommitted ticket worktree (Changes 1–4 source + Change 5's six test files, authored independently by the Plan test author). No Change text, Constraint, or scenario of this ticket changed since round 1.
- **Failure conditions that send the work back**: (a) any edit outside `## Constraints` → `Write set:` (the 15 files it lists); (b) a Change needing a responsibility/interface/seam decision instead of the described mechanical edit; (c) a schedule that no longer matches this fixed point or a named command that does not exist — including a non-zero exit from any published command, which leaves the affected Changes `- [ ]`; (d) any need to touch `*_test.go` (this session holds no test-author grant: the tests are Plan-authored and must be reported, not patched).
- **Write set and test permission**: writes are limited to the 15 files in the `Write set:` plus this ticket file; the six preset test files named by Change 5 are read-only for this session.
- **Exception carried**: `flowforge verify` (installed version) accepts a single `--artifact` per invocation and restates one quadruple per Change on every run naming it. The group's three commands therefore each run once with `--changes 1-5`, and the surviving per-Change quadruple is the last group run (`go test`, run third in this round); all three runs with their exit codes, verbatim key lines, and persisted log paths are recorded below.

### Round 1 (previous implementer session): confirmation, stop state, and read-only smoke

#### Round 1 confirmation (lightweight, Group 1 = Changes 1–5)

- **Effective verification entry**: this ticket publishes a complete `### Verification schedule` whose single group is "Changes 1–5 组成单一连续实现组". This round executes exactly that group. Published commands and expected results: `go test -count=1 ./internal/config ./internal/tracker ./internal/command` → 全部通过、0 失败; `go vet ./cmd/... ./internal/...` → exit 0; `go run ./cmd/flowforge check --dir ff-wiki/proposals --full` → 0 条 `ticket-batch-sprawl` 误报且 `closed/` 归档提案保持静默. Each is run once for the whole group and its quadruple is attached to every Change it covers.
- **Failure conditions that send the work back**: (a) any edit outside the `## Constraints` `Write set:` (15 files, listed there); (b) a Change that would need a responsibility/interface/seam decision rather than the described mechanical edit; (c) a named command that does not exist or a schedule that no longer matches this fixed point (`03d5321`, worktree clean); (d) a verification run exiting non-zero — the affected Changes stay `- [ ]`.
- **Preset tests**: only the six test files Change 5 names (`internal/config/config_test.go`, `internal/tracker/dag_test.go`, `internal/tracker/catalog_convergence_test.go`, `internal/command/catalog_discovery_test.go`, `internal/command/frontier_test.go`, `internal/command/proposal_test.go`) may be added to or edited; no other preset test is touched.
- **Exceptions carried**: none — no Change is left uncovered, no earlier result is proposed for reuse, and `internal/command/proposal.go` needs no edit (Design context lists it only as the regression lock that `TestProposalCloseRejectsPendingVerifyTicket` pins; it is not in the `Write set`). Fact re-checked this round: `flowforge_test_authority` reports `eligible: true` with `grant.status: missing` for this session, so test-file writes depend on a grant record being present.

#### Work state at the stop

Changes 1–4 are implemented in the worktree (uncommitted, all `- [ ]` left unchecked because the group's published checks never ran); Change 5 is not started beyond one refused test-file edit. Modified files: `internal/tracker/model.go`, `internal/tracker/dag.go`, `internal/tracker/catalog.go`, `internal/tracker/catalog_evidence.go`, `internal/tracker/catalog_convergence.go`, `internal/config/config.go`, `internal/command/catalog_discovery.go`, `internal/command/frontier.go`, `internal/command/status.go`, plus this ticket. All within the `## Constraints` `Write set:`.

#### Behavior observed for Changes 1–4 (read-only smoke, `/tmp` fixtures — not a substitute for Change 5's unit tests)

Built `/tmp/ff-smoke-bin` from the worktree and ran it against throwaway proposal trees under `/tmp`, so the design's `### Execution scenarios` were exercised without touching this repository:

- scenario 1: fixture `alpha/01` = `pending-verify`, `alpha/02` = `open` blocked by `01`, `beta/03` = `pending-verify`. `frontier` text printed `=== PENDING VERIFY (Static-Reviewed, Awaiting Real-Env Check) ===` with `⏸ [alpha] #01 …` and `⏸ [beta] #03 …`, printed `⛔ #02 waits on 01 (Waiting on: [01])`, and did **not** print `All tasks … are resolved/closed.`; `--json` carried `"pending_verify"` (compact `ticketRef` form); `--json --feature alpha` narrowed it to `[{"id":"01",…}]`; `--quiet` printed nothing; `status` printed `Frontier Ready: 0 | In Progress: 0 | Blocked: 1 | Pending Verify: 2` and the `⏸` icon per pending ticket; `proposal close alpha` failed with `proposal "alpha" has 2 non-terminal ticket(s): issues/01-p.md (pending-verify), issues/02-w.md (open)`.
- scenario 3: with the shipped budget (no `.flowforge/config.yaml`) a proposal holding 7 non-terminal tickets reported exactly one `warning:ticket-batch-sprawl`, a sibling proposal holding 6 reported none, and `closed/2026/old` holding 10 reported none; after writing `plan:\n  max_active_tickets: 8` into `<root>/.flowforge/config.yaml` the 7-ticket proposal fell silent; `check --dir <archived proposal>` reported none either.

Scenarios 2 and 4 are covered only by the unit tests that Change 5 could not write in round 1, so they remained unproven in round 1 (round 2 runs them below).

### Round 2 result (fresh implementer, same fixed point, group executed once)

- **Contract re-check before running** (no Change, Constraint, scenario or schedule line changed since round 1): ticket Changes 1–5, `## Constraints`, `## Done and verify`, `### Verification schedule`, `### Execution scenarios`, `### Expected tests`, `#pending-verify-and-batch-design` (design rev 1, which consumes `#pending-verify-and-batch-req` req rev 1), `AGENTS.md` stdout/stderr + 16KB + zero-value invariants, `standards.md` seam reuse. Delivered code matches the design: `StatusPendingVerify` deliberately absent from `IsTerminal()`/`IsExecutable()`; `discoverConvergenceDiagnostics` takes `Status` and returns `nil` for terminal **or** `pending-verify`; `discoverBatchSprawlDiagnostics` skips any `closed` path segment for both the scanned root and each proposal dir, sorts proposal dirs, and falls back to `DefaultMaxActiveTickets = 6` for a zero budget; `PlanConfig` is mirrored in `Config` **and** `Save`'s `fileConfig`; `frontier` projects `--feature`, compact/full `pending_verify`, the empty-queue guard, and the `=== PENDING VERIFY …===` group; `status` adds the conditional summary segment plus the `⏸` icon.
- **Change 5 preset tests (Plan-authored; this session wrote no `*_test.go`)**: `TestPlanConfigRoundTrip` (config), `TestComputeFrontierPendingVerifyIsolatesAndBlocksDownstream` (dag), `TestConvergenceSkipsPendingVerify` + `TestBatchSprawlActiveProposalWarnsAndClosedSkipped` (convergence), `TestDiscoverProposalCatalogPassesMaxActiveTickets` (catalog discovery), `TestFrontierPendingVerifyJSONAndTextAndFeatureFilter` (frontier text/JSON/`--feature`/`--quiet`/`--pi-workflow`/`status`), `TestProposalCloseRejectsPendingVerifyTicket` (proposal close) — 7 named tests in the six files Change 5 names, verified present and untouched by this session.
- **Group runs — each published command executed exactly once through `flowforge verify --changes 1-5 --check`**; `flowforge verify` restates one quadruple per Change per run, so the surviving quadruple under Changes 1–5 is run 3 (the unit-test gate) and runs 1–2 stay recorded here with their persisted logs:

  | # | command | exit | key result (verbatim) | log |
  |---|---|---|---|---|
  | 1 | `go vet ./cmd/... ./internal/...` | 0 | `(no output)` — clean | `.flowforge/verify-logs/real-world-probes-and-e2e-gates/01-pending-verify-and-batch-sprawl-20261203-152629.log` |
  | 2 | `go run ./cmd/flowforge check --dir ff-wiki/proposals --full` | 0 | `✓ Dependency graph is healthy. No cycles or dangling references found.` | `.flowforge/verify-logs/real-world-probes-and-e2e-gates/01-pending-verify-and-batch-sprawl-20261203-152631.log` |
  | 3 | `go test -count=1 ./internal/config ./internal/tracker ./internal/command` | 0 | `ok flowforge/internal/config 0.033s` / `ok flowforge/internal/tracker 0.768s` / `ok flowforge/internal/command 3.040s` | `.flowforge/verify-logs/real-world-probes-and-e2e-gates/01-pending-verify-and-batch-sprawl-20261203-152639.log` |

- **Run 2 acceptance read-out** (the whole repo's `--full` scan, `grep` over the persisted log): `ticket-batch-sprawl` 0 lines — no false positive anywhere, and no `closed/`-archived proposal reported one; every diagnostic line left in the log is pre-existing outside this ticket (`evidence-missing` 202, `evidence-artifact-missing` 33, `upstream-changed` 16, `legacy-metadata` 10, `missing-required-metadata` 5, `untracked-upstream` 3, `missing-anchor` 1), and no `blocked-evidence-present`, `execution-contract-incomplete`, `review-round-cap` or `fix-change-sprawl` line appears for this ticket. The `ticket-batch-sprawl`/budget/`closed/` silence behaviour itself is pinned by run 3's `TestBatchSprawlActiveProposalWarnsAndClosedSkipped` and `TestDiscoverProposalCatalogPassesMaxActiveTickets`.
- **Resolved blocker cleaned**: round 1's `## Blocked evidence` section (test-author grant unavailable) was removed once the blocker was gone — Change 5's tests now exist as Plan-authored files and this session made no `*_test.go` edit — so `blocked-evidence-present` no longer fires on this ticket. That blocker's full history lives in the round-1 session output.
- **Files in the delivered change set** (round 2 added no code edit; round 1's implementation is retained as-is): `internal/tracker/model.go`, `internal/tracker/dag.go`, `internal/tracker/catalog.go`, `internal/tracker/catalog_evidence.go`, `internal/tracker/catalog_convergence.go`, `internal/config/config.go`, `internal/command/catalog_discovery.go`, `internal/command/frontier.go`, `internal/command/status.go` + the six Change 5 test files + this ticket.
- **Write-set compliance**: All modifications within write set — `git status --porcelain` lists exactly the 15 `Write set:` files plus this ticket; `.flowforge/verify-logs/real-world-probes-and-e2e-gates/` is gitignored.
- **Deliberately not done in this session**: no review, no `**Status:**` change, no Completion evidence, no push — they belong to the reviewing session and the main round.

### Round 0 fix result (Fix Change 6, fixed point `8e8aab1`)

#### Fix-round confirmation

- **Effective verification entry**: this round's `Fix verification` published in `## Review rounds` → `### Round 0` (it governs Fix Change 6 and outranks the schedule for this Change). Its four commands were executed once each at fixed point `8e8aab1` (`git rev-parse HEAD` = `8e8aab1e4c420c2c10afe446b631217ae34634c0`, clean worktree for all tracked source/test/config files), against the throwaway proposal library it prescribes:
  1. `go build -trimpath -o /tmp/flowforge-ticket01-e2e/flowforge ./cmd/flowforge`
  2. `/tmp/flowforge-ticket01-e2e/flowforge frontier --dir /tmp/flowforge-ticket01-e2e/proposals --feature alpha --json` — must carry `pending_verify` and ticket 02 blocked
  3. `/tmp/flowforge-ticket01-e2e/flowforge status --dir /tmp/flowforge-ticket01-e2e/proposals` — must carry `Pending Verify: 1`
  4. `/tmp/flowforge-ticket01-e2e/flowforge proposal close alpha --dir /tmp/flowforge-ticket01-e2e/proposals` — must exit non-zero and name `pending-verify`
- **Failure conditions that send the work back**: (a) a real-CLI observation that does not match its stated expectation, or a `proposal close` that is reported as exit 0 (it must stay non-zero); (b) any need to edit source, `*_test.go`, configuration or a tool to make the observation pass; (c) a fixture that does not reproduce `pending-verify` + downstream block; (d) any file written outside this ticket, this proposal's journal, and the gitignored `.flowforge/verify-logs/`.
- **Write set / test permission**: this round edits no file from the `## Constraints` `Write set:` — all of it was already delivered and committed in `8e8aab1`; the only writes are this ticket's Implementation note, this proposal's journal record, and logs/fixture copies under the gitignored `.flowforge/verify-logs/real-world-probes-and-e2e-gates/`.
- **Reuse proposed, not re-run**: because no source, test, config, dependency, tool or runtime changed this round, the earlier three schedule checks are proposed for review to reuse at the same fixed point — `go test -count=1 ./internal/config ./internal/tracker ./internal/command` (log `…-20261203-152639.log`), `go vet ./cmd/... ./internal/...` (log `…-20261203-152629.log`), `go run ./cmd/flowforge check --dir ff-wiki/proposals --full` (log `…-20261203-152631.log`). This round did not re-run them.

#### Fixture (archived verbatim alongside the raw output)

`/tmp/flowforge-ticket01-e2e/proposals/alpha/issues/01-p.md` (`**Status:** pending-verify`, `**Blocked by:** None`) and `/tmp/flowforge-ticket01-e2e/proposals/alpha/issues/02-q.md` (`**Status:** open`, `**Blocked by:** 01`), both with `flowforge: {schema: 1, role: ticket}` frontmatter. Exact bytes copied to `.flowforge/verify-logs/real-world-probes-and-e2e-gates/fix6-fixture-alpha-01-p.md` and `…-alpha-02-q.md`. No `.flowforge/config.yaml` exists in the fixture root, so the shipped `DefaultMaxActiveTickets = 6` default applies.

#### Real-CLI runs — each command executed exactly once through `flowforge verify --changes 6`

| # | command (child argv as executed) | child exit | `flowforge verify` exit | key result (verbatim) | raw log |
|---|---|---|---|---|---|
| 1 | `go build -trimpath -o /tmp/flowforge-ticket01-e2e/flowforge ./cmd/flowforge` | 0 | 0 | `(no output)` — binary built (14,499,342 bytes) | `.flowforge/verify-logs/real-world-probes-and-e2e-gates/01-pending-verify-and-batch-sprawl-20261203-153435.log` |
| 2 | `/tmp/flowforge-ticket01-e2e/flowforge frontier --dir /tmp/flowforge-ticket01-e2e/proposals --feature alpha --json` | 0 | 0 | `"pending_verify":[{"id":"01","feature":"alpha","file_path":"/tmp/flowforge-ticket01-e2e/proposals/alpha/issues/01-p.md"}]` and `"blocked":[{"id":"02","feature":"alpha","title":"fixture downstream ticket","waiting_on":["01"]}]` | `.flowforge/verify-logs/real-world-probes-and-e2e-gates/01-pending-verify-and-batch-sprawl-20261203-153439.log` |
| 3 | `/tmp/flowforge-ticket01-e2e/flowforge proposal close alpha --dir /tmp/flowforge-ticket01-e2e/proposals` | **1** (expected) | 2 (verify maps a failed child to 2) | `Error: proposal "alpha" has 2 non-terminal ticket(s): issues/01-p.md (pending-verify), issues/02-q.md (open)` | `.flowforge/verify-logs/real-world-probes-and-e2e-gates/01-pending-verify-and-batch-sprawl-20261203-153450.log` |
| 4 | `/tmp/flowforge-ticket01-e2e/flowforge status --dir /tmp/flowforge-ticket01-e2e/proposals` | 0 | 0 (`checked: 6`) | `Frontier Ready: 0 \| In Progress: 0 \| Blocked: 1 \| Pending Verify: 1` / `⏸ #01 fixture pending-verify ticket (pending-verify)` / `⛔ #02 fixture downstream ticket (open)` | `.flowforge/verify-logs/real-world-probes-and-e2e-gates/01-pending-verify-and-batch-sprawl-20261203-153455.log` |

- **Run 3 is genuinely non-zero and is recorded as such**: child exit `1`, message naming `(pending-verify)`; `/tmp/flowforge-ticket01-e2e/proposals/alpha` was still in place afterwards (no `closed/<year>/alpha` was created). `flowforge verify` cannot leave a non-zero run checked off, so runs 3 and 4 were ordered close-then-status: the expected-rejection run never carried `--check`, and no command was re-run. Its evidence quadruple, restated by hand because run 4's `--check` restated Change 6 (verify re-states a named Change on every run):
  - cmd: /tmp/flowforge-ticket01-e2e/flowforge proposal close alpha --dir /tmp/flowforge-ticket01-e2e/proposals
  - exit: 1
  - output: Error: proposal "alpha" has 2 non-terminal ticket(s): issues/01-p.md (pending-verify), issues/02-q.md (open) (log: .flowforge/verify-logs/real-world-probes-and-e2e-gates/01-pending-verify-and-batch-sprawl-20261203-153450.log)
  - artifact: ff-wiki/proposals/real-world-probes-and-e2e-gates/issues/01-pending-verify-and-batch-sprawl.md
- **Change 6 evidence quadruple** (written by run 4, the only `--check` run) is attached under Change 6 in `## Changes`.
- **Fixture noise, not a delivery finding**: run 2's JSON also reports `"gap:execution-contract-incomplete":1` for `/tmp/…/alpha/issues/02-q.md` — the throwaway downstream ticket carries no `Write set:`/`Execution detail`, so the catalog flags its contract; it lives outside the repository and does not concern this ticket's delivery.
- **Files modified this round**: this ticket (Fix Change 6 checkbox + evidence quadruple + this note) and this proposal's journal (the Round 0 review record). **Write-set compliance**: All modifications within write set — no `## Constraints` `Write set:` file changed this round (`git status --porcelain` shows only the ticket and journal from `ff-wiki/`), and `.flowforge/verify-logs/real-world-probes-and-e2e-gates/` is gitignored.
- **Deliberately not done**: no review, no ticket close, no `**Status:**` change, no Completion evidence, no push, and no `proposal close` outside the `/tmp` fixture.

### Round 7 fix result (Fix Change 7, fixed point `e773dca` + worktree)

#### Fix-round confirmation

- **Effective verification entry**: this round's `Fix verification` published in `## Review rounds` → `### Round 1` (it governs Fix Change 7 and outranks the schedule for this Change). It prescribes, at this fixed point: (1) the preset Plan-authored test `TestFrontierPendingVerifyOutputBudget` already added to `internal/command/frontier_test.go` by the independent Plan session (this session wrote no `*_test.go`); (2) this implementer session edits only `internal/command/frontier.go`; (3) the original Verification schedule trio re-run once each — `go test -count=1 ./internal/config ./internal/tracker ./internal/command`, `go vet ./cmd/... ./internal/...`, `go run ./cmd/flowforge check --dir ff-wiki/proposals --full` — each recorded by `flowforge verify`; (4) a real binary compiled from this round's implementation and the Fix6 fixture library re-checked (`frontier --json`, `status`, expected-rejected `proposal close`) plus the 100-ticket text budget; logs and on-ticket quadruples recorded verbatim, expected non-zero stays non-zero.
- **Failure conditions that send the work back**: (a) any edit outside `internal/command/frontier.go`, this ticket, this proposal's journal, and the gitignored `.flowforge/verify-logs/real-world-probes-and-e2e-gates/` (the preset `frontier_test.go` was already authored by the Plan session and stays untouched); (b) an interface, config, or verification-observation change (returns to Review); (c) a real-CLI observation contradicting its stated expectation, or a `proposal close` rejection reported as exit 0; (d) a non-zero exit from any published schedule command.
- **Write set / test permission**: source writes this round = `internal/command/frontier.go` only (inside the ticket's `Write set:`); the six Change 5 test files including `frontier_test.go` were not modified by this session; ticket + journal text and verify logs are the only other writes.
- **Exception carried**: the schedule's three commands run through `flowforge verify --changes 7`, and verify restates the surviving per-Change quadruple on every run — the surviving quadruple under Change 7 is run 3 (the unit-test gate, run last); all five `--check` runs and the one expected-failure run are recorded in the table below with their persisted logs. The expected-rejection `proposal close` run carries no `--check` (a failed run can never look green) and is recorded by hand in the Fix6-established shape.
- **Pre-change state (counterexample reproduced)**: at the unchanged worktree (only Plan-authored test + ticket/journal text), `go test -count=1 -run TestFrontierPendingVerifyOutputBudget ./internal/command` failed once: `frontier_test.go:162: default pending-verify output emitted 27269 bytes > MaxAgentOutputBytes 16384` — matching the Round 1 review counterexample (25067 bytes via the real binary; the delta is the test's in-process cobra writer). Red state recorded before the fix; the fix followed immediately and no further red run was needed.

#### Code change delivered (the only source edit this round)

`internal/command/frontier.go`: default text `PENDING VERIFY` section now shows at most `maxPendingVerifyPreview = 6` tickets; each shown title and path is clipped to `maxPendingVerifyField = 160` bytes on a UTF-8 rune boundary by the new pure helper `truncateUTF8Bytes`; beyond 6 it prints one line `… N more pending-verify ticket(s) not shown; pass --full to list all <total>`. `--full` keeps every ticket with untruncated fields and no hint line; `--json`, `--quiet`, `--pi-workflow` paths are untouched (the preview applies only to the default text render). Reuses the existing `MaxAgentOutputBytes` budget regime and the existing group form — no new CLI flag or interface.

#### Group runs at this fixed point — each command executed exactly once

| # | command (child argv) | child exit | `flowforge verify` exit | key result (verbatim) | raw log |
|---|---|---|---|---|---|
| 1 | `go vet ./cmd/... ./internal/...` | 0 | 0 | `(no output)` — clean | `.flowforge/verify-logs/real-world-probes-and-e2e-gates/01-pending-verify-and-batch-sprawl-20261203-154947.log` |
| 2 | `go run ./cmd/flowforge check --dir ff-wiki/proposals --full` | 0 | 0 | `✓ Dependency graph is healthy. No cycles or dangling references found.` | `.flowforge/verify-logs/real-world-probes-and-e2e-gates/01-pending-verify-and-batch-sprawl-20261203-154949.log` |
| 3 | `go test -count=1 ./internal/config ./internal/tracker ./internal/command` | 0 | 0 | `ok flowforge/internal/config (…)` / `ok flowforge/internal/tracker (…)` / `ok flowforge/internal/command 3.061s` — includes `TestFrontierPendingVerifyOutputBudget` and all 7 Change 5 tests | `.flowforge/verify-logs/real-world-probes-and-e2e-gates/01-pending-verify-and-batch-sprawl-20261203-154952.log` |
| 4 | `go build -trimpath -o /tmp/flowforge-ticket01-e2e/flowforge ./cmd/flowforge` | 0 | 0 | `(no output)` — binary built (14,500,462 bytes) from this round's worktree | `.flowforge/verify-logs/real-world-probes-and-e2e-gates/01-pending-verify-and-batch-sprawl-20261203-155033.log` |
| 5 | `/tmp/flowforge-ticket01-e2e/flowforge frontier --dir /tmp/flowforge-ticket01-e2e/proposals --feature alpha --json` | 0 | 0 | `"pending_verify":[{"id":"01","feature":"alpha","file_path":"/tmp/flowforge-ticket01-e2e/proposals/alpha/issues/01-p.md",…}]` and `"blocked":[{"id":"02",…,"waiting_on":["01"]}]` — JSON semantics unchanged | `.flowforge/verify-logs/real-world-probes-and-e2e-gates/01-pending-verify-and-batch-sprawl-20261203-155037.log` |
| 6 | `/tmp/flowforge-ticket01-e2e/flowforge status --dir /tmp/flowforge-ticket01-e2e/proposals` | 0 | 0 | `Frontier Ready: 0 \| In Progress: 0 \| Blocked: 1 \| Pending Verify: 1` / `⏸ #01 fixture pending-verify ticket (pending-verify)` / `⛔ #02 fixture downstream ticket (open)` | `.flowforge/verify-logs/real-world-probes-and-e2e-gates/01-pending-verify-and-batch-sprawl-20261203-155039.log` |
| 7 | `/tmp/flowforge-ticket01-e2e/flowforge frontier --dir /tmp/ff-pending-budget-p9nlvh9i --feature alpha` (100 long-title pending-verify tickets) | 0 | 0 | payload 1583 bytes ≤ 16384; exactly 6 `⏸ [alpha] #` lines; `… 94 more pending-verify ticket(s) not shown; pass --full to list all 100`; each shown title clipped to 160 bytes (measured 160, valid UTF-8) | `.flowforge/verify-logs/real-world-probes-and-e2e-gates/01-pending-verify-and-batch-sprawl-20261203-155042.log` |
| 8 | `/tmp/flowforge-ticket01-e2e/flowforge frontier --dir /tmp/ff-pending-budget-p9nlvh9i --feature alpha --full` | 0 | 0 | 100 `⏸ [alpha] #` lines (ids 000–099, all present), no hint line, titles untruncated | `.flowforge/verify-logs/real-world-probes-and-e2e-gates/01-pending-verify-and-batch-sprawl-20261203-155104.log` |
| 9 | `/tmp/flowforge-ticket01-e2e/flowforge proposal close alpha --dir /tmp/flowforge-ticket01-e2e/proposals` | **1** (expected) | 2 (verify maps a failed child to 2) | `proposal "alpha" has 2 non-terminal ticket(s): issues/01-p.md (pending-verify), issues/02-q.md (open)`; `/tmp/…/proposals/alpha` still in place (no `closed/` created) | `.flowforge/verify-logs/real-world-probes-and-e2e-gates/01-pending-verify-and-batch-sprawl-20261203-155207.log` |

- **Run 9 is genuinely non-zero and is recorded as such**: child exit `1`, no `--check`, evidence quadruple restated by hand below (verify cannot leave a non-zero run checked off):
  - cmd: /tmp/flowforge-ticket01-e2e/flowforge proposal close alpha --dir /tmp/flowforge-ticket01-e2e/proposals
  - exit: 1
  - output: proposal "alpha" has 2 non-terminal ticket(s): issues/01-p.md (pending-verify), issues/02-q.md (open) (log: .flowforge/verify-logs/real-world-probes-and-e2e-gates/01-pending-verify-and-batch-sprawl-20261203-155207.log)
  - artifact: internal/command/frontier.go
- **UTF-8 boundary verification beyond the fixture**: a supplementary throwaway fixture (`/tmp/ff-maxfield-ii4hfwpq`, removed after the run) with six `pending-verify` tickets whose titles are 90 CJK characters (270 bytes) produced titles clipped to 159 bytes ending exactly on a 3-byte rune boundary — no split rune, valid UTF-8 — logged in `.flowforge/verify-logs/real-world-probes-and-e2e-gates/01-pending-verify-and-batch-sprawl-20261203-075123-maxfield.log`. The helper's boundary behavior was additionally probed in-process (CJK/ASCII/exact-160/4-byte-emoji cases: all clips valid UTF-8, max 160 bytes).
- **Reuse disposition (owned by Round 1 Fix verification)**: the old CLI observations involve the frontier display under change, so runs 5–9 re-ran them at this fixed point as prescribed; the unaffected config/tracker semantics keep their Round 2 proofs (`…-20261203-152629/152631/152639.log`) — runs 1–3 above re-ran the schedule trio anyway because source changed, so nothing relies on stale evidence.
- **Files modified this round**: `internal/command/frontier.go` (Fix 7), this ticket (Change 7 checkbox + evidence quadruple + this note), this proposal's journal (Round 1 review record, already present), and gitignored verify logs. **Write-set compliance**: All modifications within write set — `git status --porcelain` lists exactly the ticket, journal, `frontier.go`, and Plan-authored `frontier_test.go`; no other `Write set:` file or any other source/test file was touched this round.
- **Deliberately not done**: no review, no ticket close, no `**Status:**` change, no Completion evidence, no push, no branch change, no subagents.

## Review rounds

### Round 0

- Gaps: 1 partial (Change 5 的二进制 CLI 真机验收仅有不可复核的临时 smoke 描述；其余 Changes、三条发布检查及对应原始日志均已核对)。
- Disposition: Fix Change 6 补充真实 CLI 输出与命令记录，不改验收方法或代码；Review owns this evidence repair.
- Escalated to dual axes: no — returned to implementer.
- Fix verification (for Change 6 at `8e8aab1`): 构造 `/tmp/flowforge-ticket01-e2e/proposals/alpha/issues/01-p.md`（`**Status:** pending-verify`，`**Blocked by:** None`）和同目录 `02-q.md`（`**Status:** open`，`**Blocked by:** 01`），完整夹具内容随原始输出留档；从仓库根执行 `go build -trimpath -o /tmp/flowforge-ticket01-e2e/flowforge ./cmd/flowforge`，然后用真实二进制执行 `/tmp/flowforge-ticket01-e2e/flowforge frontier --dir /tmp/flowforge-ticket01-e2e/proposals --feature alpha --json`（须有 `pending_verify` 且 02 阻塞）、`/tmp/flowforge-ticket01-e2e/flowforge status --dir /tmp/flowforge-ticket01-e2e/proposals`（须有 `Pending Verify: 1`）、`/tmp/flowforge-ticket01-e2e/flowforge proposal close alpha --dir /tmp/flowforge-ticket01-e2e/proposals`（须非零并指明 `pending-verify`）；命令、退出码、原始输出及夹具内容落盘至 `.flowforge/verify-logs/real-world-probes-and-e2e-gates/`，票面引用日志。该三命令即设计 §验证策略已指定的二进制验收观察法，不修改其验收标准；`proposal close` 的预期非零必须如实记录，不得伪造为零。早前 `8e8aab1` 的 `go vet`、`go run ./cmd/flowforge check --dir ff-wiki/proposals --full`、`go test -count=1 ./internal/config ./internal/tracker ./internal/command` 证据分别见 Implementation note Round 2 的三份原始日志；本 Fix 只增加文档证据、不修改源码、测试、配置或运行环境，原三条结果在相同代码固定点上提议复用，交给复审核准。若实际修复扩大到源码、测试、配置、依赖、验收命令或运行环境，原三条检查需重新运行并更新 Fix verification，不能仅凭复用关票。

### Round 1

- Fixed point: `e773dca`（源码提交 `8e8aab1`，补证提交 `e773dca`）。
- Standards: [Medium] hard — `frontier` 新增 `PendingVerify` 文本循环不计输出字节，100 张票（每标题 170 字节）默认文本输出 25067 字节，超过票面 16KB 约束；[Low] heuristic — `proposalDir` 与现有 `featureForPath` 有一层目录识别逻辑重复，未触及本票可观测行为。
- Spec: none（规范轴与需求轴分开审阅，需求轴未发现缺陷）。
- Fix changes: 7（只修复新增 `PENDING VERIFY` 默认文本段落的已证实预算超限；`--full` 保留完整可见性）。
- Fix verification (Change 7, fixed point `e773dca`): Counterexample: `/tmp/ff-pending-budget-p9nlvh9i/alpha/issues/` 下的 100 张 `pending-verify` 长标题票，在 `e773dca` 二进制 `/tmp/flowforge-ticket01-e2e/flowforge frontier --dir /tmp/ff-pending-budget-p9nlvh9i --feature alpha` 曾输出 25067 字节；修复后默认输出须不超过 `MaxAgentOutputBytes = 16384`，仍展示前 6 张与剩余 94 张提示，`--full` 展示全部 100 张；通过新增 `TestFrontierPendingVerifyOutputBudget` 锁定。此轮先由独立 Plan 会话在 `internal/command/frontier_test.go` 增加预置测试，再由新实施会话只改 `internal/command/frontier.go`，按照原 Verification schedule 统一执行一次 `go test -count=1 ./internal/config ./internal/tracker ./internal/command`、`go vet ./cmd/... ./internal/...`、`go run ./cmd/flowforge check --dir ff-wiki/proposals --full`，各次运行由 `flowforge verify` 记录；然后从本轮实现编译真实二进制并按 Fix6 所列原始临时提案库复核 `frontier --json`、`status`、预期拒绝的 `proposal close`，以及上述 100 票的文本预算，日志与票面四元组如实记录。原 Change1–6 的已跑结果保留历史归属，不复制旧四元组；旧 CLI 观察涉及改动中的 frontier 展示，应复跑，未受影响的 config/tracker 语义可保留原证明并由 Round0 确认。若修改超出 `frontier.go`、`frontier_test.go`、本票与本提案 journal，或更改接口、配置、验证观察法，则返回 Review 重发 Fix verification。
- Design returns: none.
- Repair: none.
- Deferred: none（[Low] 重复代码不改变验收条件，若 Round 2 零阻塞缺陷则记录带原因的延后项）。
- Counts: 1 dual-axis invocation / 1 Fix batch dispatched / 0 recurrences.

### Round 0 (recheck at `4655832`)

- Gaps: none (missing 0 / partial 0 / contradicts 0 / unrequested 0). The prior Change 5 CLI gap was closed at `e773dca`; Change 7's budget regression, real CLI logs and current full-check logs were independently verified.
- Disposition: none; earlier Changes keep their original proof, while affected `frontier` behavior was re-verified at `4655832`.
- Escalated to dual axes: yes.

### Round 2

- Fixed point: `46558328d79ee8c286eb851383062158451ecdd0`.
- Fix verification: none, no further Fix this round; Change 7's published checks and real CLI observations passed.
- Standards: none; the Round 1 [Medium] 16KB overrun is corrected (100 long-title tickets: default preview 1583 bytes, first 6 with 94 more; `--full` shows 100).
- Spec: none; default preview and `--full` meet the pending verification display contract, and structured/quiet/PI workflow paths are unchanged.
- Fix changes: none.
- Design returns: none.
- Repair: none.
- Deferred: [Low] `proposalDir` and `featureForPath` duplicate directory lifting in two existing helpers (`internal/tracker/catalog_convergence.go:211`, `internal/tracker/catalog.go:433`); no acceptance or hard standard is affected, and Round 2 does not open another Fix batch for this maintenance-only observation.
- Counts: 2 dual-axis invocations / 1 Fix batch dispatched / 0 recurrences.

## Completion evidence

- Delivered at `46558328d79ee8c286eb851383062158451ecdd0` (initial implementation `8e8aab1`, CLI evidence fix `e773dca`): `pending-verify` is a visible non-executable/non-terminal state that blocks dependent tickets and proposal archive; `plan.max_active_tickets` defaults to 6 with `ticket-batch-sprawl` for active proposals; default pending verification text preview is bounded with full listing via `--full`.
- Actual checks at this fixed point: `go test -count=1 ./internal/config ./internal/tracker ./internal/command` exit 0 (log `01-pending-verify-and-batch-sprawl-20261203-154952.log`), `go vet ./cmd/... ./internal/...` exit 0 (log `01-pending-verify-and-batch-sprawl-20261203-154947.log`), `go run ./cmd/flowforge check --dir ff-wiki/proposals --full` exit 0 with zero `ticket-batch-sprawl` false positives (log `01-pending-verify-and-batch-sprawl-20261203-154949.log`); logs under `.flowforge/verify-logs/real-world-probes-and-e2e-gates/`.
- Real binary at this fixed point: `go build -trimpath -o /tmp/flowforge-ticket01-e2e/flowforge ./cmd/flowforge` exit 0, `frontier --json` shows pending 01 and blocked dependent 02, `status` reports `Pending Verify: 1`, `proposal close alpha` correctly refuses with child exit 1, 100-ticket default text preview is 1583 bytes with 94-ticket remainder and `--full` lists all 100. Exact commands, output and log pointers appear in the Implementation note for Fix 7.
- Independent Review: Round 0 recheck zero gaps; Standards Round 2 zero blocking findings (one [Medium] fixed from Round 1, one [Low] deferred as above); Spec Round 1 and Round 2 zero findings. No design deviations or unowned acceptance gaps.
