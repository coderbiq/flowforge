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
**Status:** closed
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

- [x] 1. 在 `internal/command/frontier.go` 中扩展 `classifyReady` 返回 `(clean, warnings, needsRefine, gaps, blocked []*tracker.Issue)`：无 blocker（且无 `standards-pending`）、含未豁免 `execution-contract-incomplete` 且不含其他未豁免 `gap` 的票进入 `needsRefine`，同时含其他 `gap` 的票留在 `gaps`；更新 `effectiveReady`（`includeGaps` 同时纳入 `needsRefine` 与 `gaps`）、`--feature` 过滤、`--json`（增加 `"needs_refine"`）与文本模式（在 `=== GAPS ===` 前输出 `=== NEEDS REFINE (Run flowforge-refine-ticket) ===`）；在 `internal/command/frontier_test.go` 更新 JSON 键断言并新增三路分流（`READY` / `NEEDS REFINE` / `GAPS`）及混合 gap 留在 `GAPS` 的测试。
  - cmd: GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run "TestFrontier|TestAgentFacingChannelsWithinBudget|TestMaxAgentOutputBytesLocked"
  - exit: 0
  - output: --- PASS: TestFrontierRoutesNeedsRefineSeparatelyFromGaps (0.00s); --- PASS: TestFrontierKeepsMixedGapTicketsOutOfNeedsRefine (0.00s); --- PASS: TestFrontierExcludesIncompleteExecutionContractsUnlessGapsAreIncluded (0.00s); 17 tests PASS, 0 FAIL; ok flowforge/internal/command 0.086s
  - artifact: internal/command/frontier.go
  - cmd: GOPROXY=https://goproxy.cn,direct go test ./internal/... && go vet ./cmd/... ./internal/...
  - exit: 0
  - output: ok flowforge/internal/command 3.067s; ok flowforge/internal/tracker 0.742s; 6 packages ok (command/config/subagent/tracker/update/verify), version no test files, 0 fail; go vet exit 0 with empty output
  - artifact: internal/command/frontier.go
- [x] 2. 在 `internal/command/assets_deploy.go` 的 `managedDeployArtifactEntries` 中新增 `.flowforge/verify-logs/` 与 `.flowforge/verify-state.json`（保持 `.flowforge/config.yaml` 单文件，不整目录忽略 `.flowforge/`）；同步更新 `internal/command/init_test.go` 的 `wantManagedGitignoreEntries`。
  - cmd: GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run "TestUpgradeSyncManagesGitignore|TestEnsureDeployArtifactGitignore|TestGitignore"
  - exit: 0
  - output: --- PASS: TestUpgradeSyncManagesGitignore (0.04s); --- PASS: TestEnsureDeployArtifactGitignoreInsertsIntoExistingBlock (0.00s); --- PASS: TestGitignoreAppendIsIdempotentAndPreservesUserContent (0.00s); 4 tests PASS, 0 FAIL; ok flowforge/internal/command 0.089s
  - artifact: internal/command/assets_deploy.go
  - cmd: GOPROXY=https://goproxy.cn,direct go test -count=1 ./internal/... && go vet ./cmd/... ./internal/...
  - exit: 0
  - output: ok flowforge/internal/command 3.067s; ok flowforge/internal/tracker 0.742s; 6 packages ok (command/config/subagent/tracker/update/verify), version no test files, 0 fail; go vet exit 0 with empty output
  - artifact: internal/command/assets_deploy.go
- [x] 3. 更新受管资产文档（`assets/skills/flowforge-align/SKILL.md`、`assets/skills/flowforge-solution-design/SKILL.md`、`assets/skills/flowforge-plan/SKILL.md`、`assets/skills/flowforge-review/SKILL.md`、`assets/skills/flowforge-implement/SKILL.md`、`assets/agents/issue-tracker.md`、`assets/AGENTS.md`）：将流水追加替换为优先使用 `flowforge journal record`、将验证取证替换为优先使用 `flowforge verify`（含只读审查直读 `.flowforge/verify-logs/`）、并补充 `NEEDS REFINE` 直接派 `flowforge-refine-ticket` 指引，同时完整保留 `TestCostAwareContinuousDeliveryContracts` 与 `TestPackagedSkillPointersResolve` 断言的所有既有契约条款。
  - cmd: make sync-assets && diff -rq assets internal/command/assets && GOPROXY=https://goproxy.cn,direct go test -count=1 -v ./internal/command -run "TestPackagedSkill|TestCostAware|TestAgentRules|TestImplement|TestReview|TestPlan|TestIssueTracker"
  - exit: 0
  - output: diff -rq assets internal/command/assets → empty output, exit 0; --- PASS: TestPackagedSkillPointersResolve (0.02s); --- PASS: TestCostAwareContinuousDeliveryContracts (0.02s); 17 tests PASS, 0 FAIL; ok flowforge/internal/command 0.093s
  - artifact: assets/skills/flowforge-implement/SKILL.md
  - cmd: GOPROXY=https://goproxy.cn,direct go test -count=1 ./internal/... && go vet ./cmd/... ./internal/...
  - exit: 0
  - output: ok flowforge/internal/command 3.067s; ok flowforge/internal/tracker 0.742s; 6 packages ok (command/config/subagent/tracker/update/verify), version no test files, 0 fail; go vet exit 0 with empty output
  - artifact: assets/AGENTS.md
- [x] 4. 执行 `make sync-assets` 同步 `assets/` 至 `internal/command/assets/`，运行全量测试与静态检查确认所有资产测试、预算测试与回归测试全绿。
  - cmd: make sync-assets && diff -rq assets internal/command/assets && GOPROXY=https://goproxy.cn,direct go test -count=1 -v ./internal/command -run "TestPackagedSkill|TestCostAware|TestAgentRules|TestImplement|TestReview|TestPlan|TestIssueTracker"
  - exit: 0
  - output: diff -rq assets internal/command/assets → empty output, exit 0; 17 tests PASS, 0 FAIL; ok flowforge/internal/command 0.093s
  - artifact: internal/command/assets
  - cmd: GOPROXY=https://goproxy.cn,direct go test -count=1 ./internal/... && go vet ./cmd/... ./internal/...
  - exit: 0
  - output: ok flowforge/internal/command 3.067s; ok flowforge/internal/tracker 0.742s; 6 packages ok (command/config/subagent/tracker/update/verify), version no test files, 0 fail; go vet exit 0 with empty output
  - artifact: internal/command/assets
- [x] 5. Fix: 在 `internal/command/frontier_test.go` 的 `TestFrontierRoutesNeedsRefineSeparatelyFromGaps` 中，将文本段落顺序断言的否定合取条件改写为等价的直接比较，消除新增的 QF1001；保留 READY < NEEDS REFINE < GAPS 的断言语义。
  - cmd: GOPROXY=https://goproxy.cn,direct go test ./internal/command -run TestFrontierRoutesNeedsRefineSeparatelyFromGaps
  - exit: 0
  - output: ok flowforge/internal/command 0.006s; --- PASS: TestFrontierRoutesNeedsRefineSeparatelyFromGaps (0.00s); PASS
  - artifact: internal/command/frontier_test.go

## Constraints

- must not 引入通过 CLI 传大段长文本的接口 — [AGENTS.md](../../../../../../AGENTS.md#核心设计原则)
- must not 修改 Issue Schema 头规范或破坏现有 CLI 命令的参数签名与兼容语义 — [AGENTS.md](../../../../../../AGENTS.md#boundaries)
- must not 在 `assets/` 中写入本仓库专用的双机拓扑、本机路径或 Repo ID — [AGENTS.md](../../../../../../AGENTS.md#boundaries)
- must 修改 `assets/` 后同步 `internal/command/assets/`（`make sync-assets`）并保证 `go test ./internal/...` 全绿 — [AGENTS.md](../../../../../../AGENTS.md#commands)
- must 保持托管 `.gitignore` 对 `.flowforge/verify-logs/`、`.flowforge/verify-state.json` 与 `.flowforge/config.yaml` 的精确路径忽略，禁止整目录忽略 `.flowforge/` — [ADR 0002](../../../../../adr/0002-deploy-artifact-localization-and-model-chain.md)
- must 保持 `frontier` 默认输出满足 `MaxAgentOutputBytes = 16KB` 预算锁定约束 — [output_budget.go](../../../../../../internal/command/output_budget.go)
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

## Implementation note

### Phase 0 — execution confirmation

- **Group executed:** the ticket's single continuous group (`### Verification schedule`, Changes 1–4). Published checks and expected results: `GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run "TestFrontier|TestAgentFacingChannelsWithinBudget|TestMaxAgentOutputBytesLocked"` (all pass); `GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run "TestUpgradeSyncManagesGitignore|TestEnsureDeployArtifactGitignore|TestGitignore"` (all pass); `make sync-assets && diff -rq assets internal/command/assets && GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run "TestPackagedSkill|TestCostAware|TestAgentRules|TestImplement|TestReview|TestPlan|TestIssueTracker"` (all pass, `diff -rq` exit 0); `GOPROXY=https://goproxy.cn,direct go test ./internal/... && go vet ./cmd/... ./internal/...` (all pass, 0 fail).
- **Failure conditions that send the work back:** a long-text CLI interface, an Issue Schema header or existing CLI signature/compat change (including `--include-gaps` semantics), a host topology / local path / Repo ID in `assets/`, a `frontier` default output above `MaxAgentOutputBytes = 16KB`, an `.flowforge/` whole-directory ignore, deleting or weakening any clause `cost_aware_assets_test.go` / `assets_deploy_test.go` asserts, a schedule that no longer matches this fixed point, a named command that does not exist, or a need to modify a test outside the write set.
- **Write set this round:** `internal/command/frontier.go`, `internal/command/frontier_test.go`, `internal/command/assets_deploy.go`, `internal/command/init_test.go`, `assets/skills/flowforge-{align,solution-design,plan,review,implement}/SKILL.md`, `assets/agents/issue-tracker.md`, `assets/AGENTS.md` (+ the `make sync-assets` mirror `internal/command/assets/`, gitignored).
- **Test permission:** this round edits `internal/command/frontier_test.go` (Change 1) and `internal/command/init_test.go` (Change 2), both preset test files inside the write set, under a test-author grant (role `plan`, session `01a236e9-cb7e-772e-8da6-40b621d4991b`, grant record `.flowforge/test-author-grants/01a236e9-cb7e-772e-8da6-40b621d4991b.json`) obtained before any edit and applied with the edit tool only — no shell write path to any `*_test.go`. No other test file was touched: `cost_aware_assets_test.go` and `assets_deploy_test.go` are byte-identical and pass.
- **Exceptions:** none. One mechanical consequence not spelled out in the Change text: the text-mode "all tasks resolved/closed" early return now also requires `len(needsRefine) == 0`, otherwise a proposal holding only skeleton tickets would print "All tasks … are resolved/closed." instead of the required `=== NEEDS REFINE ===` section. No other behaviour changed.

### Completed Changes

All four Changes (1–4) are implemented and checked off; each carries the evidence quadruple of the group run that verifies it, plus the full-regression run that covers the whole fixed point. Nothing is left unchecked.

Files delivered: `internal/command/frontier.go` (five-tuple `classifyReady` / `effectiveReady` / `--feature` filter / `needs_refine` JSON key in both modes / text section / Long text), `internal/command/frontier_test.go` (JSON key list + 5-arity call sites + new fixture and two new tests), `internal/command/assets_deploy.go` and `internal/command/init_test.go` (10 → 12 managed `.gitignore` entries), the five skill files, `assets/agents/issue-tracker.md`, `assets/AGENTS.md`, and the regenerated `internal/command/assets/` mirror.

Write-set compliance: all modifications are within the declared write set. No constraints file, no Issue Schema header, no `output_budget.go`, no `internal/verify/`, no subagent definition and no ticket outside this one was touched.

### Verification runs (one continuous group, each run once at this fixed point)

1. `GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run "TestFrontier|TestAgentFacingChannelsWithinBudget|TestMaxAgentOutputBytesLocked"` → exit `0`; 17 top-level tests PASS, 0 FAIL, `ok flowforge/internal/command 0.086s`. Covers Done item 1 / Change 1: the new `TestFrontierRoutesNeedsRefineSeparatelyFromGaps` (READY / NEEDS REFINE / GAPS mutually exclusive in both projections, text order `READY < NEEDS REFINE < GAPS`, `--feature` scoping) and `TestFrontierKeepsMixedGapTicketsOutOfNeedsRefine` (mixed gap stays in `GAPS`, waived incomplete contract stays READY), with `TestFrontierExcludesIncompleteExecutionContractsUnlessGapsAreIncluded` and `TestFrontierJSONCarriesAllGroupsAndDiagnostics` green. Budget observations logged by the same run: `frontier json=false: 7470 bytes`, `frontier json=true: 8180 bytes` against `MaxAgentOutputBytes = 16384`; `TestMaxAgentOutputBytesLocked` still pins the constant.
2. `GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run "TestUpgradeSyncManagesGitignore|TestEnsureDeployArtifactGitignore|TestGitignore"` → exit `0`; 4 top-level tests PASS, 0 FAIL, `ok flowforge/internal/command 0.089s`. Covers Done item 2 / Change 2, which asserts the 12 managed entries appear exactly once, that the block header is not duplicated, and that a bare `.flowforge/` entry is absent.
3. `make sync-assets && diff -rq assets internal/command/assets && GOPROXY=https://goproxy.cn,direct go test -count=1 -v ./internal/command -run "TestPackagedSkill|TestCostAware|TestAgentRules|TestImplement|TestReview|TestPlan|TestIssueTracker"` → exit `0`; `diff -rq` printed nothing (exit `0`), 17 top-level tests PASS, 0 FAIL, `ok flowforge/internal/command 0.093s`. Covers Done item 3 / Changes 3–4 and the constraint that no asserted clause was weakened: `TestPackagedSkillPointersResolve`, `TestCostAwareContinuousDeliveryContracts`, `TestCostAwareRulePackageSourceEmbeddedDeployed`, `TestCostAwareRolesSourceEmbeddedDeployed`, `TestImplementSkillCarriesWeakExecutorContract`, `TestImplementerPromptPinsLoopContracts`, `TestImplementPreflightRejectsIncompleteExecutionContract`, `TestReviewSkillCarriesRound0Audit`, `TestReviewSkillDescribesRepairEscalation`, `TestPlanSkillDeclaresModeLine`, `TestIssueTrackerDescribesRepairWorkflow` all pass (`TestBlockAndRecordContractPinned` and the remaining name-matching tests were run green by the same command; the run's own PASS list carries all 17).
4. `GOPROXY=https://goproxy.cn,direct go test -count=1 ./internal/... && go vet ./cmd/... ./internal/...` → exit `0` and `0`; six packages `ok` (command 3.067s, config 0.030s, subagent 0.025s, tracker 0.742s, update 0.612s, verify 0.052s), `version` has no test files, `go vet` printed nothing. Covers Done item 4 and re-covers Changes 1–4 at the same fixed point.

Two rounds of the same published checks were executed and only the later one is recorded. The first round ran after all four Changes were in place; the second round ran after the only post-implementation edits: `gofmt` alignment of the new `needs_refine` map keys in `internal/command/frontier.go` (whitespace only, compiled output identical — Go's test cache hit proves it) and the ticket's own `- artifact:` value for Change 4 (moving off a parenthetical annotation that `evaluateEvidenceQuadruple` resolves as a path). Runs 3 and 4 carry `-count=1` so no cached result is counted; runs 1 and 2 executed uncached in both rounds.

Extra observation outside the schedule (not an acceptance event): `go run ./cmd/flowforge frontier --feature cli-deterministic-verification` exits `0` and lists ticket 03 itself under READY; `go run ./cmd/flowforge frontier --json` (whole notebook) emits `"needs_refine":null` and `go run ./cmd/flowforge frontier --json --full --feature cli-deterministic-verification` emits `"needs_refine": []` — the key is present in both modes, and the queue is empty in this repository because every ticket other than 03 is closed and 03 has a complete execution contract. `frontier --help` now reads "then projects clean, warning, needs-refine, gap, claimed, and blocked executable work."

### Implementation decisions worth review attention

- **Refine split predicate.** A ticket reaches `needsRefine` only when, after the existing blocker/`standards-pending` escalation and legacy-metadata skip, the highest unwaived severity is `gap` **and** at least one such gap is `execution-contract-incomplete` **and** no other unwaived gap code is present. The `switch` became a condition `switch` so the gap branch can consult both flags; blocker precedence is untouched (a gap followed by a blocker still lands in `blocked`).
- **`--include-gaps` order.** `effectiveReady` appends `needsRefine` before `gaps`, keeping the shipped set of admitted tickets identical under the override (only intra-group ordering changed, and no test asserts that order).
- **JSON shape.** `needs_refine` is a pure addition next to `gaps` in both the compact and `--full` maps, using the existing `ticketRefs` projection, so an empty queue serialises as `null`/`[]` exactly like the sibling queues already do.
- **Managed `.gitignore`.** The two new entries sit with the other `.flowforge/` per-machine artifacts (`.flowforge/test-author-grants/` etc.), each ignored by exact path; `.flowforge/config.yaml` stays a single-file entry and no bare `.flowforge/` line is added.
- **Asset wording.** Every updated stage Skill keeps its existing contract clauses verbatim (`Fix verification`, `execution-contract-incomplete`, `at most 2 times`, `5 failed repair rounds`, `zero Round 0 gaps`, the `_shared` anchors), replaces only the "append by hand / v1 ships no journal stamp subcommand" instruction with `flowforge journal record`, and keeps the frontmatter skeleton and field list as the documented reference shape. `assets/AGENTS.md` describes only the generic multi-host FlowForge workflow — no host topology, local path, or Repo ID was introduced.

## Completion evidence

- Delivered behavior: `frontier` separates unblocked tickets with only an unwaived `execution-contract-incomplete` gap into `NEEDS REFINE` / `needs_refine`; mixed gaps stay in `GAPS`; `--include-gaps`, `--feature`, and the 16KB output budget retain their contracts. Managed `.gitignore` has exact `.flowforge/verify-logs/` and `.flowforge/verify-state.json` entries; five managed Skills, issue-tracker instructions, and AGENTS guidance use `flowforge journal record`, `flowforge verify`, and direct log inspection.
- Implementation reference: `410e68d` (baseline `6f0001b`) plus Fix 5 on `internal/command/frontier_test.go:417`, closed in the next commit. Asset producer `assets/` and embedded consumer `internal/command/assets/` agree after `make sync-assets && diff -rq` (exit 0).
- Verification: the four scheduled groups in `## Implementation note` passed (frontier/budget, gitignore management, packaged Skill and asset contracts, full `go test ./internal/...` plus `go vet ./cmd/... ./internal/...`). Fix 5 targeted `go test ./internal/command -run TestFrontierRoutesNeedsRefineSeparatelyFromGaps` passed; 343 boolean combinations matched the old assertion; new QF1001 disappeared and 27 unrelated baseline lint diagnostics remain. `flowforge check --dir ff-wiki/proposals/cli-deterministic-verification --strict --full` passed.
- Dual-axis review: Round 1 Spec 0 findings; Standards 1 Low (new QF1001), disposition Fix 5. Round 2 re-review closed the Standards finding and found no new Spec or Standards issue. No design returns or repair tickets.
- Scope: all tracked edits within the ticket Write set; `assets/` contains no local host topology, paths, or Repo IDs. MacBook desktop GUI verification and release/merge decision remain for the receiving host (this ticket changes CLI and managed text only).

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

- must 主输出（含 `--json`）写往 `cmd.OutOrStdout()` / `stdout`，告警与错误写往 `cmd.ErrOrStderr()` / `stderr` — [root.go](../../../../../../internal/command/root.go)
- `assets/AGENTS.md` 更新仅描述通用多宿主 FlowForge 工作流，严禁出现 MacBook/NUC 主机拓扑或本机路径。

---
## Review rounds
### Round 1
- Fixed point: 410e68d（基线 6f0001b）
- Fix verification: 管辖 Fix 5；允许写集仅 `internal/command/frontier_test.go`。反例：任意两段顺序颠倒或段落缺失时测试仍必须失败。修复后实际运行 `go test ./internal/command -run TestFrontierRoutesNeedsRefineSeparatelyFromGaps`，并比较 golangci-lint 结果，确认新增的 frontier_test.go QF1001 消失；基线既有诊断不计为本项失败。原 Done and verify 四项保持有效；拟复用主会话针对 410e68d 已记录的全量测试、go vet、预算、资产同步和严格检查证据。若修复扩大到生产代码、共享接口、配置或其他文件，重新运行受影响的原验收检查。
- Standards: [Low] internal/command/frontier_test.go:417 — 新增 QF1001，直接比较即可等价消除。
- Spec: none（分流、JSON、--include-gaps、预算、托管 .gitignore 与受管 Skill 契约均通过）
- Fix changes: 5（待派发）
- Design returns: none
- Repair: none
- Counts: review invocations 1 / Fix batches actually dispatched 0 / recurrences 0

#### Fix batch 1 (Fix 5) — execution confirmation

- **Group executed:** Round 1 `Fix verification` for Change 5 only. Published checks: `GOPROXY=https://goproxy.cn,direct go test ./internal/command -run TestFrontierRoutesNeedsRefineSeparatelyFromGaps` (must pass) and `golangci-lint run ./internal/command/...` compared against the pre-fix baseline (the `internal/command/frontier_test.go:417` QF1001 must disappear; pre-existing baseline diagnostics are not this Fix's failure). The original four Done and verify items stay valid and are proposed for reuse from the main session's `410e68d` evidence; they are re-run only if this Fix leaves `internal/command/frontier_test.go` and the ticket markdown.
- **Failure conditions that send the work back:** a non-equivalent rewrite (any two sections swapped, or a missing section, must still fail the test), a change to production code, a shared interface, configuration, or any file outside `internal/command/frontier_test.go` + this ticket, a Fix verification command that does not exist, or a grant that is not valid for `role: plan`, `paths: ["internal/command/frontier_test.go"]`.
- **Write set this round:** `internal/command/frontier_test.go` and this ticket only.
- **Test permission:** test-author grant `.flowforge/test-author-grants/01a236f8-c852-7702-9020-66168ef40e09.json`, role `plan`, path `internal/command/frontier_test.go`, verified `status: valid` before the edit and applied with the edit tool only — no shell write path to any `*_test.go`.

#### Fix batch 1 (Fix 5) — result

- **Fix body:** `internal/command/frontier_test.go:417` 的 `! (readyAt < refineAt && refineAt < gapsAt)` 改写为等价直接比较 `readyAt >= refineAt || refineAt >= gapsAt`；前置三段 `x < 0` 守卫不变（短路时直接报出段落缺失），`t.Fatalf` 消息不变，`readySection/refineSection/gapsSection` 切片逻辑不变。无生产代码、无辅助函数、无新断言。
- **Run 1 (targeted test):** `GOPROXY=https://goproxy.cn,direct go test ./internal/command -run TestFrontierRoutesNeedsRefineSeparatelyFromGaps` → exit `0`，`ok flowforge/internal/command 0.006s`；同一命令加 `-count=1 -v` 复跑一次取逐字证据：`--- PASS: TestFrontierRoutesNeedsRefineSeparatelyFromGaps (0.00s)` / `PASS` / `ok flowforge/internal/command 0.006s`（无缓存）。
- **Run 2 (lint comparison, same fixed point):** `golangci-lint run ./internal/command/...` → exit `1`（基线亦为 `1`）。修复前：28 项（errcheck 19 / ineffassign 1 / staticcheck 4 / unused 4），其中 `internal/command/frontier_test.go:417:50: QF1001: could apply De Morgan's law (staticcheck)`；修复后：27 项（errcheck 19 / ineffassign 1 / staticcheck 3 / unused 4），`frontier_test.go` 命中数 0。基线遗留诊断未消除也未新增，不计为本项失败。
- **Counterexample evidence (反例仍失败):** 以独立一次性程序对 `a/b/c ∈ {-3,-1,0,1,2,5,9}` 全组合枚举，旧条件与新条件 343/343 判定一致（mismatch 0），其中顺序正确 `0<5<9` 判定 false（测试通过），`5<0<9`、`0<9<5`、`9<5<0`（两段顺序颠倒/反序）与 `-1` 缺失任一/全部段落全部判定 true（测试失败）。故“任意两段顺序颠倒或段落缺失时测试仍必须失败”不被本 Fix 削弱。
- **Reuse proposal:** 原 Done and verify 四项本次未重跑，拟复用主会话针对 `410e68d` 记录的全量测试、`go vet`、预算、资产同步与严格检查证据；本 Fix 只改 `internal/command/frontier_test.go` 的一个布尔表达式与票面 markdown，未触及生产代码、共享接口或配置，不影响上述四项的结论。是否接受复用的判断权在审查会话。
- **Files changed this batch:** `internal/command/frontier_test.go`、本票 markdown。Write-set compliance: All modifications within write set.
- **Observed but untouched (out of Fix 5 scope):** `internal/command/frontier_test.go` 在 `410e68d` 即已不符合 `gofmt`（`gofmt -l` 在修复前后都列出该文件；差异首例为 `TestStrictCheckValidatesRequirementAndDesignWithoutTickets` 第 62 行的单行 `defer func() { … }()`）。本批次仅做等价条件改写，未顺手格式化以守住写集与最小变更。
- **Status:** ticket 保持 `open`，未 commit、未 push；收口与 Completion evidence 归审查/主会话。
### Round 2
- Fixed point: 410e68d + working tree Fix 5 (`internal/command/frontier_test.go:417`).
- Standards: none; Round 1 QF1001 closed by direct comparison `readyAt >= refineAt || refineAt >= gapsAt`, with three missing-section guards intact. Lint returned to the 27 pre-existing diagnostics.
- Spec: none; READY < NEEDS REFINE < GAPS and missing-section failure semantics preserved (343/343 boolean combinations equivalent). Targeted frontier routing test passed.
- Fix changes: none; design returns: none; repair: none. Two review invocations and one Fix batch, no recurrence; verdict: pass, ready to close.
