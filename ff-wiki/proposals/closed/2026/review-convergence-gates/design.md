---
flowforge:
  schema: 1
  role: design
  id: review-convergence-gates-design
  revision: 1
  consumes:
    requirements:
      review-convergence-gates-requirements: 1
  areas:
    cli-convergence-gates:
      revision: 1
      anchor: cli-convergence-gates
    review-rules-and-plain-comms:
      revision: 1
      anchor: review-rules-and-plain-comms
---
<a id="review-convergence-gates-design"></a>
# 审查收敛闸门、防验证膨胀与人机去黑话 — 方案设计

上游需求：[requirements.md](requirements.md#review-convergence-gates-requirements) (rev 1)

<a id="cli-convergence-gates"></a>
## 1. CLI 审查收敛与防膨胀诊断门禁（`cli-convergence-gates`）

### 1.1 配置模型与默认值
- 在 `internal/config/config.go` 新增 `ReviewConfig` 结构体并挂载为 `Config.Review`（标签 `yaml:"review,omitempty" mapstructure:"review"`，同步加入 `Config.Save()` 的 `fileConfig` 确保往返不丢字段）：
  - `MaxRounds int`（`yaml:"max_rounds,omitempty"`，零值回退默认 `2`）
  - `MaxFixChanges int`（`yaml:"max_fix_changes,omitempty"`，零值回退默认 `5`）
  - `MaxArtifactBytes int64`（`yaml:"max_artifact_bytes,omitempty"`，零值回退默认 `256 * 1024` 即 256 KiB）
- 在 `internal/tracker/catalog_evidence.go` 的 `Options` 中新增对应三项阈值字段（`MaxReviewRounds`、`MaxFixChanges`、`MaxArtifactBytes`），零值均自动回退默认常量；由 `internal/command/catalog_discovery.go`（`discoverProposalCatalog`）从 `cfg.Review` 透传至 `tracker.Options`，使 `check` 与 `frontier` 自动共用同一套阈值且零重复代码。

### 1.2 诊断码与检测接缝（`internal/tracker/catalog_convergence.go`）
- 在 `internal/tracker/catalog.go` 新增 3 个诊断码常量：
  - `DiagnosticReviewRoundCap DiagnosticCode = "review-round-cap"`（`SeverityGap`）
  - `DiagnosticFixChangeSprawl DiagnosticCode = "fix-change-sprawl"`（`SeverityWarning`）
  - `DiagnosticVerificationArtifactBloat DiagnosticCode = "verification-artifact-bloat"`（`SeverityWarning`）
- 新增独立文件 `internal/tracker/catalog_convergence.go`，实现两个高内聚函数：
  1. **`discoverConvergenceDiagnostics(path, body string, terminal bool, opts Options) []Diagnostic`**（在 `DiscoverArtifactsWithConfig` 遍历每个可执行票据时调用）：
     - 若 `terminal == true` 直接返回 `nil`（不回溯已关闭历史票）。
     - **轮次计数**：截取 `## Review rounds` 区块（`sectionBetween(body, reviewRoundsSectionRe)`），用 `(?mi)^###\s+Round\s+([1-9][0-9]*)\b` 匹配去重后的正整数轮次集合（天然忽略 `### Round 0`）。
     - **Fix 计数与未勾选 Fix 判定**：截取 `## Changes` 区块，用 `(?mi)^\s*-\s+\[( |x)\]\s+\d+\.\s+Fix:` 分别统计总 Fix 数与未勾选（`[ ]`）Fix 数。
     - 若 `roundCount > maxRounds` 或 `(roundCount >= maxRounds && uncheckedFixCount > 0)` → 产出 `SeverityGap` 的 `review-round-cap`，说明当前轮次、未勾选 Fix 数与收敛上限，提示转人工裁决、升级 `needs-repair` 或回流 `solution-design`（该诊断自动进入既有精确 waiver 匹配链，且被 `frontier.go` 的 `classifyReady` 自然归入 `GAPS` 而非 `READY`/`NEEDS REFINE`）。
     - 若 `totalFixCount > maxFixChanges` → 产出 `SeverityWarning` 的 `fix-change-sprawl`。
  2. **`discoverProposalBloatDiagnostics(root string, opts Options) []Diagnostic`**（在 `DiscoverArtifactsWithConfig` 末尾调用）：
     - 遍历 `root` 下的一级活跃提案目录，**显式跳过 `closed` 目录**（`filepath.SkipDir`），检查活跃提案内全部常规文件（含 `.md`、`.json`、`.jsonl`、`.log`、脚本等）的 `info.Size()`。
     - 若 `info.Size() > maxArtifactBytes`（默认 256 KiB），对该文件路径产出 `SeverityWarning` 的 `verification-artifact-bloat`，提示原始验证日志应通过 `flowforge verify` 落盘到 `.flowforge/verify-logs/`。
- **被否决方案**：把体积检查绑定在 `.md` 工件解析循环中——会漏掉 `bytes-ai-space` 实战中最常见的 `.json`/`.jsonl`/bundle 非 Markdown 临时垃圾文件。

### 1.3 `frontier` 集成边界核验
- 检查 `internal/command/frontier.go` 的 `classifyReady`：其规则是「仅含 `execution-contract-incomplete` 的 `gap` 进 `needsRefine`，含任何其他未豁免 `gap` 进 `gaps`」。因此 `review-round-cap`（`SeverityGap`）无需改动 `classifyReady` 核心逻辑即可自动从 `READY` / `NEEDS REFINE` 摘出并落入 `GAPS`；在 `frontier_test.go` 补充回归测试锁定该行为，并核验 `MaxAgentOutputBytes = 16KB` 不破。

<a id="review-rules-and-plain-comms"></a>
## 2. 审查收敛规则、防膨胀禁令与人机去黑话（`review-rules-and-plain-comms`）

### 2.1 分轮次 `[Low]` 收敛与 `Deferred` 留痕
- 更新 `assets/skills/flowforge-review/SKILL.md`、`assets/skills/_shared/ARTIFACT-CONTRACT.md`、`assets/agents/issue-tracker.md` 与 `assets/subagents/flowforge-reviewer*.md`：
  - 在 `flowforge-review/SKILL.md` §6（Fix planning）与 Review rounds 模板中新增 `- Deferred:` 字段（记录被延期的非阻塞 `[Low]` 条目与简明理由，无则写 `none`）：
    - **Round 1**：`[Critical]`/`[High]`/`[Medium]` 走既有 Fix / repair 路径；`[Low]` 可随同批其他修复合并带修，若全票仅剩纯 `[Low]` 发现，主会话可直接记入 `- Deferred:` 并在 `Completion evidence` 留痕后关票。
    - **Round 2+**：任何新冒出的非阻塞 `[Low]` 发现一律记入 `- Deferred:`，**不得创建新的 `Fix:` Change 或开启新一轮复审**；只有未解决的 `[Critical]`/`[High]`/`[Medium]` 阻塞缺陷才阻止关票。
    - **收敛上限**：默认 2 轮（与 CLI `review-round-cap` 对齐）；若第 2 轮复审后仍有未收敛的阻塞缺陷，不得盲目继续第 3 轮自动化修复，必须停下交由用户裁决、拆 `needs-repair` 或回流 `flowforge-solution-design`（保留原有「轮次不得静默豁免 Critical/High/Spec 缺陷」底线，明确只对非阻塞 Low 启用显式延期，不与现有契约冲突）。

### 2.2 防验证膨胀红线
- 在 `assets/skills/_shared/ARTIFACT-CONTRACT.md`、`assets/skills/flowforge-implement/SKILL.md`、`assets/skills/flowforge-review/SKILL.md` 与 `assets/agents/issue-tracker.md` 中加入简明防膨胀约定：
  - 验证严格限定于票面 `Done and verify`、`Verification schedule` 与当轮 `Fix verification`，禁止未经权威批准临时自造扩展验证脚手架、百项比较器或大体积证据文件；
  - 原始命令输出统一走 `flowforge verify` 落盘 `.flowforge/verify-logs/`，保持提案目录轻量（受 `verification-artifact-bloat` 256 KiB 检查守护）。

### 2.3 人机沟通去黑话（双层语言规范）
- 在 `assets/AGENTS.md` 新增简明小节 `## Human-facing communication`：明确区分「工件/CLI 层保留精准术语」与「面向用户对话层（进度汇报、阻塞说明、方案取舍、验收总结）必须转译为业务与工程大白话，不得未经解释裸抛内部流程黑话」。
- 在 6 个面向用户交互的受管 Skill（`assets/skills/flowforge-{align,solution-design,plan,review,roadmap,handoff}/SKILL.md`）结尾/输出指引处各加 1–2 行一致提示，指向或重申该双层语言原则，保持文档高信息密度不灌水。
- 同步执行 `make sync-assets`，并新增资产契约测试锁定 `Deferred`、`review-round-cap`、防验证膨胀与 `Human-facing communication` 条款，同时确保 `TestCostAwareContinuousDeliveryContracts` 与 `TestPackagedSkillPointersResolve` 全绿。

## Standards clauses

- must not 修改 Issue Schema 头规范或破坏现有 CLI 参数签名 — [AGENTS.md](../../../../../AGENTS.md#boundaries) [Constraints]
- must not 在 `assets/` 中写入本仓库专用的双机拓扑、本机路径或 Repo ID — [AGENTS.md](../../../../../AGENTS.md#boundaries) [Constraints]
- must 修改 `assets/` 后同步 `internal/command/assets/`（`make sync-assets`）并保证 `go test ./internal/...` 全绿 — [AGENTS.md](../../../../../AGENTS.md#commands) [Constraints]
- must 保持 `check` 与 `frontier` 默认输出满足 `MaxAgentOutputBytes = 16KB` 预算锁定约束 — [output_budget.go](../../../../../internal/command/output_budget.go) [Constraints]
- must 保留 `TestCostAwareContinuousDeliveryContracts` 与 `TestPackagedSkillPointersResolve` 断言的所有受管 Skill 既有契约条款与锚点指针 — [cost_aware_assets_test.go](../../../../../internal/command/cost_aware_assets_test.go) [Constraints]
- must 主输出写往 `cmd.OutOrStdout()` / `stdout`，告警与错误写往 `cmd.ErrOrStderr()` / `stderr` — [root.go](../../../../../internal/command/root.go) [Conventions]

## 验证策略

| 风险 / 行为 | 本地证明（单票自验） | 阶段证明与触发条件 | 失效条件 |
|---|---|---|---|
| `review-round-cap` / `fix-change-sprawl` / `verification-artifact-bloat` 诊断与 `ReviewConfig` 透传 | `go test -v ./internal/config ./internal/tracker -run "TestReviewConfig|TestConvergence|TestProposalBloat"` + `go test -v ./internal/command -run "TestFrontier|TestCheck|TestAgentFacingChannelsWithinBudget"` 覆盖：Round 0 不计入、Round 2 无未勾选 Fix 放行、Round 2 有未勾选 Fix 报 `gap` 且被 `frontier` 移入 `GAPS`、Round 3 报 `gap`、终态票跳过、waiver 生效、>5 Fix 报 warning、活跃提案 >256KiB 报 warning 而 `closed/` 跳过、自定义配置阈值生效 | 本仓全量 `flowforge check` 确认 `closed/2026/` 零新增收敛/膨胀诊断 | `catalog_convergence.go`、`config.go`、`catalog_discovery.go` 变更 |
| 受管 Skill 收敛规则、防膨胀禁令、去黑话约定与指针一致 | `make sync-assets && diff -rq assets internal/command/assets && go test -v ./internal/command -run "TestPackagedSkill|TestCostAware|TestConvergenceAssets|TestAgentRules"` + 全量 `go test ./internal/... && go vet ./cmd/... ./internal/...` | 全量回归 0 失败 | 任一受管 `assets/` 文件变更 |
