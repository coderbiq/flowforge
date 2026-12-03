---
flowforge:
  schema: 1
  role: ticket
  id: 05
  revision: 1
  consumes:
    design:
      verify-writeset-guard-design: 3
---

# 05: 修复 Git 仓库识别异常导致的写集拦截绕过

**Repair of:** 04
**Blocked by:** None
**Status:** closed
**Mode:** lightweight

## Delivery

在票 04 的内部 `probeGitWorkTree` 接缝上落实 design rev 3 的失败关闭规则：第一次 Git 仓库探测失败、重试成功且确认身处 Git 工作区时，必须继续检查 `git status`；找不到 `git` 程序时不能把无法探测的目录宣告为非 Git 并允许勾选。只对得到可验证的“非 Git 仓库”结果保留兼容跳过。

## Design context

消费 [设计 revision 3](../design.md#verify-writeset-guard-design) 已决定的 `InspectWorkspace(projectRoot, ticketPath) (WorkspaceStatus, error)` 与“明确非 Git 工作区才返回 `InGitRepo: false, nil`；Git 身份探测异常必须作为错误传播”的既有规则。此修复不改变返回类型、公开 CLI 接口、已确认越界退出码或票 04 的错误流。

## Touch points

- `internal/verify/git_guard.go` — `probeGitWorkTree` / `gitIdentityAnomaly` / `outsideAnyRepository`
- `internal/verify/verify_test.go` — 仓库识别一次失败后恢复的真实 Git 仓库夹具
- `internal/command/verify_test.go` — 缺失 Git 可执行程序时的 CLI 失败关闭夹具

## Changes

- [x] 1. 修正 `internal/verify/git_guard.go:probeGitWorkTree`：当第一次 `isGitWorkTree` 返回 false 时，第二次身份探测若确认是 Git 工作区则返回 `true, nil`，不得返回 `false, nil`；第二次异常应返回 error，只有确认非 Git 时才返回 `false, nil`。
  - cmd: go vet ./cmd/... ./internal/...
  - exit: 0
  - output: (no output) [head=66262e6] (log: .flowforge/verify-logs/real-world-probes-and-e2e-gates/05-git-identity-fail-closed-20261203-171110.log)
  - artifact: internal/verify/git_guard.go
- [x] 2. 修正 `internal/verify/git_guard.go:outsideAnyRepository`：`git` 程序找不到时不是“已确认非 Git”，返回错误以阻止 `--check` 放行；保留真实非 Git 目录的既有跳过语义。
  - cmd: go vet ./cmd/... ./internal/...
  - exit: 0
  - output: (no output) [head=66262e6] (log: .flowforge/verify-logs/real-world-probes-and-e2e-gates/05-git-identity-fail-closed-20261203-171110.log)
  - artifact: internal/verify/git_guard.go
- [x] 3. 由独立 Plan/Refine 测试作者在 `internal/verify/verify_test.go` 与 `internal/command/verify_test.go` 补充精确的前述两条反例和正常非 Git 回归，实施者不得修改预置测试。
  - cmd: go vet ./cmd/... ./internal/...
  - exit: 0
  - output: (no output) [head=66262e6] (log: .flowforge/verify-logs/real-world-probes-and-e2e-gates/05-git-identity-fail-closed-20261203-171110.log)
  - artifact: internal/verify/git_guard.go
- [x] 4. Fix: 在 `internal/verify/git_guard.go:probeGitWorkTree` 严格解析成功重试的 trimmed stdout：`true` 才确认 Git，`false` 才确认非 Git，空值或其他文本都返回 error；由独立 Plan 测试作者在 `internal/verify/verify_test.go:TestInspectWorkspaceTransientIdentityProbe` 的临时 Git 包装器中增加重试 exit 0 但 stdout 为空/无效文本的反例，期待 error 而非 `InGitRepo:false,nil`。
  - cmd: go vet ./cmd/... ./internal/...
  - exit: 0
  - output: (no output) (log: .flowforge/verify-logs/real-world-probes-and-e2e-gates/05-git-identity-fail-closed-20261203-171825.log)
  - artifact: internal/verify/git_guard.go

## Constraints

- must 保持 design rev 3 的 `InspectWorkspace` 双返回契约、正常非 Git 和无写集兼容行为，以及探测异常 exit 1 / 不勾选的语义。
- must 只复用现有 Git/CLI 接缝，不增加 CLI 参数或改变已确认越界 `4`、命令失败 `2`、熔断 `3` 优先级。
- must 所有真实 Git 测试使用 `t.TempDir()` 和 `-c commit.gpgsign=false`，不污染宿主仓库。
- Write set: `internal/verify/git_guard.go`, `internal/verify/verify_test.go`, `internal/command/verify_test.go`

## Done and verify

- `go test -count=1 ./internal/verify ./internal/command` — 所有现有和新增反例通过，0 失败。
- `go vet ./cmd/... ./internal/...` — exit 0。
- 真实 Git 仓库内一次身份探测失败后恢复为 true 仍采集 `git status` 并拦截未跟踪越界文件；缺失 `git` 可执行程序且用绝对路径运行 CLI 时，前置失败退出 `1`、不执行命令、不勾 Change，stderr 指明探测错误；非 Git 目录仍正常跳过。由新增预置测试在临时仓库内实测。

### Verification schedule

Changes 1–3 为单一连续组：Plan 测试作者先提交红色反例，实施者只修改 `git_guard.go` 后统一执行一次 `go test -count=1 ./internal/verify ./internal/command` 与 `go vet ./cmd/... ./internal/...`，结果经 `flowforge verify` 记录 Changes 1–3 的四元组并保存原始日志于 `.flowforge/verify-logs/real-world-probes-and-e2e-gates/`。两条反例及正常非 Git 的断言由完整包测试覆盖；不另起高成本验收脚手架。

---

## Review rounds

### Round 0

- Gaps: 1 partial (Change 1: identity retry exit 0 with empty/unrecognized stdout is treated as confirmed non-Git at `git_guard.go:294`); missing 0 / contradicts 0 / unrequested 0.
- Disposition: Fix Change 4 on the same parser/identity seam; no interface or acceptance change.
- Escalated to dual axes: no — returned to implementer.
- Fix verification (Change 4 at `b0d6f28`): Plan author adds a deterministic wrapper case to `TestInspectWorkspaceTransientIdentityProbe` for first identity failure then exit-0 empty/malformed stdout; it must return error. Keep the existing true-retry, genuine non-Git and missing-Git CLI cases. Implementer only modifies `internal/verify/git_guard.go` and this ticket, then runs once each of `go test -count=1 ./internal/verify ./internal/command` and `go vet ./cmd/... ./internal/...` through `flowforge verify --changes 4`; keep original Changes1–3 quadruples attributed to their original runs. Source/assertions changed, so no reuse substitutes for those two full published checks. Any diff outside this seam and the existing test write set returns to Review before executing.

### Round 0 (recheck at `cdd67a4`)

- Gaps: none (missing 0 / partial 0 / contradicts 0 / unrequested 0). The successful retry recognizes exactly `true` or `false`, empty/invalid answers return an error; missing Git and real non-Git behavior are covered by the same full package run.
- Disposition: none; Changes 1–3 retain historical evidence while the latest full package test and vet logs cover the current code and assertions.
- Escalated to dual axes: yes.

### Round 1

- Fixed point: `cdd67a4` (original identity repair `b0d6f28`, Fix Change 4 `cdd67a4`).
- Fix verification: none; the two published full checks ran on the final parser and assertions.
- Standards: none. The identity retry uses the existing Git seam and test fixtures use temporary repositories and unsigned commits.
- Spec: none. Retry `true` continues Git status, explicit `false` or a genuine not-a-repository result permits non-Git skip, empty/unknown success or missing Git program errors; the failure cannot check off a Change.
- Fix changes: none this round; Round 0 Fix Change 4 was verified independently.
- Design returns: none.
- Repair: none; this ticket closes repair finding for ticket 04.
- Deferred: none.
- Counts: 1 dual-axis invocation / 1 Round-0 Fix batch / 0 recurrences.

## Implementation note

**Execution confirmation (phase 0, lightweight mode).**

- **Group and published commands:** the single continuous group of `### Verification schedule` (Changes 1–3). It publishes exactly two checks, each run once this round through the repository's own `go run ./cmd/flowforge verify … --check`: `go test -count=1 ./internal/verify ./internal/command` (expected: both packages `ok`, 0 failures, covering the two new counterexamples and the non-Git regression) and `go vet ./cmd/... ./internal/...` (expected: exit 0).
- **Failure conditions that send the work back:** a published command failing (→ `## Blocked evidence` + `STATUS: BLOCKED`, no third identical attempt), a preset test that is itself wrong or unrunnable (→ the same, never an edit here), a repository fact contradicting the ticket, or any need to change `InspectWorkspace`'s two-value contract, the decided exit codes, or the public CLI. Write set: `internal/verify/git_guard.go`, `internal/verify/verify_test.go`, `internal/command/verify_test.go`; the two `*_test.go` files are the Plan test author's preset counterexamples and are **not** modified in this round.
- **Exceptions carried:** none — no uncovered Change, no reuse proposed for review, no fact re-checked beyond the group.

**Changes completed:** 1 and 2 (code, `internal/verify/git_guard.go`); 3 is delivered by the preset tests already on disk (`TestInspectWorkspaceTransientIdentityProbe`, `TestVerifyMissingGitFailsClosed`), written by the independent Plan test author and committed unmodified as part of this ticket.

**What changed in `internal/verify/git_guard.go`** (local detail inside the ticket's seam; `InspectWorkspace`, the exported surface and every exit code are untouched):

- `probeGitWorkTree` now keeps the retry's answer. The retry helper `gitIdentityAnomaly` (error-only, so a successful `true` retry was indistinguishable from the first probe's bare `false`) became `gitIdentityProbe` returning `(string, error)`; the retry answering `true` yields `(true, nil)` and the caller continues to `git status`, the retry reporting `fatal: not a git repository` yields `(false, nil)`, and any other probe error is returned.
- `outsideAnyRepository` no longer treats a missing `git` executable as “confirmed non-Git”: the `exec.LookPath("git")` permissive branch is gone, so a `*exec.Error` is no longer classified as “outside any repository” and propagates as `verify: inspecting workspace: git rev-parse --is-inside-work-tree: exec: "git": executable file not found in $PATH`. Git's own `fatal: not a git repository` answer remains the only permissive case, so real non-Git directories keep their historical skip.

**Runs actually executed this round** (each once; the second run's quadruple replaced the first inline, following the same order as `## Done and verify`, and both raw logs stay on disk):

- **Run 1 — `go test -count=1 ./internal/verify ./internal/command`** → exit 0, `checked: 1, 2, 3`, `head: 66262e6`; log `.flowforge/verify-logs/real-world-probes-and-e2e-gates/05-git-identity-fail-closed-20261203-171103.log`, body verbatim `ok  	flowforge/internal/verify	0.177s` / `ok  	flowforge/internal/command	3.972s`. Both packages green: the package-level `ok` carries the new `TestInspectWorkspaceTransientIdentityProbe` (transient first identity probe failure, retry delegated to real Git → `InGitRepo` true and `README.md` listed in `OutOfWriteSet`, plus its `confirmed non-Git directory` subtest) and the new `TestVerifyMissingGitFailsClosed` (real CLI binary built first, then `PATH` emptied: exit 1, stderr naming the probe, `command-ran` never created, ticket byte-identical and Change 1 still `- [ ]`, with and without `--allow-outside-writeset`); the earlier `TestInspectWorkspaceGitWriteSetGuard`, corrupt-index, literal-backslash, `TestVerifyWorkspaceInspectionFailure`, exit `4`/`2`/`3` and override cases stayed green in the same run.
- **Run 2 — `go vet ./cmd/... ./internal/...`** → exit 0, no output; log `.flowforge/verify-logs/real-world-probes-and-e2e-gates/05-git-identity-fail-closed-20261203-171110.log`.

Both runs reported `dirty: true` with the modified `git_guard.go`, the two preset test files and this ticket — all inside the declared write set, so no violation was reported. The Changes 1–3 quadruple now inline names Run 2 (`go vet ./cmd/... ./internal/...`, exit 0, artifact `internal/verify/git_guard.go`); Run 1's quadruple was superseded by that later run, so its result is recorded here together with its retained log path.

Before starting, `go vet ./internal/verify ./internal/command` was executed once as a compile-only probe of the preset tests (vet does not run tests, so it carries no acceptance value and is not part of the schedule).

**Files modified:** `internal/verify/git_guard.go` (this round), `ff-wiki/proposals/real-world-probes-and-e2e-gates/issues/05-git-identity-fail-closed.md` (evidence), plus the pre-placed `internal/verify/verify_test.go` and `internal/command/verify_test.go` from the Plan test author.

**Write-set compliance:** All modifications within write set.

### Round 0 Fix — Change 4 (fixed point `b0d6f28`)

**Execution confirmation (phase 0, lightweight mode).** The effective verification entry is this round's `Fix verification` (Round 0), which publishes exactly two checks, each run once: `go test -count=1 ./internal/verify ./internal/command` (expected: both packages `ok`, 0 failures, with the two new red counterexamples turning green) and `go vet ./cmd/... ./internal/...` (expected: exit 0). Failure conditions that send the work back: a published command failing (→ `## Blocked evidence` + `STATUS: BLOCKED`, no third identical attempt), a preset test that is wrong or unrunnable (never edited here), a need to change `InspectWorkspace`'s two-value contract, the decided exit codes or the public CLI, or any diff outside this seam and the existing test write set (→ back to Review before executing). Claimed write set: `internal/verify/git_guard.go` and this ticket only; `internal/verify/verify_test.go` and `internal/command/verify_test.go` hold the Plan author's preset assertions and were not modified in this round. Exceptions carried: none — no uncovered Change, no reuse proposed (source and assertions changed), no fact re-checked.

**Change completed:** 4 (code, `internal/verify/git_guard.go`). Changes 1–3 keep their original quadruples and original run (`…-171110.log`); nothing of theirs was re-run or re-attributed.

**What changed** (local detail inside the same identity-parser seam; `InspectWorkspace`, `probeGitWorkTree`'s signature and every exit code untouched): a successful identity retry is no longer folded into a bool. `probeGitWorkTree` now trims the retry's stdout and switches on the exact answer — `true` → `(true, nil)` and the caller continues to `git status`, `false` → `(false, nil)`, everything else (empty output, `unexpected identity`) → `verify: inspecting workspace: git rev-parse --is-inside-work-tree: unrecognized identity answer %q`. The prior expression `strings.TrimSpace(out) == "true"` returned `(false, nil)` for an empty answer, i.e. it fabricated a confirmed non-Git workspace; that is the Round 0 partial gap, now closed. The first-probe `isGitWorkTree` path, the `fatal: not a git repository` permissive branch, the missing-`git`-executable error and real non-Git skip behaviour are unchanged.

**Runs actually executed this round** (each published check exactly once, in schedule order, through the repository's own CLI):

- **Run A — `go test -count=1 ./internal/verify ./internal/command`** → exit 0, `checked: 4`, log `.flowforge/verify-logs/real-world-probes-and-e2e-gates/05-git-identity-fail-closed-20261203-171816.log`, body verbatim `ok  	flowforge/internal/verify	0.154s` / `ok  	flowforge/internal/command	4.391s`. Both packages green, so the two new subtests `TestInspectWorkspaceTransientIdentityProbe/empty_successful_retry` and `.../unrecognized_successful_retry` (retry exit 0 with empty / invalid stdout, asserting `err != nil`) now pass, together with the unchanged true-retry case, the `confirmed non-Git directory` subtest, `TestVerifyMissingGitFailsClosed`, the corrupt-index, literal-backslash, `TestVerifyWorkspaceInspectionFailure` and exit `4`/`2`/`3` cases.
- **Run B — `go vet ./cmd/... ./internal/...`** → exit 0, no output; log `.flowforge/verify-logs/real-world-probes-and-e2e-gates/05-git-identity-fail-closed-20261203-171825.log`. This run's quadruple is the one inline under Change 4; Run A's quadruple was superseded by that later run, so its result and retained log path are recorded here.

Both runs reported `dirty: true` with the modified `git_guard.go`, the preset `internal/verify/verify_test.go`, this ticket and the proposal `journal.md` — all inside the write set or proposal-exempt — so no write-set violation was reported. No other check was added or run: `gofmt -l internal/verify/git_guard.go` was used once as a formatting probe (no output) and carries no acceptance value.

**Files modified:** `internal/verify/git_guard.go` (this round) and this ticket (evidence). The preset tests `internal/verify/verify_test.go` / `internal/command/verify_test.go` and `ff-wiki/proposals/real-world-probes-and-e2e-gates/journal.md` were left exactly as delivered by the Plan test author and the main session; they are committed as existing changes, not authored here.

**Write-set compliance:** All modifications within write set.

## Execution detail

### Verified contracts

- `internal/verify/git_guard.go:probeGitWorkTree` 首次调用 `isGitWorkTree`；其 false 分支调用 `gitIdentityAnomaly`，后者在二次 `git rev-parse --is-inside-work-tree` 成功时只返回 nil，调用方丢失“已确认是 Git”的信息，当前回 `(false,nil)`（票04 Standards Round1）。
- `internal/verify/git_guard.go:outsideAnyRepository` 遇到 `exec.LookPath("git")` 失败直接返回 true；`InspectWorkspace` 因此以非 Git 空快照成功返回（票04 Spec Round1）。
- `internal/command/verify.go:runVerify` 的前置完整探测失败已将 error 转退出 1，阻止运行命令；本票无需修改 CLI 文件。

### Execution scenarios

1. 临时真实 Git 仓库中 PATH 包装 git：首次 `rev-parse --is-inside-work-tree` 返回失败，第二次委托真实 git 返回 true；`InspectWorkspace` 仍须读到新增写集外文件并在 `OutOfWriteSet` 列出，不能宣称非 Git。
2. Git 仓库中让 PATH 找不到 `git`，以绝对路径 CLI/验收命令启动：前置错误退出 1、不运行命令、不勾选 ticket Change；stderr 指明探测失败，`--allow-outside-writeset` 不放行。
3. `t.TempDir()` 下真正非 Git 工作区的 `InspectWorkspace` 返回 `InGitRepo:false, nil`，原有无 Git 兼容测试不回归。

### Expected tests

- `internal/verify/verify_test.go`: `TestInspectWorkspaceTransientIdentityProbe` 与既有 `TestInspectWorkspaceGitWriteSetGuard`、非 Git 跳过用例。
- `internal/command/verify_test.go`: `TestVerifyMissingGitFailsClosed` 与既有 `TestVerifyWorkspaceInspectionFailure`、正常非 Git 用例。

### Generated artifacts

- 无生成源码；仅 `flowforge verify` 运行时忽略的 `.flowforge/verify-logs/real-world-probes-and-e2e-gates/` 验收日志。

### Conventions

- must 复用 `isGitWorkTree`/`gitOutput` 和 `newVerifyFixture`/`gitInit`；无需新子命令。包装 Git 的临时脚本只在 `t.TempDir()` 中创建，不放入仓库或受管资产。

## Completion evidence

- Delivered at `cdd67a4`: Git identity retry accepts only `true`/`false`; empty or unrecognized success and unavailable Git return an inspection error instead of falsely confirming non-Git. Real non-Git directories continue to skip Git write-set checking. No CLI interface or exit-code change.
- Actual commands on the final source and preset tests: `go test -count=1 ./internal/verify ./internal/command` exit 0 (both packages pass, log `.flowforge/verify-logs/real-world-probes-and-e2e-gates/05-git-identity-fail-closed-20261203-171816.log`); `go vet ./cmd/... ./internal/...` exit 0 (log `05-git-identity-fail-closed-20261203-171825.log`). Original evidence at `b0d6f28` remains attributed to that fixed point.
- Independent review: first Round 0 found one partial gap in malformed identity responses; Fix 4 corrected it and the fresh Round 0 recheck found zero gaps. Standards and Spec axes at `cdd67a4` each found zero blocking or deferred findings. Original ticket 04's two High findings are addressed by this repair and its independent review.
