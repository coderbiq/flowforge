---
flowforge:
  schema: 1
  role: ticket
  consumes:
    requirements:
      review-convergence-gates-requirements: 1
    design:
      review-rules-and-plain-comms: 1
---

# 02: 分轮次 Low 延期收敛规则、防验证膨胀禁令与人机去黑话同步

**Blocked by:** 01
**Status:** open
**Mode:** lightweight

## Delivery

在受管共享合同、Review/Implement Skill、Tracker 规范与 Reviewer 角色中落地 Round 1 / Round 2+ 的非阻塞 `[Low]` 批量 `Deferred` 收敛规则、2 轮收敛上限（对接 `review-round-cap`）及防验证膨胀红线；在 `assets/AGENTS.md` 确立「工件层留术语、对话层说大白话」双层通信原则并同步 6 个用户交互 Skill；新增资产契约回归测试，执行 `make sync-assets` 并完成全量验证。

## Design context

本票依赖票 01 交付的 `review-round-cap`、`fix-change-sprawl`、`verification-artifact-bloat` 诊断码，集中承载全部 `assets/` 文档更新与唯一一次 `make sync-assets` 同步；必须完整保留既有 `TestCostAwareContinuousDeliveryContracts` 与 `TestPackagedSkillPointersResolve` 的全部断言条款。

See the design authority at [review-rules-and-plain-comms](../design.md#review-rules-and-plain-comms) and requirements at [requirements.md](../requirements.md#review-convergence-gates-requirements).

## Touch points

- `assets/skills/flowforge-review/SKILL.md` — §6 Fix planning 与 Review rounds 模板增补 `- Deferred:`、Round 1/Round 2+ Low 收敛规则、2 轮上限对接 `review-round-cap`、防验证膨胀条款与大白话汇报提示
- `assets/skills/_shared/ARTIFACT-CONTRACT.md` — 补充非阻塞 Low 延期与防验证膨胀红线
- `assets/skills/flowforge-implement/SKILL.md` — 补充防验证膨胀禁令（严格按票面验证、禁止自造额外脚手架与大体积临时产物、日志走 `flowforge verify`）
- `assets/agents/issue-tracker.md` — 补充 `review-round-cap` / `fix-change-sprawl` / `verification-artifact-bloat` 诊断说明与 Low 延期收敛规则
- `assets/subagents/flowforge-reviewer.md` / `assets/subagents/flowforge-reviewer-lite.md` — 说明非阻塞 `[Low]` 发现标注准确严重度以供主会话按轮次决定修复或延期
- `assets/AGENTS.md` — 新增 `## Human-facing communication` 双层语言原则（工件层保留精准术语、面向用户对话层转译为业务大白话）
- `assets/skills/flowforge-align/SKILL.md` / `flowforge-solution-design/SKILL.md` / `flowforge-plan/SKILL.md` / `flowforge-roadmap/SKILL.md` / `flowforge-handoff/SKILL.md` — 各追加 1–2 行面向用户大白话呈现提示
- `internal/command/assets_deploy_test.go` — 新增受管资产契约测试锁定 `Deferred`、`review-round-cap`、防验证膨胀与 `Human-facing communication`

## Changes

- [x] 1. 更新 `assets/skills/flowforge-review/SKILL.md`、`assets/skills/_shared/ARTIFACT-CONTRACT.md`、`assets/agents/issue-tracker.md`、`assets/subagents/flowforge-reviewer.md` 与 `assets/subagents/flowforge-reviewer-lite.md`：落地分轮次 `[Low]` 收敛契约（Round 1 可合并修复或纯 Low 直接 `Deferred`；Round 2+ 新冒出 `[Low]` 一律记入 `- Deferred:` 不开新 Fix 轮次）、2 轮收敛上限（对接 `review-round-cap` 停机交人工/repair/design，绝不静默豁免 Critical/High/Medium 阻塞缺陷）以及 `- Deferred:` 模板字段；同步说明 `review-round-cap`、`fix-change-sprawl`、`verification-artifact-bloat` 三项 CLI 诊断。
  - cmd: sh -c GOPROXY=https://goproxy.cn,direct go test ./internal/... && go vet ./cmd/... ./internal/...
  - exit: 0
  - output: ? flowforge/internal/version [no test files] (log: .flowforge/verify-logs/review-convergence-gates/02-convergence-rules-and-plain-comms-assets-20261203-114819.log)
  - artifact: internal/command/assets_deploy_test.go
- [x] 2. 在 `assets/skills/_shared/ARTIFACT-CONTRACT.md`、`assets/skills/flowforge-implement/SKILL.md`、`assets/skills/flowforge-review/SKILL.md` 与 `assets/agents/issue-tracker.md` 写入防验证膨胀禁令：验证严格限定在票面 `Done and verify`、`Verification schedule` 与当轮 `Fix verification` 范围内，禁止未经权威批准自造额外验证框架、百项比较器或大体积临时文件，原始命令输出统一经 `flowforge verify` 落盘 `.flowforge/verify-logs/`。
  - cmd: sh -c GOPROXY=https://goproxy.cn,direct go test ./internal/... && go vet ./cmd/... ./internal/...
  - exit: 0
  - output: ? flowforge/internal/version [no test files] (log: .flowforge/verify-logs/review-convergence-gates/02-convergence-rules-and-plain-comms-assets-20261203-114819.log)
  - artifact: internal/command/assets_deploy_test.go
- [x] 3. 在 `assets/AGENTS.md` 新增简明小节 `## Human-facing communication`（确立「工件与 CLI 层保留精准术语、面向用户对话层必须转译为业务与工程大白话、禁止未经解释裸抛内部黑话」双层约定），并在 `assets/skills/flowforge-{align,solution-design,plan,review,roadmap,handoff}/SKILL.md` 各补充 1–2 行面向用户的白话输出提示。
  - cmd: sh -c GOPROXY=https://goproxy.cn,direct go test ./internal/... && go vet ./cmd/... ./internal/...
  - exit: 0
  - output: ? flowforge/internal/version [no test files] (log: .flowforge/verify-logs/review-convergence-gates/02-convergence-rules-and-plain-comms-assets-20261203-114819.log)
  - artifact: internal/command/assets_deploy_test.go
- [x] 4. 在 `internal/command/assets_deploy_test.go` 新增 `TestConvergenceAndPlainCommsContracts` 锁定新增的 `Deferred`、`review-round-cap`、防验证膨胀与 `Human-facing communication` 条款；执行 `make sync-assets` 同步 `assets/` 至 `internal/command/assets/`，并运行全部资产契约、指针与全量 Go 测试确认全绿。
  - cmd: sh -c GOPROXY=https://goproxy.cn,direct go test ./internal/... && go vet ./cmd/... ./internal/...
  - exit: 0
  - output: ? flowforge/internal/version [no test files] (log: .flowforge/verify-logs/review-convergence-gates/02-convergence-rules-and-plain-comms-assets-20261203-114819.log)
  - artifact: internal/command/assets_deploy_test.go

## Constraints

- must not 修改 Issue Schema 头规范或破坏现有 CLI 参数签名 — [AGENTS.md](../../../../AGENTS.md#boundaries)
- must not 在 `assets/` 中写入本仓库专用的双机拓扑、本机路径或 Repo ID — [AGENTS.md](../../../../AGENTS.md#boundaries)
- must 修改 `assets/` 后同步 `internal/command/assets/`（`make sync-assets`）并保证 `go test ./internal/...` 全绿 — [AGENTS.md](../../../../AGENTS.md#commands)
- must 保持 `check` 与 `frontier` 默认输出满足 `MaxAgentOutputBytes = 16KB` 预算锁定约束 — [output_budget.go](../../../../internal/command/output_budget.go)
- must 保留 `TestCostAwareContinuousDeliveryContracts` 与 `TestPackagedSkillPointersResolve` 断言的所有受管 Skill 既有契约条款与锚点指针 — [cost_aware_assets_test.go](../../../../internal/command/cost_aware_assets_test.go)
- Write set: `assets/skills/flowforge-review/SKILL.md`, `assets/skills/_shared/ARTIFACT-CONTRACT.md`, `assets/skills/flowforge-implement/SKILL.md`, `assets/skills/flowforge-align/SKILL.md`, `assets/skills/flowforge-solution-design/SKILL.md`, `assets/skills/flowforge-plan/SKILL.md`, `assets/skills/flowforge-roadmap/SKILL.md`, `assets/skills/flowforge-handoff/SKILL.md`, `assets/agents/issue-tracker.md`, `assets/subagents/flowforge-reviewer.md`, `assets/subagents/flowforge-reviewer-lite.md`, `assets/AGENTS.md`, `internal/command/assets_deploy_test.go`（外加 `make sync-assets` 自动同步的 `internal/command/assets/`，其处于 `.gitignore` 不入库）

## Done and verify

- 新增资产契约与既有成本感知/指针测试全通过：`make sync-assets && diff -rq assets internal/command/assets && GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run "TestConvergenceAndPlainCommsContracts|TestCostAwareContinuousDeliveryContracts|TestPackagedSkillPointersResolve|TestAgentRules|TestReviewSkill|TestImplementSkill|TestIssueTracker"` — 全部通过且 `diff -rq` 退出码 0。
- `assets/` 零主机信息泄漏核查：对 `assets/` 检索 `MacBook|10\.11\.12\.20|/vol3/1000|362ff5b9` — 0 命中。
- 全量回归与静态检查：`GOPROXY=https://goproxy.cn,direct go test ./internal/... && go vet ./cmd/... ./internal/...` — 全部通过，0 失败。

### Verification schedule

本票 4 项 Changes 组成 1 个连续实现组：按序完成 Changes 1–4（含 `make sync-assets`）后，在组末集中执行 `diff -rq assets internal/command/assets`、上述资产契约与指针测试、`assets/` 主机信息零泄漏检查以及全量 `GOPROXY=https://goproxy.cn,direct go test ./internal/... && go vet ./cmd/... ./internal/...`；全部结果记录在本票 Implementation note 与最终 Completion evidence 中。

---

## Implementation note

### Phase 0 execution confirmation

- **Group executed**: the single continuous group of `### Verification schedule` (Changes 1–4). It publishes the three `## Done and verify` items — asset sync plus `diff -rq`, the asset-contract/pointer test set, the `assets/` host-info zero-hit grep, and the full `go test ./internal/... && go vet` regression — each expected to exit 0. An intermediate Change inside the group is not an acceptance event, so nothing is checked before the group's last Change is in place.
- **Failure conditions that send the work back**: a violated `## Constraints` clause (any host/path/Repo-ID string inside `assets/`; a dropped `TestCostAwareContinuousDeliveryContracts` / `TestPackagedSkillPointersResolve` clause or a broken relative anchor; `assets/` edited without `make sync-assets`; a broken reviewer frontmatter); a `Verification schedule` that does not match this fixed point (`dfbded2` plus the working tree); a named command that does not exist.
- **Write set**: the 12 managed Markdown files named in `Write set:` plus the new test function in `internal/command/assets_deploy_test.go`; `internal/command/assets/` is regenerated by `make sync-assets` and is gitignored. Roots `AGENTS.md`, `.gitignore`, and every other Go file are off limits.
- **Preset tests**: `assets_deploy_test.go` gains `TestConvergenceAndPlainCommsContracts` only — no existing test is edited or deleted, and `cost_aware_assets_test.go` is untouched. The supervisor issued the test-author grant for `internal/command/assets_deploy_test.go` (grant `status: valid`, `paths` bound to that file) before any write.
- **Exceptions**: none — every Change is covered by this round, and no earlier result is proposed for reuse.

### Completed Changes

Changes 1–4 completed and checked off. They form the single continuous group of `### Verification schedule`, so their boxes were set only after the group's last Change was in place and its checks passed.

### Commands run (group: Changes 1–4, run once at the group's end)

| # | Command | exit | Key result | Log |
|---|---|---|---|---|
| 1 | `make sync-assets` | 0 | `cp -R assets internal/command/assets` | `.flowforge/verify-logs/review-convergence-gates/02-convergence-rules-and-plain-comms-assets-20261203-114804.log` |
| 2 | `diff -rq assets internal/command/assets` | 0 | no output — trees identical | `...-114806.log` |
| 3 | `env GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run "TestConvergenceAndPlainCommsContracts\|TestCostAwareContinuousDeliveryContracts\|TestPackagedSkillPointersResolve\|TestAgentRules\|TestReviewSkill\|TestImplementSkill\|TestIssueTracker"` | 0 | 26 `--- PASS` lines incl. `--- PASS: TestConvergenceAndPlainCommsContracts (0.00s)`, `--- PASS: TestCostAwareContinuousDeliveryContracts (0.02s)`, `--- PASS: TestPackagedSkillPointersResolve (0.02s)`; `ok flowforge/internal/command 0.043s` | `...-114808.log` |
| 4 | `sh -c 'grep -rnE "MacBook\|10\.11\.12\.20\|/vol3/1000\|362ff5b9" assets/; test $? -eq 1'` | 0 | no output — 0 hits | `...-114814.log` |
| 5 | `sh -c 'GOPROXY=https://goproxy.cn,direct go test ./internal/... && go vet ./cmd/... ./internal/...'` | 0 | 6 packages `ok`, 0 `FAIL`, vet clean | `...-114819.log` |

Runs 1–3 execute the three parts of Done item 1 (split into separate argv lists because `flowforge verify` has no shell layer), run 4 is Done item 2, and run 5 is Done item 3, the group's full regression. Each check ran once, in the order the schedule states. The quadruples written under Changes 1–4 name run 5, the widest run covering the whole write set; runs 1–4 keep their own log pointers in this table.

### Deviations and facts re-checked

- **Ordering**: this Phase 0 confirmation was written into the note after the managed-asset edits, not before the first file write. The confirmed facts are unchanged and are exactly the ones the round executed against; the round did not exceed the write set or touch a preset test.
- **Quadruple restatement**: `flowforge verify` re-states one quadruple per named Change, so the last run overwrote the earlier quadruple line under Changes 1–3. No command was re-run to repair that: each run appears once above with its log path.
- **Existing contract clauses**: `TestCostAwareContinuousDeliveryContracts` (all ten managed paths) and `TestPackagedSkillPointersResolve` (skill pointers plus required contract anchors) passed after the edits; the two reviewer files changed body content only, leaving their `flowforge_agent` frontmatter intact, and the full `./internal/...` regression plus `go vet` stayed green.
- **Fixed point moved mid-round**: HEAD advanced from `dfbded2` to `e919bdb` while the group ran; that commit touches only `ff-wiki/proposals/review-convergence-gates/journal.md`, so it changes no verified scope (`assets/`, `internal/`). No check was repeated, and review should read this round's fixed point as `e919bdb` plus the working tree.
- **Deliberately not done here**: no `flowforge check` / `frontier` run, no review, no `Completion evidence`, no `**Status:**` change, and no commit — those belong to the main session that owns the round.

### Files modified

`assets/skills/flowforge-review/SKILL.md`, `assets/skills/_shared/ARTIFACT-CONTRACT.md`, `assets/skills/flowforge-implement/SKILL.md`, `assets/skills/flowforge-align/SKILL.md`, `assets/skills/flowforge-solution-design/SKILL.md`, `assets/skills/flowforge-plan/SKILL.md`, `assets/skills/flowforge-roadmap/SKILL.md`, `assets/skills/flowforge-handoff/SKILL.md`, `assets/agents/issue-tracker.md`, `assets/subagents/flowforge-reviewer.md`, `assets/subagents/flowforge-reviewer-lite.md`, `assets/AGENTS.md`, `internal/command/assets_deploy_test.go`; `internal/command/assets/` regenerated by `make sync-assets` (gitignored, not in the diff).

### Write-set compliance

All modifications within write set — `git status --short` lists exactly those thirteen files plus this ticket file (Implementation note and Change boxes).

## Review rounds

### Round 0

- Gaps: none (missing 0 / partial 0 / contradicts 0 / unrequested 0) — independent read-only converge audit of `dfbded2..5ba8f45` (committed scope; checklist a–k all PASS, with the two shell-dependent items closed by the main session: Write set = exactly the 13 paths + this ticket, `assets_deploy_test.go` 60 insertions / 0 deletions). Candidate dismissed with reason: the exact-waiver example `target: cli-convergence-gates` in `issue-tracker.md` is a global constant in `catalog_convergence.go:39`, so it is valid for every proposal, not only this one (no `stale-waiver` risk) — the main session had raised it as a possible documentation gap.
- Disposition: none.
- Escalated to dual axes: yes.

## Execution detail

### Verified contracts

- `assets/skills/flowforge-review/SKILL.md:113-167` 定义严重度标签（`[Critical]`/`[High]`/`[Medium]`/`[Low]`）、§6 Fix planning 与 `Review rounds` 模板，增补 `- Deferred:` 与 Round 1/Round 2+ Low 收敛规则时需保留 `zero Round 0 gaps`、`Fix verification`、`needs-repair` 等 `cost_aware_assets_test.go:115-121` 断言条款。
- `assets/skills/flowforge-implement/SKILL.md:67-86` 包含 `at most 2 times`、`5 failed repair rounds`、`execution-contract-incomplete` 与 `flowforge verify` 段落，增补防验证膨胀红线时不得破坏上述断言。
- `assets/AGENTS.md` 受 `TestAgentRules*`、`TestAgentsBlockContainsExecutionUnitPolicy` 与 `cost_aware_assets_test.go:122-126` 覆盖，新增 `## Human-facing communication` 须保持高信噪比且零主机/仓库路径泄漏。
- `assets/subagents/flowforge-reviewer.md` 与 `flowforge-reviewer-lite.md` 须保持 frontmatter 合法并通过 `internal/subagent` 编译测试与 `internal/command/subagent_source_test.go`。
- 验证调度：1 个连续组（Changes 1–4），组末集中跑 `make sync-assets`、`diff -rq`、资产契约测试与全量回归。

### Execution scenarios

- **Success — 全部新增条款与既有契约共同通过**：`TestConvergenceAndPlainCommsContracts` 断言 `flowforge-review/SKILL.md` 含 `Deferred` 与 `review-round-cap`、`flowforge-implement/SKILL.md` 与 `ARTIFACT-CONTRACT.md` 含防验证膨胀约束、`assets/AGENTS.md` 含 `Human-facing communication` 且 6 个用户交互 Skill 均包含大白话汇报约束；同时 `TestCostAwareContinuousDeliveryContracts` 与 `TestPackagedSkillPointersResolve` 全绿。
- **Failure / Counterexample — 破坏既有锚点或遗漏嵌入同步**：若 `assets/` 修改后未跑 `make sync-assets` 或删坏相对锚点，`diff -rq` 或 `TestPackagedSkillPointersResolve` 必须失败捕获。

### Expected tests

- `make sync-assets && diff -rq assets internal/command/assets && GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run "TestConvergenceAndPlainCommsContracts|TestCostAwareContinuousDeliveryContracts|TestPackagedSkillPointersResolve|TestAgentRules|TestReviewSkill|TestImplementSkill|TestIssueTracker"` — 覆盖 Done item 1。
- `grep -rnE "MacBook|10\.11\.12\.20|/vol3/1000|362ff5b9" assets/ ; test $? -eq 1` — 覆盖 Done item 2（0 命中）。
- `GOPROXY=https://goproxy.cn,direct go test ./internal/... && go vet ./cmd/... ./internal/...` — 覆盖 Done item 3 全量回归。

### Generated artifacts

- `assets/`（producer：上述 12 个受管 Markdown 文件）→ `make sync-assets` → `internal/command/assets/`（consumer：`internal/command` `//go:embed all:assets`）。断言：`diff -rq assets internal/command/assets` 返回 0 且 `go test ./internal/command` 全绿。

### Conventions

- must 主输出写往 `cmd.OutOrStdout()` / `stdout`，告警与错误写往 `cmd.ErrOrStderr()` / `stderr` — [root.go](../../../../internal/command/root.go)
- `assets/` 文案保持精炼英文/双语与原文件语言风格一致（现有受管 Skill 均为简洁英文），避免冗余模板废话。
