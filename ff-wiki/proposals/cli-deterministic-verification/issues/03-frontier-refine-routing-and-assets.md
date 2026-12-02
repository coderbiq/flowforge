---
flowforge:
  schema: 1
  role: ticket
  consumes:
    requirements:
      cli-deterministic-verification-requirements: 1
    design:
      verify-and-breaker: 1
      journal-record: 1
      frontier-refine-routing: 1
---

# 03: `frontier` 骨架票 `NEEDS REFINE` 分流、托管 `.gitignore` 与受管 Skill 同步

**Blocked by:** 01, 02
**Status:** open
**Mode:** lightweight

## Delivery

在 `flowforge frontier` 中将仅缺执行合同（`execution-contract-incomplete`）的骨架票独立分流为 `NEEDS REFINE` / `"needs_refine"`（保持 `--include-gaps` 兼容与 16KB 预算）；在托管 `.gitignore` 补齐 `.flowforge/verify-logs/` 与 `.flowforge/verify-state.json`；同步更新受管阶段 Skill、`issue-tracker.md` 与 `AGENTS.md` 接入 `flowforge verify`、`flowforge journal record` 与 `NEEDS REFINE` 路由，完成 `make sync-assets` 与全量回归。

## Design context

本票依赖票 01（`flowforge verify`）与票 02（`flowforge journal record`）已合入，集中承担全部 `assets/` 更新与唯一一次 `make sync-assets` 同步。

See the design authority at [frontier-refine-routing](../design.md#frontier-refine-routing), [verify-and-breaker](../design.md#verify-and-breaker), and [journal-record](../design.md#journal-record), and requirements at [requirements.md](../requirements.md#cli-deterministic-verification-requirements).

## Touch points

- `internal/command/frontier.go` — `classifyReady`、`effectiveReady`、`newFrontierCmd`（文本 `=== NEEDS REFINE ===`、JSON `"needs_refine"`、`--feature` 过滤）
- `internal/command/frontier_test.go` — `TestFrontierJSONCarriesAllGroupsAndDiagnostics` 与新增 `NEEDS REFINE` 分流正反测试
- `internal/command/assets_deploy.go` — `managedDeployArtifactEntries` 新增 `.flowforge/verify-logs/` 与 `.flowforge/verify-state.json`
- `internal/command/init_test.go` — `wantManagedGitignoreEntries` 同步新增两条
- `assets/skills/flowforge-align/SKILL.md` — 第 6 步改用 `flowforge journal record`
- `assets/skills/flowforge-solution-design/SKILL.md` — 第 9 步改用 `flowforge journal record`
- `assets/skills/flowforge-plan/SKILL.md` — 第 5 步改用 `flowforge journal record`
- `assets/skills/flowforge-review/SKILL.md` — 第 8 步改用 `flowforge journal record`，并说明可直接读取 `.flowforge/verify-logs/` 完整日志核验
- `assets/skills/flowforge-implement/SKILL.md` — 说明优先通过 `flowforge verify` 运行验证命令并写入规范单行四元组与自动熔断
- `assets/agents/issue-tracker.md` — 更新流水记录说明（支持 `flowforge journal record`）与 `flowforge verify` 说明
- `assets/AGENTS.md` — 提示编排者遇 `frontier` 的 `NEEDS REFINE` 队列直接派发 `flowforge-refine-ticket`

## Changes

- [ ] 1. 在 `internal/command/frontier.go` 中扩展 `classifyReady` 返回 `(clean, warnings, needsRefine, gaps, blocked []*tracker.Issue)`：无 blocker（且无 `standards-pending`）、含未豁免 `execution-contract-incomplete` 且不含其他未豁免 `gap` 的票进入 `needsRefine`，同时含其他 `gap` 的票留在 `gaps`；更新 `effectiveReady`（`includeGaps` 同时纳入 `needsRefine` 与 `gaps`）、`--feature` 过滤、`--json`（增加 `"needs_refine"`）与文本模式（在 `=== GAPS ===` 前输出 `=== NEEDS REFINE (Run flowforge-refine-ticket) ===`）；在 `internal/command/frontier_test.go` 更新 JSON 键断言并新增三路分流（`READY` / `NEEDS REFINE` / `GAPS`）及混合 gap 留在 `GAPS` 的测试。
- [ ] 2. 在 `internal/command/assets_deploy.go` 的 `managedDeployArtifactEntries` 中新增 `.flowforge/verify-logs/` 与 `.flowforge/verify-state.json`（保持 `.flowforge/config.yaml` 单文件，不整目录忽略 `.flowforge/`）；同步更新 `internal/command/init_test.go` 的 `wantManagedGitignoreEntries`。
- [ ] 3. 更新受管资产文档（`assets/skills/flowforge-align/SKILL.md`、`assets/skills/flowforge-solution-design/SKILL.md`、`assets/skills/flowforge-plan/SKILL.md`、`assets/skills/flowforge-review/SKILL.md`、`assets/skills/flowforge-implement/SKILL.md`、`assets/agents/issue-tracker.md`、`assets/AGENTS.md`）：将流水追加替换为优先使用 `flowforge journal record`、将验证取证替换为优先使用 `flowforge verify`（含只读审查直读 `.flowforge/verify-logs/`）、并补充 `NEEDS REFINE` 直接派 `flowforge-refine-ticket` 指引，同时完整保留 `TestCostAwareContinuousDeliveryContracts` 与 `TestPackagedSkillPointersResolve` 断言的所有既有契约条款。
- [ ] 4. 执行 `make sync-assets` 同步 `assets/` 至 `internal/command/assets/`，运行全量测试与静态检查确认所有资产测试、预算测试与回归测试全绿。

## Constraints

- must not 引入通过 CLI 传大段长文本的接口 — [AGENTS.md](../../../../AGENTS.md#核心设计原则)
- must not 修改 Issue Schema 头规范或破坏现有 CLI 命令的参数签名与兼容语义 — [AGENTS.md](../../../../AGENTS.md#boundaries)
- must not 在 `assets/` 中写入本仓库专用的双机拓扑、本机路径或 Repo ID — [AGENTS.md](../../../../AGENTS.md#boundaries)
- must 修改 `assets/` 后同步 `internal/command/assets/`（`make sync-assets`）并保证 `go test ./internal/...` 全绿 — [AGENTS.md](../../../../AGENTS.md#commands)
- must 保持托管 `.gitignore` 对 `.flowforge/verify-logs/`、`.flowforge/verify-state.json` 与 `.flowforge/config.yaml` 的精确路径忽略，禁止整目录忽略 `.flowforge/` — [ADR 0002](../../../adr/0002-deploy-artifact-localization-and-model-chain.md)
- must 保持 `frontier` 默认输出满足 `MaxAgentOutputBytes = 16KB` 预算锁定约束 — [output_budget.go](../../../../internal/command/output_budget.go)
- 不得删除或弱化 `internal/command/cost_aware_assets_test.go` 与 `internal/command/assets_deploy_test.go` 所断言的任何受管 Skill 条款。
- Write set: `internal/command/frontier.go`, `internal/command/frontier_test.go`, `internal/command/assets_deploy.go`, `internal/command/init_test.go`, `assets/skills/flowforge-align/SKILL.md`, `assets/skills/flowforge-solution-design/SKILL.md`, `assets/skills/flowforge-plan/SKILL.md`, `assets/skills/flowforge-review/SKILL.md`, `assets/skills/flowforge-implement/SKILL.md`, `assets/agents/issue-tracker.md`, `assets/AGENTS.md`（外加 `make sync-assets` 自动同步的 `internal/command/assets/`，其处于 `.gitignore` 不入库）

## Done and verify

- `frontier` `NEEDS REFINE` 分流、兼容与 16KB 预算通过：`GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run "TestFrontier|TestAgentFacingChannelsWithinBudget|TestMaxAgentOutputBytesLocked"` — 全部通过。
- 托管 `.gitignore` 补齐与无重复头通过：`GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run "TestUpgradeSyncManagesGitignore|TestEnsureDeployArtifactGitignore|TestGitignore"` — 全部通过。
- 受管资产契约与指针校验通过：`make sync-assets && diff -rq assets internal/command/assets && GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run "TestPackagedSkill|TestCostAware|TestAgentRules|TestImplement|TestReview|TestPlan|TestIssueTracker"` — 全部通过且 `diff -rq` 退出码 0。
- 全量回归与静态检查：`GOPROXY=https://goproxy.cn,direct go test ./internal/... && go vet ./cmd/... ./internal/...` — 全部通过，0 失败。

### Verification schedule

本票 4 项 Changes 组成 1 个连续实现组：按序完成 Changes 1–4（含 `make sync-assets`）后，在组末集中执行上述 `frontier`/预算测试、`.gitignore` 测试、受管资产测试、`diff -rq assets internal/command/assets` 及全量 `GOPROXY=https://goproxy.cn,direct go test ./internal/... && go vet ./cmd/... ./internal/...`；全部结果记录在本票 Implementation note 与最终 Completion evidence 中。

---

## Execution detail

### Verified contracts

- `internal/command/frontier.go:52,63,83-96,146-152,193-224` 当前由 `classifyReady` 返回 4 组，将所有 `SeverityGap` 票混入 `gaps`；拆出 `needsRefine` 后需在 `effectiveReady` 中保持 `includeGaps` 同时包含 `needsRefine` 与 `gaps`，确保 `internal/command/frontier_test.go:207-227`（`TestFrontierExcludesIncompleteExecutionContractsUnlessGapsAreIncluded`）继续通过。
- `internal/command/frontier_test.go:239` 断言紧凑 JSON 包含 `"ready"`, `"ready_with_warnings"`, `"gaps"`, `"claimed"`, `"blocked"`, `"diagnostics"`, `"counts"`, `"detail"`；新增 `"needs_refine"` 为纯增量键，需一并纳入断言。
- `internal/command/assets_deploy.go:75-86` 与 `internal/command/init_test.go:18-29` 当前含 10 条托管 `.gitignore` 条目，需同步增补 `.flowforge/verify-logs/` 与 `.flowforge/verify-state.json` 至 12 条。
- `assets/skills/flowforge-{align,solution-design,plan,review}/SKILL.md` 与 `assets/agents/issue-tracker.md:57` 当前写明 `v1 ships no journal stamp subcommand`，应更新为推荐调用 `flowforge journal record`。
- `internal/command/cost_aware_assets_test.go:80-150` 对 `flowforge-{plan,solution-design,implement,review}/SKILL.md`、`AGENTS.md` 与 `issue-tracker.md` 施加正则条款断言（含 `Fix verification`、`execution-contract-incomplete`、`at most 2 times`、`5 failed repair rounds`、`zero Round 0 gaps` 等），更新文案时不得破坏任一条款。
- 验证调度：1 个连续组（Changes 1–4），组末集中运行上述全部针对性测试与全量回归。

### Execution scenarios

- **Success — 三路精准分流**：同一提案含 1 张完整票、1 张仅缺 `Execution detail` 的骨架票、1 张带 `verification-unselected` 的票，运行 `frontier`（文本与 `--json`）分别落入 `READY` / `NEEDS REFINE` / `GAPS`，三组互不重复；传 `--feature` 时同步按提案过滤。
- **Failure / Counterexample — 混合 gap 不误入 `NEEDS REFINE`**：一张同时带有 `execution-contract-incomplete` 与 `verification-unselected` 的票必须留在 `GAPS`（不进入 `NEEDS REFINE`），以免编排者绕过未决验证决策直接做 Refine。
- **Success — `--include-gaps` 兼容与 16KB 预算不破**：`TestFrontierExcludesIncompleteExecutionContractsUnlessGapsAreIncluded` 与 `TestAgentFacingChannelsWithinBudget` 全部通过。
- **Success — 资产同步与指针零失效**：`make sync-assets && diff -rq assets internal/command/assets` 返回 0，`TestPackagedSkillPointersResolve` 与 `TestCostAwareContinuousDeliveryContracts` 全绿。

### Expected tests

- `GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run "TestFrontier|TestAgentFacingChannelsWithinBudget|TestMaxAgentOutputBytesLocked"` — 覆盖 Done item 1。
- `GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run "TestUpgradeSyncManagesGitignore|TestEnsureDeployArtifactGitignore|TestGitignore"` — 覆盖 Done item 2。
- `make sync-assets && diff -rq assets internal/command/assets && GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run "TestPackagedSkill|TestCostAware|TestAgentRules|TestImplement|TestReview|TestPlan|TestIssueTracker"` — 覆盖 Done item 3。
- `GOPROXY=https://goproxy.cn,direct go test ./internal/... && go vet ./cmd/... ./internal/...` — 覆盖 Done item 4 全量回归。

### Generated artifacts

- `assets/`（producer：`assets/skills/flowforge-{align,solution-design,plan,implement,review}/SKILL.md`、`assets/agents/issue-tracker.md`、`assets/AGENTS.md`）→ `make sync-assets` → `internal/command/assets/`（consumer：`internal/command` `//go:embed all:assets`）。断言：`diff -rq assets internal/command/assets` 返回 0 且 `go test ./internal/command` 全绿。

### Conventions

- must 主输出（含 `--json`）写往 `cmd.OutOrStdout()` / `stdout`，告警与错误写往 `cmd.ErrOrStderr()` / `stderr` — [root.go](../../../../internal/command/root.go)
- `assets/AGENTS.md` 更新仅描述通用多宿主 FlowForge 工作流，严禁出现 MacBook/NUC 主机拓扑或本机路径。
