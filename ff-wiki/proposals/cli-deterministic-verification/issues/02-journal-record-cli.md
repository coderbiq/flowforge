---
flowforge:
  schema: 1
  role: ticket
  consumes:
    requirements:
      cli-deterministic-verification-requirements: 1
    design:
      journal-record: 1
---

# 02: `flowforge journal record` 确定性流水追加命令

**Blocked by:** None
**Status:** open
**Mode:** lightweight

## Delivery

导出 `tracker.ValidateJournalEvent` 共享白名单校验并交付 `flowforge journal record` 子命令：无 `journal.md` 时自动创建 schema v1 骨架，已有文件时安全插入 frontmatter `---` 内部的 `events:` 块尾；自动推断 `round` 与 UTC RFC3339 `ts`，拒绝非法阶段/动作/缺原因/超长 `--reason`，写入后自检 YAML 可解析，彻底消灭手写 `journal.md` 写到 `---` 外或重复键的事故。

## Design context

复用 `internal/tracker/catalog_journal.go` 单一白名单与 `internal/command/journal.go` 既有的 frontmatter 行插入与 `journalEventLine` 渲染逻辑，避免复制两套校验规则。本票写集仅限 `catalog_journal` 与 `command/journal`，与票 01 零交集，可并行交付。

See the design authority at [journal-record](../design.md#journal-record) and requirements at [requirements.md](../requirements.md#cli-deterministic-verification-requirements).

## Touch points

- `internal/tracker/catalog_journal.go` — 抽离并导出 `ValidateJournalEvent(path string, event JournalEvent) []Diagnostic`，由 `discoverJournalDiagnostics` 调用
- `internal/tracker/catalog_journal_test.go` — 补充 `ValidateJournalEvent` 单元测试
- `internal/command/journal.go` — `newJournalCmd` 注册 `newJournalRecordCmd()`；将 `appendForceInitEvent` 泛化为 `appendJournalEvent`；实现 `--proposal`/`--dir` 目标解析、自动 `round` 推断、500 字节 `--reason` 限制、白名单校验与写后 YAML 回读自检
- `internal/command/journal_test.go` — 新增 `journal record` 全场景单测（建骨架、连续追加、自动推断 round、非法拒绝不改原文件、`--json` 输出与 `DiscoverCatalog` 零告警）

## Changes

- [ ] 1. 在 `internal/tracker/catalog_journal.go` 中将 `discoverJournalDiagnostics` 循环体内的单事件校验逻辑抽离并导出为 `ValidateJournalEvent(path string, event JournalEvent) []Diagnostic`，使 `discoverJournalDiagnostics` 直接委托调用它（保持既有诊断码与文案 100% 不变）；在 `internal/tracker/catalog_journal_test.go` 新增 `ValidateJournalEvent` 正反用例。
- [ ] 2. 在 `internal/command/journal.go` 中将 `appendForceInitEvent` 泛化为 `appendJournalEvent(path, proposalName string, event tracker.JournalEvent) error`（文件不存在时调用 `writeJournalFile` 建 schema v1 骨架；已存在时在 `---` 闭合符前的 `events:` 块尾插入 `journalEventLine`，原 `appendForceInitEvent` 改为调用该共享函数），并在写盘后立即用 `yaml.Unmarshal` 回读 frontmatter 做自检。
- [ ] 3. 在 `internal/command/journal.go` 中新增 `newJournalRecordCmd()` 并注册至 `newJournalCmd()`：支持 `--proposal <slug>` / `--dir <proposal-dir>`、`--stage`、`--action`、`--round`、`--by`、`--source`、`--reason`、`--artifacts`（逗号分隔）、`--json`；自动生成 UTC RFC3339 `ts`；`--round == 0` 时读取已有事件经 `tracker.FoldJournal` 推断（`round-open` 取 `activeRound + 1`，其余取 `max(1, activeRound)`）；限制 `--reason` 不超过 500 字节；写入前调用 `tracker.ValidateJournalEvent` 校验，任何非法组合报错至 `stderr` 且不改动磁盘文件；合法写入后文本/JSON 主输出写至 `cmd.OutOrStdout()`。
- [ ] 4. 在 `internal/command/journal_test.go` 中新增 `journal record` 单元测试，覆盖：无 `journal.md` 自动建骨架、连续追加 `align`/`design`/`plan`/`review`/`round-close`/`round-open` 均落在 `---` 内且无重复键、自动 round 递增、`--dir` 与 `--proposal` 两种定位方式、非法 `stage`/`action`/`skipped` 缺 reason/`round-open` 缺 source 或 reason/超 500 字节 reason 全部拒绝且不改原文件、以及写入结果经 `tracker.DiscoverCatalog` 零告警。

## Constraints

- must not 引入通过 CLI 传大段长文本的接口（`--reason` 强限 ≤ 500 字节） — [AGENTS.md](../../../../AGENTS.md#核心设计原则)
- must not 修改 Issue Schema 头规范或破坏现有 CLI 命令的参数签名与兼容语义（`flowforge journal init` 全部既有行为与测试不变） — [AGENTS.md](../../../../AGENTS.md#boundaries)
- must not 在 `assets/` 中写入本仓库专用的双机拓扑、本机路径或 Repo ID — [AGENTS.md](../../../../AGENTS.md#boundaries)
- must 修改 `assets/` 后同步 `internal/command/assets/`（`make sync-assets`）并保证 `go test ./internal/...` 全绿 — [AGENTS.md](../../../../AGENTS.md#commands)
- `journal record` 追加事件绝不可修改或删除历史事件行，且绝不可写到闭合 `---` 之外。
- Write set: `internal/tracker/catalog_journal.go`, `internal/tracker/catalog_journal_test.go`, `internal/command/journal.go`, `internal/command/journal_test.go`

## Done and verify

- 共享白名单校验通过：`GOPROXY=https://goproxy.cn,direct go test -v ./internal/tracker -run TestJournal` — 全部通过，含既有 12 个用例与新增 `ValidateJournalEvent` 用例。
- `journal record` 全部场景与 `DiscoverCatalog` 联合零告警通过：`GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run TestJournal` — 全部通过，含既有 `journal init` 全部回归与新增 `journal record` 用例。
- 全量回归与静态检查：`GOPROXY=https://goproxy.cn,direct go test ./internal/... && go vet ./cmd/... ./internal/...` — 全部通过，0 失败。

### Verification schedule

本票 4 项 Changes 组成 1 个连续实现组：按序完成 Changes 1–4 后，在组末集中执行 `GOPROXY=https://goproxy.cn,direct go test -v ./internal/tracker -run TestJournal`、`GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run TestJournal` 与全量 `GOPROXY=https://goproxy.cn,direct go test ./internal/... && go vet ./cmd/... ./internal/...`；全部结果记录在本票 Implementation note 与最终 Completion evidence 中。

---

## Execution detail

### Verified contracts

- `internal/tracker/catalog_journal.go:49-107` 已定义三张白名单（`journalStageWhitelist`、`journalActionWhitelist`、`journalRoundSourceWhitelist`）与 `discoverJournalDiagnostics`，可直接抽取为 `ValidateJournalEvent(path string, event JournalEvent) []Diagnostic`。
- `internal/command/journal.go:29-36` 的 `newJournalCmd()` 当前仅挂载 `newJournalInitCmd()`；`:309-425` 已实现 `appendForceInitEvent`（定位 frontmatter 起始/闭合 `---` 与 `events:` 块尾、支持 `events: []`、复用 `journalEventLine` 与 `yamlScalar`）及 `writeJournalFile`。
- `internal/command/journal.go:395-425` 的 `journalEventLine` 按固定字段顺序渲染单行 YAML flow mapping，天然保证不会输出重复键（如重复 `ts:`）。
- `internal/command/journal_test.go` 已有 9 个 `TestJournalInit*` / `TestJournalMigrated*` 回归测试，必须全部保持通过。
- 验证调度：1 个连续组（Changes 1–4），组末集中运行 tracker journal 测试、command journal 测试与全量 `go test ./internal/... && go vet ./cmd/... ./internal/...`。

### Execution scenarios

- **Success — 新提案建骨架与多轮连续追加**：在无 `journal.md` 的提案目录依次执行 `align done`、`design done`、`plan done`、`review done`、`round-close`、`round-open --source user --reason "rework"`（自动推成 `round: 2`），所有事件均落在两个 `---` 之间，既有行字节级不变，`tracker.DiscoverCatalog` 解析零诊断且 `FoldJournal` 返回 `ActiveRound == 2`。
- **Failure / Counterexample — 非法参数拒绝写入**：传入 `--stage bogus --action done`、`--stage align --action skipped`（缺 `--reason`）、`--action round-open --source bad --reason x`、或超过 500 字节的 `--reason` 时，命令返回非 nil 错误且磁盘原 `journal.md` 内容不变（若原不存在则不创建）。
- **Success — 兼容既有空列表与带正文 `journal.md`**：对含 `events: []` 且在 `---` 之后带有 Markdown 说明正文的 `journal.md` 执行 `journal record`，新事件正确插入 `---` 之前且正文完整保留。

### Expected tests

- `GOPROXY=https://goproxy.cn,direct go test -v ./internal/tracker -run TestJournal` — 覆盖 Done item 1。
- `GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run TestJournal` — 覆盖 Done item 2（含 `--json` 输出在 `stdout` 与 `DiscoverCatalog` 联合断言）。
- `GOPROXY=https://goproxy.cn,direct go test ./internal/... && go vet ./cmd/... ./internal/...` — 覆盖 Done item 3 全量回归。

### Generated artifacts

Not applicable — 本票不修改 `assets/`，不触发 `internal/command/assets/` 同步。

### Conventions

- must 主输出（含 `--json`）写往 `cmd.OutOrStdout()` / `stdout`，告警与错误写往 `cmd.ErrOrStderr()` / `stderr` — [root.go](../../../../internal/command/root.go)
- `journalEventLine` 渲染 `artifacts` 元素时如含特殊字符应使用 `yamlScalar` 转义，避免破坏 YAML flow sequence。
