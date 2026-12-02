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
**Status:** open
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

- [ ] 1. 在 `internal/command/assets_deploy.go` 中修复 `applyAgentsBlock`，使替换 `<!-- FLOWFORGE:START -->` 到 `<!-- FLOWFORGE:END -->` 区块时保留结束标记后的全部用户内容（覆盖前后均有内容、仅后有内容、仅前有内容与均为空 4 种边界），并在 `internal/command/init_test.go`（或 `assets_deploy_test.go`）新增单元测试。
- [ ] 2. 在 `internal/command/assets_deploy.go` 的 `managedDeployArtifactEntries` 新增 `.flowforge/test-author-grants/` 与 `.flowforge/model-set.active`（保持 `.flowforge/config.yaml` 单文件忽略，不整目录忽略 `.flowforge/`）；修改 `ensureDeployArtifactGitignore` 在已存在 `gitignoreBlockMarker` 行时把缺失条目紧跟现有托管块插入而不重复写注释头；同步更新 `internal/command/init_test.go` 的 `wantManagedGitignoreEntries` 并新增二次增量追加无重复注释头测试。
- [ ] 3. 在 `internal/subagent` 新增共享辅助函数 `isReadOnlyPermission(perm string) bool`（同时匹配 `"read-only"` 与 `"review-read-only"`），在 `compile_pi.go` 与 `compile_codex.go` 中调用；在 `internal/subagent/compile_test.go` 新增断言验证 `flowforge-frontend-reviewer`（`review-read-only`）在 PI 编译出只读 `tools` 白名单、在 Codex 编译出 `sandbox_mode = "read-only"`，同时保持 `TestDefaultCompilationFrozenBeforeModelReasoning` 全绿。
- [ ] 4. 更新 `assets/subagents/flowforge-frontend-reviewer.md` 对齐主会话 Owner 契约（不再声明回传给 `flowforge-reviewer` 聚合），更新 `ff-wiki/CONTEXT.md` 的 `Permission label` 词条写明 `read-only` 与 `review-read-only` 均触发编译层只读限制；更新 `assets/agents/standards.md` 与 `assets/agents/issue-tracker.md` 统一推荐 `standards: none found` 并注明 `standards: none found per guide` 兼容；更新 `assets/pi/flowforge.ts` 的 `readFlowForgeConfig` 将 `docsDir` 默认与空值回退由 `"docs"` 改为 `"ff-wiki"`。
- [ ] 5. 执行 `make sync-assets` 同步 `assets/` 到 `internal/command/assets/`，并核验 `flowforge assets verify`（或编译新二进制验证）及全部 Go 测试通过。

## Constraints

- must not 在 `assets/` 中写入本仓库专用的双机拓扑、本机路径或 Repo ID — [AGENTS.md](../../../../AGENTS.md#boundaries)
- must 修改 `assets/` 后同步 `internal/command/assets/`（`make sync-assets`）并保证 `go test ./internal/...` 全绿 — [AGENTS.md](../../../../AGENTS.md#commands)
- must not 修改 Issue Schema 头规范或变更现有 CLI 参数签名 — [AGENTS.md](../../../../AGENTS.md#boundaries)
- must 保持托管 `.gitignore` 对 `.flowforge/config.yaml` 与 per-machine 产物的精确忽略，禁止整目录忽略 `.flowforge/` — [ADR 0002](../../../adr/0002-deploy-artifact-localization-and-model-chain.md)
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

- must 保持 `ff-wiki/CONTEXT.md` 中 `Permission label` 词条与编译层实际只读行为一致 — [CONTEXT.md](../../../CONTEXT.md#glossary)
- `assets/subagents/flowforge-frontend-reviewer.md` 修改后需保持 frontmatter 字段名与 `internal/subagent` 解析器兼容，并通过 `internal/command/subagent_source_test.go` 与 `internal/command/assets_deploy_test.go` 指针检查。
