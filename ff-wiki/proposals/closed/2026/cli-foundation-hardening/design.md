---
flowforge:
  schema: 1
  role: design
  id: cli-foundation-hardening-design
  revision: 1
  consumes:
    requirements:
      cli-foundation-hardening-requirements: 1
  areas:
    cli-gates-and-io:
      revision: 1
      anchor: cli-gates-and-io
    assets-and-subagents:
      revision: 1
      anchor: assets-and-subagents
    config-and-release:
      revision: 1
      anchor: config-and-release
---
<a id="cli-foundation-hardening-design"></a>
# CLI 核心缺陷与安全边界止血 — 方案设计

上游需求：[requirements.md](requirements.md#cli-foundation-hardening-requirements) (rev 1)

<a id="cli-gates-and-io"></a>
## 1. 规范标记门禁与 CLI 标准输出流（`cli-gates-and-io`）

### 1.1 无适用规范标记双写法兼容
- **责任与接缝**：`internal/tracker/catalog_standards.go` 是票据 `Constraints` 与设计 `Standards clauses` 规范门禁的唯一判断点。
- **决策**：将 `standardsNoneRe` 放宽为 `(?mi)standards:\s*none found(?:\s+per guide)?\b`，使短写法 `standards: none found` 与旧写法 `standards: none found per guide` 均被接受；同时更新两条诊断提示文案，以 `standards: none found` 作为推荐写法（提示中兼容旧写法）。
- **受管文档对齐**：同步更新 `assets/agents/standards.md` 与 `assets/agents/issue-tracker.md` 将推荐写法统一为 `standards: none found`（并注明旧写法 `standards: none found per guide` 继续兼容）；`assets/skills/flowforge-plan/SKILL.md` 与 `assets/skills/flowforge-implement/SKILL.md` 保持现有 `standards: none found` 表述。
- **被否决方案**：仅改回技能文档为 `none found per guide`——无法兼容已按现行技能书写的票据且增加记忆负担。

### 1.2 Cobra 标准输出流分离
- **责任与接缝**：`internal/command/root.go` 的 `NewRootCmd()` 负责为全量命令树绑定默认流；`internal/command/frontier.go` 文本输出分支此前直接调用 `fmt.Println`/`fmt.Printf`，绕过 Cobra 的输出流抽象。
- **决策**：
  1. 在 `NewRootCmd()` 中显式设置 `cmd.SetOut(os.Stdout)` 与 `cmd.SetErr(os.Stderr)`，使所有 `cmd.Println`/`cmd.Printf`/`cmd.OutOrStdout()` 默认写向 `os.Stdout`，而 `cmd.ErrOrStderr()` 写向 `os.Stderr`；测试继续通过 `cmd.SetOut(&buf)` / `cmd.SetErr(&errBuf)` 注入缓冲，不受影响。
  2. 将 `internal/command/frontier.go` 文本输出分支的 `fmt.Println`/`fmt.Printf` 统一改为 `fmt.Fprintln(cmd.OutOrStdout(), ...)` / `fmt.Fprintf(cmd.OutOrStdout(), ...)`，确保文本模式与 `--json`/`--quiet`/`--pi-workflow` 一致走 Cobra 输出流，且保持 `output_budget_test.go`（直接调 `newFrontierCmd()` 并重定向 `os.Stdout`）行为兼容。
- **被否决方案**：仅在 `cmd/flowforge/main.go` 中设置 `SetOut`——会导致测试或外部包调用 `NewRootCmd()` 时行为与生产不一致。

<a id="assets-and-subagents"></a>
## 2. 受管部署资产、只读编译边界与 PI 扩展默认目录（`assets-and-subagents`）

### 2.1 `AGENTS.md` 受管区块前后文保留
- **责任与接缝**：`internal/command/assets_deploy.go` 的 `applyAgentsBlock`。
- **决策**：当同时存在 `firstStart` 与 `lastEnd`（且 `lastEnd >= firstStart`）时，分别提取 `before := strings.TrimRight(content[:firstStart], "\n")` 与 `after := strings.TrimLeft(content[lastEnd+len(endMarker):], "\n")`，按非空情况用 `\n\n` 拼接 `before`、`wrappedBlock`、`after`（若 `after` 为空则以 `\n` 结尾，否则保留 `after` 原尾部内容）。无标记或文件不存在分支保持原语义。

### 2.2 托管 `.gitignore` 补齐与无重复头追加
- **责任与接缝**：`internal/command/assets_deploy.go` 的 `managedDeployArtifactEntries` 与 `ensureDeployArtifactGitignore`。
- **决策**：
  1. 在 `managedDeployArtifactEntries` 中新增 `.flowforge/test-author-grants/` 与 `.flowforge/model-set.active`（保持 `.flowforge/config.yaml` 单文件条目，不引入 `.flowforge/` 整目录忽略）。
  2. 当 `.gitignore` 中已包含 `gitignoreBlockMarker` 行且仍有 `missing` 条目时，将缺失条目直接插入现有 `gitignoreBlockMarker` 块紧随其后（不重复写入 `gitignoreBlockMarker`）；若不存在该标记行，则按原逻辑在文件末尾追加标记头与缺失条目。
- **被否决方案**：仅跳过重复写标记头而把新条目追加到文件末尾——会导致托管条目与 FlowForge 区块被后续用户规则割裂。

### 2.3 `flowforge-frontend-reviewer` 只读权限编译强制与契约同步
- **责任与接缝**：`internal/subagent` 编译器（`compile_pi.go`、`compile_codex.go`）、内置角色定义 `assets/subagents/flowforge-frontend-reviewer.md` 与词汇表 `ff-wiki/CONTEXT.md`。
- **决策**：
  1. 在 `internal/subagent` 新增共享判定函数 `isReadOnlyPermission(perm string) bool`，将 `"read-only"` 与 `"review-read-only"` 均识别为只读权限，由 `CompilePiWithOptions`（只读工具白名单 `["read", "grep", "find", "ls"]`）与 `CompileCodexWithOptions`（`sandbox_mode = "read-only"`）共同调用。
  2. 更新 `assets/subagents/flowforge-frontend-reviewer.md`：正文与 `Workflow Position` 同步为「主会话为工作流 Owner、只读叶子返回带引用发现，不写文件也不直接规划 Fix」，将 `returns_to` 对齐为主会话/执行与设计回流路径（不再声称回传给 `flowforge-reviewer` 聚合）。
  3. 同步更新 `ff-wiki/CONTEXT.md#Glossary` 的 `Permission label` 词条，写明 `read-only` 与 `review-read-only` 均触发编译层只读限制。
- **被否决方案**：仅把 `flowforge-frontend-reviewer.md` 改为 `permission: read-only` 而不改编译器——会留下 `review-read-only` 标签继续静默退化为可写权限的结构漏洞。

### 2.4 PI 扩展默认 `docs_dir` 对齐
- **责任与接缝**：`assets/pi/flowforge.ts` 的 `readFlowForgeConfig`。
- **决策**：将 `docsDir` 初始默认值与空值回退由 `"docs"` 改为 `"ff-wiki"`，与 `internal/config/config.go` 的 `DefaultDocsDir` 保持一致。

<a id="config-and-release"></a>
## 3. 配置往返保真、升级报错可见性与发版钩子（`config-and-release`）

### 3.1 `Config.Save()` 保留 `disable_raw_script_model_guard` 与 `ConfigService.List()` 对称
- **责任与接缝**：`internal/config/config.go`（`AgentsConfig`）与 `internal/config/service.go`（`ConfigService.List`）。
- **决策**：
  1. 在 `AgentsConfig` 新增 `DisableRawScriptModelGuard bool` 字段，标签为 `yaml:"disable_raw_script_model_guard,omitempty" mapstructure:"disable_raw_script_model_guard"`，确保 `Load` → `Save` 往返不丢该开关。
  2. 在 `ConfigService.List()` 补充 `result["journal.migrated"] = fmt.Sprintf("%t", s.fileStore.Config().Journal.Migrated)`，与 `Get`/`Set` 键集合对齐。

### 3.2 `upgrade` 资产部署错误可见
- **责任与接缝**：`internal/command/upgrade.go` 的 `syncProjectAssetsAfterUpgrade`（约第 116 行）。
- **决策**：当 `deployManagedAssets` 返回非 nil 错误时，通过 `fmt.Fprintf(cmd.ErrOrStderr(), "Warning: failed to synchronize project assets: %v\n", err)` 输出明确诊断后再返回，与同函数其余失败分支保持一致的非致命告警风格。

### 3.3 `.goreleaser.yml` 清理嵌入资产目录防嵌套
- **责任与接缝**：仓库根 `.goreleaser.yml` 的 `before.hooks`。
- **决策**：在 `cp -R assets internal/command/assets` 之前加入 `rm -rf internal/command/assets`，与 `Makefile`（`sync-assets`）和 `scripts/build.sh` 保持完全一致。

## Standards clauses

- must not 在 `assets/` 中写入本仓库专用的双机拓扑、本机路径或 Repo ID — [AGENTS.md](../../../../../AGENTS.md#boundaries) [Constraints]
- must 修改 `assets/` 后同步 `internal/command/assets/`（`make sync-assets`）并保证 `go test ./internal/...` 全绿 — [AGENTS.md](../../../../../AGENTS.md#commands) [Constraints]
- must not 修改 Issue Schema 头规范或变更现有 CLI 参数签名 — [AGENTS.md](../../../../../AGENTS.md#boundaries) [Constraints]
- must 保持托管 `.gitignore` 对 `.flowforge/config.yaml` 与 per-machine 产物的精确忽略，禁止整目录忽略 `.flowforge/` — [ADR 0002](../../../../adr/0002-deploy-artifact-localization-and-model-chain.md) [Constraints]
- must 保持 `ff-wiki/CONTEXT.md` 中 `Permission label` 词条与编译层实际只读行为一致 — [CONTEXT.md](../../../../CONTEXT.md#glossary) [Conventions]

## 验证策略

| 风险 / 行为 | 本地证明（单票自验） | 阶段证明与触发条件 | 失效条件 |
|---|---|---|---|
| 规范标记双写法兼容 | `go test -v ./internal/tracker -run TestStandards` 覆盖 `none found`、`none found per guide`、`pending` 与缺失 blocker | 无需独立阶段票；最终全量 `go test ./internal/...` 覆盖 | `catalog_standards.go` 正则或技能模板变更 |
| CLI stdout/stderr 分离 | `go test -v ./internal/command` 单元测试 + 构建真实二进制验证 `flowforge check --json` 与 `frontier --quiet` 的真实 `stdout`/`stderr` 字节分离（不仅靠 `SetOut` 模拟） | 本地真二进制实测在本票内完成（真实环境不推迟） | `root.go` / `frontier.go` / `check.go` 流绑定变更 |
| `AGENTS.md` 三段保留与 `.gitignore` 无重复头 | `go test -v ./internal/command -run "TestApplyAgentsBlock|TestEnsureDeployArtifactGitignore|TestReportTracked"` | 全量 `go test ./internal/...` | `assets_deploy.go` 写入逻辑变更 |
| `frontend-reviewer` PI/Codex 只读编译 | `go test -v ./internal/subagent` 断言 PI 输出含只读 `tools` 白名单、Codex 输出含 `sandbox_mode = "read-only"` | 全量 `go test ./internal/...` + `make sync-assets` 后 `flowforge assets verify` | `compile_pi.go` / `compile_codex.go` / `flowforge-frontend-reviewer.md` 变更 |
| `flowforge.ts` 默认 `ff-wiki` | 节点运行时直接验证 `readFlowForgeConfig`（或 `node`/现有 TS 测试验证空配置与缺失文件均返回 `ff-wiki`）+ `make sync-assets` | 全量 `go test ./internal/...` | `assets/pi/flowforge.ts` 解析逻辑变更 |
| `Config.Save()` / `List()` / `upgrade` 告警 / `.goreleaser.yml` | `go test -v ./internal/config ./internal/command` 覆盖往返保存、`List()` 含 `journal.migrated`、模拟部署失败写 `stderr`；检查 `.goreleaser.yml` 钩子顺序并实跑 `make sync-assets` 两次无嵌套 | 全量 `go test ./internal/...` + `flowforge assets verify` | 对应 config/upgrade/goreleaser 文件变更 |
