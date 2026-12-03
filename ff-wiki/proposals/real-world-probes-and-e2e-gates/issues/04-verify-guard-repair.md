---
flowforge:
  schema: 1
  role: ticket
  id: 04
  revision: 2
  consumes:
    design:
      verify-writeset-guard-design: 2
---

# 04: `flowforge verify` 写集拦截失败关闭与路径隔离修复

**Repair of:** 02
**Blocked by:** None
**Status:** open

## Delivery

修复票 02 双轴审查证实的写集拦截缺陷：Git 状态采集失败必须阻止 Change 勾选；Unix 原始路径中的反斜杠不得与目录斜杠混同；普通文本模式的越界路径详情仅出现在 stderr，JSON stdout 仍可报告结构化清单。修复后用真实临时 Git 仓库验收，并让票 02 与依赖它的票 03 恢复执行。

## Design context

消费 [写集越界校验设计 revision 2](../design.md#verify-writeset-guard-design)。`internal/verify.InspectWorkspace(projectRoot, ticketPath)` 返回 `(WorkspaceStatus, error)`：仅完整探测可供验收；已识别 Git 仓库的状态/票面/HEAD 读取失败返回 error，非 Git 正常跳过，未提交仓库允许空 HEAD。`internal/command.runVerify` 前置失败不运行命令或写本次证据，后置失败保留命令日志但重置/保持所选 Change 未勾选并写明无法核验；均以现有 IO/用法码 `1` 和 stderr 原因结束，不把未知脏树伪装为已确认越界 `4`。既有成功探测优先级 `3 > 2 > 4 > 0` 不变；override 只放行已确认越界。Unix 原始反斜杠保留为文件名字符，文本越界路径只在 stderr，JSON stdout 保留结构化数组。修复只触及本票写集，不改变公开 CLI 参数/签名。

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
  git reset --mixed HEAD >/dev/null
  printf 'outside\n' > README.md
  if "$stage/flowforge" verify ff-wiki/proposals/demo/issues/01.md --changes 1 --artifact internal/foo/foo.go --check -- sh -c 'echo ok' > "$stage/text.out" 2> "$stage/text.err"; then exit 1; else test "$?" -eq 4; fi
  ! rg -F README.md "$stage/text.out"
  rg -F README.md "$stage/text.err"
  if "$stage/flowforge" verify ff-wiki/proposals/demo/issues/01.md --changes 1 --artifact internal/foo/foo.go --check --json -- sh -c 'echo ok' > "$stage/json.out" 2> "$stage/json.err"; then exit 1; else test "$?" -eq 4; fi
  rg -F '"out_of_write_set":["README.md"]' "$stage/json.out"
  rg -F -- '- [ ] 1. Verify.' ff-wiki/proposals/demo/issues/01.md
  SH
  ```

  Expected: 脚本 exit 0；损坏索引仅 stderr 报探测错误且命令未运行，文本越界返回 `4` 且 `README.md` 只出现在 stderr，JSON stdout 保留数组，Change 始终未勾选。`rg` 输出为实际匹配行。此处真实 Git/CLI 是本票局部验收，改动探测/输出路径或 Git 平台行为后须重新运行，不能只复用票 02 的历史结果。


---

## Blocked evidence

- 票 02 Round 1 证实 `InspectWorkspace` 将 `git status` 失败当空脏文件状态（`internal/verify/git_guard.go:231`）；设计责任方已在 [revision 2](../design.md#verify-writeset-guard-design) 决定 `(WorkspaceStatus, error)`、失败关闭及退出码 `1`。本票后续仍需 Plan/Refine 完成 Execution detail（`execution-contract-incomplete`），才可实施。
