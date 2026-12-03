---
flowforge:
  schema: 1
  role: ticket
  id: 04
  revision: 1
  consumes:
    design:
      verify-writeset-guard-design: 1
---

# 04: `flowforge verify` 写集拦截失败关闭与路径隔离修复

**Repair of:** 02
**Blocked by:** None
**Status:** open

## Delivery

修复票 02 双轴审查证实的写集拦截缺陷：Git 状态采集失败必须阻止 Change 勾选；Unix 原始路径中的反斜杠不得与目录斜杠混同；普通文本模式的越界路径详情仅出现在 stderr，JSON stdout 仍可报告结构化清单。修复后用真实临时 Git 仓库验收，并让票 02 与依赖它的票 03 恢复执行。

## Design context

消费票 02 原设计 [写集越界校验](../design.md#verify-writeset-guard-design) 的修复边界。设计责任方须先明确 `InspectWorkspace` 采集失败如何传给调用方、哪些错误应阻断验收和对应退出码；这个接口/错误通道目前尚未决定，不能由实现者猜测。设计修订后在此记录新 revision。

## Touch points

- `internal/verify/git_guard.go` — Git 状态失败传播与原始路径匹配
- `internal/command/verify.go` — 失败关闭和普通文本 stdout/stderr 分离
- `internal/verify/verify_test.go` — 真实 Git 索引错误与反斜杠路径契约测试
- `internal/command/verify_test.go` — 真实 CLI 失败关闭及 JSON/文本双通道契约测试

## Changes

- [ ] 1. 依据修订设计，在 `internal/verify/git_guard.go` 与 `internal/command/verify.go` 实现 Git 状态读取失败时禁止 `--check` 勾选及清晰错误返回（禁止空脏文件列表当成功）。
- [ ] 2. 在 `internal/verify/git_guard.go` 匹配 Git 原始 `-z` 路径时保持 Unix 反斜杠为普通文件名字符，避免 `internal\\foo.go` 命中 `internal/foo.go` 写集。
- [ ] 3. 在 `internal/command/verify.go:emitVerifyOutput` 将普通文本越界路径清单留在 stderr，保留 JSON 模式的 `out_of_write_set` stdout 字段。
- [ ] 4. 在上述两份预置测试文件中由 Plan/Refine 测试作者增加临时 Git 仓库端到端反例，执行修订设计发布的验证计划与完成证据。

## Constraints

- must 不放宽票 02 已完成的 `Write set` 限制、退出码 `3 > 2 > 4 > 0` 或 `--allow-outside-writeset` 的显式人工越界放行语义；真实 Git 探测失败不能被当作人工放行。
- must 保持 `verify --json` 结构化 stdout 和默认文本 stderr 越界详情分离。
- must 真实 Git 临时仓库使用 `-c commit.gpgsign=false`，所有夹具使用 `t.TempDir()`。
- Write set: `internal/verify/git_guard.go`, `internal/verify/verify_test.go`, `internal/command/verify.go`, `internal/command/verify_test.go`

## Done and verify

- 真实临时 Git 仓库索引错误、原始反斜杠文件名与默认文本/JSON 输出契约测试通过：`go test -count=1 ./internal/verify ./internal/command` — exit 0。
- 静态检查：`go vet ./cmd/... ./internal/...` — exit 0。
- 真实二进制验证索引错误与默认文本越界时不勾选 Change，且 stderr/stdout 分离；精确命令、退出码及复用范围待设计责任方发布。

---

## Blocked evidence

- 票 02 Round 1 发现 `InspectWorkspace` 将 `git status` 失败当空脏文件状态（`internal/verify/git_guard.go:231`），当前设计仅定义 `WorkspaceStatus` 单返回值，错误传播与退出码需要设计责任方决策；在修订设计与验证计划发布前本票不可实施。
