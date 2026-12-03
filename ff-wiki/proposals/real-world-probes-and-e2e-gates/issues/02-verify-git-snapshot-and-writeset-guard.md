---
flowforge:
  schema: 1
  role: ticket
  consumes:
    design:
      verify-writeset-guard-design: 1
---

# 02: `flowforge verify` 真实 Git 快照与 `Write set` 越界拦截

**Blocked by:** None
**Status:** open
**Mode:** lightweight

## Delivery

为 `flowforge verify` 补齐确定性 Git 工作区探测与票面 `Write set:` 越界校验：在日志头、JSON 输出与票面四元组摘要中记录真实 Git 短提交 `HEAD`（`[head=<sha>]`）；在 Git 仓库中检测到 `Write set:` 之外的脏文件（含未跟踪文件）时，默认禁止 `--check` 勾选并以独立退出码 `4` 拦截（附 `--allow-outside-writeset` 显式逃生参数）。

## Design context

本票实现 [`flowforge verify` 提交边界与 `Write set` 越界校验](../design.md#verify-writeset-guard-design)（design rev 1）：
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

- [ ] 1. 新建 `internal/verify/git_guard.go`：实现 `WorkspaceStatus`、`ParseWriteSet`（支持 `## Constraints` 下多行/单行 `Write set:`、反引号、`,`/`、`/`;`/`；`、花括号展开及尾部注释截断）与 `InspectWorkspace`（`git rev-parse --short HEAD` + `git status --porcelain -z -uall` + `.flowforge/` 与本提案目录自动豁免 + 精确路径/目录前缀/glob 匹配）。
- [ ] 2. 更新 `internal/verify/runner.go`：在 `Options` 新增可选 `GitHead string`，在 `writeLog` 非空时写入 `git_head: <sha>`；新增 `FormatSummaryWithHead(raw, logRelPath, headSHA string, maxLen int) string`（在 `headSHA != ""` 时产出 `<line> [head=<sha>] (log: <path>)`，保持 `FormatSummary` 原签名与行为不变）。
- [ ] 3. 更新 `internal/command/exit_error.go` 与 `internal/command/verify.go`：新增 `exitCodeWriteSetViolation = 4`；在 `verify` 命令新增 `--allow-outside-writeset` 标志并在 `verifyOutput` 新增 `git_head`/`git_dirty`/`out_of_write_set`；命令运行前读取 `HeadSHA` 传给 `RunCommand`，运行后调用 `InspectWorkspace` 判定写集越界，越界且未放行时强制 `effectiveCheck = false` 阻止勾选 `- [x]`、向 stderr 打印越界清单与逃生提示，并按 `3 > 2 > 4 > 0` 返回退出码。
- [ ] 4. 在 `internal/verify/verify_test.go` 与 `internal/command/verify_test.go` 补充单元测试与真实临时 Git 仓库端到端验收测试，覆盖全部 `Write set:` 写法、重命名/未跟踪越界拦截、提案目录豁免、`--allow-outside-writeset`、`[head=<sha>]` 摘要与既有熔断/非 Git 测试兼容性。

## Constraints

- must 严守 stdout/stderr 分离：`verify --json` 与常规输出走 stdout，越界拦截详情与提示走 stderr — [AGENTS.md](../../../../AGENTS.md)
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

- must 复用 `internal/verify` 与 `internal/command` 现有接缝（`isGitWorkTree`、`gitOutput`、`ExitError`、`gitInit`），不引入新的顶层子命令 — [standards.md](../../../agents/standards.md)
- `git status --porcelain -z -uall` 解析必须显式处理 `R`/`C` 双 NUL 路径，避免偏移错位。
