---
flowforge:
  schema: 1
  role: ticket
  id: 04
  revision: 3
  consumes:
    design:
      verify-writeset-guard-design: 3
---

# 04: `flowforge verify` 写集拦截失败关闭与路径隔离修复

**Repair of:** 02
**Blocked by:** None
**Status:** closed
**Mode:** lightweight

## Delivery

修复票 02 双轴审查证实的写集拦截缺陷：Git 状态采集失败必须阻止 Change 勾选；Unix 原始路径中的反斜杠不得与目录斜杠混同；普通文本模式的越界路径详情仅出现在 stderr，JSON stdout 仍可报告结构化清单。修复后用真实临时 Git 仓库验收，并让票 02 与依赖它的票 03 恢复执行。

## Design context

消费 [写集越界校验设计 revision 3](../design.md#verify-writeset-guard-design)。`internal/verify.InspectWorkspace(projectRoot, ticketPath)` 返回 `(WorkspaceStatus, error)`：仅完整探测可供验收；已识别 Git 仓库的状态/票面/HEAD 读取失败返回 error，非 Git 正常跳过，未提交仓库允许空 HEAD。`internal/command.runVerify` 前置失败不运行命令或写本次证据，后置失败保留命令日志但重置/保持所选 Change 未勾选并写明无法核验；均以现有 IO/用法码 `1` 和 stderr 原因结束，不把未知脏树伪装为已确认越界 `4`。既有成功探测优先级 `3 > 2 > 4 > 0` 不变；override 只放行已确认越界。Unix 原始反斜杠保留为文件名字符，文本越界路径只在 stderr，JSON stdout 保留结构化数组。修复只触及本票写集，不改变公开 CLI 参数/签名。

## Touch points

- `internal/verify/git_guard.go` — Git 状态失败传播与原始路径匹配
- `internal/command/verify.go` — 失败关闭和普通文本 stdout/stderr 分离
- `internal/verify/verify_test.go` — 真实 Git 索引错误与反斜杠路径契约测试
- `internal/command/verify_test.go` — 真实 CLI 失败关闭及 JSON/文本双通道契约测试

## Changes

- [x] 1. 依据修订设计，在 `internal/verify/git_guard.go` 与 `internal/command/verify.go` 实现 Git 状态读取失败时禁止 `--check` 勾选及清晰错误返回（禁止空脏文件列表当成功）。
  - cmd: bash -eu -o pipefail /tmp/ticket04-real-git.sh
  - exit: 0
  - output: - [ ] 1. Verify. [head=186c86a] (log: .flowforge/verify-logs/real-world-probes-and-e2e-gates/04-verify-guard-repair-20261203-165542.log)
  - artifact: internal/verify/git_guard.go
- [x] 2. 在 `internal/verify/git_guard.go` 匹配 Git 原始 `-z` 路径时保持 Unix 反斜杠为普通文件名字符，避免 `internal\\foo.go` 命中 `internal/foo.go` 写集。
  - cmd: bash -eu -o pipefail /tmp/ticket04-real-git.sh
  - exit: 0
  - output: - [ ] 1. Verify. [head=186c86a] (log: .flowforge/verify-logs/real-world-probes-and-e2e-gates/04-verify-guard-repair-20261203-165542.log)
  - artifact: internal/verify/git_guard.go
- [x] 3. 在 `internal/command/verify.go:emitVerifyOutput` 将普通文本越界路径清单留在 stderr，保留 JSON 模式的 `out_of_write_set` stdout 字段。
  - cmd: bash -eu -o pipefail /tmp/ticket04-real-git.sh
  - exit: 0
  - output: - [ ] 1. Verify. [head=186c86a] (log: .flowforge/verify-logs/real-world-probes-and-e2e-gates/04-verify-guard-repair-20261203-165542.log)
  - artifact: internal/verify/git_guard.go
- [x] 4. 在上述两份预置测试文件中由 Plan/Refine 测试作者增加临时 Git 仓库端到端反例，执行修订设计发布的验证计划与完成证据。
  - cmd: bash -eu -o pipefail /tmp/ticket04-real-git.sh
  - exit: 0
  - output: - [ ] 1. Verify. [head=186c86a] (log: .flowforge/verify-logs/real-world-probes-and-e2e-gates/04-verify-guard-repair-20261203-165542.log)
  - artifact: internal/verify/git_guard.go

## Constraints

- must 不放宽票 02 已完成的 `Write set` 限制、退出码 `3 > 2 > 4 > 0` 或 `--allow-outside-writeset` 的显式人工越界放行语义；真实 Git 探测失败不能被当作人工放行。
- must 保持 `verify --json` 结构化 stdout 和默认文本 stderr 越界详情分离。
- must 真实 Git 临时仓库使用 `-c commit.gpgsign=false`，所有夹具使用 `t.TempDir()`。
- Write set: `internal/verify/git_guard.go`, `internal/verify/verify_test.go`, `internal/command/verify.go`, `internal/command/verify_test.go`

## Done and verify

- Plan/Refine 在 `internal/verify/verify_test.go` 增补 `TestInspectWorkspaceCorruptIndexFailsClosed`（`git rev-parse --is-inside-work-tree` exit 0 / `git status --porcelain -z -uall` exit 128，`InspectWorkspace` 返回 error 而不是空脏树）、`TestInspectWorkspaceLiteralBackslashOnUnix`（`runtime.GOOS != "windows"` 下真实 `internal\\foo.go` 对写集 `internal/foo.go` 被列为越界，Windows 跳过该 Unix 专属夹具）；在 `internal/command/verify_test.go` 增补 `TestVerifyWorkspaceInspectionFailure`（前置索引错误 exit 1、不运行命令、不勾选、带 override 仍 exit 1；命令中损坏索引导致后置错误 exit 1、日志可追溯、原已勾选项重置）；`TestVerifyOutsidePathsOutputChannels`（文本 stdout 无越界路径、stderr 有路径；JSON stdout `out_of_write_set` 含路径）。均使用 `t.TempDir()`、真实 Git 和 `-c commit.gpgsign=false`。
- 定向验证：`go test -count=1 -run 'TestInspectWorkspace(CorruptIndexFailsClosed|LiteralBackslashOnUnix)$' ./internal/verify` 与 `go test -count=1 -run 'TestVerify(WorkspaceInspectionFailure|OutsidePathsOutputChannels)$' ./internal/command` — 命名用例通过、0 失败；随后 `go test -count=1 ./internal/verify ./internal/command` — 两包全部通过、0 失败；`go vet ./cmd/... ./internal/...` — exit 0。已有干净仓库、越界 exit 4、override exit 0、命令失败 exit 2/熔断 exit 3 的测试仍通过。
- 真实二进制与真实 Git 命令（在仓库根执行；不修改本仓工作区）：

  ```bash
  bash -eu -o pipefail <<'SH'
  tmp=$(mktemp -d)
  stage=$(mktemp -d)
  trap 'rm -rf "$tmp" "$stage"' EXIT
  go build -trimpath -o "$stage/flowforge" ./cmd/flowforge
  cd "$tmp"
  mkdir -p .flowforge ff-wiki/proposals/demo/issues internal/foo
  printf 'version: 1\ndocs_dir: ff-wiki\n' > .flowforge/config.yaml
  printf 'package foo\n' > internal/foo/foo.go
  cat > ff-wiki/proposals/demo/issues/01.md <<'TICKET'
  # 01: Guard fixture
  **Blocked by:** None
  **Status:** open
  ## Changes
  - [ ] 1. Verify.
  ## Constraints
  - Write set: `internal/foo.go`
  ## Done and verify
  - echo ok
  TICKET
  git init -q
  git add -A
  git -c commit.gpgsign=false -c user.email=fixture@example.com -c user.name=fixture commit -qm init
  test "$(git rev-parse --is-inside-work-tree)" = true
  printf 'broken-index\n' > .git/index
  if git status --porcelain -z -uall > "$stage/git-status.out" 2> "$stage/git-status.err"; then exit 1; else test "$?" -eq 128; fi
  if "$stage/flowforge" verify ff-wiki/proposals/demo/issues/01.md --changes 1 --artifact internal/foo/foo.go --check --allow-outside-writeset --json -- sh -c 'touch command-ran' > "$stage/probe.out" 2> "$stage/probe.err"; then exit 1; else test "$?" -eq 1; fi
  test ! -e command-ran
  rg -F -- 'git status' "$stage/probe.err"
  rg -F -- '- [ ] 1. Verify.' ff-wiki/proposals/demo/issues/01.md
  test "$PWD" = "$tmp"
  rm -- "$tmp/.git/index"
  git reset --mixed HEAD >/dev/null
  git status --porcelain -z -uall > "$stage/recovered-status.out" 2> "$stage/recovered-status.err"
  test -f "$tmp/.git/index"
  printf 'outside\n' > README.md
  if "$stage/flowforge" verify ff-wiki/proposals/demo/issues/01.md --changes 1 --artifact internal/foo/foo.go --check -- sh -c 'echo ok' > "$stage/text.out" 2> "$stage/text.err"; then exit 1; else test "$?" -eq 4; fi
  ! rg -F README.md "$stage/text.out"
  rg -F README.md "$stage/text.err"
  if "$stage/flowforge" verify ff-wiki/proposals/demo/issues/01.md --changes 1 --artifact internal/foo/foo.go --check --json -- sh -c 'echo ok' > "$stage/json.out" 2> "$stage/json.err"; then exit 1; else test "$?" -eq 4; fi
  rg -F '"out_of_write_set":["README.md"]' "$stage/json.out"
  rg -F -- '- [ ] 1. Verify.' ff-wiki/proposals/demo/issues/01.md
  SH
  ```

  Expected: 脚本 exit 0；损坏索引仅 stderr 报探测错误且命令未运行，仅在本脚本的临时 Git 仓库内删除损坏索引并重建后 `git status` exit 0，文本越界返回 `4` 且 `README.md` 只出现在 stderr，JSON stdout 保留数组，Change 始终未勾选。`rg` 输出为实际匹配行。此前直接 `git reset --mixed HEAD` 在损坏索引上 exit 128，令 `bash -eu` 提前结束；临时 Git 夹具中删除 `.git/index` 后 reset exit 0、后续 status exit 0。此处真实 Git/CLI 是本票局部验收，改动探测/输出路径或 Git 平台行为后须重新运行，不能只复用票 02 的历史结果。

### Verification schedule

本票 Changes 1–4 组成单一连续实现组：按序完成代码（Changes 1–3）与预置测试（Change 4）后，统一执行本票 Done and verify 已发布命令各一次——`go test -count=1 -run 'TestInspectWorkspace(CorruptIndexFailsClosed|LiteralBackslashOnUnix)$' ./internal/verify`（命名用例通过、0 失败）；`go test -count=1 -run 'TestVerify(WorkspaceInspectionFailure|OutsidePathsOutputChannels)$' ./internal/command`（命名用例通过、0 失败）；`go test -count=1 ./internal/verify ./internal/command`（两包全部通过、0 失败）；`go vet ./cmd/... ./internal/...`（exit 0）；上方真实二进制 + 真实 Git 验收脚本（`bash -eu -o pipefail`，脚本 exit 0）。组内不产生任何中间验收运行，全部通过后一次勾选 Change 1–4，结果经 `flowforge verify` 写入四元组并存盘于 `.flowforge/verify-logs/real-world-probes-and-e2e-gates/`。

---

## Implementation note

### Execution confirmation (Phase 0, lightweight)

- **Group executed this round:** the single implementation group of `### Verification schedule` — Changes 1–3 (code) with Change 4's preset tests already on disk, then exactly one run each of the five published checks, every run recorded through the real `flowforge verify` CLI under Changes 1–4:
  1. `go test -count=1 -run 'TestInspectWorkspace(CorruptIndexFailsClosed|LiteralBackslashOnUnix)$' ./internal/verify` (expected: named cases pass, 0 failures);
  2. `go test -count=1 -run 'TestVerify(WorkspaceInspectionFailure|OutsidePathsOutputChannels)$' ./internal/command` (same);
  3. `go test -count=1 ./internal/verify ./internal/command` (both packages `ok`);
  4. `go vet ./cmd/... ./internal/...` (exit 0);
  5. the `Done and verify` real-binary + real-Git script, extracted from this ticket (de-indented) to `/tmp/ticket04-real-git.sh` and passed as a file argv so `verify` hands it to `bash` without re-quoting (script exit 0).
- **Failure conditions that send the work back:** a `## Constraints` invariant broken (exit priority `3 > 2 > 4 > 0`; `--allow-outside-writeset` only forgiving a *confirmed* violation, never an inspection failure; JSON `out_of_write_set` array kept on stdout; text stdout free of out-of-write-set paths); a schedule group that does not match this fixed point; a named command that does not exist; a reading that contradicts design `verify-writeset-guard-design` revision 3 — that last one returns `STATUS: BLOCKED`, it is never improvised.
- **Write set (only files this round may modify):** `internal/verify/git_guard.go`, `internal/command/verify.go`, `internal/verify/verify_test.go`, `internal/command/verify_test.go` — this round edits only the two source files and carries the two preset test files into the commit unchanged.
- **Preset tests this round may not modify:** `internal/verify/verify_test.go` and `internal/command/verify_test.go` (no test-author grant). Their added counterexamples and the two-value `InspectWorkspace` call sites were left byte-identical; no assertion was edited around.
- **Exceptions carried:** none — no uncovered Change, no reuse proposed for review, no fact re-checked beyond the contracts cited in `### Execution detail`.

### Changes completed

- Changes 1, 2, 3, 4 — all completed; none left unchecked.
- `internal/verify/git_guard.go`: `InspectWorkspace(projectRoot, ticketPath) (WorkspaceStatus, error)`. The identity probe is `probeGitWorkTree` + `gitIdentityAnomaly` + `outsideAnyRepository`: `probeGitWorkTree` still asks the shared `isGitWorkTree` seam first, and only when that bool says "no" re-reads the same probe with `LC_ALL=C`/`LANG=C` so a genuine `fatal: not a git repository` (or a missing `git` executable) stays the non-Git `InGitRepo:false, nil` path while any other probe anomaly returns an error — the bool can no longer swallow it. `headCommit`/`hasUnbornHead` return `HeadSHA == ""` only for a confirmed commit-less repository (`rev-parse --verify HEAD` fails while `symbolic-ref HEAD` still resolves) and an error otherwise. `git status --porcelain -z -uall` and the ticket read now return `WorkspaceStatus{}, err` instead of an empty dirty list. `normalizeWriteSetPath` folds `\`→`/` only on Windows (a declared path), and `matchWriteSetPattern` no longer rewrites Git's raw `-z` path, so a literal `internal\foo.go` file stays outside the `internal/foo.go` Write set on Unix.
- `internal/command/verify.go`: the pre-run inspection failure returns the existing IO/usage code `1` naming the phase and cause before the command runs and before any evidence or log is written; `--allow-outside-writeset` does not apply. The post-run inspection failure keeps the command log, records `Check: false` evidence naming the retained log ("workspace inspection failed after the command ran; this run cannot be verified"), leaves the selected Changes `- [ ]`, lets the breaker keep the command's own real result, names phase and cause on stderr, and returns `1` without emitting a green JSON report. `emitVerifyOutput` text mode now prints `outside: N file(s)` only; the path list stays on stderr via `reportWriteSetViolation`, while `--json` keeps the `out_of_write_set` array on stdout. The success-probe exit priority `3 > 2 > 4 > 0` and the CLI signature are untouched.

### Verification runs (one execution per command of the schedule group, via the real CLI)

Each command ran once, in the schedule order, at fixed point `186c86a` (dirty tree), through

`flowforge verify <this ticket> --changes 1,2,3,4 --artifact <write-set file> --check -- <cmd>`

- **Run 1 — `go test -count=1 -run 'TestInspectWorkspace(CorruptIndexFailsClosed|LiteralBackslashOnUnix)$' ./internal/verify`** → exit 0, `checked: 1, 2, 3, 4`, `head: 186c86a`; log body `ok  \tflowforge/internal/verify\t0.030s`; log `.flowforge/verify-logs/real-world-probes-and-e2e-gates/04-verify-guard-repair-20261203-165525.log`.
- **Run 2 — `go test -count=1 -run 'TestVerify(WorkspaceInspectionFailure|OutsidePathsOutputChannels)$' ./internal/command`** → exit 0, `checked: 1, 2, 3, 4`; log body `ok  \tflowforge/internal/command\t0.111s`; log `…-20261203-165529.log`.
- **Run 3 — `go test -count=1 ./internal/verify ./internal/command`** → exit 0; log body `ok  \tflowforge/internal/verify\t0.136s` / `ok  \tflowforge/internal/command\t3.357s`; log `…-20261203-165533.log`. The pre-existing `TestInspectWorkspaceGitWriteSetGuard` (clean repo, rename/copy `-z` records, glob Write set, non-Git directory), `TestVerifyWriteSetViolationBlocksCheckAndExitsFour` (`2` before `4`, previous check reset), `TestVerifyAllowOutsideWriteSetOverride`, `TestVerifyGitHeadRecordedInSummaryLogAndJSON`, the breaker tests and the clean-repo acceptance tests all stayed green.
- **Run 4 — `go vet ./cmd/... ./internal/...`** → exit 0, no output; log `…-20261203-165539.log`.
- **Run 5 — `bash -eu -o pipefail /tmp/ticket04-real-git.sh`** → exit 0; log `.flowforge/verify-logs/real-world-probes-and-e2e-gates/04-verify-guard-repair-20261203-165542.log`. The log carries the script's real output, in order: `Error: verify: cannot inspect the working tree before running 'sh -c touch command-ran': verify: inspecting workspace: git status --porcelain -z -uall: exit status 128` (corrupt index → exit 1, `command-ran` never created, Change stayed `- [ ]`), the retained `- [ ] 1. Verify.` match after the run, the stderr violation line `  - README.md`, and the JSON stdout line `{"ticket":"ff-wiki/proposals/demo/issues/01.md",…,"git_dirty":true,"out_of_write_set":["README.md"]}` (exit 4, array intact on stdout).

The quadruple under Changes 1–4 is the one Run 5 wrote, because every run covers the same four Changes and each run re-states them from its own result; Runs 1–4 are preserved verbatim above and in their logs. None of the runs reported a Write set violation against this repository (`dirty: true`, no `outside:` line, no `reportWriteSetViolation` output).

**Superseded first pass.** The same five commands were first run at this same commit before the last source edit (identity probe extracted behind the existing `isGitWorkTree` seam, which the `Conventions` line requires; logs `…-165330` … `…-165400`). All five passed there too, but that content is not what ships, so the pass recorded above is the governing one and the first-pass quadruples were replaced by it. No command was retried after a failure: both passes were green on their first attempt.

### Facts re-checked (not acceptance runs)

- `go test -list '<same -run patterns>'` on both packages listed exactly `TestInspectWorkspaceCorruptIndexFailsClosed`, `TestInspectWorkspaceLiteralBackslashOnUnix`, `TestVerifyWorkspaceInspectionFailure`, `TestVerifyOutsidePathsOutputChannels` — confirming Runs 1–2 were not vacuous.
- In a scratch directory, `git rev-parse --is-inside-work-tree` with `LC_ALL=C` answers `fatal: not a git repository (or any of the parent directories): .git` at exit 128, and a fresh `git init` shows `rev-parse --short HEAD` exit 128 / `rev-parse --verify --quiet HEAD` exit 1 / `symbolic-ref --quiet HEAD` exit 0 — the two classifications `outsideAnyRepository` and `hasUnbornHead` rely on.

### Files modified

`internal/verify/git_guard.go`, `internal/command/verify.go` (implementation); `internal/verify/verify_test.go`, `internal/command/verify_test.go` (Plan author's preset tests, committed unchanged); this ticket and `ff-wiki/proposals/real-world-probes-and-e2e-gates/journal.md` (appended by the main session's journal record, not hand-edited here).

### Write-set compliance

All modifications within write set. No file outside the declared four paths was edited by this round; the two preset `*_test.go` files were carried into the commit byte-identical, and `journal.md` was only staged as the main session left it.

## Execution detail

### Verified contracts

- `internal/verify/git_guard.go:215` — `InspectWorkspace(projectRoot, ticketPath string) WorkspaceStatus` 目前单值返回；design rev 3 决定改为 `(WorkspaceStatus, error)`，仅完整探测可供验收，失败不得以空 `DirtyFiles`/`OutOfWriteSet` 伪装成功。
- `internal/verify/git_guard.go:221-231` — 票 02 Round 1 证实的缺陷：`git status --porcelain -z -uall` 失败当前在 `:231` 静默 `return status`（空 `DirtyFiles`），损坏索引临时仓库实测 `git rev-parse --is-inside-work-tree` exit 0 而 `git status --porcelain -z -uall` exit 128；正确行为是返回 error（`return WorkspaceStatus{}, err`）。
- `internal/verify/git_guard.go:228-237` — `rev-parse --short HEAD` 与 `os.ReadFile(ticketPath)` 失败当前同样静默吞掉；design rev 3 要求已识别 Git 仓库的 HEAD/票面读取失败返回 error，仅「无提交仓库」保留 `HeadSHA == ""`；非 Git 工作区仍 `InGitRepo: false, nil`。
- `internal/verify/git_guard.go:193,337` — `normalizeWriteSetPath` 与 `matchWriteSetPattern` 均 `strings.ReplaceAll(..., "\\", "/")`，把 Unix 原始反斜杠改写为 `/`，使 `internal\\foo.go` 命中 `internal/foo.go` 写集；design rev 3 要求 Unix 反斜杠保留为文件名字符，仅声明写集路径按宿主平台规则规范化目录分隔符，Git 报出路径以 `/` 为分隔符匹配。
- `internal/command/verify.go:188,229` — `runVerify` 两处 `InspectWorkspace` 调用点：前置（`:188`）失败须不运行命令、不写证据、stderr 报探测阶段与原因并退出既有 IO/用法码 `1`；后置（`:229`）失败须保留命令日志、以 `Check: false` 保持/重置 `- [ ]`、记录「工作区无法核验」证据、退出 `1`。
- `internal/command/verify.go:380-381` — 普通文本 `emitVerifyOutput` 目前在 stdout 打印 `outside: <paths>`；design rev 3 要求文本越界路径清单仅进 stderr（`reportWriteSetViolation`，`internal/command/verify.go:318-327`），stdout 只给摘要，JSON `out_of_write_set` 数组保持 stdout。
- `internal/command/exit_error.go:9-28` — 退出码常量 `exitCodeOK=0`/`exitCodeUsage=1`/`exitCodeCommandFailed=2`/`exitCodeBreakerTripped=3`/`exitCodeWriteSetViolation=4`；探测/IO 失败复用 `1`，成功探测优先级 `3 > 2 > 4 > 0` 不变，`--allow-outside-writeset` 只放行已确认越界、对探测错误无效。
- 公开 CLI 签名不变：`flowforge verify <ticket> --changes <spec> --artifact <rel> [--check] [--reset-breaker] [--max-failures N] [--allow-outside-writeset] [--json] -- <cmd...>`（`internal/command/verify.go:69`），本次只改内部返回与输出通道。
- `internal/verify/verify_test.go:53,64,81,95,103,106,132` — 既有 `TestInspectWorkspaceGitWriteSetGuard` 8 处单值 `InspectWorkspace` 调用，签名改为 `(WorkspaceStatus, error)` 后须同步改为两值接收（断言语义不变）。

### Execution scenarios

- 成功：干净真实 Git 仓库中完成全部 Changes 后，`flowforge verify` 依次运行上方五个验收命令全部通过，退出 `0`，Change 1–4 勾选 `- [x]`，日志头含 `git_head: <sha>`。
- 失败（前置探测）：真实 `git init` 仓库中写坏 `.git/index`（`git status --porcelain -z -uall` exit 128）后，`flowforge verify <ticket> --changes 1 --artifact <rel> --check --allow-outside-writeset --json -- sh -c 'touch command-ran'` 必须 exit `1`、不创建 `command-ran`、stderr 报 `git status` 探测错误、票面 Change 保持 `- [ ]`，override 不放行探测失败（对应 `TestVerifyWorkspaceInspectionFailure` 前置分支）。
- 失败（后置探测）：命令本身成功但命令运行后损坏索引使后置 `InspectWorkspace` 失败 → exit `1`、保留命令日志、原已勾选 Change 重置/保持 `- [ ]`、stderr 说明阶段与原因（对应 `TestVerifyWorkspaceInspectionFailure` 后置分支）。
- 失败（文本/JSON 通道）：写集外 `README.md` 时文本模式 exit `4`、stdout 无 `README.md` 路径、stderr 有；JSON 模式 exit `4`、stdout `"out_of_write_set":["README.md"]` 数组保留（对应 `TestVerifyOutsidePathsOutputChannels`）。
- 失败（Unix 字面反斜杠）：`runtime.GOOS != "windows"` 下真实文件 `internal\\foo.go` 对写集 `internal/foo.go` 被列为越界（不命中）；Windows 跳过该 Unix 专属夹具（对应 `TestInspectWorkspaceLiteralBackslashOnUnix`）。

### Expected tests

- `internal/verify/verify_test.go`：`TestInspectWorkspaceCorruptIndexFailsClosed`、`TestInspectWorkspaceLiteralBackslashOnUnix` — 覆盖 Changes 1/2 与 Done「前置失败关闭」「Unix 反斜杠字面」。
- `internal/command/verify_test.go`：`TestVerifyWorkspaceInspectionFailure`、`TestVerifyOutsidePathsOutputChannels` — 覆盖 Changes 1/3 与 Done「失败关闭」「文本/JSON 通道分离」。
- `go test -count=1 -run 'TestInspectWorkspace(CorruptIndexFailsClosed|LiteralBackslashOnUnix)$' ./internal/verify` — 命名用例通过、0 失败。
- `go test -count=1 -run 'TestVerify(WorkspaceInspectionFailure|OutsidePathsOutputChannels)$' ./internal/command` — 命名用例通过、0 失败。
- `go test -count=1 ./internal/verify ./internal/command` — 两包全部通过、0 失败（含既有 `TestInspectWorkspaceGitWriteSetGuard`、`TestVerifyWriteSetViolationBlocksCheckAndExitsFour` 等回归）。
- `go vet ./cmd/... ./internal/...` — exit 0。
- 真实二进制 + 真实 Git 验收脚本（上方 Done and verify 代码块）— 脚本 exit 0。

### Generated artifacts

- 无代码生成产物；运行期 `.flowforge/verify-logs/real-world-probes-and-e2e-gates/` 日志由 `flowforge verify` 写入（不入库）。

### Conventions

- must 复用 `internal/verify` 与 `internal/command` 现有接缝（`isGitWorkTree`/`gitOutput`、`ExitError`、`gitInit`、`newVerifyFixture`、`requireGit`），不引入新的顶层子命令 — [standards.md](../../../../../agents/standards.md)
- 测试夹具使用 `t.TempDir()`、真实 `git`，commit 一律 `-c commit.gpgsign=false`；`requireGit`（`internal/verify/verify_test.go:837`）与 `gitInit`（`internal/command/verify_test.go:638`）已内置该约定。
- `git status --porcelain -z -uall` 解析须显式处理 `R`/`C` 双 NUL 路径（`internal/verify/git_guard.go:258 parsePorcelainZ`），避免偏移错位。

## Review rounds

### Round 0

- Gaps: none (missing 0 / partial 0 / contradicts 0 / unrequested 0). Every Change 1–4 matches the fixed diff `186c86a...c306d53` and all five published checks have complete logs.
- Disposition: none; the expected `git status` exit 128 and `verify` exit 1/4 are observed inside the successful real Git acceptance script, whose top-level exit is 0.
- Escalated to dual axes: yes.

### Round 1

- Fixed point: `c306d53` (implementation scope `186c86a...c306d53`).
- Fix verification: none on this ticket while substantive repair 05 proves identity-probe failure closure.
- Standards: [High] `probeGitWorkTree` returns `(false, nil)` after a failed first probe even if the second `rev-parse --is-inside-work-tree` succeeds inside Git (`internal/verify/git_guard.go:282`), skipping post-run status inspection.
- Spec: [High] missing `git` executable is treated as confirmed non-Git by `outsideAnyRepository` (`internal/verify/git_guard.go:313`), so a Git workspace can bypass pre/post guard using an absolute CLI binary and command without Git in PATH.
- Fix changes: none on this ticket — both findings can silently check a Change and cross the fail-closed acceptance boundary.
- Design returns: none; design rev 3 already requires identity-probe errors to fail closed, the decision and interface remain valid.
- Repair: ticket [05-git-identity-fail-closed.md](05-git-identity-fail-closed.md) (`05`); ticket 04 remains `needs-repair` until 05 passes independent review.
- Deferred: none.
- Counts: 1 dual-axis invocation / 0 Fix batches dispatched / 0 recurrences.

### Round 2 (repair reviewed at `bffe543`)

- Fixed point: `bffe543` (ticket 04 implementation `c306d53`, identity repair `b0d6f28` + `cdd67a4`, repair close `bffe543`).
- Fix verification: none on original ticket; ticket 05's independently reviewed `go test -count=1 ./internal/verify ./internal/command` and `go vet ./cmd/... ./internal/...` logs cover the identity error path on current code. The original ticket 04's five full checks remain attributed to `c306d53`; its real Git/CLI script is unaffected by the scoped identity parser correction, and the current package test covers the combined code.
- Standards: none; the Round 1 [High] retry false-positive is corrected by ticket 05 and the independent Standards reviewer confirmed the repaired code.
- Spec: none; the Round 1 [High] missing-Git bypass is corrected by ticket 05. The independent Spec reviewer found no remaining failure-closure bypass for the specified paths.
- Fix changes: none; substantive issues were handled by repair ticket 05.
- Design returns: none, revision 3 remains applicable.
- Repair: ticket 05 closed with independent Round 0 zero gaps and Standards/Spec no findings.
- Deferred: none.
- Counts: 2 dual-axis invocations (the second reviewed the combined repair) / 0 same-ticket Fix batches / 0 recurrences.

## Completion evidence

- Delivered at `c306d53` plus independently reviewed repair `cdd67a4`: `InspectWorkspace` propagates Git status/HEAD/ticket read errors; pre-run errors stop command execution, post-run errors keep the log while leaving selected Changes unchecked and return 1; Unix raw backslash stays literal, ordinary text stdout shows only the violation count while stderr names paths, JSON stdout keeps its structured list. Ticket 05 closes the additional identity probe bypass.
- Actual ticket 04 verification at `c306d53`: two targeted tests, full `go test -count=1 ./internal/verify ./internal/command`, `go vet ./cmd/... ./internal/...`, and the real Git/CLI script all exit 0; full logs are `.flowforge/verify-logs/real-world-probes-and-e2e-gates/04-verify-guard-repair-20261203-165525.log`, `…-165529.log`, `…-165533.log`, `…-165539.log`, `…-165542.log`. The script observes corrupt-index exit 1 with no Change checked, a confirmed write-set violation exit 4, and correct stdout/stderr separation.
- On the combined final identity code, ticket 05's `go test -count=1 ./internal/verify ./internal/command` and `go vet ./cmd/... ./internal/...` also exit 0 (logs `05-git-identity-fail-closed-20261203-171816.log`, `…-171825.log`). Independent Round 0 found zero delivery gaps for ticket 04; its first dual-axis review found two High identity paths, both corrected by ticket 05, whose own dual-axis review and combined repair-chain recheck found no remaining findings. No deferred items or design deviations.
