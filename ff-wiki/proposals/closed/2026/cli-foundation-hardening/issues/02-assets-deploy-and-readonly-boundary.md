---
flowforge:
  schema: 1
  role: ticket
  consumes:
    requirements:
      cli-foundation-hardening-requirements: 1
    design:
      cli-gates-and-io: 1
      assets-and-subagents: 1
---

# 02: 受管部署安全边界、前端审查只读编译与 PI 默认目录对齐

**Blocked by:** None
**Status:** closed
**Mode:** lightweight

## Delivery

修复所有涉及受管部署与 `assets/` 资产链的 4 项安全与一致性缺陷：`applyAgentsBlock` 完整保留 `AGENTS.md` 结束标记后的用户内容；托管 `.gitignore` 补齐 `.flowforge/test-author-grants/` 与 `.flowforge/model-set.active` 且追加时不重复插注释头；PI/Codex 将 `review-read-only` 编译为只读并同步 `flowforge-frontend-reviewer.md` 与 `CONTEXT.md`；受管文档统一推荐 `standards: none found`、PI 扩展默认 `docs_dir` 对齐 `ff-wiki` 并完成嵌入资产同步验证。

## Design context

本票集中承载全部 `assets/` 修改与唯一一次 `make sync-assets` 嵌入同步，写集与票 01 完全隔离，避免并发同步 `internal/command/assets/` 产生冲突。

See the design authority at [assets-and-subagents](../design.md#assets-and-subagents) and [cli-gates-and-io](../design.md#cli-gates-and-io), and requirements at [requirements.md](../requirements.md#cli-foundation-hardening-requirements).

## Touch points

- `internal/command/assets_deploy.go` — `managedDeployArtifactEntries`、`ensureDeployArtifactGitignore`、`applyAgentsBlock`
- `internal/command/init_test.go` — `wantManagedGitignoreEntries` 与 `.gitignore` / `applyAgentsBlock` 单元测试
- `internal/subagent/compile_pi.go` — `CompilePiWithOptions`（只读权限判定）
- `internal/subagent/compile_codex.go` — `CompileCodexWithOptions`（只读权限判定）
- `internal/subagent/compile_test.go` / `internal/subagent/compile_pi_test.go` — `review-read-only` 编译断言测试
- `assets/subagents/flowforge-frontend-reviewer.md` — 同步为主会话 Owner 只读叶子契约
- `assets/agents/standards.md` — 统一推荐 `standards: none found`（注明旧写法兼容）
- `assets/agents/issue-tracker.md` — 统一推荐 `standards: none found`（注明旧写法兼容）
- `assets/pi/flowforge.ts` — `readFlowForgeConfig` 默认 `docsDir` 改为 `"ff-wiki"`
- `ff-wiki/CONTEXT.md` — `Glossary` 中 `Permission label` 词条同步

## Changes

- [x] 1. 在 `internal/command/assets_deploy.go` 中修复 `applyAgentsBlock`，使替换 `<!-- FLOWFORGE:START -->` 到 `<!-- FLOWFORGE:END -->` 区块时保留结束标记后的全部用户内容（覆盖前后均有内容、仅后有内容、仅前有内容与均为空 4 种边界），并在 `internal/command/init_test.go`（或 `assets_deploy_test.go`）新增单元测试。
  - cmd: `GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run "TestApplyAgentsBlock|TestUpgradeSyncManagesGitignore|TestEnsureDeployArtifactGitignore|TestGitignore"`
  - exit: 0
  - output: `--- PASS: TestApplyAgentsBlockPreservesUserContentOutsideBlock (0.00s)` / 子用例 `before_and_after`、`after_only`、`before_only`、`neither` 全 PASS / `ok  \tflowforge/internal/command\t0.075s`
  - artifact: `internal/command/assets_deploy.go`
- [x] 2. 在 `internal/command/assets_deploy.go` 的 `managedDeployArtifactEntries` 新增 `.flowforge/test-author-grants/` 与 `.flowforge/model-set.active`（保持 `.flowforge/config.yaml` 单文件忽略，不整目录忽略 `.flowforge/`）；修改 `ensureDeployArtifactGitignore` 在已存在 `gitignoreBlockMarker` 行时把缺失条目紧跟现有托管块插入而不重复写注释头；同步更新 `internal/command/init_test.go` 的 `wantManagedGitignoreEntries` 并新增二次增量追加无重复注释头测试。
  - cmd: `GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run "TestApplyAgentsBlock|TestUpgradeSyncManagesGitignore|TestEnsureDeployArtifactGitignore|TestGitignore"`
  - exit: 0
  - output: `--- PASS: TestEnsureDeployArtifactGitignoreInsertsIntoExistingBlock (0.00s)` / `--- PASS: TestGitignoreAppendIsIdempotentAndPreservesUserContent (0.00s)` / `ok  \tflowforge/internal/command\t0.075s`
  - artifact: `internal/command/assets_deploy.go`
- [x] 3. 在 `internal/subagent` 新增共享辅助函数 `isReadOnlyPermission(perm string) bool`（同时匹配 `"read-only"` 与 `"review-read-only"`），在 `compile_pi.go` 与 `compile_codex.go` 中调用；在 `internal/subagent/compile_test.go` 新增断言验证 `flowforge-frontend-reviewer`（`review-read-only`）在 PI 编译出只读 `tools` 白名单、在 Codex 编译出 `sandbox_mode = "read-only"`，同时保持 `TestDefaultCompilationFrozenBeforeModelReasoning` 全绿。
  - cmd: `GOPROXY=https://goproxy.cn,direct go test -v ./internal/subagent`
  - exit: 0
  - output: `--- PASS: TestFrontendReviewerCompilesReadOnly (0.00s)` / `--- PASS: TestIsReadOnlyPermissionMatchesBothLabels (0.00s)` / `--- PASS: TestDefaultCompilationFrozenBeforeModelReasoning (0.00s)` / `ok  \tflowforge/internal/subagent\t0.017s`
  - artifact: `internal/subagent/compile_pi.go`
- [x] 4. 更新 `assets/subagents/flowforge-frontend-reviewer.md` 对齐主会话 Owner 契约（不再声明回传给 `flowforge-reviewer` 聚合），更新 `ff-wiki/CONTEXT.md` 的 `Permission label` 词条写明 `read-only` 与 `review-read-only` 均触发编译层只读限制；更新 `assets/agents/standards.md` 与 `assets/agents/issue-tracker.md` 统一推荐 `standards: none found` 并注明 `standards: none found per guide` 兼容；更新 `assets/pi/flowforge.ts` 的 `readFlowForgeConfig` 将 `docsDir` 默认与空值回退由 `"docs"` 改为 `"ff-wiki"`。
  - cmd: `node --experimental-strip-types /tmp/ff-02-driver.ts`（从 `assets/pi/flowforge.ts` 逐字抽取 `readFlowForgeConfig` + `unquote` + 接口定义，仅补 `import { readFileSync }` 后运行）
  - exit: 0
  - output: `CASE missing-file: docsDir="ff-wiki"` / `CASE no-docs-dir-key: docsDir="ff-wiki"` / `CASE explicit-docs-dir: docsDir="custom-wiki"` / `CASE empty-docs-dir: docsDir="ff-wiki"`
  - artifact: `assets/pi/flowforge.ts`
- [x] 5. 执行 `make sync-assets` 同步 `assets/` 到 `internal/command/assets/`，并核验 `flowforge assets verify`（或编译新二进制验证）及全部 Go 测试通过。
  - cmd: `make sync-assets && diff -rq assets internal/command/assets; echo DIFF_EXIT=$?` + `GOPROXY=https://goproxy.cn,direct go test ./internal/...`
  - exit: 0
  - output: `rm -rf internal/command/assets` / `cp -R assets internal/command/assets` / `DIFF_EXIT=0`（无差异，无输出） / `ok flowforge/internal/command 2.964s | ok flowforge/internal/config 0.030s | ok flowforge/internal/subagent 0.020s | ok flowforge/internal/tracker 0.698s | ok flowforge/internal/update 0.602s`
  - artifact: `internal/command/assets/`
- [x] 6. Fix: 加固 `internal/command/init_test.go` 的 `TestEnsureDeployArtifactGitignoreInsertsIntoExistingBlock`：在种子托管块之后追加一条尾部用户规则（如 `# user tail rule\ndist/\n`），并把第 192–197 行的弱断言（`strings.Index(content, entry) < blockStart`）改为：对 `wantManagedGitignoreEntries` 每个条目断言 `blockStart < idx < tailStart`（tailStart 为尾部用户规则索引），使「跳过重复标记头但把新条目追加到文件末尾」这一设计 2.2 明确否决的替代方案必然失败；保留 marker 计数严格 1、各条目计数 1、前缀逐字保留与重复调用幂等断言。不得改动生产代码。
  - cmd: `GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run "TestEnsureDeployArtifactGitignore|TestGitignore|TestApplyAgentsBlock|TestUpgradeSyncManagesGitignore"` / `golangci-lint run ./internal/command/... 2>/dev/null | grep -c "init_test.go"` / `GOPROXY=https://goproxy.cn,direct go test ./internal/...`
  - exit: 0
  - output: `--- PASS: TestApplyAgentsBlockPreservesUserContentOutsideBlock (0.00s)`（子用例 `before_and_after`/`after_only`/`before_only`/`neither` 全 PASS） / `--- PASS: TestGitignoreAppendIsIdempotentAndPreservesUserContent (0.00s)` / `--- PASS: TestEnsureDeployArtifactGitignoreInsertsIntoExistingBlock (0.00s)` / `--- PASS: TestUpgradeSyncManagesGitignore (0.08s)` / `--- PASS: TestGitignoreTrackedArtifactGuidance (0.03s)` / `ok  \tflowforge/internal/command\t0.119s` / lint `init_test.go` 命中 0 / `go test ./internal/...` 5 ok（`internal/command` 2.958s、`internal/config`、`internal/subagent`、`internal/tracker` 0.647s、`internal/update`）0 FAIL
  - artifact: internal/command/init_test.go

## Constraints

- must not 在 `assets/` 中写入本仓库专用的双机拓扑、本机路径或 Repo ID — [AGENTS.md](../../../../../../AGENTS.md#boundaries)
- must 修改 `assets/` 后同步 `internal/command/assets/`（`make sync-assets`）并保证 `go test ./internal/...` 全绿 — [AGENTS.md](../../../../../../AGENTS.md#commands)
- must not 修改 Issue Schema 头规范或变更现有 CLI 参数签名 — [AGENTS.md](../../../../../../AGENTS.md#boundaries)
- must 保持托管 `.gitignore` 对 `.flowforge/config.yaml` 与 per-machine 产物的精确忽略，禁止整目录忽略 `.flowforge/` — [ADR 0002](../../../../../adr/0002-deploy-artifact-localization-and-model-chain.md)
- 本票测试文件修改（含更新 `wantManagedGitignoreEntries` 与新增单元测试）属于本票明确授权范围；`TestDefaultCompilationFrozenBeforeModelReasoning` 的既有断言不得放宽或删除。
- Write set: `internal/command/assets_deploy.go`, `internal/command/init_test.go`, `internal/command/assets_deploy_test.go`, `internal/subagent/compile_pi.go`, `internal/subagent/compile_codex.go`, `internal/subagent/compile_test.go`, `assets/subagents/flowforge-frontend-reviewer.md`, `assets/agents/standards.md`, `assets/agents/issue-tracker.md`, `assets/pi/flowforge.ts`, `ff-wiki/CONTEXT.md`（外加 `make sync-assets` 自动同步的 `internal/command/assets/`，其处于 `.gitignore` 不入库）

## Done and verify

- `AGENTS.md` 三段保留与托管 `.gitignore` 补齐且无重复头：`GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run "TestApplyAgentsBlock|TestUpgradeSyncManagesGitignore|TestEnsureDeployArtifactGitignore|TestGitignore"` — 全部通过。
- `review-read-only` 在 PI/Codex 编译为只读且冻结基准未破：`GOPROXY=https://goproxy.cn,direct go test -v ./internal/subagent` — 全部通过。
- `assets/pi/flowforge.ts` 默认 `docsDir` 返回 `ff-wiki`：用 `node` 直接验证 `readFlowForgeConfig` 对缺失文件与无 `docs_dir` 配置均返回 `ff-wiki`（或 `grep` + `node --experimental-strip-types` / TS 表达式执行验证），且显式配置 `docs_dir: custom` 返回 `custom`。
- 嵌入资产同步与全量回归：`make sync-assets && GOPROXY=https://goproxy.cn,direct go test ./internal/...` — 0 失败，`diff -rq assets internal/command/assets` 无差异。

### Verification schedule

本票 5 项 Changes 组成 1 个连续实现组：按序完成 Changes 1–5（含 `make sync-assets`）后，在组末集中执行 `GOPROXY=https://goproxy.cn,direct go test -v ./internal/subagent`、`GOPROXY=https://goproxy.cn,direct go test -v ./internal/command`、`readFlowForgeConfig` 默认值实测、`diff -rq assets internal/command/assets` 与全量 `GOPROXY=https://goproxy.cn,direct go test ./internal/...`；所有验证结果记录在本票 Implementation note 与最终 Completion evidence 中。

---

## Execution detail

### Verified contracts

- `internal/command/assets_deploy.go:165-199` 的 `applyAgentsBlock` 在第 184–188 行仅拼接 `content[:firstStart]` 与 `wrappedBlock`，丢失 `content[lastEnd+len(endMarker):]`；修正时保留非空 `after` 并规范分隔空行。
- `internal/command/assets_deploy.go:74-131` 的 `managedDeployArtifactEntries` 当前有 8 条，缺少 `.flowforge/test-author-grants/` 与 `.flowforge/model-set.active`；`ensureDeployArtifactGitignore` 第 123 行每次存在 `missing` 都会无条件追加 `gitignoreBlockMarker`，当 `.gitignore` 已有该标记行时应将 `missing` 插入现有标记块下而非追加第二个标记头。
- `internal/command/init_test.go:18-27` 的 `wantManagedGitignoreEntries` 镜像了 `managedDeployArtifactEntries`，需同步加入 `.flowforge/test-author-grants/` 与 `.flowforge/model-set.active`。
- `internal/subagent/compile_pi.go:50` 与 `internal/subagent/compile_codex.go:15` 仅判断 `def.Permission == "read-only"`，漏判 `assets/subagents/flowforge-frontend-reviewer.md:8` 的 `permission: review-read-only`；`internal/subagent/compile_test.go:497` 的 `TestDefaultCompilationFrozenBeforeModelReasoning` 冻结了 `read-only` 与 `workspace-write` 的字节级输出，不得破坏。
- `assets/subagents/flowforge-frontend-reviewer.md:11,32,41-42` 当前仍写 `returns_to: [flowforge-reviewer]` 与 `aggregation and fix planning stay with the two-axis reviewer of record`，需对照 `assets/subagents/flowforge-reviewer.md:11-43` 对齐为主会话 Owner 只读叶子语义。
- `assets/pi/flowforge.ts:74,94` 当前硬编码回退 `"docs"`，而 `internal/config/config.go:18` 已使用 `DefaultDocsDir = "ff-wiki"`。
- `assets/agents/standards.md:45` 与 `assets/agents/issue-tracker.md:67` 当前写 `standards: none found per guide`，需改为推荐 `standards: none found` 并注明旧写法继续兼容。
- 验证调度：1 个连续组（Changes 1–5），组末集中执行上述测试、TS 默认值实测、`diff -rq assets internal/command/assets` 与全量 `go test ./internal/...`。

### Execution scenarios

- **Success — `AGENTS.md` 三段保留**：原文件包含顶部项目说明 + 受管区块 + 底部补充说明，调用 `applyAgentsBlock` 后中间区块更新，顶部与底部文本完整保留且多次调用幂等。
- **Failure / Counterexample — 仅截断回归检测**：若实现遗漏 `content[lastEnd+len(endMarker):]`，三段保留测试必须失败捕获。
- **Success — `.gitignore` 增量追加无重复头**：对已含旧 8 条和 1 个 `# flowforge: managed deploy artifacts (per-machine)` 注释头的 `.gitignore` 执行 `ensureDeployArtifactGitignore`，补齐新增 2 条且注释头计数仍严格为 1。
- **Success — `review-read-only` 只读编译**：编译 `flowforge-frontend-reviewer.md` 为 PI（含 `tools: [read, grep, find, ls]`）与 Codex（含 `sandbox_mode = "read-only"`）；对照 `workspace-write` 角色在 Codex 仍为 `sandbox_mode = "workspace-write"` 且 PI 无只读白名单。
- **Success — PI 扩展默认目录**：`readFlowForgeConfig` 读取不存在的路径或不含 `docs_dir` 的 YAML 返回 `docsDir === "ff-wiki"`；读取含 `docs_dir: custom-wiki` 的 YAML 返回 `"custom-wiki"`。

### Expected tests

- `GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run "TestApplyAgentsBlock|TestUpgradeSyncManagesGitignore|TestEnsureDeployArtifactGitignore|TestGitignore"` — 覆盖 Done item 1。
- `GOPROXY=https://goproxy.cn,direct go test -v ./internal/subagent` — 覆盖 Done item 2（含 `review-read-only` 新用例与既有冻结测试全绿）。
- `node` 实测 `assets/pi/flowforge.ts` 的 `readFlowForgeConfig` 缺失文件/缺键/显式键三种情况 — 覆盖 Done item 3（若环境 node 不支持直接 import TS，可用 `node -e` 加载或验证函数逻辑，记录精确命令与输出）。
- `make sync-assets && diff -rq assets internal/command/assets && GOPROXY=https://goproxy.cn,direct go test ./internal/...` — 覆盖 Done item 4 全量同步与回归。

### Generated artifacts

- `assets/`（producer：`assets/subagents/flowforge-frontend-reviewer.md`、`assets/agents/{standards,issue-tracker}.md`、`assets/pi/flowforge.ts`）→ `make sync-assets` → `internal/command/assets/`（consumer：`internal/command` `//go:embed all:assets`）。断言：`diff -rq assets internal/command/assets` 返回 0 且 `go test ./internal/command` 全绿。

### Conventions

- must 保持 `ff-wiki/CONTEXT.md` 中 `Permission label` 词条与编译层实际只读行为一致 — [CONTEXT.md](../../../../../CONTEXT.md#glossary)
- `assets/subagents/flowforge-frontend-reviewer.md` 修改后需保持 frontmatter 字段名与 `internal/subagent` 解析器兼容，并通过 `internal/command/subagent_source_test.go` 与 `internal/command/assets_deploy_test.go` 指针检查。

## Implementation note

### Phase 0 — Execution confirmation

- **本轮执行的验证组**：`### Verification schedule` 公布的唯一连续组「Changes 1–5 组成 1 个连续实现组，组末集中验证」。公布命令与预期结果：`go test -v ./internal/command -run "TestApplyAgentsBlock|TestUpgradeSyncManagesGitignore|TestEnsureDeployArtifactGitignore|TestGitignore"` 全通过（三段保留 + `.gitignore` 增量无重复头）；`go test -v ./internal/subagent` 全通过（`review-read-only` 只读编译 + 冻结基准不破）；`node` 实测 `readFlowForgeConfig` 三情况；`make sync-assets && diff -rq assets internal/command/assets` 空输出；`go test ./internal/...` 0 失败。
- **回退（失败）条件**：组内任一公布命令非 0 退出；`Verified contracts` 给出的行号/符号与当前源码不符（以源码为准、不改写语义）；需要改动 `Constraints` 之外的文件；`TestDefaultCompilationFrozenBeforeModelReasoning` 的既有断言需放宽或删除；需要做责任/接口/接缝层面的设计判断；需要触碰 `internal/subagent/compile_pi_test.go`（不在 Write set、不在 grant paths）。
- **写集**：`internal/command/assets_deploy.go`, `internal/command/init_test.go`, `internal/command/assets_deploy_test.go`, `internal/subagent/compile_pi.go`, `internal/subagent/compile_codex.go`, `internal/subagent/compile_test.go`, `assets/subagents/flowforge-frontend-reviewer.md`, `assets/agents/standards.md`, `assets/agents/issue-tracker.md`, `assets/pi/flowforge.ts`, `ff-wiki/CONTEXT.md`（外加 `make sync-assets` 产物 `internal/command/assets/`，处于 `.gitignore` 不入库）。
- **预设测试不可改**：`TestDefaultCompilationFrozenBeforeModelReasoning`（`compile_test.go:497`）的 8 条字节级期望；`internal/subagent/compile_pi_test.go` 整文件（不在 Write set）。
- **例外**：无未覆盖 Change；无提议复用；本轮重新核对的仓库事实为 `Verified contracts` 的行号与符号（`applyAgentsBlock` 原 165–199 行、`managedDeployArtifactEntries` 原 8 条、`compile_pi.go:50` / `compile_codex.go:15` 的 `== "read-only"`、`flowforge.ts:74/94` 的 `"docs"`、`standards.md:45` / `issue-tracker.md:67` 的旧写法），全部与源码一致。
- **测试授权**：`flowforge_test_authority` 首次返回 `grant.status = "missing"`，经 `contact_supervisor` 上报后主会话为 instanceId `b55fbf32-4031-41c1-bb64-2a0b13c0d0e4` 签发 grant（role: refine，expiresAt 2026-12-02T06:04:55Z）；复核 `grant.status = "valid"`，paths 恰为 `internal/command/init_test.go`、`internal/command/assets_deploy_test.go`、`internal/subagent/compile_test.go`。

### 完成情况

Changes 1–5 全部完成并勾选，无未完成项、无 design return。

### 验证组执行记录（本票唯一连续组：Changes 1–5 组末集中验证）

| # | 命令 | 退出码 | 结果摘要 |
|---|---|---|---|
| 1 | `GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run "TestApplyAgentsBlock\|TestUpgradeSyncManagesGitignore\|TestEnsureDeployArtifactGitignore\|TestGitignore"` | 0 | 5 个顶层测试全 PASS：`TestApplyAgentsBlockPreservesUserContentOutsideBlock`（4 子用例 `before_and_after` / `after_only` / `before_only` / `neither`）、`TestGitignoreAppendIsIdempotentAndPreservesUserContent`、`TestEnsureDeployArtifactGitignoreInsertsIntoExistingBlock`、`TestUpgradeSyncManagesGitignore`、`TestGitignoreTrackedArtifactGuidance`；`ok flowforge/internal/command 0.075s` |
| 2 | `GOPROXY=https://goproxy.cn,direct go test -v ./internal/subagent` | 0 | 19 个顶层 PASS / 31 个 PASS（含子测试）/ 0 FAIL；含新增 `TestIsReadOnlyPermissionMatchesBothLabels`、`TestFrontendReviewerCompilesReadOnly`，以及既有 `TestDefaultCompilationFrozenBeforeModelReasoning` 8 子用例全 PASS（字节级冻结未破）；`ok flowforge/internal/subagent 0.017s` |
| 3 | `node --experimental-strip-types /tmp/ff-02-driver.ts` | 0 | `CASE missing-file: docsDir="ff-wiki"` / `CASE no-docs-dir-key: docsDir="ff-wiki"` / `CASE explicit-docs-dir: docsDir="custom-wiki"` / `CASE empty-docs-dir: docsDir="ff-wiki"`（空值回退也已对齐） |
| 4 | `make sync-assets && diff -rq assets internal/command/assets` | 0 | `rm -rf internal/command/assets` / `cp -R assets internal/command/assets`；`diff -rq` 空输出，`DIFF_EXIT=0` |
| 5 | `GOPROXY=https://goproxy.cn,direct go test ./internal/...` | 0 | `ok flowforge/internal/command 2.964s` / `ok flowforge/internal/config 0.030s` / `ok flowforge/internal/subagent 0.020s` / `ok flowforge/internal/tracker 0.698s` / `ok flowforge/internal/update 0.602s`；0 FAIL |
| 6 | `GOPROXY=https://goproxy.cn,direct go test -v ./internal/command`（全包补跑） | 0 | 174 个 `--- PASS`、0 FAIL；`TestSubagentSourceFilesExist` / `TestSubagentSourceFrontmatterValid` / `TestSubagentSourceDefaultSkillResolves` / `TestSubagentSourceHasFiveSections` 全 PASS（`frontend-reviewer` frontmatter 与解析器兼容）；`go test -v ./internal/command -run "TestSubagentSource"` exit 0 |
| 7 | 真实二进制端到端（`go build -o /tmp/ff-02 ./cmd/flowforge`，在 `/tmp/ff-02-proj` 与 `/tmp/ff-02-inc` 两个临时项目里 `init` + `agents deploy`） | 0 | `.pi/agents/flowforge-frontend-reviewer.md` 含 `tools:` / `- read` / `- grep` / `- find` / `- ls`；`.codex/agents/flowforge-frontend-reviewer.toml` 含 `sandbox_mode = "read-only"`；对照 `flowforge-implementer` 的 PI 产物 `tools:` 计数为 0（可写角色未被误限）；增量场景（预置旧 8 条 + 标记头）运行 `init` 后新增两条紧跟标记块，`MARKER_COUNT=1` |
| 8 | `golangci-lint run ./internal/subagent/... ./internal/command/...` | 1（lint 有历史命中，非失败判定） | 改前基线 31 issues（errcheck 19 / ineffassign 1 / staticcheck 7 / unused 4）；改后同为 31 issues、同样分布，新增命中 0（本票触碰文件仅剩 `assets_deploy.go` 的 5 条既有 errcheck 与 `compile_codex.go` 的 3 条既有 QF1012，皆在基线内） |
| 9 | `gofmt -l` 于本票 6 个 Go 文件 | 0 | 空输出（格式合规） |
| 10 | `/tmp/ff-02 assets verify` | 0 | 51 current / 2 drifted / 1 project-owned。`drifted` 的两个是本仓库自身的 `ff-wiki/agents/{standards,issue-tracker}.md` 部署副本（由 `flowforge agents deploy` 生成，属 per-machine 部署产物，不入库、不在本票 Write set），本票只改 `assets/` 源；未采取动作，见下节。 |

### readFlowForgeConfig 实测命令全文

由于 `assets/pi/flowforge.ts` 顶层 `import { Type } from "@sinclair/typebox"`（harness 运行时注入，裸 node 导入会 ERR_MODULE_NOT_FOUND），采用「逐字抽取函数体 + `node --experimental-strip-types` 运行」的方式，未重写被测逻辑：

```bash
# 1) 从 assets/pi/flowforge.ts 逐字抽取 interface + unquote + readFlowForgeConfig
python3 - <<'PY'
import pathlib
src = pathlib.Path("assets/pi/flowforge.ts").read_text()
def block(start, end_anchor="\n}\n"):
    i = src.index(start); j = src.index(end_anchor, i); return src[i:j+3]
out = block("interface FlowForgeProjectConfig") + "\n" + block("function unquote") + "\n" + block("export function readFlowForgeConfig") + "\n"
pathlib.Path("/tmp/ff-02-readcfg.ts").write_text('import { readFileSync } from "node:fs";\n' + out)
PY
# 2) 四情况驱动（缺失文件 / 无 docs_dir 键 / docs_dir: custom-wiki / docs_dir: ""）
node --experimental-strip-types /tmp/ff-02-driver.ts
```

输出：`CASE missing-file: docsDir="ff-wiki"` / `CASE no-docs-dir-key: docsDir="ff-wiki"` / `CASE explicit-docs-dir: docsDir="custom-wiki"` / `CASE empty-docs-dir: docsDir="ff-wiki"`，exit 0。

### 修改文件清单

- `internal/command/assets_deploy.go` — `applyAgentsBlock` 保留末尾用户内容（`before`/`after` 非空段以空行拼接，`after` 为空才补尾随 `\n`）；`managedDeployArtifactEntries` 新增 `.flowforge/model-set.active`、`.flowforge/test-author-grants/`（`.flowforge/config.yaml` 仍为单文件条目，未引入 `.flowforge/` 整目录忽略）；`ensureDeployArtifactGitignore` 在已存在标记行时把 `missing` 插入该块内而非再写一个标记头。
- `internal/command/assets_deploy_test.go` — 新增 `TestApplyAgentsBlockPreservesUserContentOutsideBlock`（4 边界 + 每种形态幂等）与 `readFileString` 辅助。
- `internal/command/init_test.go` — `wantManagedGitignoreEntries` 同步两条新条目；新增 `TestEnsureDeployArtifactGitignoreInsertsIntoExistingBlock`（预置旧 8 条 + 标记头 → 补齐 + 标记头计数严格 1 + 用户内容逐字保留 + 托管条目仍在块内 + 重复调用幂等）。
- `internal/subagent/compile_pi.go` — 新增共享 `isReadOnlyPermission`（`read-only` || `review-read-only`）并用于只读工具白名单判定。
- `internal/subagent/compile_codex.go` — 改用 `isReadOnlyPermission` 决定 `sandbox_mode`。
- `internal/subagent/compile_test.go` — 新增 `TestIsReadOnlyPermissionMatchesBothLabels` 与 `TestFrontendReviewerCompilesReadOnly`（PI 白名单 + Codex 只读 + 可写角色反例）；`TestCompilePiFields` 第 407 行判定由 `def.Permission == "read-only"` 改为 `isReadOnlyPermission(def.Permission)`（见下节）。
- `assets/subagents/flowforge-frontend-reviewer.md` — `returns_to` 改为 `[flowforge-implementer, flowforge-architect]`；Identity / Non-negotiables / Workflow Position / Result Contract 对齐「主会话是 workflow owner、本角色是只读叶子、只返回带引用发现、不写文件、不规划 Fix、不派发其他角色」；frontmatter 字段名未变。
- `assets/agents/standards.md` — 推荐写法改为 `standards: none found` 并注明旧写法兼容。
- `assets/agents/issue-tracker.md` — 同上（`Standards marker states and frontier exclusion` 段）。
- `assets/pi/flowforge.ts` — `readFlowForgeConfig` 的 `docsDir` 初始默认值与空值回退 `"docs"` → `"ff-wiki"`（2 处）。
- `ff-wiki/CONTEXT.md` — `Permission label` 词条改写为 `read-only` 与 `review-read-only` 均触发编译层只读限制。
- `internal/command/assets/` — `make sync-assets` 产物，`.gitignore` 覆盖，不入库。

### 对既有测试期望的唯一改动（逐字记录）

`internal/subagent/compile_test.go:407`（`TestCompilePiFields`）：

- 改前：`if def.Permission == "read-only" {`（要求「只有 read-only 才有 tools 白名单，其他一律不得有」）
- 改后：`if isReadOnlyPermission(def.Permission) {`

原因：该断言的 else 分支是 `else if hasTools { t.Errorf("unexpected tools allowlist") }`，而本票让 `flowforge-frontend-reviewer`（`permission: review-read-only`）开始编译出只读白名单，旧判定必然报 `CompilePi(flowforge-frontend-reviewer): unexpected tools allowlist [read grep find ls]`。改动只把该测试自己的分类条件换成生产代码引入的同一个共享判定函数，断言的强度（只读角色必须有 4 条白名单且 `tools[0] == "read"`；非只读角色必须没有白名单）完全未放宽、未删除。仅此 1 行，未涉及 `frontend-reviewer` 之外的期望。

`TestDefaultCompilationFrozenBeforeModelReasoning`（`compile_test.go:497`）**未改动任何一行**：它的 8 条用例只覆盖 `read-only` 与 `workspace-write` 两种 permission，对 `isReadOnlyPermission` 的求值结果与旧代码完全一致（`read-only` → true，`workspace-write` → false），8 个子用例全 PASS 可证字节级冻结未破。

### write-set 合规声明

All modifications within write set。逐项核对：commit `466c618` 含 12 个文件 —— 票面 `Write set:` 列出的 11 个源码/资产文件（`internal/command/assets_deploy.go`、`internal/command/init_test.go`、`internal/command/assets_deploy_test.go`、`internal/subagent/compile_pi.go`、`internal/subagent/compile_codex.go`、`internal/subagent/compile_test.go`、`assets/subagents/flowforge-frontend-reviewer.md`、`assets/agents/standards.md`、`assets/agents/issue-tracker.md`、`assets/pi/flowforge.ts`、`ff-wiki/CONTEXT.md`）加本票面 `02-assets-deploy-and-readonly-boundary.md`（证据与 Implementation note），无写集外文件；`internal/command/assets/` 已被 `.gitignore` 覆盖（`git status` 未出现）；未修改 `internal/subagent/compile_pi_test.go`（不在 Write set / 不在 grant paths，且实测无需改动）；未修改 `internal/command/output_budget_test.go`、`closed/`、`parser-prototype`，未调用 `flowforge-review`，未改 `**Status:**`，未写 Completion evidence，未 push。

### 观察（不在本票范围，未采取动作）

1. `flowforge assets verify` 报本仓库自身 `ff-wiki/agents/{standards,issue-tracker}.md` 为 `drifted`：这两个是该仓库已部署的 per-machine 副本，本票只改 `assets/` 源，重新部署由 `flowforge agents deploy` / `upgrade` 在需要时完成，属部署动作而非本票写集。若需消除 drift，应另票或在合并后于仓库内跑一次 `agents deploy`（会改写 `ff-wiki/agents/`，超出本票 Write set）。
2. `internal/subagent/compile_codex.go:21-23` 的 3 条 `QF1012`（`WriteString(fmt.Sprintf(...))`）是基线既有命中；本票只改第 15 行判定，未顺手重构，以免把范围外债务混入 diff。
3. `golangci-lint` 全量命中数改前改后均为 31（分布一致），新增命中 0。

### 临时产物清理

`/tmp/ff-02`、`/tmp/ff-02-driver.ts`、`/tmp/ff-02-readcfg.ts`、`/tmp/ff-02-proj/`、`/tmp/ff-02-inc/` 为本轮验证产物，已在验证完成后删除（见回执）。

### Fix 6 执行记录（执行确认：只改 `internal/command/init_test.go` 的 `TestEnsureDeployArtifactGitignoreInsertsIntoExistingBlock` 一个测试函数，不改生产代码，不动 Changes 1–5）

**改动点**（diff 仅此文件：+16/−6）
1. 测试函数文档注释：`preserves user rules written before the block verbatim` → `preserves user rules written before and after the block verbatim`。
2. 种子末尾追加尾部用户规则：`.flowforge/config.yaml\n" + "\n# user tail rule\ndist/\n"`（marker 块之后首次出现用户内容）。
3. 弱断言替换为两个边界判定：`blockStart := strings.Index(content, marker)`、`tailStart := strings.Index(content, "# user tail rule")`；先 `t.Fatalf` 校验 `blockStart >= 0` 与 `tailStart > blockStart`（尾部用户规则必须逐字保留在块之后），再对 `wantManagedGitignoreEntries` 每个条目断言 `blockStart < idx < tailStart`，失败时打印 `idx/blockStart/tailStart` 与全文；原注释「no user rule may sit between the header and a managed entry」改为「managed entries must sit between the header and the trailing user rule」。
4. 未改动：marker 计数严格 1、`gitignoreLineCounts` 各条目计数 1、`HasPrefix(content, "# user ignore rules\nnode_modules/\n")` 前缀逐字、第二次 `ensureDeployArtifactGitignore` 的 `bytes.Equal` 幂等；未改 `gitignoreLineCounts`、`wantManagedGitignoreEntries`、生产代码、其他测试。

**seed 字面量（完整）**
```go
seed := "# user ignore rules\nnode_modules/\n\n" +
	"# flowforge: managed deploy artifacts (per-machine)\n" +
	".flowforge/agent-model-state.json\n" +
	".claude/agents/\n" +
	".opencode/agent/\n" +
	".codex/agents/\n" +
	".pi/agents/\n" +
	".pi/extensions/\n" +
	".agents/\n" +
	".flowforge/config.yaml\n" +
	"\n# user tail rule\ndist/\n"
```

**期望 content 形态**（由 `assets_deploy.go:126-137`「插在 marker 行之后、原有条目之前」语义推导，测试实测通过）：`# user ignore rules` → `node_modules/` → 空行 → marker 头 → **missing 2 条**（`.flowforge/model-set.active`、`.flowforge/test-author-grants/`）→ **旧 8 条**（`.flowforge/agent-model-state.json`…`.flowforge/config.yaml`）→ 空行 → `# user tail rule` → `dist/` → 结尾 `\n`（marker 计数 1、10 条目各 1 行）。同种子复算索引：`blockStart=35`、`tailStart=289`。

**被否决方案必失败的只读推演**（未改 `assets_deploy.go`，只用同一 seed 复算索引）：若把 `missing` 追加到文件末尾（设计 2.2 明确否决的「跳过重复标记头、新条目追加到 EOF」），则 `blockStart=35`、`tailStart=230`，两条新条目索引为 `idx(.flowforge/model-set.active)=253`、`idx(.flowforge/test-author-grants/)=281`，均 `> tailStart`，故新断言 `blockStart < idx < tailStart` 必失败并打印全文；旧断言 `idx < blockStart` 对此仍成立（不报错）——即该方案加固前通过、加固后必然被抓。

**3 条验证结果（各执行一次）**
- 验证 1：`GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run "TestEnsureDeployArtifactGitignore|TestGitignore|TestApplyAgentsBlock|TestUpgradeSyncManagesGitignore"` → exit 0；PASS：`TestApplyAgentsBlockPreservesUserContentOutsideBlock`（4 子用例）、`TestGitignoreAppendIsIdempotentAndPreservesUserContent`、`TestEnsureDeployArtifactGitignoreInsertsIntoExistingBlock`、`TestUpgradeSyncManagesGitignore`、`TestGitignoreTrackedArtifactGuidance`；`ok flowforge/internal/command 0.119s`。
- 验证 2：`golangci-lint run ./internal/command/... 2>/dev/null | grep -c "init_test.go"` → 输出 `0`（`init_test.go` 零命中；`grep` 无匹配故管道末命令 exit 1，计数为本条断言依据）。
- 验证 3：`GOPROXY=https://goproxy.cn,direct go test ./internal/...` → exit 0，5 ok / 0 FAIL（`internal/command` 2.958s、`internal/config`、`internal/subagent`、`internal/tracker` 0.647s、`internal/update`；`internal/version` 无测试文件）。
- 附加：`gofmt -l internal/command/init_test.go` 无输出。

**write-set 合规**：本次 diff 仅 `internal/command/init_test.go`（`git diff --stat` = 1 file changed，16 insertions(+)，6 deletions(-)）+ 本票面文本（证据与本节）；未改 `internal/command/assets_deploy.go` 或其他生产代码、未改 Changes 1–5 产物、未触碰 `.flowforge/`、未改 `**Status:**`、未调用 review、未 push。测试写保护：`flowforge_test_authority` 在 grant `status=valid`（role `refine`，paths `["internal/command/init_test.go"]`）后才修改该文件。

## Completion evidence

- 交付行为：`applyAgentsBlock` 刷新受管区块时完整保留 `<!-- FLOWFORGE:START -->` 之前与 `<!-- FLOWFORGE:END -->` 之后的用户内容（4 种边界 + 幂等），无标记/文件不存在分支语义不变；托管 `.gitignore` 新增 `.flowforge/model-set.active` 与 `.flowforge/test-author-grants/`（`.flowforge/config.yaml` 保持单文件、未引入 `.flowforge/` 整目录忽略），已有 marker 时缺失条目插入现有块且 marker 严格 1 个；`internal/subagent` 新增共享 `isReadOnlyPermission`，`review-read-only` 在 PI 编译为 `tools: [read, grep, find, ls]`、Codex 为 `sandbox_mode = "read-only"`，`workspace-write` 不受影响；`flowforge-frontend-reviewer.md` 与 `ff-wiki/CONTEXT.md` Permission label 对齐「主会话 Owner、只读叶子、不规划 Fix」契约（`returns_to: [flowforge-implementer, flowforge-architect]`）；受管文档统一推荐 `standards: none found` 并注明旧写法兼容；`assets/pi/flowforge.ts` 默认与空值回退 `docsDir` 改为 `ff-wiki`；`make sync-assets` 后 `diff -rq assets internal/command/assets` 空输出。
- 命令与结果（Implementation note + 主会话独立复跑）：`go test -v ./internal/command -run "TestApplyAgentsBlock|TestUpgradeSyncManagesGitignore|TestEnsureDeployArtifactGitignore|TestGitignore"` exit 0（5 顶层测试含 4 边界子用例）；`go test -v ./internal/subagent` exit 0（19 顶层 / 31 含子测试；`TestDefaultCompilationFrozenBeforeModelReasoning` 零 diff 全绿）；`node --experimental-strip-types` 实测 `readFlowForgeConfig` 4 组（缺失文件 / 无键 / 显式键 / 空值 → `ff-wiki` / `ff-wiki` / `custom-wiki` / `ff-wiki`）；`make sync-assets && diff -rq` exit 0；真实二进制 `init && agents deploy` 端到端验证 PI 审查角色只读白名单与 Codex `read-only`、增量 gitignore 场景 `MARKER_COUNT=1`；`go test ./internal/...` 5 ok / 0 FAIL；`golangci-lint ./internal/subagent/... ./internal/command/...` 基线 31 = HEAD 31。
- 双轴与处置（Round 1，reviewer `flowforge-reviewer`）：Spec 轴 2.1–2.4 与受管文档/角色契约全部对齐，1 项 Minor——`TestEnsureDeployArtifactGitignoreInsertsIntoExistingBlock` 弱断言（`idx < blockStart`）无法区分设计 2.2 否决的「追加到文件末尾」方案 → Fix Change 6 已执行（种子追加尾部用户规则，断言 `blockStart < idx < tailStart`），主会话变异测试证实被否决方案现在必然失败（`idx=254/282 > tailStart=230`）；Standards 轴 1 项 Minor——Implementation note 陈旧 SHA `492b5ae` → 主会话更正为 `466c618`；1 项 Note——`assets_deploy.go` 三次 `strings.Split` 可复用 → authority-owned disposition：记录不处理。无 Design return、无 Repair ticket。
- 偏差与处置：无写集补充（grant 恰覆盖 Write set 内 3 个测试文件；`compile_pi_test.go` 虽存在但不在写集，经核实无需改动）。范围外观察记录：本仓根 `.gitignore` 的 `.flowforge/` 整目录忽略与双 marker 头为历史状态；`flowforge.ts` `unquote` 对 `docs_dir: ""  # c` 的行为为基线既有。
- 实现引用：commit `466c618`（Changes 1–5，12 文件）、`d1cba16`（Round 1 记录 + Fix 6 创建）、`3c04dc9`（Fix 6）；变更集 `12f3b17..3c04dc9`。

## Review rounds

### Round 1

- Fixed point: `466c618`（单次实现提交；变更集 `12f3b17..466c618`，12 个文件 +431/−28）
- Fix verification: 已执行（Fix 6 后）—— `GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run "TestEnsureDeployArtifactGitignore|TestGitignore|TestApplyAgentsBlock|TestUpgradeSyncManagesGitignore"` → exit 0（5 个 PASS：`TestApplyAgentsBlockPreservesUserContentOutsideBlock`（4 子用例）、`TestGitignoreAppendIsIdempotentAndPreservesUserContent`、`TestEnsureDeployArtifactGitignoreInsertsIntoExistingBlock`、`TestUpgradeSyncManagesGitignore`、`TestGitignoreTrackedArtifactGuidance`；`ok flowforge/internal/command 0.119s`）；`golangci-lint run ./internal/command/... | grep -c "init_test.go"` → `0`（`init_test.go` 零命中，全量命中与基线 31 持平、零新增）；`GOPROXY=https://goproxy.cn,direct go test ./internal/...` → exit 0，5 ok / 0 FAIL。详见 Implementation note「Fix 6 执行记录」。
- Standards:
  - [Minor] 票面 Implementation note「write-set 合规声明」引用 `492b5ae`，主会话 `git log 12f3b17..466c618` 确认范围内仅 `466c618` 一个提交且 `492b5ae` 不可达（陈旧值）→ 主会话已更正为 `466c618`（票面文本修正，非 Fix Change）。
  - [Note] `assets_deploy.go:108,124,132` 三次 `strings.Split(content, "\n")` 可复用——smell baseline 判断项，不引入 errcheck/govet 风险 → authority-owned disposition：记录，不在本票处理。
  - 写集合规：主会话 `git diff --name-only 12f3b17..466c618` ⊆ 票面 Write set（12 文件 = Write set 11 项 + 票面自身）；未触碰 `closed/`、`parser-prototype`、票 01 已交付文件、`.flowforge/`。
  - assets/ 边界：reviewer 与主会话各自独立 grep `10.11.12.20|/vol3/|/Users/qiangbi|410de0de|362ff5b9|MacBook|NUC|fnOS` 于 `assets/` 与 `internal/command/assets/`，两处均零命中；`make sync-assets` 后 `diff -rq` 空输出、无嵌套 `assets/assets`。
  - ADR 0002：`.flowforge/config.yaml` 保持单文件条目，新增 `.flowforge/model-set.active` 与 `.flowforge/test-author-grants/`，未引入 `.flowforge/` 整目录忽略。
  - 测试质量：`TestApplyAgentsBlockPreservesUserContentOutsideBlock` 四边界各做完整字符串相等 + `stale block` 残留检查 + 每形态二次调用幂等；`TestIsReadOnlyPermissionMatchesBothLabels` 2 正例 + 7 反例；`TestFrontendReviewerCompilesReadOnly` PI `tools` 数组逐项相等、Codex 精确含 `sandbox_mode = "read-only"`；`compile_test.go:404` 唯一期望改动（`isReadOnlyPermission(def.Permission)`）未放宽非只读角色的 `unexpected tools allowlist` 断言。
  - 冻结测试：主会话 `git diff -U0` 确认 `TestDefaultCompilationFrozenBeforeModelReasoning`（基线 497–530 行）零 diff；`compile_test.go` 两个 hunk 分别在 `:404`（期望更新）与 `:528+`（纯新增测试）。
  - lint：`golangci-lint run ./internal/subagent/... ./internal/command/...` 基线 31 = HEAD 31，零新增。
- Spec:
  - 2.1 `assets_deploy.go:215-228` before/after 提取、`"\n\n"` 拼接、after 为空补 `"\n"`，与设计逐字一致；文件不存在分支（`:197-199`）与无标记追加分支（`:231-238`）语义未变（主会话 diff 确认 `applyAgentsBlock` 仅一个 hunk `@@ -185,3 +211,20`）。
  - 2.2 新条目准确；`assets_deploy.go:130-137` 在 `lines[:blockLine+1]` 后、`lines[blockLine+1:]` 前插入 missing，与设计「插入现有块紧随 header 之后」字面一致。**[Minor] Spec-1**：`init_test.go:192-197` 断言 `idx < blockStart` 仅排除「条目在 marker 之前」，种子在 marker 后无用户内容，故设计 2.2 明确否决的「追加到文件末尾」替代方案仍会通过——生产代码正确但测试未钉住行为 → Fix Change 6。
  - 2.3 `isReadOnlyPermission` 同时命中 `read-only`/`review-read-only`，PI 白名单 `[read, grep, find, ls]`、Codex `sandbox_mode = "read-only"`，`workspace-write` 角色不受影响；`compile_pi.go`/`compile_codex.go` 两处均改调用共享函数。
  - 2.4 `flowforge.ts:74,94` 默认值与空值回退均 `"ff-wiki"`，显式 `docs_dir` 以配置为准；Implementation note 记录 node 实测 4 组输出（缺失文件 / 无键 / 显式键 / 空值 → `ff-wiki`/`ff-wiki`/`custom-wiki`/`ff-wiki`）。
  - 受管文档：`standards.md:45`、`issue-tracker.md:67` 推荐 `standards: none found` 并注明旧写法兼容；`assets/skills/flowforge-plan`、`flowforge-implement` 未改。
  - 角色契约：`flowforge-frontend-reviewer.md` 保留 `permission: review-read-only`，`returns_to: [flowforge-implementer, flowforge-architect]`，正文「主会话为工作流 Owner、只读叶子返回带引用发现、不规划 Fix」；仅 2 处 `flowforge-reviewer` 提及均为范围说明/词汇共享，非回传声明；`CONTEXT.md` Permission label 词条与编译语义一致。
- Fix changes: 6（Round 1，测试加固）
- Design returns: none
- Repair: none
- Counts: review invocations 1 / Fix batches dispatched 1 / recurrences of the same problem 0
- 范围外观察（reviewer，记录不处理）：本仓根 `.gitignore:10` 整目录忽略 `.flowforge/` 与 `:58`/`:66` 两个托管 marker 头为本票之前的历史状态；`flowforge.ts` 的 `unquote` 对 `docs_dir: ""  # c` 返回字面引号为基线既有行为。
- 结论: PASS with Minor — 无 Blocker、无 Major；Fix 6 为测试加固，执行并复验后即可收口。
