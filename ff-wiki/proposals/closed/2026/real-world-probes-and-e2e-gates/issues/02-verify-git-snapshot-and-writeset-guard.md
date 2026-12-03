---
flowforge:
  schema: 1
  role: ticket
  consumes:
    design:
      verify-writeset-guard-design: 3
---

# 02: `flowforge verify` 真实 Git 快照与 `Write set` 越界拦截

**Blocked by:** None
**Status:** closed
**Mode:** lightweight

## Delivery

为 `flowforge verify` 补齐确定性 Git 工作区探测与票面 `Write set:` 越界校验：在日志头、JSON 输出与票面四元组摘要中记录真实 Git 短提交 `HEAD`（`[head=<sha>]`）；在 Git 仓库中检测到 `Write set:` 之外的脏文件（含未跟踪文件）时，默认禁止 `--check` 勾选并以独立退出码 `4` 拦截（附 `--allow-outside-writeset` 显式逃生参数）。

## Design context

本票最初实现 [`flowforge verify` 提交边界与 `Write set` 越界校验](../design.md#verify-writeset-guard-design)（design rev 1）；其下历史 Change 与验证记录仍按 rev 1 归属。当前消费 design rev 3：票 04/05 已按修订接口和失败关闭规则完成修复，以下初始接缝摘要由修复后的实现与本票 Round 2 证据共同解释：
- 新建 `internal/verify/git_guard.go`：实现 `WorkspaceStatus`、`ParseWriteSet(ticketContent)` 与 `InspectWorkspace(projectRoot, ticketPath)`，复用 `breaker.go` 既有 `isGitWorkTree` / `gitOutput`。
- `ParseWriteSet` 兼容真实票面全部写法（反引号包裹、`,`/`、`/;`/`；` 分隔、花括号 `dir/{a.go,b.go}` 展开、尾部中文/英文括注截断、纯文本无反引号路径）。
- `InspectWorkspace` 使用 `git status --porcelain -z -uall` 避免路径转义与未跟踪目录折叠漏检；自动豁免 `.flowforge/`、本票自身路径及本票所在提案目录（`<proposal>/`）；票面无 `Write set:` 或非 Git 目录时不触发越界拦截。
- `internal/verify/runner.go` 扩展日志头记录 `git_head`（可选）并新增 `FormatSummaryWithHead`（保留原 `FormatSummary` 向后兼容）。
- `internal/command/exit_error.go` 新增 `exitCodeWriteSetViolation = 4`；`internal/command/verify.go` 新增 `--allow-outside-writeset`、扩展 `verifyOutput` JSON 字段、在命令执行后核查工作区越界并按优先级 `熔断 3 > 命令失败 2 > 写集越界 4 > 成功 0` 返回。

## Touch points

- `internal/verify/git_guard.go` — 新建 `WorkspaceStatus`、`ParseWriteSet`、`InspectWorkspace`、`matchWriteSetPattern`、`expandBraces`
- `internal/verify/runner.go` — `Options.GitHead`、`writeLog`、`FormatSummaryWithHead`
- `internal/verify/verify_test.go` — `ParseWriteSet` 与真实临时 Git 仓库 `InspectWorkspace` 单元测试
- `internal/command/exit_error.go` — `exitCodeWriteSetViolation = 4`
- `internal/command/verify.go` — `verifyOutput`（`git_head`/`git_dirty`/`out_of_write_set`）、`verifyRunOptions.AllowOutsideWriteSet`、`--allow-outside-writeset`、`runVerify`、`emitVerifyOutput`
- `internal/command/verify_test.go` — 真实临时 Git 仓库端到端 CLI 验收测试（越界退 4 不勾选、`--allow-outside-writeset` 放行、合集修改放行、`[head=<sha>]` 摘要与日志头）

## Changes

- [x] 1. 新建 `internal/verify/git_guard.go`：实现 `WorkspaceStatus`、`ParseWriteSet`（支持 `## Constraints` 下多行/单行 `Write set:`、反引号、`,`/`、`/`;`/`；`、花括号展开及尾部注释截断）与 `InspectWorkspace`（`git rev-parse --short HEAD` + `git status --porcelain -z -uall` + `.flowforge/` 与本提案目录自动豁免 + 精确路径/目录前缀/glob 匹配）。
  - cmd: go vet ./cmd/... ./internal/...
  - exit: 0
  - output: (no output) [head=70c75e7] (log: .flowforge/verify-logs/real-world-probes-and-e2e-gates/02-verify-git-snapshot-and-writeset-guard-20261203-161136.log)
  - artifact: internal/verify/git_guard.go
- [x] 2. 更新 `internal/verify/runner.go`：在 `Options` 新增可选 `GitHead string`，在 `writeLog` 非空时写入 `git_head: <sha>`；新增 `FormatSummaryWithHead(raw, logRelPath, headSHA string, maxLen int) string`（在 `headSHA != ""` 时产出 `<line> [head=<sha>] (log: <path>)`，保持 `FormatSummary` 原签名与行为不变）。
  - cmd: go vet ./cmd/... ./internal/...
  - exit: 0
  - output: (no output) [head=70c75e7] (log: .flowforge/verify-logs/real-world-probes-and-e2e-gates/02-verify-git-snapshot-and-writeset-guard-20261203-161136.log)
  - artifact: internal/verify/git_guard.go
- [x] 3. 更新 `internal/command/exit_error.go` 与 `internal/command/verify.go`：新增 `exitCodeWriteSetViolation = 4`；在 `verify` 命令新增 `--allow-outside-writeset` 标志并在 `verifyOutput` 新增 `git_head`/`git_dirty`/`out_of_write_set`；命令运行前读取 `HeadSHA` 传给 `RunCommand`，运行后调用 `InspectWorkspace` 判定写集越界，越界且未放行时强制 `effectiveCheck = false` 阻止勾选 `- [x]`、向 stderr 打印越界清单与逃生提示，并按 `3 > 2 > 4 > 0` 返回退出码。
  - cmd: go vet ./cmd/... ./internal/...
  - exit: 0
  - output: (no output) [head=70c75e7] (log: .flowforge/verify-logs/real-world-probes-and-e2e-gates/02-verify-git-snapshot-and-writeset-guard-20261203-161136.log)
  - artifact: internal/verify/git_guard.go
- [x] 4. 在 `internal/verify/verify_test.go` 与 `internal/command/verify_test.go` 补充单元测试与真实临时 Git 仓库端到端验收测试，覆盖全部 `Write set:` 写法、重命名/未跟踪越界拦截、提案目录豁免、`--allow-outside-writeset`、`[head=<sha>]` 摘要与既有熔断/非 Git 测试兼容性。
  - cmd: go vet ./cmd/... ./internal/...
  - exit: 0
  - output: (no output) [head=70c75e7] (log: .flowforge/verify-logs/real-world-probes-and-e2e-gates/02-verify-git-snapshot-and-writeset-guard-20261203-161136.log)
  - artifact: internal/verify/git_guard.go
- [x] 5. Fix: 在 `internal/verify/git_guard.go:parseWriteSetValue` 分隔无反引号的 `Write set:` 列表时保留花括号内的逗号，待 `expandBraces` 展开后再规范化；由独立 Plan 测试作者在已列写集 `internal/verify/verify_test.go:TestParseWriteSetVariants` 增加无反引号 `internal/config/{a.go,b.go}` 的两条展开断言（同时确保普通路径之间的逗号仍是分隔符），不改其它解析规则或 CLI 接口。
  - cmd: go vet ./cmd/... ./internal/...
  - exit: 0
  - output: (no output) [head=e0f045a] (log: .flowforge/verify-logs/real-world-probes-and-e2e-gates/02-verify-git-snapshot-and-writeset-guard-20261203-161902.log)
  - artifact: internal/verify/git_guard.go

## Constraints

- must 严守 stdout/stderr 分离：`verify --json` 与常规输出走 stdout，越界拦截详情与提示走 stderr — [AGENTS.md](../../../../../../AGENTS.md)
- must 保持非 Git 目录、无 `Write set:` 票面以及既有 `verify_test.go` 用例（含 `TestVerifyBreakerRecoversAfterWorkingTreeChange`）行为 100% 兼容
- must 在 `git` 测试辅助中使用 `-c commit.gpgsign=false`，禁止依赖宿主机全局 git 签名配置
- Write set: `internal/verify/git_guard.go`, `internal/verify/runner.go`, `internal/verify/verify_test.go`, `internal/command/exit_error.go`, `internal/command/verify.go`, `internal/command/verify_test.go`

## Done and verify

- `internal/verify` 与 `internal/command` 全部单测及真实临时 Git 仓库端到端测试通过：`go test -count=1 ./internal/verify ./internal/command` — 全部通过，0 失败
- 静态检查通过：`go vet ./cmd/... ./internal/...` — exit 0

### Verification schedule

本票 Changes 1–4 组成单一连续实现组：按序完成代码与真实 Git 仓库测试后，统一执行一次 `go test -count=1 ./internal/verify ./internal/command` 与 `go vet ./cmd/... ./internal/...`，结果通过 `flowforge verify` 写入四元组并存盘于 `.flowforge/verify-logs/real-world-probes-and-e2e-gates/`。

---

## Execution detail

### Verified contracts

- `internal/verify/breaker.go:170-209`：已实现包内 helper `isGitWorkTree(projectRoot string) bool` 与 `gitOutput(projectRoot string, args ...string) (string, error)`，可直接复用。
- `internal/verify/runner.go:37-47,117-159,191-206`：`Options`、`writeLog`、`FormatSummary(raw, logRelPath string, maxLen int) string`。
- `internal/command/exit_error.go:9-23`：当前已定义 `exitCodeOK = 0`、`exitCodeUsage = 1`、`exitCodeCommandFailed = 2`、`exitCodeBreakerTripped = 3`。
- `internal/command/verify.go:21-45,113-267,285-319`：`verifyOutput`、`verifyRunOptions`、`runVerify`、`emitVerifyOutput`。
- `internal/command/verify_test.go:60-78,274-309,485-506`：`newVerifyFixture`（非 Git 临时目录，Write set 为 `` `internal/foo/` ``，artifact 为 `internal/foo/foo.go`）；`gitInit(t, dir)` 已内置 `-c commit.gpgsign=false`；`TestVerifyBreakerRecoversAfterWorkingTreeChange` 在失败命令（exit 7）时创建 `runs.txt`，因退出码优先级 `3 > 2 > 4 > 0` 仍保持返回 `2`/`3` 不回归。
- `internal/verify/verify_test.go:688-702`：`git(t, dir, args...)` 已内置 `-c commit.gpgsign=false`。

### Execution scenarios

1. `ParseWriteSet` 输入覆盖：
   - `` - Write set: `internal/tracker/`, `internal/command/verify.go` ``
   - `` - Write set: `assets/AGENTS.md`、`internal/command/assets_deploy_test.go`（外加同步目录） ``
   - `` - Write set: `internal/config/{config.go,config_test.go}`；`internal/verify/`。不新增依赖 ``
   - `- Write set: internal/foo/, internal/bar.go`
   - 无 `Write set:` 行 → 返回空切片。
2. 真实 `git init` 仓库中：
   - 仅修改 `internal/foo/foo.go` 与本票所在提案文件 `ff-wiki/proposals/demo/journal.md`、`.flowforge/verify-logs/...` → `OutOfWriteSet` 为空，`--check` 正常勾选 `- [x]`，退出码 `0`，日志头含 `git_head: <sha>`，票面四元组 `output:` 含 `[head=<sha>]`；
   - 新增未跟踪文件 `internal/other/leak.go` 或修改写集外已跟踪文件 `README.md` → 即使命令返回 `0` 且传 `--check`，仍拒绝勾选（保持 `- [ ]`，若原为 `- [x]` 则重置为 `- [ ]`），stderr 列出越界路径，JSON `out_of_write_set` 包含该路径，退出码 `4`；
   - 同一越界状态下传入 `--allow-outside-writeset` → 放行勾选 `- [x]`，退出码 `0`（JSON 仍如实汇报 `out_of_write_set` 便于审计）；
   - 命令本身失败（如 `exit 7`）且存在写集外文件 → 优先返回 `2`（或熔断 `3`），且 stderr 附带越界提示。
3. 非 Git 目录或无 `Write set:` 票面 → 跳过写集拦截，行为与现行版本一致。

### Expected tests

- `internal/verify/verify_test.go`：`TestParseWriteSetVariants`、`TestInspectWorkspaceGitWriteSetGuard`、`TestFormatSummaryWithHead`
- `internal/command/verify_test.go`：`TestVerifyWriteSetViolationBlocksCheckAndExitsFour`、`TestVerifyAllowOutsideWriteSetOverride`、`TestVerifyGitHeadRecordedInSummaryLogAndJSON`

### Generated artifacts

- 无代码生成产物；仅运行期 `.flowforge/verify-logs/real-world-probes-and-e2e-gates/` 日志。

### Conventions

- must 复用 `internal/verify` 与 `internal/command` 现有接缝（`isGitWorkTree`、`gitOutput`、`ExitError`、`gitInit`），不引入新的顶层子命令 — [standards.md](../../../../../agents/standards.md)
- `git status --porcelain -z -uall` 解析必须显式处理 `R`/`C` 双 NUL 路径，避免偏移错位。

---

## Implementation note

### Execution confirmation (Phase 0, lightweight)

- **Group executed this round:** the single implementation group of `### Verification schedule` — Changes 1–4 are implemented in order, then one run each of the published commands `go test -count=1 ./internal/verify ./internal/command` (expected: all pass, 0 failures) and `go vet ./cmd/... ./internal/...` (expected: exit 0), recorded through the real `flowforge verify` CLI as the evidence quadruple under Changes 1–4 with logs in `.flowforge/verify-logs/real-world-probes-and-e2e-gates/`.
- **Failure conditions that send the work back:** a `## Constraints` invariant broken (stdout/stderr separation; non-Git workspace, ticket without `Write set:` and every existing `verify_test.go` case — including `TestVerifyBreakerRecoversAfterWorkingTreeChange` — must stay 100% compatible; `git` test helpers keep `-c commit.gpgsign=false`); a schedule group that does not match this fixed point; a named verification command that does not exist. Any of those stops the round with the scene preserved.
- **Write set (only files this round may modify):** `internal/verify/git_guard.go`, `internal/verify/runner.go`, `internal/verify/verify_test.go`, `internal/command/exit_error.go`, `internal/command/verify.go`, `internal/command/verify_test.go` (plus this ticket file).
- **Preset tests this round may not modify:** `internal/verify/verify_test.go` and `internal/command/verify_test.go` were authored by the Plan author from `### Expected tests`; this round only adds the missing production symbols they exercise and reports (never edits around) any preset assertion that is wrong.
- **Exceptions carried:** none — no uncovered Change, no reuse proposed for review, no fact re-checked beyond the contracts already cited in `### Execution detail`.

### Changes completed

- Changes 1, 2, 3, 4 — all completed as specified; none left unchecked.
- Implemented exactly the Touch points named by the ticket: `internal/verify/git_guard.go` (`WorkspaceStatus`, `ParseWriteSet`, `constraintsSection`, `parseWriteSetValue`, `truncateWriteSetAnnotations`, `quotedWriteSetPaths`, `expandBraces`, `normalizeWriteSetPath`, `InspectWorkspace`, `parsePorcelainZ`, `writeSetExemptions`, `isExemptFromWriteSet`, `matchWriteSetPattern`), `internal/verify/runner.go` (`Options.GitHead`, `writeLog` header line, `FormatSummaryWithHead`; `FormatSummary` now delegates to it with `headSHA == ""`, so its signature and output are byte-identical), `internal/command/exit_error.go` (`exitCodeWriteSetViolation = 4`), `internal/command/verify.go` (`verifyOutput.GitHead/GitDirty/OutOfWriteSet`, `verifyRunOptions.AllowOutsideWriteSet`, `--allow-outside-writeset`, pre-run HEAD snapshot, post-run `InspectWorkspace`, forced `effectiveCheck = false`, stderr violation report, exit priority `3 > 2 > 4 > 0`).

### Verification runs (one execution per command of the schedule group, via the real CLI)

Both commands were executed once each, in the order the schedule states, through

`go run ./cmd/flowforge verify ff-wiki/proposals/real-world-probes-and-e2e-gates/issues/02-verify-git-snapshot-and-writeset-guard.md --changes 1,2,3,4 --artifact internal/verify/git_guard.go --check -- <cmd>`

- **Run A — `go test -count=1 ./internal/verify ./internal/command`** → exit 0
  - output: `ok flowforge/internal/verify 0.095s` / `ok flowforge/internal/command 3.216s`
  - log: `.flowforge/verify-logs/real-world-probes-and-e2e-gates/02-verify-git-snapshot-and-writeset-guard-20261203-161127.log` (header carries `git_head: 70c75e7`)
  - checked 1, 2, 3, 4; `git` is on PATH, so the `requireGit`/`LookPath("git")` skips in the new tests did not trigger.
- **Run B — `go vet ./cmd/... ./internal/...`** → exit 0, no output
  - log: `.flowforge/verify-logs/real-world-probes-and-e2e-gates/02-verify-git-snapshot-and-writeset-guard-20261203-161136.log` (header carries `git_head: 70c75e7`)
  - checked 1, 2, 3, 4.

The evidence quadruple under Changes 1–4 is the one Run B wrote, because the two runs share the same Changes and each run re-states that Change from its own result; Run A's quadruple (same cmd/exit/artifact fields, `output: ok flowforge/internal/verify 0.095s / ok flowforge/internal/command 3.216s [head=70c75e7]`) was superseded by Run B's write and is preserved verbatim in the log above. Neither run reported a Write set violation: both printed `dirty: true` with no `outside:` line and no stderr output, confirming the ticket/repository's own dirty files all sit inside the declared Write set or its exemptions.

### Files modified

`internal/verify/git_guard.go` (new), `internal/verify/runner.go`, `internal/command/exit_error.go`, `internal/command/verify.go`, `internal/verify/verify_test.go` (Plan author's preset tests, committed unchanged), `internal/command/verify_test.go` (same), and this ticket file.

### Write-set compliance

All modifications within write set. No production file outside the six declared paths was touched, and the two preset `*_test.go` files were carried into the commit without any edit by this round.

### Round 0 Fix — Change 5 (execution confirmation, lightweight)

- **Group executed this round:** the `### Round 0` Fix verification — the ticket's own two acceptance commands, each run once: `go test -count=1 ./internal/verify ./internal/command` (expected: all packages `ok`, 0 failures) and `go vet ./cmd/... ./internal/...` (expected: exit 0), both recorded against Change 5 through the real `flowforge verify` CLI at fixed point `e0f045a`.
- **Failure conditions that send the work back:** the red counterexample in `TestParseWriteSetVariants` still failing after the fix; any ordinary comma/`、`/`;`/`；` separator, backtick extraction, or trailing-annotation truncation behaviour changed; a named command that does not exist; a schedule/Fix verification that does not match this fixed point. Any of those stops the round with the scene preserved.
- **Write set (only files this round may modify):** the ticket's original six paths — this round touches only `internal/verify/git_guard.go` plus this ticket file; the other four paths are unchanged.
- **Preset tests this round may not modify:** `internal/verify/verify_test.go:TestParseWriteSetVariants` (the Plan author's unquoted `internal/config/{a.go,b.go}, internal/other.go` counterexample) and `internal/command/verify_test.go`. No `*_test.go` was edited by this round; `verify_test.go` is carried into the commit exactly as the Plan author left it.

### Change 5 completed

- Implemented only `internal/verify/git_guard.go`: `parseWriteSetValue` no longer splits a bare list with `strings.FieldsFunc`; it calls the new `splitWriteSetList`, which defers `,`/`、`/`;`/`；` while the rune scanner sits inside an unmatched `{` and only cuts at depth 0, so `internal/config/{a.go,b.go}` reaches `expandBraces` whole and unfolds to `internal/config/a.go` + `internal/config/b.go` while the following `internal/other.go` stays a separate entry. Quoted-path extraction (`quotedWriteSetPaths`), trailing-comment truncation (`truncateWriteSetAnnotations`), `expandBraces`, and `normalizeWriteSetPath` are untouched, so backticked lists, ordinary comma/`、`/`；` separators, brace expressions and `（…）`/`(…)`/`。` annotations behave exactly as before. No CLI, config, or interface change.
- Red evidence before the fix (focused run, not a published check): `go test -count=1 -run TestParseWriteSetVariants ./internal/verify` → `ParseWriteSet() = []string{"internal/config/{a.go", "b.go}", "internal/other.go"}, want []string{"internal/config/a.go", "internal/config/b.go", "internal/other.go"}` — the inner comma split the entry into the three wrong fragments the Review reported.

### Verification runs (one execution per command of the Fix verification, via the real CLI)

Both commands were executed once each, in the stated order, at `e0f045a` with the amended test and the fix present:

`go run ./cmd/flowforge verify <this ticket> --changes 5 --artifact internal/verify/git_guard.go --check -- <cmd>`

- **Run A — `go test -count=1 ./internal/verify ./internal/command`** → exit 0, `checked: 5`, `head: e0f045a`, `dirty: true`, no `outside:` line, no stderr.
  - output: `ok flowforge/internal/verify 0.097s` / `ok flowforge/internal/command 3.233s`
  - log header carries `cmd: go test -count=1 ./internal/verify ./internal/command` and `git_head: e0f045a`; log: `.flowforge/verify-logs/real-world-probes-and-e2e-gates/02-verify-git-snapshot-and-writeset-guard-20261203-161854.log`
- **Run B — `go vet ./cmd/... ./internal/...`** → exit 0, `checked: 5`, `head: e0f045a`, `dirty: true`, no `outside:` line, no stderr; output `(no output)`
  - log header carries `git_head: e0f045a`; log: `.flowforge/verify-logs/real-world-probes-and-e2e-gates/02-verify-git-snapshot-and-writeset-guard-20261203-161902.log`

The quadruple under Change 5 is Run B's write (the two runs share the Change and each restates it from its own result); Run A's result is preserved verbatim above and in its log. Changes 1–4 keep their original `70c75e7` quadruples unchanged — they were not rewritten by these runs.

### Files modified (this Fix round)

`internal/verify/git_guard.go` (fix only), this ticket file (Change 5 quadruple by the CLI, this note). Carried without edit into the commit: `internal/verify/verify_test.go` (Plan author's red counterexample) and `ff-wiki/proposals/real-world-probes-and-e2e-gates/journal.md` (Review journal entries).

### Write-set compliance (this Fix round)

All modifications within write set. Only `internal/verify/git_guard.go` and this ticket were changed by the implementer; no `*_test.go`, no other production file, and no file outside the ticket's six declared paths and its journal was written.

## Review rounds

### Round 0

- Gaps: 1 partial (Changes 1/4: unquoted brace expression `internal/config/{a.go,b.go}` is split at the inner comma before `expandBraces`; verified against `git_guard.go:93` and `design.md:78`); missing 0, contradicts 0, unrequested 0.
- Disposition: Fix Change 5, same approved parser seam and write set; no design return.
- Escalated to dual axes: no — returned to implementer.
- Fix verification (Change 5 at `e0f045ae352b83a972039aeb18ef7ee94a2ca3be`): Plan authors the red `TestParseWriteSetVariants` unquoted `dir/{a.go,b.go}` counterexample in `internal/verify/verify_test.go`, preserving ordinary comma-separated bare paths. Implementer changes only `internal/verify/git_guard.go` and records the amended test, then executes the original ticket's `go test -count=1 ./internal/verify ./internal/command` (all green) and `go vet ./cmd/... ./internal/...` (exit 0) once each through `flowforge verify` against Change 5, retaining original Changes 1–4 quadruples under their prior fixed point. The previously run tests/vet from `e0f045a` are retained as historical proof but cannot substitute for these runs because parsing and assertions changed. Write set remains the ticket's original six paths; if CLI interfaces, observation method, config, or other files change, return to Review for a new verification entry rather than infer reuse.

### Round 0 (recheck at `672dfff`)

- Gaps: none (missing 0 / partial 0 / contradicts 0 / unrequested 0). Unquoted brace alternatives and comma-separated bare paths now pass the Plan-authored counterexample.
- Disposition: none; the full `go test -count=1 ./internal/verify ./internal/command` and `go vet ./cmd/... ./internal/...` were rerun on the amended parser and assertions, with logs cited in the Fix 5 Implementation note.
- Escalated to dual axes: yes.

### Round 1

- Fixed point: `672dfffa43bc200eb771ba438f2dfe03707ae6ae` (initial implementation `e0f045a`).
- Fix verification: none on the original ticket while the substantive repair is pending; the new repair ticket owns its tests and real Git observations.
- Standards: [Medium] hard — ordinary text `emitVerifyOutput` repeats the out-of-write-set path list on stdout although the ticket assigns violation details to stderr (`internal/command/verify.go:381`).
- Spec: [High] `git status --porcelain -z -uall` errors return an empty `OutOfWriteSet` and may let `--check` check a Change (`internal/verify/git_guard.go:231`, `internal/command/verify.go:234`); [Medium] Unix raw filename `internal\\foo.go` normalizes to slash and falsely matches write set `internal/foo.go` (`internal/verify/git_guard.go:322`). A temporary corrupt-index Git repository independently confirmed `rev-parse --is-inside-work-tree` exit 0 while `git status --porcelain -z -uall` exited 128.
- Fix changes: none on this ticket — the [High] failure and changed error propagation cross the downstream write-set acceptance boundary.
- Design returns: decide the `InspectWorkspace` Git status error channel, fail-closed behavior and CLI exit outcome; publish a precise real Git counterexample verification strategy before implementing.
- Repair: `04` in [04-verify-guard-repair.md](04-verify-guard-repair.md); this ticket is `needs-repair` until the repair receives independent review and proves the original acceptance terms.
- Deferred: none; both [Medium] findings join the blocking repair.
- Counts: 1 dual-axis invocation / 0 Fix batches dispatched / 0 recurrences.

### Round 2 (repair reviewed at `bffe543`)

- Fixed point: `bffe543` (original implementation `e0f045a`, parser fix `672dfff`, reviewed repair 04 `c306d53` and identity repair 05 `b0d6f28` + `cdd67a4`).
- Fix verification: none on original ticket; the current combined code was exercised by ticket 05's full `go test -count=1 ./internal/verify ./internal/command` and `go vet ./cmd/... ./internal/...` logs, while ticket 04's five checks include the real Git binary/CLI gate. Historical original Change quadruples retain their earlier fixed point and are not rewritten.
- Standards: none; ordinary text stdout no longer repeats the out-of-write-set path list, and the independent Standards recheck found no remaining hard breach.
- Spec: none; the `git status` failure, Unix raw backslash mismatch and subsequent identity-probe bypasses are closed by tickets 04/05. The independent Spec recheck found no outstanding executable counterexample under design rev 3.
- Fix changes: none; blocking findings were resolved by repair 04 and its reviewed repair 05.
- Design returns: resolved in design revision 3 (`InspectWorkspace` returns `(WorkspaceStatus, error)`, pre/post failure exits 1 without a false check).
- Repair: 04 and 05 both closed after independent Round 0, Standards and Spec reviews; this original ticket can now close.
- Deferred: none.
- Counts: 2 dual-axis invocations (the second reviews the combined repair) / 0 same-ticket Fix batches / 0 recurrences.

## Completion evidence

- Delivered at `e0f045a` with parser fix `672dfff`, finalized by reviewed repair commits `c306d53`, `b0d6f28`, `cdd67a4`: `flowforge verify` records Git HEAD in JSON/log/quadruple, checks all dirty/untracked paths against `Write set` using raw `-z` Git paths, blocks confirmed violations with exit 4 and `--check` reset, permits explicit override only for confirmed out-of-write-set files, and fails closed on Git inspection errors with exit 1. No public CLI argument/signature changed beyond the originally approved flags.
- Original published checks at `e0f045a` and parser fix `672dfff`: `go test -count=1 ./internal/verify ./internal/command` and `go vet ./cmd/... ./internal/...` both exit 0 at each implementation point; Fix 5 logs `.flowforge/verify-logs/real-world-probes-and-e2e-gates/02-verify-git-snapshot-and-writeset-guard-20261203-161854.log` and `…-161902.log`. Ticket 04's five checks include real Git binary/CLI exit 1/4, plus both package tests and vet at `c306d53`; ticket 05's latest full test and vet exit 0 on final guard code (logs `05-git-identity-fail-closed-20261203-171816.log`, `…-171825.log`).
- Review: initial Round 0 found the unquoted-brace parser gap and its recheck was zero; Round 1 found one Standards and two Spec blocking defects, repaired in ticket 04; ticket 04 Round 1's identity bypasses were repaired and independently reviewed in ticket 05; combined Round 2 Standards and Spec found zero remaining findings. No deferred findings. The design revision changed only the internal error channel and verification, with its owner recording revision 3 and all affected findings disposed through the repair chain.
