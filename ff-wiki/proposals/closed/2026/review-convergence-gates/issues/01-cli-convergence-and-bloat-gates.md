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
**Status:** closed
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

- [x] 1. 在 `internal/config/config.go` 中新增 `ReviewConfig`（`MaxRounds int`、`MaxFixChanges int`、`MaxArtifactBytes int64`，含 `yaml` 与 `mapstructure` 标签），挂载到 `Config.Review` 并同步加入 `Config.Save()` 的 `fileConfig`；在 `internal/config/config_test.go` 新增 `TestReviewConfigLoadSave` 覆盖往返保存与未配置零值行为。
  - cmd: env GOPROXY=https://goproxy.cn,direct go test -v ./internal/config -run TestReviewConfig
  - exit: 0
  - output: ok flowforge/internal/config 0.004s (log: .flowforge/verify-logs/review-convergence-gates/01-cli-convergence-and-bloat-gates-20261203-111338.log)
  - artifact: internal/config/config.go
- [x] 2. 在 `internal/tracker/catalog.go` 新增 `DiagnosticReviewRoundCap = "review-round-cap"`、`DiagnosticFixChangeSprawl = "fix-change-sprawl"`、`DiagnosticVerificationArtifactBloat = "verification-artifact-bloat"`，在 `internal/tracker/catalog_evidence.go` 的 `Options` 新增 `MaxReviewRounds`、`MaxFixChanges`、`MaxArtifactBytes`；新增 `internal/tracker/catalog_convergence.go` 实现默认常量（`2`、`5`、`256*1024`）、`discoverConvergenceDiagnostics`（跳过终态票；忽略 `### Round 0`；正整数 `### Round N` 去重计数；`roundCount > maxRounds || (roundCount >= maxRounds && uncheckedFixCount > 0)` 报 `SeverityGap`；`totalFixCount > maxFixChanges` 报 `SeverityWarning`）与 `discoverProposalBloatDiagnostics`（跳过 `closed/`，扫描活跃提案内全部常规文件，超过 `maxArtifactBytes` 报 `SeverityWarning`），并在 `DiscoverArtifactsWithConfig` 中接入调用。
  - cmd: env GOPROXY=https://goproxy.cn,direct go test -v ./internal/tracker -run TestConvergence|TestProposalBloat
  - exit: 0
  - output: ok flowforge/internal/tracker 0.010s (log: .flowforge/verify-logs/review-convergence-gates/01-cli-convergence-and-bloat-gates-20261203-111342.log)
  - artifact: internal/tracker/catalog_convergence.go
- [x] 3. 在 `internal/command/catalog_discovery.go` 的 `discoverProposalCatalog` 中透传 `cfg.Review.MaxRounds`、`cfg.Review.MaxFixChanges`、`cfg.Review.MaxArtifactBytes` 至 `tracker.Options`。
  - cmd: env GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run TestFrontier|TestCatalogDiscovery|TestAgentFacingChannelsWithinBudget|TestMaxAgentOutputBytesLocked
  - exit: 0
  - output: ok flowforge/internal/command 0.099s (log: .flowforge/verify-logs/review-convergence-gates/01-cli-convergence-and-bloat-gates-20261203-111354.log)
  - artifact: internal/command/catalog_discovery.go
- [x] 4. 编写 `internal/tracker/catalog_convergence_test.go`、在 `internal/command/catalog_discovery_test.go` 与 `internal/command/frontier_test.go` 补充集成回归测试（覆盖 `review-round-cap` 落入 `GAPS` 不进 `READY`/`NEEDS REFINE`、精确 `waiver` 豁免、自定义 `review.*` 配置生效、活跃提案大体积非 `.md` 文件告警与 `closed/` 跳过、以及 `MaxAgentOutputBytes = 16KB` 预算不破）。
  - cmd: sh -c GOPROXY=https://goproxy.cn,direct go test ./internal/... && go vet ./cmd/... ./internal/...
  - exit: 0
  - output: ? flowforge/internal/version [no test files] (log: .flowforge/verify-logs/review-convergence-gates/01-cli-convergence-and-bloat-gates-20261203-111358.log)
  - artifact: internal/tracker/catalog.go
- [x] 5. Fix: in `internal/command/catalog_discovery_test.go` `TestCatalogDiscoveryReviewThresholdsFromConfig`, extend the fixture so the `review.max_fix_changes` path is actually asserted: give the ticket at least 6 `Fix:` Changes, keep the first half proving `fix-change-sprawl` is absent under `max_fix_changes: 8`, and add the inverse (same fixture, default/unset `max_fix_changes`) asserting `fix-change-sprawl` is present — covering requirements scenario 5's third threshold end to end. In `internal/tracker/catalog_convergence.go` `discoverProposalBloatDiagnostics`, replace the hand-built `Diagnostic{...}` literal with the existing package helper `warning(DiagnosticVerificationArtifactBloat, path, message)` from `catalog.go` (Standards ①, same-shape reuse; the two Area-carrying convergence diagnostics stay as they are).
  - cmd: env GOPROXY=https://goproxy.cn,direct go test -count=1 ./internal/command -run TestCatalogDiscovery
  - exit: 0
  - output: ok flowforge/internal/command 0.005s (log: .flowforge/verify-logs/review-convergence-gates/01-cli-convergence-and-bloat-gates-20261203-113731.log)
  - artifact: internal/command/catalog_discovery_test.go

## Constraints

- must not 修改 Issue Schema 头规范或破坏现有 CLI 参数签名 — [AGENTS.md](../../../../../../AGENTS.md#boundaries)
- must not 在 `assets/` 中写入本仓库专用的双机拓扑、本机路径或 Repo ID — [AGENTS.md](../../../../../../AGENTS.md#boundaries)
- must 修改 `assets/` 后同步 `internal/command/assets/`（`make sync-assets`）并保证 `go test ./internal/...` 全绿 — [AGENTS.md](../../../../../../AGENTS.md#commands)
- must 保持 `check` 与 `frontier` 默认输出满足 `MaxAgentOutputBytes = 16KB` 预算锁定约束 — [output_budget.go](../../../../../../internal/command/output_budget.go)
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

## Implementation note

### Phase 0 execution confirmation

- **Group executed**: the single continuous group of `### Verification schedule` (Changes 1–4). It publishes the four `## Done and verify` commands, all expected to exit 0; an intermediate Change is not an acceptance event, so nothing was checked before the group's last Change was in place.
- **Failure conditions that would have sent the work back**: a violated `## Constraints` clause (notably `closed/` and terminal tickets must stay diagnostic-free, and `check`/`frontier` must stay inside `MaxAgentOutputBytes = 16KB`); a Verification schedule not matching this fixed point (uncommitted working tree on baseline `362596d`); a published command that does not exist.
- **Write set (not exceeded)**: `internal/config/config.go`, `internal/config/config_test.go`, `internal/tracker/catalog.go`, `internal/tracker/catalog_evidence.go`, `internal/tracker/catalog_convergence.go`, `internal/tracker/catalog_convergence_test.go`, `internal/command/catalog_discovery.go`, `internal/command/catalog_discovery_test.go`, `internal/command/frontier_test.go`.
- **Preset tests**: `catalog_discovery_test.go` and `frontier_test.go` receive new test functions only; no existing test was edited or deleted. `config_test.go` likewise only gains `TestReviewConfigLoadSave`.

### Completed Changes

1, 2, 3, 4 — all four completed and checked. Nothing was left unchecked.

### Commands run (group: Changes 1–4, executed once at the group's end)

| # | Command | exit | Result | Log |
|---|---|---|---|---|
| 1 | `GOPROXY=https://goproxy.cn,direct go test -v ./internal/config -run TestReviewConfig` | 0 | `ok flowforge/internal/config` — `TestReviewConfigLoadSave` PASS (round trip + zero value) | `.flowforge/verify-logs/review-convergence-gates/01-cli-convergence-and-bloat-gates-20261203-111338.log` |
| 2 | `GOPROXY=https://goproxy.cn,direct go test -v ./internal/tracker -run "TestConvergence\|TestProposalBloat"` | 0 | `ok flowforge/internal/tracker` — `TestConvergenceReviewRoundCap` (6 subtests), `TestConvergenceFixChangeSprawl` (4), `TestConvergenceWaiverReleasesRoundCap` (2), `TestProposalBloatActiveProposalWarnsAndClosedSkipped` all PASS | `.flowforge/verify-logs/review-convergence-gates/01-cli-convergence-and-bloat-gates-20261203-111342.log` |
| 3 | `GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run "TestFrontier\|TestCatalogDiscovery\|TestAgentFacingChannelsWithinBudget\|TestMaxAgentOutputBytesLocked"` | 0 | `ok flowforge/internal/command` — including `TestFrontierRoutesReviewRoundCapTicketsToGaps` and `TestCatalogDiscoveryReviewThresholdsFromConfig` | `.flowforge/verify-logs/review-convergence-gates/01-cli-convergence-and-bloat-gates-20261203-111354.log` |
| 4 | `GOPROXY=https://goproxy.cn,direct go test ./internal/... && go vet ./cmd/... ./internal/...` | 0 | 6 packages `ok`, `go vet` silent | `.flowforge/verify-logs/review-convergence-gates/01-cli-convergence-and-bloat-gates-20261203-111358.log` |
| 5 | `go run ./cmd/flowforge check --dir ff-wiki/proposals --full` (real-repo zero-noise audit of Done item 4) | 0 | `Checked 120 issues in ff-wiki/proposals`; 270 `warning:` lines (identical to the pre-change baseline recorded in `journal.md`); 0 `gap:`/`blocker:` lines; **0** occurrences of `review-round-cap`, `fix-change-sprawl`, `verification-artifact-bloat` | `.flowforge/verify-logs/review-convergence-gates/real-repo-check-full-20261203-111428.log` |

Runs 1–4 went through `flowforge verify` and their quadruples are inside `## Changes`. Run 5 was deliberately **not** replayed through `flowforge verify`: it targets the same Change 4 that run 4 already covers, and `verify` re-states a named Change, which would have replaced run 4's full-regression quadruple with the audit result. It executed as a plain command with its complete output captured under the verify-log directory, so both assertions of Done item 4 keep their own record.

Pre-group diagnostic runs (not acceptance events, exit 0 unless noted): `go build -trimpath -o /tmp/ff-build-check ./cmd/flowforge` + `go vet ./cmd/... ./internal/...`; `go test ./internal/tracker ./internal/config ./internal/command` — the first attempt failed only in `TestFrontierRoutesReviewRoundCapTicketsToGaps` because the test decoded the frontier JSON into `map[string][]struct`, which cannot accept the string-valued `detail` key; the parse was corrected and both published runs above come from the fixed tree.

### Deviations and facts re-checked

- **Waiver matching needs an `Area`** (decision by the main session, not an implementer choice). `catalog_semantics.go` `applyWaiver` matches on `Artifact` + `Code` **+ `Area == waiver.target`**, so the Verified-contracts claim that "`Artifact` + `Code` alone enter the waiver chain" is inaccurate. Per the main session's decision, `review-round-cap` and `fix-change-sprawl` carry `Area = "cli-convergence-gates"` (the design area anchor the gating tickets consume, held in the `convergenceArea` constant), so `waivers: [{diagnostic: review-round-cap, target: cli-convergence-gates, reason: ...}]` releases the gate exactly like the `upstream-changed` precedent. `verification-artifact-bloat` stays area-less because it reports a proposal file, not a consumed authority. Reviewer should confirm this once.
- `go build ./...` fails on pre-existing unbuildable fixtures under `ff-wiki/proposals/closed/.../parser-prototype/*.throwaway.go`; the project's documented build command (`go build ./cmd/flowforge`) and the package-scoped `go vet` were used instead.
- `flowforge verify` runs without a shell layer, so the `-run` regular expressions were passed as single argv elements and their recorded `cmd:` lines show no shell quotes; add quotes before replaying runs 2 and 3 in a shell.
- `gofmt -l` flags `internal/command/check.go`, `internal/command/output_budget.go`, `internal/update/manifest.go` and one pre-existing hunk at `internal/command/frontier_test.go:59`; all are pre-existing and untouched. The added code is gofmt-clean.

### Files modified

`internal/config/config.go`, `internal/config/config_test.go`, `internal/tracker/catalog.go`, `internal/tracker/catalog_evidence.go`, `internal/tracker/catalog_convergence.go` (new), `internal/tracker/catalog_convergence_test.go` (new), `internal/command/catalog_discovery.go`, `internal/command/catalog_discovery_test.go`, `internal/command/frontier_test.go`.

### Write-set compliance

All modifications within write set. No file outside it was touched: `assets/`, the repository-root `.gitignore` and `AGENTS.md` are unchanged, and `## Generated artifacts` (Not applicable) held — no `make sync-assets` was needed. Test-file writes were made under the session's test-author grant (paths limited to the four declared test files).

Not done by design: no `flowforge-review` invocation, no `## Completion evidence`, no `**Status:**` change, no commit.

### Fix round 1 (Change 5)

- **Round confirmation** — effective verification entry for this round is `### Round 1` → `Fix verification` (the Changes 1–4 schedule is already closed and does not govern here). Published commands: `go test -count=1 ./internal/command -run "TestCatalogDiscovery|TestConvergence"` and `go test -count=1 ./internal/tracker -run "TestConvergence"`; the `command` package has no `TestConvergence*` function, so the narrower `-run TestCatalogDiscovery` argv recorded under Change 5 has identical coverage. Failure conditions that would have sent the work back: the configured `max_fix_changes: 8` side still reporting `fix-change-sprawl` at six `Fix:` Changes, any new lint diagnostic on `catalog_convergence.go`, or a fixture change that needed `discoverProposalCatalog` itself. Write set this round: `internal/command/catalog_discovery_test.go`, `internal/tracker/catalog_convergence.go` only, and no preset test other than that one fixture may be edited.
- **What changed**
  - `internal/command/catalog_discovery_test.go` `TestCatalogDiscoveryReviewThresholdsFromConfig`: the fixture's `## Changes` now carries six `Fix:` items (`- [ ] 2.` … `- [ ] 7.`, all unchecked so the same fixture's round-cap behaviour is unchanged) — six is over the default budget of five and under the configured eight. Both assertion loops now cover three codes: the shipped defaults (`version: 5.0.0`) must report `review-round-cap`, `fix-change-sprawl` and `verification-artifact-bloat`; the configured thresholds (`max_rounds: 3`, `max_fix_changes: 8`, `max_artifact_bytes: 524288`) must silence all three. No other test in the file was edited.
  - `internal/tracker/catalog_convergence.go` `discoverProposalBloatDiagnostics`: the hand-built `Diagnostic{...}` literal is replaced by `warning(DiagnosticVerificationArtifactBloat, path, fmt.Sprintf(...))` (`catalog.go:439`), which produces the same fields (`warning` sets no `Area`, matching the previous literal). The two `Area: convergenceArea` diagnostics are untouched.
- **Commands run (this round)**

| # | Command | exit | Result | Log |
|---|---|---|---|---|
| 1 | `flowforge verify … --changes 5 --artifact internal/command/catalog_discovery_test.go --check -- env GOPROXY=https://goproxy.cn,direct go test -count=1 ./internal/command -run TestCatalogDiscovery` | 0 | `ok flowforge/internal/command 0.005s`; `checked: 5`, quadruple written inline under Change 5 | `.flowforge/verify-logs/review-convergence-gates/01-cli-convergence-and-bloat-gates-20261203-113731.log` |
| 2 | `env GOPROXY=https://goproxy.cn,direct go test -count=1 ./internal/tracker -run TestConvergence` | 0 | `ok flowforge/internal/tracker 0.009s` — helper reuse leaves the convergence suite green | not persisted (plain run, no Change to attach) |
| 3 | `go vet ./internal/tracker ./internal/command` | 0 | silent | — |
| 4 | `golangci-lint run ./internal/tracker ./internal/command` | 1 | 27 findings, all pre-existing in untouched files (`internal/command/config.go` 6, `assets_deploy.go` 5, `modelset.go` 4, …); **0** in `catalog_convergence.go` or `catalog_discovery_test.go` | `/tmp/lint-fix5.txt` |
| 5 | `gofmt -l internal/command/catalog_discovery_test.go internal/tracker/catalog_convergence.go` | 0 | no output (both files formatted) | — |

- **Counterexample status**: not observed. With `max_fix_changes: 8` and six `Fix:` Changes the configured side asserts the code is absent and run 1 is green; the default side proves the same fixture does report `fix-change-sprawl`, so the fixture is discriminating rather than inert. The `warning()` reuse introduced no compile, vet or lint diagnostic, and `discoverProposalCatalog` was not touched.
- **Reuse (not re-run)**: Done item 4's real-repo `check --full` and full `go test ./internal/...` from the group table above, per the Round 1 `Fix verification` reuse proposal — Change 5 touches one test fixture and one in-package helper call, so no shared interface, configuration or tool trust changed.
- **Write-set compliance**: All modifications within the Change 5 write set (`internal/command/catalog_discovery_test.go`, `internal/tracker/catalog_convergence.go`) plus this ticket's own Change 5 checkbox/quadruple and this note. No other file touched; no commit, no `flowforge-review`, no `## Completion evidence`, no `**Status:**` change. The test-file write ran under the session grant for instance `d9746359-ca84-413e-a9c3-094b8fab9362` (`grant.status: valid`, `paths: ["internal/command/catalog_discovery_test.go"]`); the earlier `## Blocked evidence` section is left verbatim for the main session to annotate as resolved.

## Completion evidence

- **Delivered behavior** (fixed point `29ef24a`, branch `feat/review-convergence-gates`, base `main@362596d`):
  - `internal/config`: new `ReviewConfig` (`max_rounds` / `max_fix_changes` / `max_artifact_bytes`, zero-value = shipped defaults 2 / 5 / 256 KiB) mounted as `Config.Review` and mirrored in `Save()`'s `fileConfig` (round-trip safe).
  - `internal/tracker`: three diagnostics in `catalog_convergence.go` — `review-round-cap` (**gap**: non-terminal ticket with `roundCount > max_rounds`, or `>= max_rounds` with an unchecked `Fix:`; `### Round 0` never counts), `fix-change-sprawl` (**warning**: `> max_fix_changes` Fix Changes, checked or not), `verification-artifact-bloat` (**warning**: any regular file `> max_artifact_bytes` inside an active proposal; `closed/` skipped via `filepath.SkipDir`). Terminal tickets (`closed`/`resolved`/`wontfix`) are silent. The two ticket-level codes carry `Area: cli-convergence-gates` so an exact waiver `{diagnostic: review-round-cap, target: cli-convergence-gates}` releases the gate; `frontier`'s existing `classifyReady` routes the gap into `GAPS` (not `READY`, not `NEEDS REFINE`) with no change to `classifyReady`.
  - `internal/command`: `discoverProposalCatalog` passes `cfg.Review.*` into `tracker.Options` — the single seam shared by `check` and `frontier`.
- **Commands actually run and observed results**: all Done and verify items 1–4 executed at `ab5c85c` through `flowforge verify` (quadruples and `.flowforge/verify-logs/review-convergence-gates/*.log` under Changes 1–4); Fix Change 5 executed at `29ef24a` through `flowforge verify` (quadruple under Change 5). Real-repo `check --dir ff-wiki/proposals --full`: 270 warnings, byte-identical diagnostic lines to the `362596d` baseline, **zero** occurrences of the three new codes. Full regression at `29ef24a` (main session): `GOPROXY=https://goproxy.cn,direct go test -count=1 ./internal/...` → 6 packages ok / 0 FAIL; `go vet ./cmd/... ./internal/...` → clean; `golangci-lint run ./cmd/... ./internal/...` with a fresh cache → 46 findings, identical to the fresh-cache baseline at file+rule+message level (only line shifts in `config.go`). Live smoke on a synthetic proposal confirmed the gate fires for `needs-repair`/`claimed`/`ready-for-agent` and stays silent for `closed`/`wontfix`/`resolved`.
- **Review axes and dispositions**: Round 0 converge audit — zero gaps (checklist a–k all PASS; one dismissal reason corrected in Round 1, conclusion unchanged). Round 1 — Standards axis: 0 hard violations, 4 Low judgement calls; Spec axis: 0 Critical/High/Medium, 2 Low. Dispositions: Spec (a) + Standards ① → Fix Change 5 (verified, discriminating counterexample observed); Spec (c) and Standards ②③④ → `Deferred` with recorded reasons (Round 1). Round 2 — both Round 1 items RESOLVED, no new findings, no recurrence. Zero blocking findings outstanding.
- **Deviations and their handling**: (1) Ticket Verified contracts / design §1.2 assumed "Artifact + Code enters the waiver chain"; the real `applyWaiver` also requires `Area == waiver.target`. Main-session adjudication (journal, ticket Round 1): bind `Area` to the consumed design-area anchor `cli-convergence-gates` — the repository's existing convention for `Area` — so the requirement's "exact waiver release" holds; confirmed by both axes. (2) The `## Blocked evidence` section records a dispatch-handshake timing defect on the main session's side (test-author grant keyed to a child `instanceId` that only exists after start); resolved by issuing the grant in-session, grant revoked afterwards. Both are recorded, not waived silently.
- **Implementation reference**: commits `ab5c85c` (Changes 1–4), `bf4f1a2` (Round 0/1 records + Fix Change 5), `29ef24a` (Fix Change 5 implementation) on `feat/review-convergence-gates`.

## Review rounds

### Round 0

- Gaps: none (missing 0 / partial 0 / contradicts 0 / unrequested 0) — independent read-only converge audit of `362596d..ab5c85c` (committed scope, 11 paths all inside the Write set); checklist a–k all PASS (Round 0 excluded from the cap; Round 2 + unchecked Fix → gap; Round 3 → gap; terminal tickets skipped; closed/ `SkipDir`; zero-value threshold fallback; `cfg.Review` passthrough; `fileConfig` mirror; frontier GAPS routing + 16 KB budget; existing tests append-only).
- Disposition: none. Six candidate gaps dismissed with recorded reasons. **Correction (Round 1):** the Round 0 dismissal of "non-executable `claimed`/`needs-repair` tickets are outside the dispatch surface" used a wrong premise — `artifact.Executable` is set unconditionally for every ticket under `issues/` (`catalog.go:327`), not from `Status.IsExecutable()`. The conclusion (not a gap) stands for a different reason: those non-terminal tickets *are* checked, which is exactly what requirements §2 asks ("仅针对未关闭的非终态票"). Verified empirically in Round 1 (`needs-repair`/`claimed`/`ready-for-agent` → gap fires; `closed`/`wontfix`/`resolved` → silent).
- Escalated to dual axes: yes.

### Round 1

- Fixed point: `ab5c85c` (committed scope `362596d..ab5c85c`, 11 paths, all inside the Write set)
- Fix verification: Change 5 is verified by `GOPROXY=https://goproxy.cn,direct go test -count=1 ./internal/command -run "TestCatalogDiscovery|TestConvergence"` (must pass) plus `GOPROXY=https://goproxy.cn,direct go test -count=1 ./internal/tracker -run "TestConvergence"` (must stay green after the `warning()` helper reuse); the counterexample that exposes a partial fix is a `max_fix_changes: 8` fixture that still reports `fix-change-sprawl` at 6 Fix Changes, or any new lint diagnostic on `catalog_convergence.go`. Proposed reuse (no re-run needed): the full Done item 4 real-repo `check --full` and full `go test ./internal/...` runs from the Implementation note — Change 5 touches only a test fixture and one in-package helper call, so no shared interface, configuration, or tool trust changes. Expansion condition: if the fixture change requires touching `discoverProposalCatalog` itself, stop and return to Review. Write set for Change 5: `internal/command/catalog_discovery_test.go`, `internal/tracker/catalog_convergence.go` only; preset tests other than the fixture may not be modified.
- Standards (verbatim from the read-only Standards axis): 0 hard violations; 4 Low judgement calls — (①) `catalog_convergence.go` bloat diagnostic hand-builds the same shape as the existing `warning()` helper in `catalog.go` (Duplicated Code); (②) `filepath.Walk` callback swallows `err` and the `walkErr` branch is unreachable — an unreadable directory inside a proposal would silently hide its oversized files; (③) `convergenceNumber` in the test uses rune arithmetic instead of `strconv.Itoa` (>99 would misrender; only ≤6 is used); (④) the string `"cli-convergence-gates"` is duplicated between `catalog_convergence.go` and `frontier_test.go` because the constant is unexported. Lint delta independently measured by the main session with a fresh `GOLANGCI_LINT_CACHE` on both commits: 46 → 46, identical at file+rule+message level; the only line-level difference is `config.go:207→220` and `225→238` (pure shift from the +13 inserted lines).
- Spec (verbatim from the read-only Specification axis): 0 Critical/High/Medium; 2 Low — (a) scenario 5's `review.max_fix_changes` config→Options path has no effective assertion (`catalog_discovery_test.go` fixture carries 1 `Fix:`, so neither default 5 nor configured 8 can be distinguished; the assertion loop only checks `review-round-cap`/`verification-artifact-bloat`); (c) with `--dir <feature>` the proposal's root-level files (`design.md`, `requirements.md`) are skipped by `len(segments) < 2`, so a 300 KiB root file would not warn under that invocation. All special-focus checks PASS (regexes identical to design; cap condition exact incl. Round 3 with all Fix checked; `>` threshold; `closed/` `SkipDir`; frontier test asserts not in `needs_refine`; Done item 4 log genuine; stdout/stderr channeling intact). The main-session Area adjudication is confirmed to hold: waiver release requires `target: cli-convergence-gates` exactly; `verification-artifact-bloat` is intentionally not waivable (warning-only, requirements ask waiver release only for `review-round-cap`).
- Fix changes: 5 (Spec (a) + Standards ①)
- Design returns: none
- Repair: none
- Deferred:
  - Spec (c) `--dir <feature>` skips proposal-root files — Low, non-blocking: design §1.2 defines the scan as "一级活跃提案目录" relative to the proposals root, and both `check` and `frontier` (default and `--feature` modes) discover from `ResolveProposalsDir` ("discovery stays at the proposals root"); only an explicit user-typed `--dir <feature>` hits this path. Changing the root's meaning is a design decision, not a mechanical fix; recorded here for the design owner to decide whether §1.2 should mention `--dir` scoping.
  - Standards ② swallowed walk error / unreachable `walkErr` branch — Low, non-blocking: no realistic trigger under `proposals/`; changing `check` to fail on an unreadable directory would alter its failure semantics (a design judgement). The next time this function is touched for a real reason, return the error instead.
  - Standards ③ `convergenceNumber` rune arithmetic — Low, non-blocking: values in use are ≤6; swap to `strconv.Itoa` opportunistically.
  - Standards ④ `"cli-convergence-gates"` duplicated across packages — Low, non-blocking: the constant is unexported; exporting it widens the tracker package's public surface (an interface change), not worth it for one test literal.
- Counts: review invocations 1 (Round 0 audit + 2 axes) / Fix batches dispatched 1 (pending) / recurrences 0

### Round 2

- Fixed point: `29ef24a` (Fix scope `bf4f1a2..29ef24a`: `internal/command/catalog_discovery_test.go`, `internal/tracker/catalog_convergence.go`, this ticket)
- Fix verification: ran as published in Round 1 — `flowforge verify … --changes 5 --check -- env GOPROXY=https://goproxy.cn,direct go test -count=1 ./internal/command -run TestCatalogDiscovery` (exit 0, log `…-20261203-113731.log`); `go test -count=1 ./internal/tracker -run TestConvergence` (exit 0); `go vet ./internal/tracker ./internal/command` (exit 0). Main-session counterexample executed and observed: with the `opts.MaxFixChanges = cfg.Review.MaxFixChanges` passthrough severed, the test fails with `configured review.* thresholds must silence fix-change-sprawl` — the new assertion discriminates rather than being inert. Reuse confirmed by the reviewer: Done item 4's real-repo `check --full` and the full `go test ./internal/...` from the Implementation note still hold (Change 5 touched one test fixture and one in-package helper call only); the main session additionally re-ran the full suite at `29ef24a` (6 packages ok, 0 FAIL, vet clean, fresh-cache lint 46/46 identical to baseline).
- Standards: none (Fix scope) — Standards ① from Round 1 is RESOLVED: `discoverProposalBloatDiagnostics` now uses the package `warning()` helper (`catalog_convergence.go:144-146`), field-for-field equivalent to the former literal (no `Area`, `Source.Path == path`); the two `Area: convergenceArea` diagnostics untouched.
- Spec: none (Fix scope) — Spec (a) from Round 1 is RESOLVED: fixture carries six `Fix:` Changes, the shipped-defaults side asserts `fix-change-sprawl` is present and the `max_fix_changes: 8` side asserts it is absent, with the `review-round-cap` / `verification-artifact-bloat` two-way assertions preserved. No scope creep, no regression in neighbouring tests, `discoverProposalCatalog` untouched.
- Fix changes: none
- Design returns: none
- Repair: none
- Deferred: none added — the four Round 1 Deferred items did not recur and no Round 2 new Low appeared.
- Counts: review invocations 2 (Round 0 + 2 axes; Round 2 re-review by the same Spec reviewer) / Fix batches dispatched 1 (executed, verified) / recurrences 0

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

- must 主输出写往 `cmd.OutOrStdout()` / `stdout`，告警与错误写往 `cmd.ErrOrStderr()` / `stderr` — [root.go](../../../../../../internal/command/root.go)
- 所有测试使用 `t.TempDir()` 与 `withWorkingDir` 隔离，不修改仓库内历史提案。

## Blocked evidence

> **Resolved (main session, Round 1):** this was a dispatch-handshake timing defect, not a code or contract blocker. The test-author grant must be keyed to the child session's `instanceId`, which is rolled by `session_start` and therefore cannot exist before the child starts; the first dispatch promised a grant that could not yet have been written. Resolution: the implementer was revived in place, reported its live receipt (`instanceId d9746359-ca84-413e-a9c3-094b8fab9362`), the main session issued `.flowforge/test-author-grants/01a239f7-b8d6-7744-86da-04437dae9a1f.json` limited to `internal/command/catalog_discovery_test.go`, and Change 5 then executed normally (see `### Fix round 1 (Change 5)`). The grant was revoked after the run. Kept verbatim below as the audit trail.

- Round: 1 — Fix batch 1 (Change 5, lightweight mode)
- Stage: preflight — `test-author` authority check, before Phase 0 execution confirmation and before any repository file was read for modification. No code file, no test file, and no ticket checkbox was touched; `git status --short` stayed empty.
- Failure: the session's test-author grant does not exist, so the write to `internal/command/catalog_discovery_test.go` required by Change 5 is not authorized. The dispatch prompt states the guard was issued at `.flowforge/test-author-grants/<sessionId>.json`; that directory was created but contains no record.

Verbatim `flowforge_test_authority` output (read-only, queried twice ~5s apart, identical both times):

```json
{
  "sessionId": "01a239f7-b8d6-7744-86da-04437dae9a1f",
  "instanceId": "98cf26db-58fb-41fe-8ede-501b00780761",
  "projectRoot": "/home/biqiang/orca/workspaces/flowforge/review-convergence-gates",
  "grantPath": "/home/biqiang/orca/workspaces/flowforge/review-convergence-gates/.flowforge/test-author-grants/01a239f7-b8d6-7744-86da-04437dae9a1f.json",
  "eligible": true,
  "grant": {
    "status": "missing",
    "role": "",
    "paths": [],
    "expiresAt": "",
    "reason": "no grant record for this session"
  }
}
```

Commands tried (both read-only):

| command | exit | observed |
| --- | --- | --- |
| `flowforge_test_authority` (tool) | n/a | `grant.status = "missing"`, `reason: no grant record for this session` |
| `ls -la .flowforge/test-author-grants/` | 0 | directory exists (`Dec 3 11:16`), total 8, only `.` and `..` — no `*.json` record |
| `find .flowforge -maxdepth 2 -type f` | 0 | `config.yaml`, `agent-model-state.json`, `model-set.active`, `verify-state.json` — no grant file |

Not attempted (deliberately): no `go test`, no `flowforge verify`, no `go vet`, no edit of either write-set file, and no manual creation of the grant record — fabricating the authorization (including any bash/heredoc write of the grant file or of the test file) is out of bounds for this role.

Next hypothesis: the main session must publish the grant record at `.flowforge/test-author-grants/01a239f7-b8d6-7744-86da-04437dae9a1f.json` with `paths` limited to `internal/command/catalog_discovery_test.go` (a session/instance-id mismatch, or a grant written for a different session id, would produce exactly this `missing` receipt — the `sessionId` above is the value the check reads). Once `flowforge_test_authority` reports `grant.status == "valid"` for that path, Change 5 can be executed as written: the test-fixture extension plus the `warning(DiagnosticVerificationArtifactBloat, path, ...)` helper reuse in `discoverProposalBloatDiagnostics`, verified by `flowforge verify ... --changes 5 --check -- env GOPROXY=https://goproxy.cn,direct go test -count=1 ./internal/command -run TestCatalogDiscovery`.
