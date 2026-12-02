---
flowforge:
  schema: 1
  role: ticket
  consumes:
    requirements:
      cli-foundation-hardening-requirements: 1
    design:
      cli-gates-and-io: 1
      config-and-release: 1
---

# 01: CLI 规范门禁、输出流、配置保真与发版钩子修复

**Blocked by:** None
**Status:** closed
**Mode:** lightweight

## Delivery

修复纯 Go CLI/配置/构建链路中的 5 项高危缺陷：规范门禁同时兼容 `standards: none found` 与 `standards: none found per guide`；CLI 主输出写往 `stdout`、诊断写往 `stderr`；`Config.Save()` 保留 `agents.disable_raw_script_model_guard`；`config list` 补齐 `journal.migrated`；`upgrade` 不再静默吞掉受管资产同步错误；`.goreleaser.yml` 复制资产前先清理目标目录。

## Design context

本票仅改动 Go 源码、单元测试与 `.goreleaser.yml`，不修改 `assets/` 目录，与票 02 的写集完全无交集，可独立并行交付与验证。

See the design authority at [cli-gates-and-io](../design.md#cli-gates-and-io) and [config-and-release](../design.md#config-and-release), and requirements at [requirements.md](../requirements.md#cli-foundation-hardening-requirements).

## Touch points

- `internal/tracker/catalog_standards.go` — `standardsNoneRe`、`discoverStandardsDiagnostics`、`discoverDesignClausesDiagnostics`
- `internal/tracker/catalog_standards_test.go` — `TestStandardsMarkerGateMatrix`、`TestStandardsDesignClausesDiagnostic`
- `internal/command/root.go` — `NewRootCmd`
- `internal/command/frontier.go` — `newFrontierCmd` 文本输出分支（第 125–171 行 `fmt.Println`/`fmt.Printf`）
- `internal/command/frontier_test.go` / `internal/command/check_output_test.go` — stdout/stderr 分离验证测试
- `internal/config/config.go` — `AgentsConfig` 结构体
- `internal/config/service.go` — `ConfigService.List`
- `internal/config/config_test.go` — 配置往返保存与 `List` 测试
- `internal/command/upgrade.go` — `syncProjectAssets`（第 116–118 行 `deployManagedAssets` 错误处理）
- `internal/command/init_test.go` 或新增 `internal/command/upgrade_test.go` — `syncProjectAssets` 报错输出测试
- `.goreleaser.yml` — `before.hooks`

## Changes

- [x] 1. 在 `internal/tracker/catalog_standards.go` 中将 `standardsNoneRe` 更新为同时匹配 `standards: none found` 与 `standards: none found per guide`（大小写不敏感、单词边界），并更新两条诊断消息文本推荐 `standards: none found`；在 `internal/tracker/catalog_standards_test.go` 补充 `standards: none found`（票据与设计两侧）的正反用例。
  - cmd: `GOPROXY=https://goproxy.cn,direct go test -v ./internal/tracker -run TestStandards`
  - exit: 0
  - output: `--- PASS: TestStandardsMarkerGateMatrix/none-found-short (0.00s)` / `--- PASS: TestStandardsDesignClausesDiagnostic/none-found-declared-short (0.00s)` / `ok  \tflowforge/internal/tracker\t0.015s`
  - artifact: `internal/tracker/catalog_standards.go`
- [x] 2. 在 `internal/command/root.go` 的 `NewRootCmd()` 中显式绑定 `cmd.SetOut(os.Stdout)` 与 `cmd.SetErr(os.Stderr)`；将 `internal/command/frontier.go` 文本输出分支的 `fmt.Println`/`fmt.Printf` 统一改为写入 `cmd.OutOrStdout()`；补充真实子进程/命令测试验证 `check --json` 与 `frontier --quiet` 主输出在 `stdout`、诊断在 `stderr`。
  - cmd: `GOPROXY=https://goproxy.cn,direct go test -v ./internal/command`
  - exit: 0
  - output: `--- PASS: TestRootCheckJSONSeparatesStdoutAndStderr (0.00s)` / `--- PASS: TestRootFrontierQuietSeparatesStdoutAndStderr (0.00s)` / `ok  \tflowforge/internal/command\t2.849s`
  - artifact: `internal/command/root.go`
- [x] 3. 在 `internal/config/config.go` 的 `AgentsConfig` 新增 `DisableRawScriptModelGuard bool`（标签 `yaml:"disable_raw_script_model_guard,omitempty" mapstructure:"disable_raw_script_model_guard"`）；在 `internal/config/service.go` 的 `ConfigService.List()` 补充 `journal.migrated` 键值；在 `internal/config/config_test.go` 新增往返保存保留 `disable_raw_script_model_guard` 与 `List()` 含 `journal.migrated` 的测试。
  - cmd: `GOPROXY=https://goproxy.cn,direct go test -v ./internal/config`
  - exit: 0
  - output: `--- PASS: TestAgentsDisableRawScriptModelGuardRoundTrip (0.00s)` / `--- PASS: TestConfigServiceListIncludesJournalMigrated (0.00s)` / `ok  \tflowforge/internal/config\t0.031s`
  - artifact: `internal/config/config.go`
- [x] 4. 在 `internal/command/upgrade.go` 的 `syncProjectAssets` 中，当 `deployManagedAssets` 返回非 nil 错误时向 `cmd.ErrOrStderr()` 输出明确 `Warning:` 信息后再返回，并补充对应单元测试验证 `stderr` 非空告警。
  - cmd: `GOPROXY=https://goproxy.cn,direct go test -v ./internal/command`
  - exit: 0
  - output: `--- PASS: TestSyncProjectAssetsWarnsWhenDeployFails (0.01s)` / `ok  \tflowforge/internal/command\t2.849s`
  - artifact: `internal/command/upgrade.go`
- [x] 5. 在 `.goreleaser.yml` 的 `before.hooks` 中，于 `cp -R assets internal/command/assets` 之前添加 `rm -rf internal/command/assets`。
  - cmd: `python3 -c "lines=open('.goreleaser.yml').read().splitlines(); ..."`（定位两行的行号并比较先后）+ `GOPROXY=https://goproxy.cn,direct go test ./internal/...`
  - exit: 0
  - output: `rm_lineno [6] cp_lineno [7]` / `ORDER_OK` / `go test ./internal/...`：`EXIT=0`、`FAIL_LINES=0`、`OK_PKGS=5`
  - artifact: `.goreleaser.yml`
- [x] 6. Fix: 在 `internal/command/check_output_test.go` 的 `captureRootStreams` 中处理 4 处未检查的 `Close()` 返回值（`stdoutRead.Close()` / `stdoutWrite.Close()` 两处管道清理分支），改为显式接收返回值（如 `_ = stdoutRead.Close()` 或并入 `t.Fatalf`），消除 `golangci-lint errcheck` 新增命中；不得改变测试断言与流捕获逻辑。
  - cmd: `GOPROXY=https://goproxy.cn,direct go test ./internal/command` + `golangci-lint run ./internal/command/... 2>&1 | grep "check_output_test.go" | grep -c errcheck` + `GOPROXY=https://goproxy.cn,direct go test ./internal/...`
  - exit: 0
  - output: `ok  \tflowforge/internal/command\t2.960s` / `ERRCHECK_HITS_IN_FILE=0`（修复前 4 处：143/144/177/178；管道 exit 1 系 `grep -c` 零命中语义） / `EXIT_3=0`、`OK_PKGS=5`、`FAIL_LINES=0`
  - artifact: `internal/command/check_output_test.go`

## Constraints

- must not 在 `assets/` 中写入本仓库专用的双机拓扑、本机路径或 Repo ID — [AGENTS.md](../../../../../../AGENTS.md#boundaries)
- must 修改 `assets/` 后同步 `internal/command/assets/`（`make sync-assets`）并保证 `go test ./internal/...` 全绿 — [AGENTS.md](../../../../../../AGENTS.md#commands)
- must not 修改 Issue Schema 头规范或变更现有 CLI 参数签名 — [AGENTS.md](../../../../../../AGENTS.md#boundaries)
- 保持 `internal/command/output_budget_test.go`（直接调 `newFrontierCmd()`/`newCheckCmd()` 且不调 `NewRootCmd()`）全部通过，不破坏 16KB 输出预算断言。
- 本票测试文件修改仅限于覆盖本票新增/修复行为（如需通过 PI `flowforge_test_authority` 授权，由主会话按本票写集授权）。
- Write set: `internal/tracker/catalog_standards.go`, `internal/tracker/catalog_standards_test.go`, `internal/command/root.go`, `internal/command/frontier.go`, `internal/command/frontier_test.go`, `internal/command/check_output_test.go`, `internal/command/upgrade.go`, `internal/command/upgrade_test.go`, `internal/config/config.go`, `internal/config/service.go`, `internal/config/config_test.go`, `.goreleaser.yml`, `internal/command/init_docs_test.go`

## Done and verify

- 规范门禁双写法兼容通过：`GOPROXY=https://goproxy.cn,direct go test -v ./internal/tracker -run TestStandards` — 全部通过，含 `none found` 与 `none found per guide` 用例且无标记写集票仍报 blocker。
- 配置往返保真与 `List` 对称通过：`GOPROXY=https://goproxy.cn,direct go test -v ./internal/config` — 全部通过，包含 `disable_raw_script_model_guard` 往返与 `journal.migrated` 列表断言。
- CLI 输出流分离、预算与升级告警通过：`GOPROXY=https://goproxy.cn,direct go test -v ./internal/command` — 全部通过；另编译真实二进制 `go build -o /tmp/ff-verify-01 ./cmd/flowforge` 执行 `/tmp/ff-verify-01 check --dir ff-wiki/proposals/cli-foundation-hardening --json` 验证 `stdout` 非空合法 JSON 且 `stderr` 为空（验证后删除临时二进制）。
- `.goreleaser.yml` 钩子顺序核对与全量回归：`GOPROXY=https://goproxy.cn,direct go test ./internal/...` — 0 失败，且 `.goreleaser.yml` 中 `rm -rf internal/command/assets` 位于 `cp -R assets internal/command/assets` 之前。

### Verification schedule

本票 5 项 Changes 组成 1 个连续实现组：按序完成 Changes 1–5 后，在组末集中执行 `GOPROXY=https://goproxy.cn,direct go test -v ./internal/tracker -run TestStandards`、`GOPROXY=https://goproxy.cn,direct go test -v ./internal/config`、`GOPROXY=https://goproxy.cn,direct go test -v ./internal/command`、真实二进制 `check --json` / `frontier --quiet` 的 `stdout`/`stderr` 分离实测，以及全量 `GOPROXY=https://goproxy.cn,direct go test ./internal/...`；所有验证输出记录在本票 Implementation note 与最终 Completion evidence 中。

---

## Execution detail

### Verified contracts

- `internal/tracker/catalog_standards.go:15` 当前定义 `standardsNoneRe = regexp.MustCompile("(?mi)standards:\\s*none found per guide")`，由 `discoverStandardsDiagnostics`（第 31 行）与 `discoverDesignClausesDiagnostics`（第 63 行）共同调用；将其更新为 `(?mi)standards:\s*none found(?:\s+per guide)?\b` 即可同时放行两种写法。
- `internal/command/root.go:8-34` 当前未调用 `cmd.SetOut` / `cmd.SetErr`，导致 Cobra 的 `cmd.Println`/`cmd.Printf`（内部走 `OutOrStderr()`）在真实进程中默认写往 `os.Stderr`；在 `NewRootCmd()` 中显式设置 `cmd.SetOut(os.Stdout)` 与 `cmd.SetErr(os.Stderr)` 可修复全量命令树，且不阻断测试中的 `cmd.SetOut(&buf)` 覆盖。
- `internal/command/frontier.go:125-171` 文本分支直接调用 `fmt.Println`/`fmt.Printf`，改为 `fmt.Fprintln(cmd.OutOrStdout(), ...)` / `fmt.Fprintf(cmd.OutOrStdout(), ...)` 后既走 Cobra 输出流，也兼容 `internal/command/output_budget_test.go:72-94` 直接调用 `newFrontierCmd()` 并重定向 `os.Stdout` 的方式。
- `internal/config/config.go:51-61` 的 `AgentsConfig` 缺少 `DisableRawScriptModelGuard` 字段，但 `assets/pi/flowforge.ts:63` 已读取 `agents.disable_raw_script_model_guard`；`internal/config/service.go:48,82` 已支持 `Get`/`Set` `journal.migrated`，仅 `List()`（第 97–114 行）遗漏。
- `internal/command/upgrade.go:116-118` 中 `if err := deployManagedAssets(projectRoot, cfg.DocsRoot(projectRoot)); err != nil { return }` 静默返回，紧邻的上下行（第 113、121、125、132 行）均使用 `fmt.Fprintf(cmd.ErrOrStderr(), "Warning: ...\n", err)`。
- `.goreleaser.yml:3-6` 当前为 `go mod tidy` 后直接 `cp -R assets internal/command/assets`，对比 `Makefile:16-17` 缺少前置 `rm -rf internal/command/assets`。
- 验证调度：1 个连续组（Changes 1–5），组末集中执行上述 4 条 Go test 命令与 1 次真实二进制 stdout/stderr 分离验证。

### Execution scenarios

- **Success — 规范门禁双写法**：Write-set 票据 `Constraints` 含 `standards: none found` 或 `standards: none found per guide` 时，`go test -v ./internal/tracker -run TestStandards` 均产出 0 条 `standards-*` 诊断；设计文档含 `standards: none found` 时也不再报 `standards-clauses-missing`。
- **Failure / Counterexample — 规范门禁漏标**：Write-set 票据 `Constraints` 既无 `must`/`must not` 又无 `standards: none found*` 或 `standards: pending` 时，仍必须报 `SeverityBlocker` 的 `standards-marker-missing`。
- **Success — 真实进程 stdout/stderr 分离**：构建二进制执行 `flowforge check --dir ff-wiki/proposals/cli-foundation-hardening --json 1>out.json 2>err.txt`，`out.json` 为非空合法 JSON 且 `err.txt` 为空；执行 `frontier --quiet` 在存在 warning 时，`stdout` 仅含票据路径、`stderr` 含诊断文本。
- **Failure / Counterexample — 升级资产同步失败可见**：在 `syncProjectAssets` 遇到不可写目标（如将 `.agents` 预先创建为普通只读文件导致 `deployManagedAssets` 失败）时，`cmd.ErrOrStderr()` 捕获到包含 `Warning:` 的错误信息而非空输出。
- **Success — 配置往返保真**：写入含 `agents.disable_raw_script_model_guard: true` 的 `config.yaml`，经 `Load` → `Save` → `Load` 后 `cfg.Agents.DisableRawScriptModelGuard == true`，且 `ConfigService.List()` 返回 `journal.migrated`。

### Expected tests

- `GOPROXY=https://goproxy.cn,direct go test -v ./internal/tracker -run TestStandards` — 覆盖 Done item 1（`TestStandardsMarkerGateMatrix` 与 `TestStandardsDesignClausesDiagnostic` 均含短写法与旧写法用例及 blocker 反例）。
- `GOPROXY=https://goproxy.cn,direct go test -v ./internal/config` — 覆盖 Done item 2（新增 `disable_raw_script_model_guard` 往返保存测试与 `List()` 包含 `journal.migrated` 断言）。
- `GOPROXY=https://goproxy.cn,direct go test -v ./internal/command` — 覆盖 Done item 3（新增 `NewRootCmd` stdout/stderr 分离测试、`syncProjectAssets` 失败告警测试，且 `TestAgentFacingChannelsWithinBudget` 通过）。
- 真实二进制验证：`go build -o /tmp/ff-verify-01 ./cmd/flowforge && /tmp/ff-verify-01 check --dir ff-wiki/proposals/cli-foundation-hardening --json > /tmp/ff-out.json 2> /tmp/ff-err.txt && test -s /tmp/ff-out.json && test ! -s /tmp/ff-err.txt && rm -f /tmp/ff-verify-01 /tmp/ff-out.json /tmp/ff-err.txt` — 覆盖 Done item 3 真实流分离。
- `GOPROXY=https://goproxy.cn,direct go test ./internal/...` — 覆盖 Done item 4 全量回归 0 失败。

### Generated artifacts

Not applicable — 本票不修改 `assets/`，不触发 `internal/command/assets/` 嵌入同步，也不生成新的托管项目部署产物。

### Conventions

- `internal/command` 测试中修改工作目录需遵循现有 `withWorkingDir` 辅助模式并在 `t.TempDir()` 内隔离，不污染仓库目录。
- `upgrade.go` 中非致命同步失败统一输出到 `cmd.ErrOrStderr()` 并以 `Warning:` 开头。

## Implementation note

### Phase 0 — Execution confirmation

- **本轮执行的验证组**：`### Verification schedule` 公布的唯一连续组「Changes 1–5 组末集中验证」。公布命令与预期结果：`go test -v ./internal/tracker -run TestStandards` 全通过（含双写法用例与 blocker 反例）；`go test -v ./internal/config` 全通过（含 `disable_raw_script_model_guard` 往返与 `journal.migrated`）；`go test -v ./internal/command` 全通过（含 stdout/stderr 分离、升级告警、16KB 预算）；真实二进制 `check --json` / `frontier --quiet` 的 stdout/stderr 分离实测；`go test ./internal/...` 0 失败且 `.goreleaser.yml` 钩子顺序正确。
- **回退（失败）条件**：组内任一公布命令非 0 退出；票面 `Verified contracts` 的行号/符号与当前源码不符（以源码为准且不改写语义）；需要改动 `Constraints` 之外的文件；需要触碰 `internal/command/output_budget_test.go`；需要对责任/接口/接缝做设计判断。
- **写集**：`internal/tracker/catalog_standards.go`, `internal/tracker/catalog_standards_test.go`, `internal/command/root.go`, `internal/command/frontier.go`, `internal/command/frontier_test.go`, `internal/command/check_output_test.go`, `internal/command/upgrade.go`, `internal/command/upgrade_test.go`, `internal/config/config.go`, `internal/config/service.go`, `internal/config/config_test.go`, `.goreleaser.yml`。
- **预设测试不可改**：`internal/command/output_budget_test.go`（仅保证通过，不改）。
- **例外**：无未覆盖 Change；无提议复用；本轮重新核对的仓库事实为 `Verified contracts` 给出的行号与符号（`standardsNoneRe` 在第 15 行、`syncProjectAssets` 定义于 `upgrade.go:95`、`deployManagedAssets` 静默返回在 116–118 行、`.goreleaser.yml:3-6` hooks）。
- **测试授权**：`flowforge_test_authority` grant.status = `valid`（role: refine，instanceId `dbcaa958-4214-409b-af7d-12bf982cefa5`，恰覆盖写集内 5 个测试文件）。

### 完成情况

Changes 1–5 全部完成并勾选，无未完成项、无 design return。

### 验证组执行记录（本票唯一连续组：Changes 1–5 组末集中验证）

| # | 命令 | 退出码 | 结果摘要 |
|---|---|---|---|
| 1 | `GOPROXY=https://goproxy.cn,direct go test -v ./internal/tracker -run TestStandards` | 0 | 全部 PASS；含新增 `none-found-short` / `none-found-legacy`（票据侧）与 `none-found-declared-short` / `none-found-declared-legacy`（设计侧），以及 `all-missing`/`claimed-missing`/`near-miss-none` 三个 blocker 反例；`ok flowforge/internal/tracker 0.015s` |
| 2 | `GOPROXY=https://goproxy.cn,direct go test -v ./internal/config` | 0 | 全部 PASS；含 `TestAgentsDisableRawScriptModelGuardRoundTrip`、`TestConfigServiceListIncludesJournalMigrated`；`ok flowforge/internal/config 0.031s` |
| 3 | `GOPROXY=https://goproxy.cn,direct go test -v ./internal/command` | 0（第 1 次失败，见下） | 172 个 `--- PASS`、0 个 FAIL；含 `TestRootCheckJSONSeparatesStdoutAndStderr`、`TestRootFrontierQuietSeparatesStdoutAndStderr`、`TestSyncProjectAssetsWarnsWhenDeployFails`、`TestAgentFacingChannelsWithinBudget`（frontier json=false 7470 B / json=true 8160 B / check 97 B / 215 B，均在 16KB 预算内）；`ok flowforge/internal/command 2.849s` |
| 4a | `go build -o /tmp/ff-verify-01 ./cmd/flowforge` + `/tmp/ff-verify-01 check --dir ff-wiki/proposals/cli-foundation-hardening --json 1>/tmp/ff-out.json 2>/tmp/ff-err.txt` | 0 | 第 1 次（Changes 已实现、勾选前）：`stdout` 211 B 合法 JSON，`valid=true`、`issues_count=2`；`stderr` **0 B**。第 2 次（勾选后当前固定点，`/tmp/ff-verify-01b`）：`stdout` 974 B、`JSON_VALID`、`valid=True`、`issues_count=2`；`stderr` **0 B** |
| 4b | `/tmp/ff-verify-01 frontier --quiet 1>/tmp/ff-q-out.txt 2>/tmp/ff-q-err.txt` | 0 | 第 1 次：`stdout` 304 B / 2 行，**非 `/` 开头行数 = 0**（两行为 `.../issues/01-cli-io-config-and-release.md`、`.../issues/02-assets-deploy-and-readonly-boundary.md`）；`stderr` 75691 B / 254 行全部以 `warning:` 开头（首行 `warning: evidence-artifact-missing ...`）。第 2 次（勾选后）：`stdout` 304 B / 2 行、**非 `/` 行数 = 0**，`stderr` 259 行全部 `warning:` 开头 |
| 5 | `GOPROXY=https://goproxy.cn,direct go test ./internal/...` | 0 | `OK_PKGS=5`、`FAIL_LINES=0` |
| 6 | `.goreleaser.yml` 钩子顺序核对（python3 定位行号） | 0 | `rm_lineno [6] cp_lineno [7]` → `ORDER_OK`；与 `Makefile` 的 `sync-assets`（先 `rm -rf` 再 `cp -R`）完全一致 |

`go test -v ./internal/command` 第 1 次执行的逐字失败（已由授权的写集补充修复后转绿）：

```
--- FAIL: TestConfigListIsStableAndIncludesDocsDir (0.00s)
    init_docs_test.go:93: config list output:
        Project Config:
          docs_dir = wiki
          journal.migrated = false
          standards.guide = agents/standards.md
          version_check = true

        want:
        Project Config:
          docs_dir = wiki
          standards.guide = agents/standards.md
          version_check = true
```

### 真实二进制实测产物清理

`rm -f /tmp/ff-verify-01 /tmp/ff-out.json /tmp/ff-err.txt /tmp/ff-q-out.txt /tmp/ff-q-err.txt` 已执行，本次产生的全部临时验证文件已删除。`/tmp` 下残留的 `ff-01-baseline.log`、`ff-01-full.log`、`ff-check.json` 是 11 月历史的既有文件，非本票产物，未删除。

### 修改文件清单

- `internal/tracker/catalog_standards.go`（`standardsNoneRe` 放宽为 `(?mi)standards:\s*none found(?:\s+per guide)?\b`；两条诊断文案推荐短写法；注释同步）
- `internal/tracker/catalog_standards_test.go`（票据侧 / 设计侧各新增短写法正例 + 保留旧写法用例）
- `internal/command/root.go`（`NewRootCmd()` 显式 `SetOut(os.Stdout)` / `SetErr(os.Stderr)`）
- `internal/command/frontier.go`（文本分支 9 处 `fmt.Println`/`fmt.Printf` → `fmt.Fprintln/Fprintf(cmd.OutOrStdout(), ...)`）
- `internal/command/frontier_test.go`（新增 `TestRootFrontierQuietSeparatesStdoutAndStderr`）
- `internal/command/check_output_test.go`（新增 `captureRootStreams` helper + `TestRootCheckJSONSeparatesStdoutAndStderr`）
- `internal/command/upgrade.go`（`syncProjectAssets` 资产部署失败输出 `Warning: failed to synchronize project assets: %v`）
- `internal/command/upgrade_test.go`（新增；`TestSyncProjectAssetsWarnsWhenDeployFails`）
- `internal/command/init_docs_test.go`（**仅第 92 行期望字符串**，见下节）
- `internal/config/config.go`（`AgentsConfig.DisableRawScriptModelGuard`）
- `internal/config/service.go`（`List()` 补 `journal.migrated`）
- `internal/config/config_test.go`（往返保真 + `List`/`Get` 对称两个测试）
- `.goreleaser.yml`（`before.hooks` 加 `rm -rf internal/command/assets`）

### Write-set 补充（主会话授权）

- **文件**：`internal/command/init_docs_test.go`
- **改动范围**：仅第 92 行期望字符串，`want` 中于 `docs_dir = wiki` 与 `standards.guide = ...` 之间插入 `  journal.migrated = false\n`；该文件其他内容与断言逻辑均未改动。
- **根因**：`config list` 的键集合被该测试逐字写死为 3 个键，而设计 3.1 决策 2 要求 `ConfigService.List()` 输出 `journal.migrated`，两者必然冲突；票面原 Write set 漏列该文件（列出的是 `frontier_test.go` / `check_output_test.go` / `upgrade_test.go`，但 `config list` 键集合断言实际住在 `init_docs_test.go`）。
- **授权来源**：主会话 2026-12-02 supervisor 裁决（写集漏列，非设计判断）；同时已将该路径追加进 test-author grant 的 `paths`（`flowforge_test_authority` 复核 `grant.status = valid`，paths 含 `internal/command/init_docs_test.go`）。票面 Constraints 的 `Write set:` 行已同步追加该文件。

### write-set 合规声明

All modifications within write set（含上述经主会话授权追加的 `internal/command/init_docs_test.go`，且仅限第 92 行期望字符串）。未修改 `internal/command/output_budget_test.go`（仅验证其通过）、未触碰 `assets/`、`internal/command/assets/`、`closed/` 下任何文件。

### 观察（不在本票范围，未采取动作）

`frontier --quiet` 的 `stderr` 为 75691 B / 254 条 `warning:`，主要来自历史提案的 `evidence-artifact-missing` 等诊断。这是既有诊断量级，与本票的输出流分离修复无关（修复只保证主输出在 `stdout`、诊断在 `stderr`），如需收敛属另票范围。

### 表单校验与既有债务（不含动作）

- `gofmt -l` 报 `internal/command/frontier.go` 与 `internal/command/frontier_test.go`，但两者在基线 `5a661ed` 就已不合格式（`git show HEAD:<file> | gofmt -l /dev/stdin` 同样报），`gofmt -d` 的唯一 hunk 分别落在未触碰的 `frontier.go:85-97`（map 字面量对齐）与 `frontier_test.go:59-65`（defer 换行）。本票新增/改写的代码行在 `gofmt -d` 中零命中，因此不重新格式化，避免把范围外的既有债务混入本票 diff。
- 第 2 次真实二进制复测（勾选后）产生的 `/tmp/ff-verify-01b`、`/tmp/ff-out2.json`、`/tmp/ff-err2.txt`、`/tmp/ff-q-out2.txt`、`/tmp/ff-q-err2.txt` 已随该命令 `rm -f` 清理。

### Fix 6 执行记录（Round 1 Standards 轴 Minor）

- **执行模式**：lightweight（Fix 轮次）；有效验证条目 = Round 1 `Fix verification`；固定点 `c9bbb4c` + 本工作树改动。
- **测试授权**：`flowforge_test_authority` grant.status = `valid`（role: refine，instanceId `ba6809f1-31a4-4681-9100-372efc63a2a2`，paths = `internal/command/check_output_test.go`）。
- **改动行**（`internal/command/check_output_test.go`，仅 4 行，`4 insertions(+), 4 deletions(-)`）：
  - 143 `stdoutRead.Close()` → `_ = stdoutRead.Close()`；144 `stdoutWrite.Close()` → `_ = stdoutWrite.Close()`（第二根 `os.Pipe()` 失败后的清理分支，其后的 `t.Fatal(err)` 原语义不变）
  - 177 `stdoutRead.Close()` → `_ = stdoutRead.Close()`；178 `stderrRead.Close()` → `_ = stderrRead.Close()`（读取端清理）
- **未改动的部分**：测试断言、`os.Pipe()` 捕获逻辑、两个 goroutine 结构、`closeErr`/`stderrCloseErr` 的 `t.Fatalf` 语义、`gofmt` 格式，全部保持原样；未顺手改动该文件既有债务（如 `data, _ := io.ReadAll`）。
- **验证命令（各执行一次）**：

| # | 命令 | 退出码 | 结果 |
|---|---|---|---|
| 1 | `GOPROXY=https://goproxy.cn,direct go test ./internal/command` | 0 | `ok  \tflowforge/internal/command\t2.960s`；`FAIL_LINES=0` |
| 2 | `golangci-lint run ./internal/command/... 2>&1 \| grep "check_output_test.go" \| grep -c errcheck` | 1（`grep -c` 零命中语义） | 计数 `0`；修复前同命令为 `4`（143/144/177/178 逐条 `errcheck`） |
| 3 | `GOPROXY=https://goproxy.cn,direct go test ./internal/...` | 0 | 5 个包 `ok`、`FAIL_LINES=0`（`internal/version` 无测试文件） |

- **write-set 合规**：All modifications within write set。本轮仅修改 `internal/command/check_output_test.go`（写集内）与本票 `01-cli-io-config-and-release.md`（票面证据）；未触碰 `internal/command/output_budget_test.go`、`assets/`、`internal/command/assets/`、`closed/`、`.flowforge/`；Changes 1–5 及其证据未改动。

## Completion evidence

- 交付行为：规范门禁同时接受 `standards: none found` 与 `standards: none found per guide`（大小写不敏感、单词边界），两条诊断文案改为推荐短写法；`NewRootCmd()` 显式绑定 `SetOut(os.Stdout)`/`SetErr(os.Stderr)`，`frontier` 文本分支全部走 `cmd.OutOrStdout()`；`AgentsConfig.DisableRawScriptModelGuard` 往返保真；`config list` 补 `journal.migrated`；`upgrade` 资产同步失败输出 `Warning:` 到 `cmd.ErrOrStderr()`；`.goreleaser.yml` 在 `cp -R assets` 前先 `rm -rf internal/command/assets`。
- 命令与结果（Implementation note + 主会话独立复跑）：`go test -v ./internal/tracker -run TestStandards` exit 0（含 `none-found-short`/`none-found-legacy` 及 4 个 blocker 反例、`pending` warning 反例）；`go test -v ./internal/config` exit 0（新增往返保真与 `List` 对称 2 测试）；`go test -v ./internal/command` exit 0（172 PASS / 0 FAIL；新增真实流分离 2 测试与 upgrade 告警 1 测试）；`go test ./internal/...` 5 ok / 0 FAIL；真实二进制 `check --json` stdout 974B 合法 JSON / stderr 0B，`frontier --quiet` stdout 仅 2 行票面绝对路径、诊断全部在 stderr；`golangci-lint` 对 3 个包的命中数与基线 `5a661ed` 持平（29），`check_output_test.go` errcheck 归零。
- 双轴与处置（Round 1，reviewer `flowforge-reviewer`）：Spec 轴 5 项 Changes 与设计 1.1/1.2/3.1/3.2/3.3 逐条对齐，反例成立，无发现；Standards 轴 2 项 Minor——(a) `captureRootStreams` 新增 4 处 errcheck → Fix Change 6 已执行并复验归零；(b) `internal/command/version.go:16` 基线既有 `fmt.Printf` 直写 stdout（行为正确、绕过 Cobra 流抽象、不在本变更集）→ authority-owned disposition：记入后续「本仓工程卫生与文档对齐」路线节点，不在本票处理。无 Design return、无 Repair ticket。
- 偏差与处置：(1) 票面 Write set 漏列 `internal/command/init_docs_test.go`（第 92 行逐字写死 `config list` 键集合，与设计 3.1 决策 2 必然冲突）——主会话裁决为写集漏列、非设计判断，授权仅 1 行期望字符串改动并同步 test-author grant，reviewer 复核认可；(2) 证据四元组 `output:` 初次写成多行子列表导致 5 条 `evidence-incomplete`，主会话改为仓库惯用的内联单行格式（`98ca383`），内容未变。
- 实现引用：commit `e17e887`（Changes 1–5）、`98ca383`（证据格式）、`c9bbb4c`（Round 1 记录 + Fix 6）、`7cd7f0a`（Fix 6）；变更集 `5a661ed..7cd7f0a`，14 个文件全部在票面 Write set（含授权补充）内。

## Review rounds

### Round 1

- Fixed point: `98ca383`（实现 `e17e887` + 主会话证据格式修复 `98ca383`；变更集 `5a661ed..98ca383`）
- Fix verification: `GOPROXY=https://goproxy.cn,direct go test ./internal/command` → exit 0（`ok  \tflowforge/internal/command\t2.960s`，0 FAIL）；`golangci-lint run ./internal/command/... 2>&1 | grep "check_output_test.go" | grep -c errcheck` → `0`（修复前 4 处：143/144/177/178，新增 errcheck 命中归零；管道自身 exit 1 系 `grep -c` 零命中语义）；`GOPROXY=https://goproxy.cn,direct go test ./internal/...` → exit 0（`OK_PKGS=5`、`FAIL_LINES=0`）
- Standards:
  - [Minor] `internal/command/check_output_test.go:143-144,177-178` 新增 4 处 `errcheck`（`Close()` 返回值未检查）——主会话对基线 `5a661ed`（29 命中）与 HEAD（33 命中）做 lint 差分确认全部为本次新增，均来自新辅助函数 `captureRootStreams`。可修复 → Fix Change 6。
  - [Minor·范围外] `internal/command/version.go:16` 残留 `fmt.Printf` 直写 `os.Stdout`：基线既有、不在本变更集、行为正确（主输出本就在 stdout），但绕过 Cobra 流抽象使测试无法 `SetOut` 捕获。处置：authority-owned disposition，记入后续「本仓工程卫生与文档对齐」路线节点，不在本票处理。
  - 写集合规：主会话 `git diff 5a661ed..98ca383 --name-only` ⊆ 票面 Write set（无多余文件）；`init_docs_test.go` 恰为 +1/−1 一行；`output_budget_test.go` 不在 diff 中（关闭 reviewer S8/T1 证据缺口）。
  - 未触碰 `assets/`、`internal/command/assets/`、`closed/`、`.flowforge/`；Issue Schema 头与 CLI 参数签名未变。
  - 测试质量（reviewer 复核）：真实流分离测试用 `os.Pipe()` 替换真实 `os.Stdout/os.Stderr` 后再 `NewRootCmd()`，无 `SetOut` 注入，并断言 stdout 每行为存在的绝对路径；upgrade 告警测试预置 `.agents` 普通文件使 `deployManagedAssets` 真实失败并含负向断言。判定为真实行为断言。
- Spec:
  - 5 项 Changes 与设计 1.1 / 1.2 / 3.1 / 3.2 / 3.3 逐条对齐（reviewer 逐处引用：`catalog_standards.go:15,44,69`；`root.go:30-31`；`frontier.go:119-171`；`config.go:66`；`service.go:114`；`upgrade.go:114-119`；`.goreleaser.yml:5-7`）。主会话独立 diff 抽查结论一致。
  - 反例仍成立：`all-missing` / `claimed-missing` / `near-miss-none`（`standards: none`）/ `near-miss-must-prefix` 仍为 `SeverityBlocker` + `standards-marker-missing`；`pending` 仍为 `SeverityWarning`（`catalog_standards_test.go:70-74`）。
  - 主会话授权的写集补充（`init_docs_test.go:92` 追加 `journal.migrated = false`）：reviewer 认可——与设计 3.1 决策 2 逻辑必然冲突、改动最小（1 行期望字符串）、grant 已同步、票面留痕完整。
- Fix changes: 6（Round 1，errcheck）
- Design returns: none
- Repair: none
- Counts: review invocations 1 / Fix batches dispatched 1 / recurrences of the same problem 0
- 结论: PASS with Minor — 无 Blocker、无 Major；Fix 6 为机械 lint 修复，执行并复验后即可收口。
