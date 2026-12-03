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
**Status:** open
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

- [ ] 1. 修正 `internal/verify/git_guard.go:probeGitWorkTree`：当第一次 `isGitWorkTree` 返回 false 时，第二次身份探测若确认是 Git 工作区则返回 `true, nil`，不得返回 `false, nil`；第二次异常应返回 error，只有确认非 Git 时才返回 `false, nil`。
- [ ] 2. 修正 `internal/verify/git_guard.go:outsideAnyRepository`：`git` 程序找不到时不是“已确认非 Git”，返回错误以阻止 `--check` 放行；保留真实非 Git 目录的既有跳过语义。
- [ ] 3. 由独立 Plan/Refine 测试作者在 `internal/verify/verify_test.go` 与 `internal/command/verify_test.go` 补充精确的前述两条反例和正常非 Git 回归，实施者不得修改预置测试。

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
