---
flowforge:
  schema: 1
  role: ticket
  consumes:
    requirements:
      cli-deterministic-verification-requirements: 1
    design:
      verify-and-breaker: 1
---

# 01: `flowforge verify` 确定性验收引擎、日志落盘与连续失败熔断

**Blocked by:** None
**Status:** closed
**Mode:** lightweight

## Delivery

交付独立核心包 `internal/verify` 与 `flowforge verify` 子命令：在项目根真实执行显式命令，将完整输出落盘至 `.flowforge/verify-logs/`，把保证单行安全的摘要与四元组精确写入目标票据指定 Changes 下；仅当 `exit == 0`、传入 `--check` 且 `--artifact` 存在时才勾选 `- [x]`；通过 `.flowforge/verify-state.json` 实现 3 次连续失败硬熔断（返回退出码 `3` 并自动追加 `## Blocked evidence`，源码变更或 `--reset-breaker` 自动恢复），支持 `--json` 输出。

## Design context

将验收执行、日志采集、票面四元组回写与熔断计数封装为独立深模块 `internal/verify`，`internal/command/verify.go` 仅作 Cobra 接线与输出呈现；引入类型化 `ExitError` 在 `cmd/flowforge/main.go` 区分退出码 `0/1/2/3`。本票纯 Go 实现，不触碰 `assets/`，写集与票 02 完全隔离。

See the design authority at [verify-and-breaker](../design.md#verify-and-breaker) and requirements at [requirements.md](../requirements.md#cli-deterministic-verification-requirements).

## Touch points

- `internal/verify/runner.go` — 命令执行、1MB 截断日志落盘 `.flowforge/verify-logs/` 与 `FormatSummary` 安全单行摘要
- `internal/verify/ticket_writer.go` — `--changes` 区间解析、`## Changes` 精准四元组替换/插入、`--check` 勾选门禁与 `AppendBlockedEvidence`
- `internal/verify/breaker.go` — `.flowforge/verify-state.json` 持久化计数、`git status`/`git diff HEAD` 树指纹计算与熔断判定/重置
- `internal/verify/verify_test.go` — 核心引擎单元测试（成功/失败/单行化/熔断/恢复/保护 `## Constraints` 等）
- `internal/command/exit_error.go` — `ExitError` 类型与 `ExitCode(err error) int`
- `internal/command/verify.go` — `newVerifyCmd()` Cobra 命令定义与文本/JSON 输出
- `internal/command/verify_test.go` — CLI 集成测试（含与 `tracker.DiscoverCatalog` 联合零告警校验及真二进制端到端退出码 `0/2/3` 验证）
- `internal/command/root.go` — `NewRootCmd()` 注册 `newVerifyCmd()`
- `cmd/flowforge/main.go` — 识别 `command.ExitCode(err)` 并以对应状态码退出

## Changes

- [x] 1. 创建 `internal/verify/runner.go`：实现命令直接执行（`exec.CommandContext(ctx, args[0], args[1:]...)`，工作目录为 `projectRoot`）、合并 `stdout`+`stderr`（硬上限 1MB 防 OOM）、写入带元信息头的 `.flowforge/verify-logs/<feature>/<ticket-stem>-<YYYYMMDD-HHMMSS>.log`，以及 `FormatSummary`（提取尾部有效非空行、清除换行/制表符/反引号并折叠空白、截断至 ≤200 字符并附 `(log: <relPath>)`）。
  - cmd: GOPROXY=https://goproxy.cn,direct go test -v ./internal/verify
  - exit: 0
  - output: 21 top-level tests PASS, 0 FAIL; ok flowforge/internal/verify 0.038s
  - artifact: internal/verify/runner.go
- [x] 2. 创建 `internal/verify/ticket_writer.go`：实现 `ParseChangeSpec`（支持 `1`, `1,3`, `1-5`, `1-3,6` 升序去重）、`WriteEvidence`（严格限定在 `## Changes` 至下一 `## ` 标题之间匹配全部目标编号，缺失任一编号直接失败不改文件；原地替换或插入 2 空格缩进四元组；仅当 `exit == 0 && check && artifactExists` 才把 `- [ ]` 改为 `- [x]`，非零严禁勾选，绝不破坏 `## Constraints` 等后续标题）与 `AppendBlockedEvidence`（票尾追加或更新结构化 `## Blocked evidence`）。
  - cmd: GOPROXY=https://goproxy.cn,direct go test -v ./internal/verify
  - exit: 0
  - output: 21 top-level tests PASS, 0 FAIL; ok flowforge/internal/verify 0.038s
  - artifact: internal/verify/ticket_writer.go
- [x] 3. 创建 `internal/verify/breaker.go`：实现 `.flowforge/verify-state.json` 读写（键为 `<ticket-rel-path>\x00<normalized-cmd>`）、`TreeFingerprint(projectRoot)`（`git status --porcelain` + `git diff HEAD` SHA-256，非 git 目录为空串）、运行前熔断检查（`--reset-breaker` 或源码指纹变化自动重置，未变且 `count >= maxFailures` 拒绝执行）与运行后更新（`exit == 0` 删键，`exit != 0` 递增并在达阈值时返回 `Tripped: true`）。
  - cmd: GOPROXY=https://goproxy.cn,direct go test -v ./internal/verify
  - exit: 0
  - output: 21 top-level tests PASS, 0 FAIL; ok flowforge/internal/verify 0.038s
  - artifact: internal/verify/breaker.go
- [x] 4. 新增 `internal/command/exit_error.go`（`ExitError` 与 `ExitCode`）、`internal/command/verify.go`（`flowforge verify <ticket> --changes <spec> --artifact <rel-path> [--check] [--reset-breaker] [--max-failures 3] [--json] -- <cmd...>`，退出码 `0/1/2/3`，主输出写 `cmd.OutOrStdout()`、错误与熔断提示写 `cmd.ErrOrStderr()`），在 `internal/command/root.go` 注册 `newVerifyCmd()`，并在 `cmd/flowforge/main.go` 使用 `command.ExitCode(err)` 退出。
  - cmd: GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run TestVerify
  - exit: 0
  - output: 10 top-level TestVerify* tests PASS, 0 FAIL; ok flowforge/internal/command 0.112s
  - artifact: internal/command/verify.go
- [x] 5. 编写 `internal/verify/verify_test.go` 与 `internal/command/verify_test.go`：完整覆盖单行摘要与 `tracker.DiscoverCatalog` 联合 0 告警、非零拒绝勾选、3 次连续失败自动追加 `## Blocked evidence` 且返回退出码 `3`、第 4 次拒绝执行、源码变更与 `--reset-breaker` 恢复、缺失 Change 编号/缺失 artifact 快速失败、`--json` 输出至 `stdout` 与 `## Constraints` 完好保留。
  - cmd: GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run TestVerify
  - exit: 0
  - output: 10 top-level TestVerify* tests PASS, 0 FAIL; ok flowforge/internal/command 0.112s
  - artifact: internal/command/verify_test.go
- [x] 6. Fix: `internal/verify/runner.go:149` — `writeLog` 的 `WriteString` 失败分支显式处理 `file.Close()` 返回值（按仓库惯例 `_ = file.Close()`，同 `internal/command/verify.go:100-101`，或 `errors.Join` 合并），消除 golangci-lint errcheck 新增告警；同步更新 `RunCommand` 文档注释（runner.go:66-67）注明同秒碰撞时日志名追加 `-N` 后缀。
  - cmd: golangci-lint run ./internal/verify/...
  - exit: 0
  - output: 0 issues.
  - artifact: internal/verify/runner.go
- [x] 7. Fix: `internal/verify/breaker.go:128` — `Breaker.Check` 仅在已存指纹与当前指纹均非空且不同时判定"源码已变更"并清键放行；任一侧为空串（非 git 目录或 `git status`/`git diff` 瞬时失败）保持拒绝、只能 `--reset-breaker` 恢复；在 `internal/verify/verify_test.go` 新增 `TestBreakerCheckDoesNotFreshenOnUnknownFingerprint`（存 `""`/当前 `"abc"` 与存 `"abc"`/当前 `""` 两种均须 `Refused`）；删除无调用方的 `Breaker.Path`（breaker.go:83）。
  - cmd: GOPROXY=https://goproxy.cn,direct go test -v ./internal/verify
  - exit: 0
  - output: 22 top-level tests PASS, 0 FAIL (--- PASS: TestBreakerCheckDoesNotFreshenOnUnknownFingerprint); ok flowforge/internal/verify 0.036s
  - artifact: internal/verify/breaker.go
- [x] 8. Fix: `internal/command/verify.go` — 在 `--check` flag 帮助与 `Long` 文本中明确：被覆盖的 Change 在任一不满足 `exit == 0 && --check && artifact 存在` 的运行（含 exit 0 但未传 `--check`）都会被重置为 `- [ ]`；在 `internal/command/verify_test.go` 新增 `TestVerifyWithoutCheckResetsCheckedChange` 固化该行为（已勾选 + exit 0 + 无 `--check` → `- [ ]` 且四元组更新）。
  - cmd: GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run TestVerify
  - exit: 0
  - output: 12 top-level TestVerify* tests PASS, 0 FAIL (--- PASS: TestVerifyWithoutCheckResetsCheckedChange); ok flowforge/internal/command 0.106s
  - artifact: internal/command/verify.go
- [x] 9. Fix: `internal/command/verify.go` `runVerify` — 在执行子命令前拒绝绝对路径或经 `filepath.Clean` 后以 `..` 开头（逃逸项目根）的 `--artifact`，返回退出码 `1` 与清晰错误（`verify: --artifact must be a repository-relative path inside the project, got %q`），票面字节不变、子命令不运行；在 `internal/command/verify_test.go` 新增 `TestVerifyRejectsAbsoluteArtifactPath`。
  - cmd: GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run TestVerify
  - exit: 0
  - output: 12 top-level TestVerify* tests PASS, 0 FAIL (--- PASS: TestVerifyRejectsAbsoluteArtifactPath); ok flowforge/internal/command 0.106s
  - artifact: internal/command/verify.go
- [x] 10. Fix: `internal/verify/verify_test.go:616-630` 与 `internal/command/verify_test.go:406-421` 的 git 提交辅助函数追加 `-c commit.gpgsign=false`，避免测试依赖开发者全局 git 配置。
  - cmd: GOPROXY=https://goproxy.cn,direct go test ./internal/verify ./internal/command -run "TestVerify|TestTreeFingerprint"
  - exit: 0
  - output: ok flowforge/internal/verify 0.024s; ok flowforge/internal/command 0.107s
  - artifact: internal/verify/verify_test.go

## Constraints

- must not 引入通过 CLI 传大段长文本的接口（`verify` 参数仅接收路径、编号与命令） — [AGENTS.md](../../../../../../AGENTS.md#核心设计原则)
- must not 修改 Issue Schema 头规范或破坏现有 CLI 命令的参数签名与兼容语义 — [AGENTS.md](../../../../../../AGENTS.md#boundaries)
- must not 在 `assets/` 中写入本仓库专用的双机拓扑、本机路径或 Repo ID — [AGENTS.md](../../../../../../AGENTS.md#boundaries)
- must 修改 `assets/` 后同步 `internal/command/assets/`（`make sync-assets`）并保证 `go test ./internal/...` 全绿 — [AGENTS.md](../../../../../../AGENTS.md#commands)
- `WriteEvidence` 必须先验证所有请求 Change 编号均存在于 `## Changes` 且（当 `--check` 且 `exit==0` 时）`--artifact` 文件存在，才写回票据；不得截断或改动 `## Constraints` 及之后任何章节。
- Write set: `internal/verify/`, `internal/command/exit_error.go`, `internal/command/verify.go`, `internal/command/verify_test.go`, `internal/command/root.go`, `cmd/flowforge/main.go`

## Done and verify

- 核心验收引擎单测通过：`GOPROXY=https://goproxy.cn,direct go test -v ./internal/verify` — 全部通过，0 失败。
- CLI 接线与 Catalog 联合零告警通过：`GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run TestVerify` — 全部通过，含退出码 `0/1/2/3`、`--json` 在 `stdout` 与 `tracker.DiscoverCatalog` 零 `evidence-*` 诊断断言。
- 真实二进制端到端退出码与流分离实测：构建临时二进制 `/tmp/ff-verify-e2e`，在临时 git 目录中对测试票据实跑成功（退出码 `0` + 勾选 + 日志落盘）、连续 3 次失败（第 1/2 次退出码 `2` 未勾选、第 3 次退出码 `3` 且票尾生成 `## Blocked evidence`）、第 4 次直接拒绝（退出码 `3`）及 `--reset-breaker` 恢复，验证后清理临时目录与二进制。
- 全量回归与静态检查：`GOPROXY=https://goproxy.cn,direct go test ./internal/... && go vet ./cmd/... ./internal/...` — 全部通过，0 失败。

### Verification schedule

本票 5 项 Changes 组成 1 个连续实现组：按序完成 Changes 1–5 后，在组末集中执行 `GOPROXY=https://goproxy.cn,direct go test -v ./internal/verify`、`GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run TestVerify`、临时二进制端到端 `0/2/3` 退出码实测，以及全量 `GOPROXY=https://goproxy.cn,direct go test ./internal/... && go vet ./cmd/... ./internal/...`；全部结果记录在本票 Implementation note 与最终 Completion evidence 中。

---

## Implementation note

### Phase 0 — execution confirmation

- **Group executed:** the ticket's single continuous group (`### Verification schedule`), Changes 1–5. Published checks and expected results: `go test -v ./internal/verify` (all pass, 0 fail); `go test -v ./internal/command -run TestVerify` (all pass, incl. exit codes 0/1/2/3, `--json` on stdout, `tracker.DiscoverCatalog` zero `evidence-*`); temp-binary end-to-end 0/2/3 on a temp git dir; `go test ./internal/... && go vet ./cmd/... ./internal/...` (all pass).
- **Failure conditions that send the work back:** any constraint violation (CLI carrying long text, Issue Schema header change, `assets/` write, broken existing CLI signature), a schedule that no longer matches this fixed point, a named command that does not exist, or a need to modify a test outside the write set. Write set this round: `internal/verify/`, `internal/command/exit_error.go`, `internal/command/verify.go`, `internal/command/verify_test.go`, `internal/command/root.go`, `cmd/flowforge/main.go`.
- **Test permission:** this round creates `internal/verify/verify_test.go` and `internal/command/verify_test.go` (they are in the write set, Changes 5); no pre-existing test may be modified.
- **Exceptions:** none. Changes, Constraints and Execution scenarios are cited by reference, unchanged.

### Completed Changes

All five Changes (1–5) are implemented and checked off; each carries the evidence quadruple of the group run that covers it. Files delivered: `internal/verify/runner.go`, `internal/verify/ticket_writer.go`, `internal/verify/breaker.go`, `internal/verify/verify_test.go`, `internal/command/exit_error.go`, `internal/command/verify.go`, `internal/command/verify_test.go` (modified: `internal/command/root.go`, `cmd/flowforge/main.go`).

Write-set compliance: all modifications are inside the declared write set; `assets/`, journal files and frontier files were not touched.

### Verification runs (one continuous group, run once each at this fixed point)

1. `GOPROXY=https://goproxy.cn,direct go test -v ./internal/verify` → exit `0`; 21 top-level tests PASS, 0 FAIL (`ok flowforge/internal/verify 0.038s`). Covers Changes 1–3 and the engine half of Change 5.
2. `GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run TestVerify` → exit `0`; 10 top-level tests PASS, 0 FAIL (`ok flowforge/internal/command 0.112s`). Covers Changes 4–5, including exit codes `0/1/2/3`, `--json` on `stdout`, breaker refusal with diagnostics on `stderr`, and `tracker.DiscoverArtifactsWithConfig` reporting zero `evidence-*` diagnostics after a successful run.
3. Temp-binary end-to-end (`go build -o /tmp/ff-verify-e2e ./cmd/flowforge`, real temp git repo, both cleaned afterwards): success run exit `0` with Changes 1–2 checked, `## Constraints` intact and log written under `.flowforge/verify-logs/demo/`; three consecutive failures exit `2`, `2`, `3` (Change 1 stays `- [ ]`, ticket gains `## Blocked evidence` with `consecutive_failures: 3 (threshold 3)`); fourth call refused with exit `3` while the marker file proved the child command did not run (3 executions); `--reset-breaker` re-ran it (4 executions) with exit `2`; missing artifact exit `1`; `--json` result on `stdout` with exit `2`.
4. `GOPROXY=https://goproxy.cn,direct go test ./internal/... && go vet ./cmd/... ./internal/...` → exit `0` for both; all six test packages `ok` (command, config, subagent, tracker, update, verify), `version` has no test files, and `go vet` produced no output.

No `.flowforge/verify-logs/` or `.flowforge/verify-state.json` was left in the repository root: every test isolates through `t.TempDir()` + `withWorkingDir`, and the end-to-end run used a throwaway temp directory.

### Implementation decisions worth review attention

- **Log file collisions.** The documented `<ticket-stem>-<YYYYMMDD-HHMMSS>.log` name would overwrite itself when two runs finish inside the same second (exactly what the 3-failure scenario does), destroying the previous run's raw output. `RunCommand` therefore opens the log with `O_EXCL` and appends `-1`, `-2`, … on collision, keeping the documented prefix while every run stays addressable.
- **Fingerprint timing.** The breaker records its `tree_fingerprint` after `WriteEvidence`/`AppendBlockedEvidence` have finished, so `verify`'s own ticket writes do not count as "the developer changed something"; only an external edit refreshes a tripped breaker (design 1.5 recovery path).
- **Checkbox on non-zero exit.** When `--check` is passed and the command exits non-zero, an already-checked Change is explicitly returned to `- [ ]` together with the non-zero quadruple, so a checked item can never carry `exit != 0` (tracker `evidence-exit-nonzero`).
- **Command identity.** `cmd:` records the argv joined by single spaces, matching the tracker's `normalizeEvidenceCmd`/`strings.Fields` identity so the breaker key and the reviewer-facing command agree. The argv itself is executed without a shell; callers needing a pipeline pass `-- sh -c "..."` as the design requires.
- **`--artifact` is required.** It is a required flag (exit `1` when absent), matching the design's signature; the existence check runs before the ticket file is touched, so a missing artifact leaves the ticket byte-identical.
- **`.gitignore` managed entries** for `.flowforge/verify-logs/` and `.flowforge/verify-state.json` are outside this ticket's write set (`internal/command/assets_deploy.go`, `internal/command/init_test.go`) and are owned by ticket `03` (design 1.5 + section 3.2); nothing was changed there.

### Open item for the round owner

The dispatcher's completion definition asked for `Completion evidence` plus `**Status:** done`. This ticket declares `**Mode:** lightweight`, and both the flowforge-implement contract (3e) and the implementer role boundary reserve review, Completion evidence and status transition to the reviewing session / main session that owns the round. This session therefore stopped at a fully evidenced, checked-off implementation note and left `**Status:** open` for the reviewer to consume.

### Fix batch (Round 1) — Changes 6–10

Completed: 6, 7, 8, 9, 10（全部五项）。Files modified: `internal/verify/runner.go`、`internal/verify/breaker.go`、`internal/command/verify.go`、`internal/verify/verify_test.go`、`internal/command/verify_test.go`（后两者受 `**/*_test.go` 保护，在 test-author grant `role: plan` 写入后才用 edit 工具修改，未使用任何 shell 写路径）。

- Fix 6：`writeLog` 的 `WriteString` 失败分支改为 `_ = file.Close()`；`RunCommand` 文档注释补上同秒碰撞的 `-N` 日志后缀。
- Fix 7：`Breaker.Check` 只在两侧指纹均非空且不同时 freshen；任一侧为空（非 git 目录或 `git status`/`git diff` 瞬时失败）保持 `Refused`，只能 `--reset-breaker` 恢复。`Breaker.Path` 删除（无调用方）。新测试覆盖 `""/"abc"` 与 `"abc"/""` 两个方向，并附反例：存空指纹、当前指纹已知时第 4 次仍被拒、执行标记不变。
- Fix 8：`--check` flag 帮助与 `Long` 文本明确「被覆盖的 Change 每次运行都从本次结果重算，任一不满足 `exit == 0 && --check && artifact 存在`（含 exit 0 但未传 `--check`）都重置为 `- [ ]`」。
- Fix 9：新增 `validateArtifactPath`，在子命令执行前、任何票面写入前拒绝绝对路径与 `filepath.Clean` 后以 `..` 逃逸的 `--artifact`，退出码 `1`，错误 `verify: --artifact must be a repository-relative path inside the project, got %q`。
- Fix 10：两个 git 测试辅助统一前置 `-c commit.gpgsign=false`。

Commands run (all exit `0`; full detail in the Fix batch record under `## Review rounds`): `golangci-lint run ./internal/verify/...`（0 issues）；`go test -v ./internal/verify`（22 top-level PASS / 0 FAIL）；`go test -v ./internal/command -run TestVerify`（12 top-level PASS / 0 FAIL）；`go test ./internal/verify ./internal/command -run "TestVerify|TestTreeFingerprint"`；`go test ./internal/... && go vet ./cmd/... ./internal/...`；临时二进制端到端（自建 `/tmp/ff-verify-e2e` 与临时 git 目录，用后均已删除）。

Write-set compliance: All modifications within write set（`internal/verify/`、`internal/command/verify.go`、`internal/command/verify_test.go`）；`ticket_writer.go`、`exit_error.go`、`root.go`、`cmd/flowforge/main.go`、`assets/` 均未改动。

## Completion evidence

- **Delivered behavior**: `flowforge verify <ticket> --changes <spec> --artifact <rel-path> [--check] [--reset-breaker] [--max-failures N] [--json] -- <cmd...>` executes the command at the project root, persists raw output under `.flowforge/verify-logs/<feature>/<stem>-<ts>[-N].log`, writes a single-line-safe `cmd/exit/output/artifact` quadruple under each covered Change (strictly inside `## Changes`), ticks `- [x]` only when `exit == 0 && --check && artifact exists`, and enforces a host-agnostic 3-consecutive-failure circuit breaker (`.flowforge/verify-state.json`, exit code `3`, auto `## Blocked evidence`, recovery via `--reset-breaker` or a changed non-empty tree fingerprint). Exit codes `0/1/2/3` preserved through `command.ExitCode` in `cmd/flowforge/main.go`.
- **Implementation reference**: implementation commit `a3a3380` (baseline `f4a42d0`) + Fix batch 1 (uncommitted in the closing commit); changed artifacts `internal/verify/{runner,ticket_writer,breaker}.go`, `internal/verify/verify_test.go`, `internal/command/{exit_error,verify}.go`, `internal/command/verify_test.go`, `internal/command/root.go`, `cmd/flowforge/main.go`, this ticket.
- **Commands run (single continuous group at a3a3380)**: `go test -v ./internal/verify` → 21 PASS / 0 FAIL; `go test -v ./internal/command -run TestVerify` → 10 PASS / 0 FAIL; temp-binary e2e → success `0`, failures `2`,`2`, trip `3` + `## Blocked evidence`, 4th call refused `3` (child not executed), `--reset-breaker` recovers, missing artifact `1`, `--json` on stdout; `go test ./internal/... && go vet ./cmd/... ./internal/...` → all `ok`, vet silent.
- **Commands run (Fix batch 1, re-verified by main session)**: `golangci-lint run ./internal/verify/...` → 0 issues (errcheck regression cleared); `go test ./internal/verify` → 22 PASS; `go test -v ./internal/command -run TestVerify` → 12 PASS; e2e re-run incl. SPEC-1 counterexample (empty stored fingerprint + known current → still refused, marker unchanged); `go test ./internal/... && go vet` → all `ok`; `flowforge check --strict --full` → healthy.
- **Review axes**: Round 1 (dual-axis on a3a3380) — Standards 3 Low (STD-1/2/3), Spec 3 Medium + 1 Low (SPEC-1/2/3/4); implementer decisions (a)(b)(c) accepted. Round 2 (post-fix re-review) — STD-1/2/3 and SPEC-1/2/3 **closed** with file:line evidence, SPEC-4 disposition kept (design-mandated 1 MiB head cap), **no new findings**, verdict pass.
- **Deviations**: test-authority grant for `verify_test.go` files issued by the main session (role `plan`) — in Round 1 implementation the grant was requested before writing; in the Fix batch the grant was requested before writing and no shell write path touched a `*_test.go`.
- **Generated artifacts**: not applicable — this ticket does not touch `assets/`; `.gitignore` managed entries for `verify-logs/` / `verify-state.json` are owned by ticket 03.

Known pre-existing noise, unchanged by this batch: `golangci-lint run ./internal/command/...` 报 27 条既有告警（全部在写集外文件，`verify.go` 无告警）；`go build ./...` 因 `ff-wiki/proposals/closed/2026/documentation-contract-refinement/parser-prototype/` 下的 throwaway 原型失败，故回归命令为 `go test ./internal/... && go vet ./cmd/... ./internal/...`。

## Execution detail

### Verified contracts

- `internal/tracker/catalog_evidence.go:27-33,86-120` 规定证据四元组由 `evidenceKeyRe = ^\s*-\s+(cmd|exit|output|artifact):\s*(.*)$` 按单行匹配，`cleanEvidenceValue` 剥离首尾空白/反引号/双引号；`discoverEvidenceDiagnostics` 要求四键均非空、勾选的 Change `exit == "0"` 且 `filepath.Join(artifactBase, artifact)` 存在。
- `internal/tracker/catalog_evidence.go:155-157` 定义命令规范化为 `strings.Join(strings.Fields(cmd), " ")`，熔断键必须复用一致的规范化口径。
- `internal/command/root.go:18-47` 已显式绑定 `cmd.SetOut(os.Stdout)` / `cmd.SetErr(os.Stderr)`，所有主输出走 `cmd.OutOrStdout()`、错误/警告走 `cmd.ErrOrStderr()`。
- `cmd/flowforge/main.go:11-16` 当前对任意非 nil 错误一律 `os.Exit(1)`，需通过 `command.ExitCode(err)` 保留退出码 `2`（命令失败）与 `3`（熔断），同时保持其他错误继续退出 `1`。
- `internal/tracker/catalog.go:54` 识别票尾 `## Blocked evidence` 章节并产出 `blocked-evidence-present` 诊断（供 `flowforge-refine-ticket` 消费）。
- 验证调度：1 个连续组（Changes 1–5），组末集中跑单测、临时二进制端到端与全量 `go test ./internal/... && go vet ./cmd/... ./internal/...`。

### Execution scenarios

- **Success — 连续组成功取证与勾选**：对含 3 条未勾选 Changes 的票运行 `flowforge verify <ticket> --changes 1-3 --artifact <existing> --check -- go version`，退出码 `0`，Changes 1–3 全部变为 `- [x]` 且带有单行四元组，`.flowforge/verify-logs/` 存在对应日志文件，`tracker.DiscoverCatalog` 产出 0 条 `evidence-*` 诊断，且 `## Constraints` 完整未变。
- **Failure / Counterexample — 非零退出拒绝勾选与 3 次连续失败熔断**：运行必败命令（如 `sh -c "echo boom >&2; exit 7"`）传 `--check`：第 1、2 次退出码 `2`、四元组记 `exit: 7` 且 Change 保持 `- [ ]`；第 3 次退出码 `3` 且票尾自动追加 `## Blocked evidence`；第 4 次在未改源码且未传 `--reset-breaker` 时拒绝运行子命令（可通过向标记文件追加行验证命令确未执行）直接返回退出码 `3`；修改仓库文件或传 `--reset-breaker` 后恢复执行。
- **Failure / Counterexample — 缺失 Change 编号或缺失 `--artifact`**：请求 `--changes 99` 或 `--artifact nonexistent.go --check` 时返回退出码 `1`，且目标票据文件字节级未改动。
- **Success — 嘈杂多行输出安全单行化**：命令输出包含多行文本、反引号与 >20KB 内容时，写入票面的 `output:` 仍严格为单行（不含 `\n`），`tracker.DiscoverCatalog` 无 `evidence-incomplete` 告警，完整内容可在 `.flowforge/verify-logs/` 日志读出。

### Expected tests

- `GOPROXY=https://goproxy.cn,direct go test -v ./internal/verify` — 覆盖 Done item 1（`ParseChangeSpec`、`FormatSummary`、`WriteEvidence`、`AppendBlockedEvidence`、`Breaker` 全部路径）。
- `GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run TestVerify` — 覆盖 Done item 2（Cobra 命令参数、`--json` 输出流、`ExitCode` 与 `DiscoverCatalog` 联合校验）。
- 临时二进制端到端实测（覆盖 Done item 3）：`go build -o /tmp/ff-verify-e2e ./cmd/flowforge` 后在临时目录验证 `exit 0`、`exit 2`、`exit 3`（含第 4 次拒绝执行与 `--reset-breaker`）并清理临时目录与 `/tmp/ff-verify-e2e`。
- `GOPROXY=https://goproxy.cn,direct go test ./internal/... && go vet ./cmd/... ./internal/...` — 覆盖 Done item 4 全量回归。

### Generated artifacts

Not applicable — 本票不修改 `assets/`，不触发 `internal/command/assets/` 同步。

### Conventions

- must 主输出（含 `--json`）写往 `cmd.OutOrStdout()` / `stdout`，告警与错误写往 `cmd.ErrOrStderr()` / `stderr` — [root.go](../../../../../../internal/command/root.go)
- 所有测试使用 `t.TempDir()` 与 `withWorkingDir` 隔离，不得在仓库根留下 `.flowforge/verify-logs/` 或 `.flowforge/verify-state.json` 临时文件。

---
## Review rounds
### Round 1
- Fixed point: a3a3380（工作树 HEAD；相对 f4a42d0 的差异仅限票面 Write set 的 9 个文件）
- Fix verification: Fix 6 — `golangci-lint run ./internal/verify/...` 无新增 errcheck 且 `GOPROXY=https://goproxy.cn,direct go test ./internal/verify` 通过；Fix 7 — `GOPROXY=https://goproxy.cn,direct go test -v ./internal/verify`（新测试通过，既有 Breaker 测试不变）；Fix 8/9 — `GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run TestVerify`（新增 2 测试通过，既有 10 测试不变）；Fix 10 — `go test ./internal/verify ./internal/command -run "TestVerify|TestTreeFingerprint"`。复用：Fix 仅触及上述文件时，本轮 `go vet ./cmd/... ./internal/...` 与 `flowforge check --strict` 结果仍有效。扩大条件：Fix 触及 `ticket_writer.go` 写回逻辑、`breaker.go` 状态文件格式、`exit_error.go` 或 `main.go` 时，重跑全部 Done and verify 项与临时二进制端到端。暴露部分修复的反例：Fix 7 — 存指纹为空、当前非空时第 4 次调用仍须退出 3 且标记文件计数不变；Fix 9 — `--artifact /abs/x.go --check` 须退出 1、票面字节不变、子命令未运行。
- Standards: STD-1 [Low] runner.go:149 errcheck `file.Close` 未检查；STD-2 [Low·判断] breaker.go:83 `Breaker.Path` 无调用方；STD-3 [Low] 两处 git 测试辅助未禁用全局 `commit.gpgsign`
- Spec: SPEC-1 [Medium] breaker.go:128（+:169/:173）空指纹↔非空指纹被误判为源码变更；SPEC-2 [Medium] ticket_writer.go:309-321 无 `--check` 的 exit 0 运行也把已勾选重置为 `[ ]`，超出决策 (c) 且未文档化；SPEC-3 [Medium] ticket_writer.go:165-168 接受绝对 `--artifact`，而 tracker 以仓库根 Join 解析（catalog_evidence.go:124-126）→ 勾选后 `flowforge check` 报 `evidence-artifact-missing`；SPEC-4 [Low·观察] 1MB 头部截断使真实尾部缺席日志与摘要（设计规定上限，`exit:` 仍真实，不修）
- 决策裁定: (a) 接受；(b) 接受且为必要条件（写票面前采集将令熔断永不拒绝；`internal/command/verify_test.go:274` 在 git 仓库中证明第 4 次被拒、源码编辑后放行）；(c) 非零情形接受，无 `--check` 情形归入 SPEC-2
- Fix changes: 6, 7, 8, 9, 10
- Design returns: none
- Repair: none
- Counts: 1 次审查调用（只读双轴 leaf）/ 1 个 Fix 批次已派发（Fix 6–10）/ 0 次复发

#### Fix batch 1 (Changes 6–10) — verification record

- Fixed point: 同一工作树（over `a3a3380`），只改 `internal/verify/` 与 `internal/command/verify.go`、`internal/command/verify_test.go`；未 commit。
- Fix 6 — `golangci-lint run ./internal/verify/...` → exit `0`, `0 issues.`（errcheck 无告警）；`runner.go:149` 改为 `_ = file.Close()`，`RunCommand` 注释注明同秒碰撞文件名追加 `-N`。
- Fix 7 — `Check` 仅当 `stored != "" && current != "" && stored != current` 才 freshen，任一侧空串保持 `Refused`；删除无调用方的 `Breaker.Path`。`GOPROXY=https://goproxy.cn,direct go test -v ./internal/verify` → exit `0`，22 top-level PASS / 0 FAIL（含新 `TestBreakerCheckDoesNotFreshenOnUnknownFingerprint`，既有 Breaker 测试不变）。
- Fix 8/9 — `GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run TestVerify` → exit `0`，12 top-level PASS / 0 FAIL（既有 10 不变 + 新 `TestVerifyWithoutCheckResetsCheckedChange`、`TestVerifyRejectsAbsoluteArtifactPath`）。
- Fix 10 — `GOPROXY=https://goproxy.cn,direct go test ./internal/verify ./internal/command -run "TestVerify|TestTreeFingerprint"` → exit `0`，两包 `ok`。
- 暴露部分修复的反例（复跑）：Fix 7 — 存指纹为空、当前非空时第 4 次调用仍退出 `3` 且标记文件计数不变（临时二进制端到端：连续失败 `2`/`2`/`3`、第 4 次 `3`、marker 停在 3 次执行；随后 `git init` 使指纹变为已知，仍 `3` 且 marker 不变；`--reset-breaker` 后重跑 `2`、marker 4 次）；Fix 9 — `--artifact <abs> --check` 退出 `1`、票面 sha256 不变、子命令未运行（marker 不存在），逃逸路径 `../../outside.go` 同。
- 扩大条件判定：本轮未触及 `ticket_writer.go` 写回逻辑、`breaker.go` 状态文件格式（仅判定分支）、`exit_error.go`、`main.go`，故不触发重跑全部 Done and verify 项；按 Fix verification 的复用条款沿用 Round 1 的 `go vet ./cmd/... ./internal/...` 与 `flowforge check --strict`，并在本轮重新确认：`go test ./internal/...`（6 包 ok，`internal/version` 无 test files）`&& go vet ./cmd/... ./internal/...` → exit `0`，无输出。
### Round 2
- Fixed point: a3a3380 + 工作树未提交 Fix diff（Fix 批次 1，Changes 6–10）；范围 `internal/verify/runner.go`、`internal/verify/breaker.go`、`internal/verify/verify_test.go`、`internal/command/verify.go`、`internal/command/verify_test.go` + 票面
- Fix verification: 按 Round 1 发布项执行并由实现方记录——Fix 6 `golangci-lint run ./internal/verify/...`（0 issues）；Fix 7 `go test -v ./internal/verify`（22 top-level PASS，含 `TestBreakerCheckDoesNotFreshenOnUnknownFingerprint`）；Fix 8/9 `go test -v ./internal/command -run TestVerify`（12 top-level PASS，含 2 个新测试）；Fix 10 `go test ./internal/verify ./internal/command -run "TestVerify|TestTreeFingerprint"`（两包 ok）；本轮重确认 `go test ./internal/... && go vet ./cmd/... ./internal/...` 与 `flowforge check --strict --full` 通过。扩大条件未触发（未触及 `ticket_writer.go` 写回逻辑、状态文件格式、`exit_error.go`、`main.go`）。复审 leaf 逐行核对：`breaker.go:131` 严格判定、`verify.go:144` 校验先于 :148/:166/:171/:188/:201、`:270-284` `Clean` 后 `..`/`../` 前缀判定正确。
- Standards: none（Round 1 STD-1/2/3 全部 closed：`runner.go:152`、`Breaker.Path` 已删、`verify_test.go:693` + `command/verify_test.go:492`）
- Spec: none（Round 1 SPEC-1/2/3 全部 closed：`breaker.go:131`、`verify.go:72-76`/:104、`verify.go:144`+:270-284；SPEC-4 维持不修）。观察：`validateArtifactPath` 为词法校验不解析符号链接，与 tracker `catalog_evidence.go:115-116` 口径一致，无错位，不要求修复。
- 决策裁定: none
- Fix changes: none
- Design returns: none
- Repair: none
- Counts: 2 次审查调用（Round 1 双轴 leaf + Round 2 复审 leaf）/ 1 个 Fix 批次已派发（Fix 6–10）/ 0 次复发
