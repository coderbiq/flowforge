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
**Status:** open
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

- [ ] 1. 在 `internal/tracker/catalog_standards.go` 中将 `standardsNoneRe` 更新为同时匹配 `standards: none found` 与 `standards: none found per guide`（大小写不敏感、单词边界），并更新两条诊断消息文本推荐 `standards: none found`；在 `internal/tracker/catalog_standards_test.go` 补充 `standards: none found`（票据与设计两侧）的正反用例。
- [ ] 2. 在 `internal/command/root.go` 的 `NewRootCmd()` 中显式绑定 `cmd.SetOut(os.Stdout)` 与 `cmd.SetErr(os.Stderr)`；将 `internal/command/frontier.go` 文本输出分支的 `fmt.Println`/`fmt.Printf` 统一改为写入 `cmd.OutOrStdout()`；补充真实子进程/命令测试验证 `check --json` 与 `frontier --quiet` 主输出在 `stdout`、诊断在 `stderr`。
- [ ] 3. 在 `internal/config/config.go` 的 `AgentsConfig` 新增 `DisableRawScriptModelGuard bool`（标签 `yaml:"disable_raw_script_model_guard,omitempty" mapstructure:"disable_raw_script_model_guard"`）；在 `internal/config/service.go` 的 `ConfigService.List()` 补充 `journal.migrated` 键值；在 `internal/config/config_test.go` 新增往返保存保留 `disable_raw_script_model_guard` 与 `List()` 含 `journal.migrated` 的测试。
- [ ] 4. 在 `internal/command/upgrade.go` 的 `syncProjectAssets` 中，当 `deployManagedAssets` 返回非 nil 错误时向 `cmd.ErrOrStderr()` 输出明确 `Warning:` 信息后再返回，并补充对应单元测试验证 `stderr` 非空告警。
- [ ] 5. 在 `.goreleaser.yml` 的 `before.hooks` 中，于 `cp -R assets internal/command/assets` 之前添加 `rm -rf internal/command/assets`。

## Constraints

- must not 在 `assets/` 中写入本仓库专用的双机拓扑、本机路径或 Repo ID — [AGENTS.md](../../../../AGENTS.md#boundaries)
- must 修改 `assets/` 后同步 `internal/command/assets/`（`make sync-assets`）并保证 `go test ./internal/...` 全绿 — [AGENTS.md](../../../../AGENTS.md#commands)
- must not 修改 Issue Schema 头规范或变更现有 CLI 参数签名 — [AGENTS.md](../../../../AGENTS.md#boundaries)
- 保持 `internal/command/output_budget_test.go`（直接调 `newFrontierCmd()`/`newCheckCmd()` 且不调 `NewRootCmd()`）全部通过，不破坏 16KB 输出预算断言。
- 本票测试文件修改仅限于覆盖本票新增/修复行为（如需通过 PI `flowforge_test_authority` 授权，由主会话按本票写集授权）。
- Write set: `internal/tracker/catalog_standards.go`, `internal/tracker/catalog_standards_test.go`, `internal/command/root.go`, `internal/command/frontier.go`, `internal/command/frontier_test.go`, `internal/command/check_output_test.go`, `internal/command/upgrade.go`, `internal/command/upgrade_test.go`, `internal/config/config.go`, `internal/config/service.go`, `internal/config/config_test.go`, `.goreleaser.yml`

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
