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
**Status:** closed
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
- [x] 6. Fix: (a) `assets/skills/flowforge-review/SKILL.md` §7 Return, the closing enumeration "Every finding either becomes a fix Change, a design return, a repair ticket, or an authority-owned disposition recorded in the Review rounds section" must admit the Deferred route as a fifth, review-owned disposition — append "or a review-recorded `- Deferred:` entry for a non-blocking `[Low]`" so §6 and §7 no longer disagree. (b) `assets/subagents/flowforge-reviewer.md` `## Severity labels`: the final sentence "A `[Low]` claim MUST name the concrete non-blocking behaviour it affects" is unsatisfiable for the style/naming/comment class the same paragraph allows — replace with "A `[Low]` claim MUST name the concrete file and line it concerns" and align the `[Low]` gloss with `flowforge-review/SKILL.md` §5 ("minor robustness: style, naming, comment, small smell"); `flowforge-reviewer-lite.md` keeps the same gloss. (c) `assets/AGENTS.md` `## Human-facing communication`: "Two language layers, one rule each" miscounts the three bullets that follow — change to "Two language layers, three rules". (d) `internal/command/assets_deploy_test.go` `TestConvergenceAndPlainCommsContracts`: strengthen the `flowforge-review/SKILL.md` assertions from word-level to clause-level so that deleting any one of the Round 1 rule, the Round 2+ rule, or the per-entry-reason requirement fails the test — assert on distinctive phrases from each of `**Round 1**`, `**Round 2 and later**`, `**Round cap**`, `one-line reason`, and `- Deferred:` in the template; reuse the existing package helpers (`readSkillBody` / `readFileString`) instead of the local `readAsset` closure where the path allows. Then `make sync-assets`.
  - cmd: sh -c make sync-assets && diff -rq assets internal/command/assets && GOPROXY=https://goproxy.cn,direct go test -count=1 ./internal/command -run "TestConvergenceAndPlainCommsContracts|TestCostAwareContinuousDeliveryContracts|TestPackagedSkillPointersResolve|TestAgentRules|TestReviewSkill"
  - exit: 0
  - output: ok flowforge/internal/command 0.040s (log: .flowforge/verify-logs/review-convergence-gates/02-convergence-rules-and-plain-comms-assets-20261203-120709.log)
  - artifact: assets/skills/flowforge-review/SKILL.md

## Constraints

- must not 修改 Issue Schema 头规范或破坏现有 CLI 参数签名 — [AGENTS.md](../../../../../../AGENTS.md#boundaries)
- must not 在 `assets/` 中写入本仓库专用的双机拓扑、本机路径或 Repo ID — [AGENTS.md](../../../../../../AGENTS.md#boundaries)
- must 修改 `assets/` 后同步 `internal/command/assets/`（`make sync-assets`）并保证 `go test ./internal/...` 全绿 — [AGENTS.md](../../../../../../AGENTS.md#commands)
- must 保持 `check` 与 `frontier` 默认输出满足 `MaxAgentOutputBytes = 16KB` 预算锁定约束 — [output_budget.go](../../../../../../internal/command/output_budget.go)
- must 保留 `TestCostAwareContinuousDeliveryContracts` 与 `TestPackagedSkillPointersResolve` 断言的所有受管 Skill 既有契约条款与锚点指针 — [cost_aware_assets_test.go](../../../../../../internal/command/cost_aware_assets_test.go)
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

### Fix round 1 (Change 6)

#### Phase 0: execution confirmation

- **Group executed**: the single entry of this round's effective verification entry, `### Round 1` → `Fix verification` (Change 6 has no `Verification schedule` group of its own, and the ticket's schedule published only the Changes 1–4 group already executed). It publishes two runs, each expected exit 0: `flowforge verify <this ticket> --changes 6 --artifact assets/skills/flowforge-review/SKILL.md --check -- sh -c 'make sync-assets && diff -rq assets internal/command/assets && GOPROXY=https://goproxy.cn,direct go test -count=1 ./internal/command -run "TestConvergenceAndPlainCommsContracts|TestCostAwareContinuousDeliveryContracts|TestPackagedSkillPointersResolve|TestAgentRules|TestReviewSkill"'`, and `GOPROXY=https://goproxy.cn,direct go vet ./internal/command`. Both run once, at the end, after all four clauses (a)–(d) are in place.
- **Failure conditions that send the work back**: a `## Constraints` clause violated — any host/path/Repo ID string written into `assets/`, a dropped `TestCostAwareContinuousDeliveryContracts` / `TestPackagedSkillPointersResolve` clause or anchor, `assets/` edited without `make sync-assets`, or a broken reviewer frontmatter; an edit needing a file outside the Change 6 write set; a `Fix verification` that does not match this fixed point (`0dbcedf` plus the working tree) or names a command that does not exist. Any of them stops the round before further writes.
- **Write set this round**: `assets/skills/flowforge-review/SKILL.md` (the §7 closing enumeration sentence only), `assets/subagents/flowforge-reviewer.md` (`## Severity labels` only, frontmatter untouched), `assets/AGENTS.md` (the `## Human-facing communication` count wording only), `internal/command/assets_deploy_test.go` (inside `TestConvergenceAndPlainCommsContracts` only), plus the gitignored `internal/command/assets/` output of `make sync-assets`. No other file may change.
- **Preset tests this round may not modify**: every other test function in `assets_deploy_test.go` (notably `TestPackagedSkillPointersResolve`, `TestAgentRules`, `TestReviewSkill`) and all of `cost_aware_assets_test.go`. The supervisor issued the test-author grant for `internal/command/assets_deploy_test.go` before any write (`flowforge_test_authority` re-polled at the start of phase 1: `grant.status: valid`, `paths: ["internal/command/assets_deploy_test.go"]`).
- **Exceptions carried**: Done item 2 (`grep` 0 hits) is re-run rather than reused because this round edits `assets/`; Done item 3 (full `go test ./internal/... && go vet`) is proposed for review reuse and not re-run. The counterexample the `Fix verification` demands (delete the `**Round 2 and later**` bullet, sync, expect a FAIL) runs as part of this round.

#### Clauses delivered

- **(a)** `assets/skills/flowforge-review/SKILL.md` §7 Return — the closing enumeration now names the fifth, review-owned route: `... or an authority-owned disposition recorded in the Review rounds section, or a review-recorded `- Deferred:` entry for a non-blocking `[Low]` with its one-line reason.` §6 and §7 no longer disagree. No other line of the file changed (diff is one line).
- **(b)** `assets/subagents/flowforge-reviewer.md` `## Severity labels` — the unsatisfiable final sentence became `A `[Low]` claim MUST name the concrete file and line it concerns.` The paragraph's `[Low]` gloss already reads `(minor robustness: style, naming, comment, small smell)`, the unified string, so it needed no edit; the file's `flowforge_agent` frontmatter is byte-identical (diff is that one sentence, 2 lines → 1). Not edited because outside the Write set: `flowforge-review/SKILL.md` §5 carries `(minor robustness)` and `flowforge-reviewer-lite.md` carries `(style, naming, comment, small smell)`. The three-way gloss unification (b) asks for therefore stops at the one file this round may touch — see the residual note below; Change 6's own write set forbids the other two, and (a)'s instruction for that file is "this sentence only".
- **(c)** `assets/AGENTS.md` `## Human-facing communication` — `Two language layers, one rule each:` → `Two language layers, three rules:`, matching the three bullets that follow. One line.
- **(d)** `internal/command/assets_deploy_test.go` `TestConvergenceAndPlainCommsContracts` — the Review Skill is now asserted at clause level: one sub-assertion per distinctive phrase `**Round 1**`, `**Round 2 and later**`, `**Round cap**`, `one-line reason`, `- Deferred:`, each with a failure message naming the phrase and the rule it carries. The word-level anchors (`Deferred:`, `review-round-cap`, `needs-repair`, `verification-artifact-bloat`) stay. The local `readAsset` closure is gone: the Review Skill is read through the package helper `readSkillBody`, and the remaining table rows through `readFileString` — both existing package helpers, no test-signature change. Everything else in the file, including `TestPackagedSkillPointersResolve`, `TestAgentRules`, `TestReviewSkill` and the implement / ARTIFACT-CONTRACT anti-bloat / `AGENTS.md` / six-Skill plain-language assertions, is untouched (every diff hunk sits inside this one function).

#### Commands run

| # | Command | exit | Key result | Log |
|---|---|---|---|---|
| 1 | `flowforge verify <this ticket> --changes 6 --artifact assets/skills/flowforge-review/SKILL.md --check -- sh -c 'make sync-assets && diff -rq assets internal/command/assets && GOPROXY=https://goproxy.cn,direct go test -count=1 ./internal/command -run "TestConvergenceAndPlainCommsContracts|TestCostAwareContinuousDeliveryContracts|TestPackagedSkillPointersResolve|TestAgentRules|TestReviewSkill"'` | 0 | `checked: 6`; `ok  flowforge/internal/command  0.040s`; the run's `make sync-assets` copied the tree and `diff -rq` printed nothing | `.flowforge/verify-logs/review-convergence-gates/02-convergence-rules-and-plain-comms-assets-20261203-120709.log` |
| 2 | `GOPROXY=https://goproxy.cn,direct go vet ./internal/command` | 0 | no output — clean | hand-run, no log; output was empty |
| 3 | `sh -c 'grep -rnE "MacBook|10\.11\.12\.20|/vol3/1000|362ff5b9" assets/'` (Done item 2, re-run because this round edits `assets/`) | 1 | no output — 0 hits | hand-run, no log; output was empty |

Runs 1–2 are the two runs the `### Round 1` `Fix verification` publishes; run 1 also re-executes Done item 1's substance (`make sync-assets`, `diff -rq`, the asset-contract and pointer test set) on the post-Fix tree. Done item 3's full `go test ./internal/... && go vet ./cmd/... ./internal/...` was **not** re-run: it stays proposed for review reuse exactly as the `Fix verification` states.

#### Counterexample actually executed

The `Fix verification` demands a counterexample, so it ran before the acceptance runs, on the fixed tree:

1. Deleted the whole `- **Round 2 and later** — ...` bullet from `assets/skills/flowforge-review/SKILL.md` (`sed -i '/^- \*\*Round 2 and later\*\*/d'`; the file went 245 → 244 lines, `grep -c` = 0), ran `make sync-assets` (exit 0), then `GOPROXY=https://goproxy.cn,direct go test -count=1 ./internal/command -run TestConvergenceAndPlainCommsContracts` — the package reported `FAIL`. Verbatim failure message:

```
--- FAIL: TestConvergenceAndPlainCommsContracts (0.00s)
    assets_deploy_test.go:809: assets/skills/flowforge-review/SKILL.md missing distinctive phrase "**Round 2 and later**" — it carries the Round 2+ rule (a new non-blocking `[Low]` never opens a Fix batch or a further round)
FAIL
FAIL	flowforge/internal/command	0.003s
FAIL
```

2. Restored the file from the pre-deletion copy kept in `/tmp/review-skill-change6-fixed.md` (`grep -c "Round 2 and later"` = 1 again), re-ran `make sync-assets`, `diff -rq assets internal/command/assets` → exit 0 with no output, and `go test -count=1 ./internal/command -run TestConvergenceAndPlainCommsContracts` → `ok  flowforge/internal/command  0.003s`. The tree the acceptance runs above then verified is this restored tree.

Order note: the confirmation above landed in this note after the four file edits rather than before the first write, the same ordering deviation the earlier round recorded; the fixed facts it names are the ones the round ran against, and the write set was not exceeded. The test-author grant was polled and confirmed (`status: valid`, `paths: ["internal/command/assets_deploy_test.go"]`) before any write, and no test file was written by shell heredoc.

#### Write-set compliance (this round)

`git status --short` lists exactly `assets/skills/flowforge-review/SKILL.md`, `assets/subagents/flowforge-reviewer.md`, `assets/AGENTS.md`, `internal/command/assets_deploy_test.go`, and this ticket. `internal/command/assets/` is regenerated by `make sync-assets` and gitignored. Root `AGENTS.md`, `.gitignore`, the other ten Write set paths from the earlier group, `cost_aware_assets_test.go`, and every other Go file are unchanged. No `flowforge init` and no locally built `bin/flowforge init` ran in this worktree.

#### Residual for review (not fixed here)

- **(b) three-way gloss unification is partial.** `flowforge-review/SKILL.md` §5 (`(minor robustness)`) and `flowforge-reviewer-lite.md` (`(style, naming, comment, small smell)`) still differ from the unified `(minor robustness: style, naming, comment, small smell)` now stated in `flowforge-reviewer.md`. This round's write set admits neither file for that edit: (a) restricts the Review Skill to its §7 sentence, and `flowforge-reviewer-lite.md` is not in the Change 6 write set at all. The `Fix verification` calls this an expansion condition, so it is recorded rather than performed; a reviewer wanting it needs either a wider write set or a follow-up Low.

## Completion evidence

- **Delivered behavior** (fixed point `2d08655`, branch `feat/review-convergence-gates`, base `main@362596d`):
  - **Round-based `[Low]` convergence** (requirements §1): `flowforge-review/SKILL.md` §6 now states Round 1 (a `[Low]` may ride along in an existing Fix batch; a pure-`[Low]` remainder is recorded as deferred and the ticket closes), Round 2+ (a new non-blocking `[Low]` goes into `- Deferred:` and never opens a new `Fix:` or round), and the two-round cap wired to the CLI `review-round-cap` gap with the stop destinations (user decision / `needs-repair` / `flowforge-solution-design`); the Review rounds template carries `- Deferred:` with a `none` placeholder; §7's disposition enumeration admits the Deferred route; every deferred entry carries a one-line reason and no `[Critical]`/`[High]`/`[Medium]` is ever waived. The same contract is stated in `ARTIFACT-CONTRACT.md`, `issue-tracker.md`, and both reviewer roles (`## Severity labels`: label accurately, the main session chooses `Fix:` vs `- Deferred:` by round).
  - **Anti-bloat red line** (requirements §3) in all four required files (`ARTIFACT-CONTRACT.md`, `flowforge-implement/SKILL.md`, `flowforge-review/SKILL.md`, `issue-tracker.md`): verification is bounded by `Done and verify` / `Verification schedule` / the round's `Fix verification`; no self-invented scaffold, hundred-item comparator, or large evidence dump without authority approval; raw output goes to `.flowforge/verify-logs/` via `flowforge verify`. `issue-tracker.md` documents all three CLI diagnostics (severity, trigger, defaults 2 / 5 / 256 KiB, `closed/` skipped, `frontier` → `GAPS`, exact waiver `target: cli-convergence-gates`).
  - **Human-facing communication** (requirements §4): `assets/AGENTS.md` gains `## Human-facing communication` (artifacts/CLI exact; user-facing prose plain across progress, blockers, options, acceptance; never an unexplained internal term); the six user-interaction Skills (align, solution-design, plan, review, roadmap, handoff) each carry the same two-line reporting rule pointing at it.
  - **Contract test**: `TestConvergenceAndPlainCommsContracts` locks every clause above, with the Review Skill asserted at clause level on five distinctive phrases.
- **Commands actually run and observed results**: Done items 1–3 executed at `5ba8f45` through `flowforge verify` (quadruples under Changes 1–4, logs in `.flowforge/verify-logs/review-convergence-gates/`); Fix Change 6 executed at `2d08655` through `flowforge verify` (quadruple under Change 6). `make sync-assets` + `diff -rq assets internal/command/assets` → clean at both fixed points. Contract suite (11 tests) PASS; `grep -rnE "MacBook|10\.11\.12\.20|/vol3/1000|362ff5b9" assets/` → 0 hits (re-run after Change 6); full `go test -count=1 ./internal/...` at `2d08655` → 6 packages ok / 0 FAIL; `go vet ./cmd/... ./internal/...` clean; fresh-cache `golangci-lint run ./cmd/... ./internal/...` → 46 findings identical to the baseline at file+rule+message level. Counterexample for the strengthened test observed by two independent parties.
- **Review axes and dispositions**: Round 0 converge audit — zero gaps (checklist a–k PASS; one main-session concern about the waiver example dismissed with reason: the Area is a global constant valid for every proposal). Round 1 — Standards: 0 hard violations, 6 Low; Spec: 0 Critical/High/Medium, 1 Low; one cross-axis disagreement (`flowforge-review/SKILL.md:201` enumeration) adjudicated by the main session in favour of the Standards axis and recorded with both readings. Dispositions: Standards ②③⑥ + Spec (c) + helper reuse → Fix Change 6 (verified); Standards ①④⑤ + Spec Area-comment nit → Deferred with reasons (Round 1). Round 2 — Spec (c), ②, ③, ⑤ RESOLVED; ⑥ PARTIAL (one of three glosses unified, the other two outside the write set) → Deferred under the Round 2+ rule; no Round 2 new Low. Zero blocking findings outstanding.
- **Deviations and their handling**: (1) Standards ⑥ could only be completed for `flowforge-reviewer.md` because Fix Change 6's write set excluded `flowforge-review/SKILL.md` §5 and `flowforge-reviewer-lite.md`; the implementer recorded this rather than widening the write set, and Review deferred it with a reason instead of opening a third round — the first application of this proposal's own Round 2+ rule to a Round 2 finding. (2) During main-session verification, running `flowforge init` from a locally built binary rewrote the repository-root `AGENTS.md` managed block (+10 lines); it was reverted immediately, never committed, and recorded in the journal as a handoff-constraint risk (root `AGENTS.md` updates belong to the release-side `flowforge init`).
- **Implementation reference**: commits `5ba8f45` (Changes 1–4), `0dbcedf` (Round 0/1 records + Fix Change 6), `2d08655` (Fix Change 6) on `feat/review-convergence-gates`; `internal/command/assets/` regenerated by `make sync-assets` (gitignored).

## Review rounds

### Round 0

- Gaps: none (missing 0 / partial 0 / contradicts 0 / unrequested 0) — independent read-only converge audit of `dfbded2..5ba8f45` (committed scope; checklist a–k all PASS, with the two shell-dependent items closed by the main session: Write set = exactly the 13 paths + this ticket, `assets_deploy_test.go` 60 insertions / 0 deletions). Candidate dismissed with reason: the exact-waiver example `target: cli-convergence-gates` in `issue-tracker.md` is a global constant in `catalog_convergence.go:39`, so it is valid for every proposal, not only this one (no `stale-waiver` risk) — the main session had raised it as a possible documentation gap.
- Disposition: none.
- Escalated to dual axes: yes.

### Round 1

- Fixed point: `5ba8f45` (committed scope `dfbded2..5ba8f45`, 13 Write set paths + this ticket)
- Fix verification: Change 6 is verified by `flowforge verify <this ticket> --changes 6 --artifact assets/skills/flowforge-review/SKILL.md --check -- sh -c 'make sync-assets && diff -rq assets internal/command/assets && GOPROXY=https://goproxy.cn,direct go test -count=1 ./internal/command -run "TestConvergenceAndPlainCommsContracts|TestCostAwareContinuousDeliveryContracts|TestPackagedSkillPointersResolve|TestAgentRules|TestReviewSkill"'` (must exit 0) plus `GOPROXY=https://goproxy.cn,direct go vet ./internal/command` (must stay clean). Counterexample that exposes a partial fix: with the strengthened test in place, deleting the `**Round 2 and later**` bullet from `assets/skills/flowforge-review/SKILL.md` and re-running `make sync-assets` must make `TestConvergenceAndPlainCommsContracts` FAIL; a test that still passes proves clause (d) is not done. Proposed reuse (no re-run needed): Done item 2 (`grep` 0 hits) and Done item 3 (full `go test ./internal/... && go vet`) from the Implementation note — Change 6 edits three Markdown sentences and one test function, no shared interface, configuration, or tool-trust change. Expansion condition: if any edit would need a file outside `{flowforge-review/SKILL.md, flowforge-reviewer.md, assets/AGENTS.md, assets_deploy_test.go}`, stop and return to Review. Write set for Change 6: those four files only (plus `make sync-assets` output, gitignored).
- Standards (verbatim from the read-only Standards axis): 0 hard violations — no production Go touched (no stdout/stderr, 16 KB budget, or CLI signature surface) and zero host topology / local paths in the new `assets/` text. 6 Low judgement calls: (①) the same 40-word plain-language rule is copied verbatim into six Skills while the authority is `assets/AGENTS.md:156-166` (acceptable because Skills deploy independently; collapsing to a pointer would also need `assets_deploy_test.go:841` updated); (②) **self-contradiction**: new §6 admits `- Deferred:` as a fifth disposition (`flowforge-review/SKILL.md:150-153`) while §7 still enumerates only four (`:201` "Every finding either becomes a fix Change, a design return, a repair ticket, or an authority-owned disposition") — falsification failed; (③) `assets/AGENTS.md:158` says "one rule each" but three bullets follow; (④) `flowforge-roadmap/SKILL.md:91` appends the reporting rule under `## Boundaries` whereas the other Skills put it under `## Completion`; (⑤) `assets_deploy_test.go:793` adds a local `readAsset` closure although package-level `readSkillBody` (`:15`) and `readFileString` (`:94`) exist and the same test already uses `readSkillBody`; (⑥) `[Low]` gloss differs across three files ("minor robustness" / "minor robustness: style, naming, comment, small smell" / "style, naming, comment, small smell") and `flowforge-reviewer.md:35-36` demands every `[Low]` "name the concrete non-blocking behaviour" — unsatisfiable for the comment class it also allows.
- Spec (verbatim from the read-only Specification axis): 0 Critical/High/Medium; (a) none — requirements §1 three-segment rule (`flowforge-review/SKILL.md:150-153`, template `:175`), §3 four-file red line (`ARTIFACT-CONTRACT.md:109`, `flowforge-implement/SKILL.md:83`, `flowforge-review/SKILL.md:129`, `issue-tracker.md:87`), §4 AGENTS.md section + six Skill hints all present; (b) none — `AGENTS.md:164` "Delegated roles inherit this rule" is an extra sentence consistent with §4, not creep; (c) 1 Low — `assets_deploy_test.go:806-808,828` locks the Review Skill at word level only (`Deferred:`, `review-round-cap`, `Round 2`): deleting the Round 1 rule, the Round 2+ rule, or the per-entry-reason requirement individually leaves the test green, so requirements §1's "每一条 Low 延期均须…简明理由" has no regression guard. Special-focus conclusions: Round 1 both clauses covered (`:150`); Completion-evidence trace derivable from `:189` + `:201` (readability nit, not reported); per-entry reason present (`:153`/`:175`, `issue-tracker.md:36`); no logical conflict with existing Fix planning; all four dialogue scenes present in `AGENTS.md:161`; **Area semantics judged NOT a (c) defect** — `issue-tracker.md:83` gives the literal constant valid for every proposal, and the `catalog_convergence.go:33-39` comment explains the name's origin without claiming it varies per ticket; at most a Low readability nit in tracker, no Fix recommended; reviewer Severity-label sections convey the Fix-vs-Deferred hand-off (`flowforge-reviewer.md:28-35`, `flowforge-reviewer-lite.md:31-36`).
- Main-session adjudication of the one cross-axis disagreement: the Standards axis calls `:201` a contradiction (Deferred is review-owned, not authority-owned); the Spec axis folds Deferred into "authority-owned disposition". The main session sides with Standards: the Deferred entry is written by the main session in its review-owner role, not by the requirement/design authority, and the enumeration is the sentence agents execute against — five words remove the ambiguity. Standards ② therefore becomes part of Fix Change 6; the Spec axis's reading is preserved here, not merged or re-ranked.
- Fix changes: 6 (Standards ②③⑥ + Spec (c) + helper reuse from ⑤ where the path allows)
- Design returns: none
- Repair: none
- Deferred:
  - Standards ① six verbatim copies of the plain-language rule — Low, non-blocking: each Skill is deployed and read independently, the ticket asked for 1–2 lines per Skill, and the authority section is linked; collapsing to a bare pointer would also change the contract test.
  - Standards ④ reporting rule placed under `## Boundaries` in `flowforge-roadmap/SKILL.md` — Low, non-blocking: `flowforge-roadmap/SKILL.md` has no `## Completion` section to host it and adding one is a structural change to a Skill outside Change 6's scope; move it opportunistically when that Skill is next edited.
  - Standards ⑤ local `readAsset` closure — Low, non-blocking: partially addressed in Change 6 where the existing helper already covers the path; the AGENTS.md / contract reads keep the closure only if the package helpers cannot reach them without widening the test's signature.
  - Spec readability nit on the `catalog_convergence.go:33-39` comment (Area is a global constant for every proposal, the comment names this proposal's design area as its origin) — Low, non-blocking: ticket 01 is closed and its Write set is not reopened for a comment; recorded for the design owner.
- Counts: review invocations 1 (Round 0 audit + 2 axes) / Fix batches dispatched 1 (executed as Change 6, verified) / recurrences 0

### Round 2

- Fixed point: `2d08655` (Fix scope `0dbcedf..2d08655`: `assets/skills/flowforge-review/SKILL.md`, `assets/subagents/flowforge-reviewer.md`, `assets/AGENTS.md`, `internal/command/assets_deploy_test.go`, this ticket)
- Fix verification: ran as published in Round 1 — `flowforge verify … --changes 6 --artifact assets/skills/flowforge-review/SKILL.md --check -- sh -c 'make sync-assets && diff -rq assets internal/command/assets && go test -count=1 ./internal/command -run "TestConvergenceAndPlainCommsContracts|TestCostAwareContinuousDeliveryContracts|TestPackagedSkillPointersResolve|TestAgentRules|TestReviewSkill"'` (exit 0, `checked: 6`, log `…-20261203-120709.log`); `go vet ./internal/command` (exit 0). **Counterexample executed twice** — by the implementer and independently by the main session: with the `**Round 2 and later**` bullet deleted from the Review Skill and assets re-synced, `TestConvergenceAndPlainCommsContracts` fails with `missing distinctive phrase "**Round 2 and later**" — it carries the Round 2+ rule …`; restored, it passes. Reuse confirmed by the reviewer: Done item 2 (`grep` 0 hits — re-run by both the implementer and the main session after the `assets/` edits, still 0) and Done item 3 full suite; the main session additionally re-ran the full suite at `2d08655` (6 packages ok, 0 FAIL, vet clean, fresh-cache lint 46/46 identical to baseline at file+rule+message level).
- Standards (Fix scope): Standards ② RESOLVED — §7 now enumerates the review-recorded `- Deferred:` entry as the fifth disposition (`flowforge-review/SKILL.md:201`), §6 and §7 agree. Standards ③ RESOLVED — `assets/AGENTS.md:158` reads "Two language layers, three rules". Standards ⑥ PARTIAL but non-blocking — `flowforge-reviewer.md:35` now asks a `[Low]` to "name the concrete file and line it concerns" (satisfiable for style/naming/comment findings); the three-way `[Low]` gloss is unified only in `flowforge-reviewer.md` because `flowforge-review/SKILL.md:113` was restricted to its §7 sentence and `flowforge-reviewer-lite.md` is outside the Change 6 write set — recorded below under Deferred. Standards ⑤ helper reuse RESOLVED (closure removed, `readSkillBody` / `readFileString` used).
- Spec (Fix scope): Spec (c) RESOLVED — the Review Skill is asserted at clause level on five distinctive phrases (`**Round 1**`, `**Round 2 and later**`, `**Round cap**`, `one-line reason`, `- Deferred:`), each with its own failure message naming the missing phrase and the rule it carries; the redundant word-level `"Round 2"` anchor was removed because the clause assertion covers it. No scope creep, no regression in neighbouring tests, frontmatter byte-identical.
- Fix changes: none
- Design returns: none
- Repair: none
- Deferred (added this round, per the Round 2+ rule — non-blocking `[Low]`, no new Fix batch):
  - Standards ⑥ residual — three-way `[Low]` gloss: `flowforge-review/SKILL.md:113` (`minor robustness`) and `flowforge-reviewer-lite.md:32-33` (`style, naming, comment, small smell`) still differ from `flowforge-reviewer.md`'s unified `minor robustness: style, naming, comment, small smell`. Reason: all three are readable and none mislabels a severity; unifying them means editing two files outside Change 6's write set for a wording preference. Unify opportunistically when either Skill is next edited.
  - Ticket-record nit — the Change 6 `--run` filter is narrower than Done item 1's original command (omits `TestImplementSkill` / `TestIssueTracker`); those two tests were green in the Change 4 group run and in the main session's full-suite re-run, so coverage is not lost.
- Counts: review invocations 2 (Round 0 + 2 axes; Round 2 re-review by the same Spec reviewer) / Fix batches dispatched 1 (executed, verified) / recurrences 0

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

- must 主输出写往 `cmd.OutOrStdout()` / `stdout`，告警与错误写往 `cmd.ErrOrStderr()` / `stderr` — [root.go](../../../../../../internal/command/root.go)
- `assets/` 文案保持精炼英文/双语与原文件语言风格一致（现有受管 Skill 均为简洁英文），避免冗余模板废话。
