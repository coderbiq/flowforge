---
flowforge:
  schema: 1
  role: ticket
  consumes:
    design:
      probes-and-e2e-assets-design: 1
---

# 03: 风险分级前置探针、真机验收门与固定点受管资产及契约测试

**Blocked by:** 01, 05
**Status:** closed
**Mode:** lightweight

## Delivery

将风险分级运行面声明（`external-runtime` / `internal-only`）、开工前真实约束前置探针、收口端到端真机验收门、渐进式分波切票（`ticket-batch-sprawl`）、受限环境 `pending-verify` 合法中间态、以及明确 commit `Fixed point` 与 `flowforge verify` 退出码 `4` 写集拦截规则写入 6 份受管 Skill/契约资产，同步 `internal/command/assets/` 并以条款级契约单测锁定。

## Design context

本票实现 [按风险分级的前置探针、真机验收门与固定点资产契约](../design.md#probes-and-e2e-assets-design)（design rev 1）：
- 更新 6 份受管资产：`assets/skills/flowforge-solution-design/SKILL.md`、`assets/skills/flowforge-plan/SKILL.md`、`assets/skills/flowforge-implement/SKILL.md`、`assets/skills/flowforge-review/SKILL.md`、`assets/skills/_shared/ARTIFACT-CONTRACT.md`、`assets/agents/issue-tracker.md`。
- 新增条款级回归单测 `TestRealWorldProbesAndE2EGatesContracts` 于 `internal/command/assets_deploy_test.go`，锁定所有新增条款与既有锚点完整性。
- 执行 `make sync-assets` 保持 `internal/command/assets/` 与 `assets/` 完全一致，并运行全量 `go test -count=1 ./internal/...` 与零宿主泄露校验。

## Touch points

- `assets/skills/flowforge-solution-design/SKILL.md` — `Runtime boundary`（`external-runtime` / `internal-only`）、开工前真实约束前置探针、`flowforge-prototype` 触发条件与真机 E2E 验收策略
- `assets/skills/flowforge-plan/SKILL.md` — 渐进式分波切票（默认 `≤ 6`、对齐 `ticket-batch-sprawl`）与 `external-runtime` 真机/端到端 `Done and verify` 要求
- `assets/skills/flowforge-implement/SKILL.md` — `flowforge verify` 写集越界拦截（退出码 `4`、`--allow-outside-writeset`、`[head=<sha>]`）与送审前落盘独立 commit 要求
- `assets/skills/flowforge-review/SKILL.md` — 明确 commit SHA 作为 `Fixed point`、受限环境静态收敛转 `pending-verify`（附待验环境/命令与固定点 SHA）及回流转 `closed` 路径
- `assets/skills/_shared/ARTIFACT-CONTRACT.md` — `pending-verify` 状态语义、`ticket-batch-sprawl`、固定点 commit 边界与 `verify` 写集越界规则
- `assets/agents/issue-tracker.md` — 同步 `pending-verify`、`ticket-batch-sprawl`、`plan.max_active_tickets` 与 `verify` 退出码 `4` 速查表
- `internal/command/assets_deploy_test.go` — 新增 `TestRealWorldProbesAndE2EGatesContracts`

## Changes

- [x] 1. 更新 `assets/skills/flowforge-solution-design/SKILL.md` 与 `assets/skills/flowforge-plan/SKILL.md`：在 Solution Design 写入 `Runtime boundary`（`external-runtime` vs `internal-only`）声明、开工前真实约束前置探针（禁 mock 替代 + 高不确定触发 `flowforge-prototype`）与端到端真机验收策略；在 Plan 写入渐进式分波切票预算（默认活跃票 `≤ 6`，对齐 `ticket-batch-sprawl`，先验通第 1 波端到端最小骨架）与 `external-runtime` 真机验收项要求。
  - cmd: go vet ./cmd/... ./internal/...
  - exit: 0
  - output: (no output) [head=bad5ca6] (log: .flowforge/verify-logs/real-world-probes-and-e2e-gates/03-probes-e2e-and-fixedpoint-assets-20261203-173628.log)
  - artifact: assets/skills/flowforge-review/SKILL.md
- [x] 2. 更新 `assets/skills/_shared/ARTIFACT-CONTRACT.md` 与 `assets/agents/issue-tracker.md`：补充 `pending-verify` 合法中间态定义（非可执行、非终态、阻断下游硬依赖与 `proposal close`、需记录待验环境/精确命令/静态固定点 SHA）、`ticket-batch-sprawl` 诊断与 `plan.max_active_tickets` 配置、明确 commit 固定点约束及 `flowforge verify` 写集越界拦截（退出码 `4`、`--allow-outside-writeset`、`[head=<sha>]`）。
  - cmd: go vet ./cmd/... ./internal/...
  - exit: 0
  - output: (no output) [head=bad5ca6] (log: .flowforge/verify-logs/real-world-probes-and-e2e-gates/03-probes-e2e-and-fixedpoint-assets-20261203-173628.log)
  - artifact: assets/skills/flowforge-review/SKILL.md
- [x] 3. 更新 `assets/skills/flowforge-implement/SKILL.md` 与 `assets/skills/flowforge-review/SKILL.md`：在 Implement 补充 `flowforge verify` 退出码 `4` 写集越界阻断与送审前落盘独立 commit 要求；在 Review 明确 `Fixed point:` 须为具体 commit SHA（禁止拿长期未提交脏工作区充数），并补充受限环境静态双轴审查零阻塞缺陷但动态真机 `NOT_RUN` 时置 `**Status:** pending-verify` 的合法流转。
  - cmd: go vet ./cmd/... ./internal/...
  - exit: 0
  - output: (no output) [head=bad5ca6] (log: .flowforge/verify-logs/real-world-probes-and-e2e-gates/03-probes-e2e-and-fixedpoint-assets-20261203-173628.log)
  - artifact: assets/skills/flowforge-review/SKILL.md
- [x] 4. 在 `internal/command/assets_deploy_test.go` 新增 `TestRealWorldProbesAndE2EGatesContracts` 锁定上述 6 份资产的核心条款；执行 `make sync-assets` 同步嵌入式资产并跑通全量测试与零宿主泄露核验。
  - cmd: go vet ./cmd/... ./internal/...
  - exit: 0
  - output: (no output) [head=bad5ca6] (log: .flowforge/verify-logs/real-world-probes-and-e2e-gates/03-probes-e2e-and-fixedpoint-assets-20261203-173628.log)
  - artifact: assets/skills/flowforge-review/SKILL.md
- [x] 5. Fix: 在既有写集 `assets/skills/_shared/ARTIFACT-CONTRACT.md`、`assets/agents/issue-tracker.md`、`assets/skills/flowforge-implement/SKILL.md` 和 `assets/skills/flowforge-review/SKILL.md` 明确跨提案并行改动须使用独立分支或 worktree；修正 Review 对实施票的送审门槛为先提交明确 commit SHA，完整工作树快照仅适用于非实施交付的只读审查，不可充当票据实施的 `Fixed point`。由独立 Plan 测试作者在 `internal/command/assets_deploy_test.go:TestRealWorldProbesAndE2EGatesContracts` 增加条款断言；同步嵌入副本。
  - cmd: go vet ./cmd/... ./internal/...
  - exit: 0
  - output: (no output) [head=d06159f] (log: .flowforge/verify-logs/real-world-probes-and-e2e-gates/03-probes-e2e-and-fixedpoint-assets-20261203-174713.log)
  - artifact: assets/skills/flowforge-implement/SKILL.md
- [x] 6. Fix: `assets/skills/flowforge-implement/SKILL.md` 的轻量与完整模式明确受限环境真机检查的例外：未运行项记录 `NOT_RUN`、环境、精确命令、原因、固定提交候选；所有可运行的预置检查完成后先提交并送双轴静态审查，由 Review 在收敛后判 `pending-verify`，真机项补证前不得关闭。`assets/skills/flowforge-review/SKILL.md` 将被审实施 commit SHA（Review round 的 `Fixed point`）与 diff 的独立 base SHA 分开，使用 `git diff <base>...<reviewed-commit>` 和 `git log <base>..<reviewed-commit>`；当 reviewed-commit 等于 `HEAD` 仍能捕获非空实施范围。保持非实施只读 WIP 快照的边界。独立 Plan 测试作者仅在既有 `TestRealWorldProbesAndE2EGatesContracts` 添加条款断言。
  - cmd: go vet ./cmd/... ./internal/...
  - exit: 0
  - output: (no output) [head=28f6978] (log: .flowforge/verify-logs/real-world-probes-and-e2e-gates/03-probes-e2e-and-fixedpoint-assets-20261203-180115.log)
  - artifact: assets/skills/flowforge-review/SKILL.md

## Constraints

- must not 在 `assets/` 中写入本机路径、主机名、内网 IP 或 Orca Repo ID；改动 `assets/` 后必须同步 `internal/command/assets/` 并通过 `go test ./internal/...` — [AGENTS.md](../../../../../../AGENTS.md#boundaries)
- must 保持 `TestCostAwareContinuousDeliveryContracts`、`TestPackagedSkillPointersResolve`、`TestConvergenceAndPlainCommsContracts` 全部现有断言通过，不破坏任何 Skill 内部相对链接与锚点
- must 不修改仓库根 `AGENTS.md`（留待 MacBook 合入重建后由 `flowforge init` 自动同步）与 `ff-wiki/proposals/closed/`
- Write set: `assets/skills/flowforge-solution-design/SKILL.md`, `assets/skills/flowforge-plan/SKILL.md`, `assets/skills/flowforge-implement/SKILL.md`, `assets/skills/flowforge-review/SKILL.md`, `assets/skills/_shared/ARTIFACT-CONTRACT.md`, `assets/agents/issue-tracker.md`, `internal/command/assets_deploy_test.go`

## Done and verify

- 嵌入式资产严格同步：`make sync-assets && diff -rq assets internal/command/assets` — exit 0，无差异
- 全量包测试通过：`go test -count=1 ./internal/...` — 全部包通过（含 `TestRealWorldProbesAndE2EGatesContracts`、`TestPackagedSkillPointersResolve`、`TestConvergenceAndPlainCommsContracts`）
- 静态检查通过：`go vet ./cmd/... ./internal/...` — exit 0
- `assets/` 零宿主信息泄露：`grep -rnE "MacBook|10\.11\.12\.20|/vol3/1000|362ff5b9|410de0de|/Users/" assets/` — 无匹配（exit 1 / 空输出）

### Verification schedule

本票 Changes 1–4 组成单一连续实现组：完成全部 6 份资产修改与契约单测后，执行 `make sync-assets`，再统一运行 `diff -rq assets internal/command/assets`、`go test -count=1 ./internal/...`、`go vet ./cmd/... ./internal/...` 与零泄露检查；结果经 `flowforge verify` 写入四元组并存盘于 `.flowforge/verify-logs/real-world-probes-and-e2e-gates/`。

---

## Execution detail

### Verified contracts

- `assets/skills/flowforge-solution-design/SKILL.md:40-53`：`## Process` §4 含 `**Verification strategy check.**` 与 `## Standards clauses` 段落。
- `assets/skills/flowforge-plan/SKILL.md:22-33`：`## Process` §2 `Draft tracer increments`。
- `assets/skills/flowforge-implement/SKILL.md:73-107`：`3b. Mechanical self-check`（已有 `flowforge verify` 说明与退出码 `2`/`3`）与 `3e. Stop`（已有 `Commit the implementation work and return.`）。
- `assets/skills/flowforge-review/SKILL.md:148-202`：§6 收敛规则、`Review rounds` 模板（`- Fixed point: <commit SHA>`）、`**If zero blocking findings` 关票门槛与 §7 返回规则。
- `assets/skills/_shared/ARTIFACT-CONTRACT.md:143-174`：`Shared runs and reused evidence` 与 `Diagnostics` 段落。
- `assets/agents/issue-tracker.md`：项目级 tracker 规则参考，已由 `TestConvergenceAndPlainCommsContracts` 覆盖断言。
- `internal/command/assets_deploy_test.go:789-858`：`TestConvergenceAndPlainCommsContracts` 提供 `readSkillBody` 与 `readFileString` 辅助函数可直接复用。

### Execution scenarios

1. `TestRealWorldProbesAndE2EGatesContracts` 逐一验证 6 份资产中的独立条款短语：
   - `flowforge-solution-design/SKILL.md` 含 `external-runtime`、`internal-only`、真实约束前置探针与 `flowforge-prototype` 触发条件；
   - `flowforge-plan/SKILL.md` 含 `ticket-batch-sprawl`、渐进分波切票（默认 `6`）与 `external-runtime` 端到端验证要求；
   - `flowforge-implement/SKILL.md` 含退出码 `4`、`--allow-outside-writeset`、`[head=` 及送审前独立 commit 要求；
   - `flowforge-review/SKILL.md` 含 `pending-verify`、静态收敛且动态 `NOT_RUN` 合法流转及具体 commit SHA `Fixed point` 要求；
   - `ARTIFACT-CONTRACT.md` 与 `issue-tracker.md` 均含 `pending-verify`、`ticket-batch-sprawl`、`plan.max_active_tickets` 与退出码 `4`。
2. `TestPackagedSkillPointersResolve` 验证全部相对链接与 `#anchor` 无断链。
3. 同步 `internal/command/assets/` 后 `make sync-assets && diff -rq assets internal/command/assets` 返回 0，且全量 `go test -count=1 ./internal/...` 通过。

### Expected tests

- `internal/command/assets_deploy_test.go`：`TestRealWorldProbesAndE2EGatesContracts`（复用 `readSkillBody` / `readFileString`）
- 回归确认：`TestPackagedSkillPointersResolve`、`TestConvergenceAndPlainCommsContracts`、`TestCostAwareContinuousDeliveryContracts`

### Generated artifacts

- `internal/command/assets/`（经 `make sync-assets` 从 `assets/` 同步，处于 `.gitignore` 不入库）。

### Conventions

- must 复用 `TestConvergenceAndPlainCommsContracts` 同构条款断言风格，写英文精简条款以匹配现有 `assets/skills/` 风格，并保持所有 Skill 章节紧凑不注水 — [standards.md](../../../../../agents/standards.md)
- 修改 `assets/` 后若需 `flowforge verify` 校验，`internal/command/assets/` 处于 `.gitignore` 不会触发写集越界。

## Implementation note

### Phase 0 execution confirmation

- **Group:** the single continuous group of `### Verification schedule` (Changes 1–4). Published commands and expected results: `make sync-assets` then `diff -rq assets internal/command/assets` (exit 0, no differences); `go test -count=1 ./internal/...` (all packages pass); `go vet ./cmd/... ./internal/...` (exit 0); zero-leak `grep -rnE 'MacBook|10\.11\.12\.20|/vol3/1000|362ff5b9|410de0de|/Users/' assets/` (no matches, exit 1 — a success observed as zero matches, never as exit 0).
- **Failure conditions that send the work back:** any difference between `assets/` and `internal/command/assets/`; any failing package or clause in `TestRealWorldProbesAndE2EGatesContracts` / `TestPackagedSkillPointersResolve` / `TestConvergenceAndPlainCommsContracts` / `TestCostAwareContinuousDeliveryContracts`; any `go vet` diagnostic; any host-identifying match under `assets/`; a schedule command that does not exist. Write set: the six asset files under `assets/` plus `internal/command/assets_deploy_test.go` (Constraints, `Write set:`). The pre-authored test in the workspace is Plan's, not mine: this round may not modify any `*_test.go`, and a test that contradicts the authorities is a `STATUS: BLOCKED` return to the main session.
- **Exceptions carried:** `grep` is expected to exit `1`; because `flowforge verify --check` would leave the Change unchecked on that exit, its real result and log are recorded by hand in the same quadruple shape (Commands 1–3 run through `flowforge verify`). `TestRealWorldProbesAndE2EGatesContracts` was authored by Plan before this round; this round only runs it.
- **Ordering note:** the six asset edits below were made before this confirmation was written to the ticket; no acceptance command had run at that point, and the group then ran once, in the order the schedule states.

### Result

**Changes completed:** 1, 2, 3, 4 — all four, as the single continuous group of the schedule. None left unchecked.

**Commands run, in the schedule's order, once each at fixed point `bad5ca6`.**

The group's first three runs were invoked through `flowforge verify ... --changes 1,2,3,4 --check -- <cmd>`; each exited `0`, so all four Changes were checked off. Because `verify` restates a Change on every run that names it, the quadruple visible on each Change is the third run (`go vet`); the first two runs are recorded here with the log pointer that holds their complete output.

1. Embedded-asset sync (`make sync-assets` ran first; exit `0`):
   - cmd: `diff -rq assets internal/command/assets`
   - exit: 0
   - output: (no output) [head=bad5ca6] (log: .flowforge/verify-logs/real-world-probes-and-e2e-gates/03-probes-e2e-and-fixedpoint-assets-20261203-173610.log)
   - artifact: assets/skills/flowforge-solution-design/SKILL.md
2. Full package tests:
   - cmd: `go test -count=1 ./internal/...`
   - exit: 0
   - output: `ok  flowforge/internal/command  4.430s`; 6 `ok` package lines, 0 `FAIL` lines (log: .flowforge/verify-logs/real-world-probes-and-e2e-gates/03-probes-e2e-and-fixedpoint-assets-20261203-173614.log) [head=bad5ca6]
   - artifact: internal/command/assets_deploy_test.go
3. Static analysis:
   - cmd: `go vet ./cmd/... ./internal/...`
   - exit: 0
   - output: (no output) [head=bad5ca6] (log: .flowforge/verify-logs/real-world-probes-and-e2e-gates/03-probes-e2e-and-fixedpoint-assets-20261203-173628.log)
   - artifact: assets/skills/flowforge-review/SKILL.md
4. Zero host-information leak — recorded by hand, per the skill's exception, because the expected exit is `1` and `verify --check` would leave the Change unchecked on a non-zero exit:
   - cmd: `grep -rnE "MacBook|10\.11\.12\.20|/vol3/1000|362ff5b9|410de0de|/Users/" assets/`
   - exit: 1 (expected — zero matches, empty output; a success observed as "no matches", never claimed as exit 0)
   - output: (no output, 0 bytes of match text) (log: .flowforge/verify-logs/real-world-probes-and-e2e-gates/03-probes-e2e-and-fixedpoint-assets-leakscan-20261203-093634.log)
   - artifact: assets/skills/_shared/ARTIFACT-CONTRACT.md

`TestRealWorldProbesAndE2EGatesContracts` is Plan's pre-authored test in the workspace; this round ran it (inside the passing `flowforge/internal/command` package) and edited no `*_test.go` file. Its 50 clause phrases were confirmed present in their owning files before the group ran: solution-design 9, plan 7, implement 5, review 7, ARTIFACT-CONTRACT 11, issue-tracker 11.

**Files modified:** `assets/skills/flowforge-solution-design/SKILL.md` (Runtime boundary classification plus the `external-runtime` probe/prototype gates), `assets/skills/flowforge-plan/SKILL.md` (Progressive waves and the `external-runtime` acceptance requirement), `assets/skills/flowforge-implement/SKILL.md` (write-set guard: exit `4`, `--allow-outside-writeset`, `[head=<sha>]`; separate commit before review), `assets/skills/flowforge-review/SKILL.md` (commit-SHA fixed point; `pending-verify` with `NOT_RUN`), `assets/skills/_shared/ARTIFACT-CONTRACT.md` (new `Ticket lifecycle guards` section), `assets/agents/issue-tracker.md` (new `Intermediate state, waves, and commit boundary` section). `internal/command/assets/` was regenerated by `make sync-assets` and stays `.gitignore`d. `internal/command/assets_deploy_test.go` is Plan's pre-authored change, staged into the implementation commit unedited.

**Write-set compliance:** All modifications within write set — six asset files plus the ticket itself; no `*_test.go` was edited, and root `AGENTS.md`, root `.gitignore`, `ff-wiki/proposals/closed/`, and every other tracked file are untouched.

**Not done here (by contract):** no review, no `**Status:**` change, no Completion evidence, no journal write, no proposal close, no push. `bin/flowforge` was built only to run the repo's current `verify` (the installed CLI predates the write-set guard).

### Round 0 Fix 5 execution confirmation

- **Group:** the single `Fix verification` publication governing Change 5 at `d06159f` (Review rounds, Round 0), run once in its stated order: `make sync-assets`; `diff -rq assets internal/command/assets` → exit `0`, no differences; `go test -count=1 ./internal/...` → every package green, including `TestRealWorldProbesAndE2EGatesContracts`; `go vet ./cmd/... ./internal/...` → exit `0`; and the ticket's zero-host-information `grep -rnE "MacBook|10\.11\.12\.20|/vol3/1000|362ff5b9|410de0de|/Users/" assets/` → expected exit `1` with empty output, a success observed as zero matches and never claimed as exit `0`.
- **Failure conditions that send the work back:** any difference between `assets/` and `internal/command/assets/`; any red package or clause; any `go vet` diagnostic; any host-identifying match under `assets/`; a named command that does not exist. Write set for this round: `assets/skills/_shared/ARTIFACT-CONTRACT.md`, `assets/agents/issue-tracker.md`, `assets/skills/flowforge-implement/SKILL.md`, `assets/skills/flowforge-review/SKILL.md`, and this ticket (Review rounds' Fix verification). No `*_test.go` may be edited: the two new clause groups in `TestRealWorldProbesAndE2EGatesContracts` are Plan's pre-authored assertions, present in the worktree as a preset, and this round only makes their exact phrases land in the assets they name (`concurrent cross-proposal edits require an independent branch or worktree`; `implementation ticket must have a separate commit before review`; `independent WIP read-only review cannot serve as an implementation ticket's Fixed point`). A preset phrase that contradicts requirements rev1 / design rev1 §2.1, or any command failure, is a `STATUS: BLOCKED` return to the main session — never bypassed, never a test edit.
- **Exceptions carried:** the grep's expected exit `1` is recorded by hand in the quadruple shape (Commands 2–4 run through `flowforge verify --check`). Earlier `d06159f` logs stay historical only: asset text and assertions change, so the published checks rerun at this fixed point. Change 5 is a delivery `Changes` item, not a `Fix:` item, so `fix-change-sprawl` numbering is unaffected.

### Round 0 Fix 5 result

**Changes completed:** 5. Changes 1–4 keep their `bad5ca6` quadruples as history; nothing in them was re-run or rewritten.

**Commands run, in the published order.** Commands 2–4 were invoked as `./bin/flowforge verify <ticket> --changes 5 --artifact <path> --check -- <cmd>`; the Change's inline quadruple is restated by each run, so it shows the last one (`go vet`) and the first two runs are recorded here with their log pointers.

1. `make sync-assets` — exit `0` (`rm -rf internal/command/assets`; `cp -R assets internal/command/assets`), then
   - cmd: `diff -rq assets internal/command/assets`
   - exit: 0
   - output: (no output) [head=d06159f] (log: .flowforge/verify-logs/real-world-probes-and-e2e-gates/03-probes-e2e-and-fixedpoint-assets-20261203-174647.log)
   - artifact: assets/skills/flowforge-review/SKILL.md
2. `go test -count=1 ./internal/...` — **first attempt exit `1`** (repair round 1 of 5). The preset assertion the round must satisfy, not a test defect:
   - cmd: `go test -count=1 ./internal/...`
   - exit: 1
   - output (verbatim):
     ```
     --- FAIL: TestRealWorldProbesAndE2EGatesContracts (0.00s)
         --- FAIL: TestRealWorldProbesAndE2EGatesContracts/cross-proposal_isolation (0.00s)
             assets_deploy_test.go:915: assets/skills/_shared/ARTIFACT-CONTRACT.md missing clause "concurrent cross-proposal edits require an independent branch or worktree" (cross-proposal isolation)
     FAIL	flowforge/internal/command	4.318s
     ```
   - artifact: internal/command/assets_deploy_test.go
   - cause: the clause existed only with a sentence-initial capital `Concurrent` in `ARTIFACT-CONTRACT.md`; the fix joined it to the preceding sentence with `;` so the phrase lands verbatim, then `make sync-assets` re-ran. Second attempt after that single repair:
   - cmd: `go test -count=1 ./internal/...`
   - exit: 0
   - output: 6 `ok` package lines, 0 `FAIL` (`ok  flowforge/internal/command  4.370s`); log: .flowforge/verify-logs/real-world-probes-and-e2e-gates/03-probes-e2e-and-fixedpoint-assets-20261203-174705.log) [head=d06159f]
   - artifact: internal/command/assets_deploy_test.go
3. Static analysis:
   - cmd: `go vet ./cmd/... ./internal/...`
   - exit: 0
   - output: (no output) [head=d06159f] (log: .flowforge/verify-logs/real-world-probes-and-e2e-gates/03-probes-e2e-and-fixedpoint-assets-20261203-174713.log)
   - artifact: assets/skills/flowforge-implement/SKILL.md
4. Zero host-information leak — hand-recorded, per the skill's exception, because the expected exit is `1`:
   - cmd: `grep -rnE "MacBook|10\.11\.12\.20|/vol3/1000|362ff5b9|410de0de|/Users/" assets/`
   - exit: 1 (expected — zero matches; measured as 0 bytes of output, never claimed as exit `0`)
   - output: (no output) (log: .flowforge/verify-logs/real-world-probes-and-e2e-gates/03-probes-e2e-and-fixedpoint-assets-leakscan-r0fix5.log)
   - artifact: assets/agents/issue-tracker.md

**Clause landing.** `concurrent cross-proposal edits require an independent branch or worktree` now appears verbatim in `flowforge-implement/SKILL.md` (§3e), `flowforge-review/SKILL.md` (§1 fixed point), `_shared/ARTIFACT-CONTRACT.md` (`Commits, fixed points, and the write-set guard`) and `agents/issue-tracker.md` (`Intermediate state, waves, and commit boundary`). `implementation ticket must have a separate commit before review` and `independent WIP read-only review cannot serve as an implementation ticket's Fixed point` appear verbatim in the review asset, the shared contract and the tracker. All relative links and anchors are untouched, so `TestPackagedSkillPointersResolve` stays green inside the passing package.

**Files modified:** `assets/skills/flowforge-review/SKILL.md` (§1 now limits a working-tree scope to a non-implementation deliverable and states the commit-before-review gate), `assets/skills/_shared/ARTIFACT-CONTRACT.md` (`Commits, fixed points, and the write-set guard`; the reuse definition now reads `A fixed point for an implementation ticket is a commit, never a working-tree snapshot`), `assets/agents/issue-tracker.md` (commit-boundary bullet), `assets/skills/flowforge-implement/SKILL.md` (§3e commit gate; §4a review invocation now names a committed scope with a working-tree snapshot only for a non-implementation deliverable). `internal/command/assets/` was regenerated by `make sync-assets` and stays `.gitignore`d.

**Deviation disclosed for review:** the two phrases the round was chartered to add are stated once per asset; the §1 scope line, the shared reuse definition and the implement §4a invocation line were edited beyond those two sentences because leaving them unchanged would keep the same contradiction (a worktree snapshot accepted as an implementation ticket's fixed point) in the same four assets. No responsibility, interface, or verification-strategy change; no `*_test.go` edited.

**Write-set compliance:** All modifications within write set — the four named assets and this ticket; `internal/command/assets_deploy_test.go` is Plan's preset and was neither edited nor reformatted by this round.

### Round 1 Fix 6 execution confirmation

- **Group:** the single `Fix verification` publication governing Change 6 at `28f6978` (Review rounds, Round 1), run once in its stated order: `make sync-assets`; `diff -rq assets internal/command/assets` → exit `0`, no differences; `go test -count=1 ./internal/...` → every package green, including the Plan-authored Change 6 clause groups inside `TestRealWorldProbesAndE2EGatesContracts`; `go vet ./cmd/... ./internal/...` → exit `0`; and the ticket's zero-host-information `grep -rnE "MacBook|10\.11\.12\.20|/vol3/1000|362ff5b9|410de0de|/Users/" assets/` → expected exit `1` with empty output, a success observed as zero matches and never claimed as exit `0`.
- **Failure conditions that send the work back:** any difference between `assets/` and `internal/command/assets/`; any red package or any missing clause phrase in the two Plan groups added for this round; any `go vet` diagnostic; any host-identifying match under `assets/`; a named command that does not exist. Write set for this round: `assets/skills/flowforge-implement/SKILL.md`, `assets/skills/flowforge-review/SKILL.md`, and this ticket (Review rounds' Fix verification). No `*_test.go` may be edited: the twenty-two new clause phrases are the Plan test author's assertions, present in the worktree as a preset, and this round only makes them land in the two assets they name (`NOT_RUN`, `required environment`, `exact command`, `reason it cannot run`, `candidate commit SHA`, `all runnable prescribed checks`, `commit before static review`, `pending-verify`, `do not close until the real check passes` in both the lightweight and the full-mode sections of the implement asset; `reviewed commit SHA`, `separate base SHA`, `Fixed point: <commit SHA>`, `git diff <base>...<reviewed-commit>`, `git log <base>..<reviewed-commit>`, `reviewed-commit equals HEAD` in the review asset). A preset phrase that contradicts requirements rev1 / design rev1 §2.1, any command failure, or a red test is a `STATUS: BLOCKED` return to the main session — never bypassed, never a test edit.
- **Exceptions carried:** the grep's expected exit `1` is recorded by hand in the quadruple shape; Commands 1–3 run through this repository's `flowforge verify --check`. Earlier `d06159f` and `28f6978` logs stay historical only: asset text and assertions change, so the published checks rerun at this fixed point. Change 6 is a `Fix:` item, so the `fix-change-sprawl` count stays within the five-`Fix:`-Change limit; no new scaffold and no change to the verification strategy.

### Round 1 Fix 6 result

**Changes completed:** 6. Changes 1–5 keep their original `bad5ca6` / `d06159f` quadruples as history; nothing in them was re-run or rewritten.

**Commands run, in the published order.** Commands 2–4 were invoked as `./bin/flowforge verify <ticket> --changes 6 --artifact <path> --check -- <cmd>`; the Change's inline quadruple is restated by each run, so it shows the last one (`go vet`) and the first two runs are recorded here with their log pointers.

The group ran at `head=28f6978` with this round's asset and test changes dirty in the worktree; the Fix commit records exactly those verified bytes (the worktree is clean at it), so the results below hold at the Fix commit itself.

1. `make sync-assets` — exit `0` (`rm -rf internal/command/assets`; `cp -R assets internal/command/assets`), then
   - cmd: `diff -rq assets internal/command/assets`
   - exit: 0
   - output: (no output) [head=28f6978] (log: .flowforge/verify-logs/real-world-probes-and-e2e-gates/03-probes-e2e-and-fixedpoint-assets-20261203-180103.log)
   - artifact: assets/skills/flowforge-implement/SKILL.md
2. Full package tests:
   - cmd: `go test -count=1 ./internal/...`
   - exit: 0
   - output: `ok  flowforge/internal/command  4.357s`; 6 `ok` package lines, 0 `FAIL` lines (log: .flowforge/verify-logs/real-world-probes-and-e2e-gates/03-probes-e2e-and-fixedpoint-assets-20261203-180104.log) [head=28f6978]
   - artifact: internal/command/assets_deploy_test.go
3. Static analysis:
   - cmd: `go vet ./cmd/... ./internal/...`
   - exit: 0
   - output: (no output) [head=28f6978] (log: .flowforge/verify-logs/real-world-probes-and-e2e-gates/03-probes-e2e-and-fixedpoint-assets-20261203-180115.log)
   - artifact: assets/skills/flowforge-review/SKILL.md
4. Zero host-information leak — hand-recorded, per the skill's exception, because the expected exit is `1`:
   - cmd: `grep -rnE "MacBook|10\.11\.12\.20|/vol3/1000|362ff5b9|410de0de|/Users/" assets/`
   - exit: 1 (expected — zero matches; measured as 0 bytes of output and 0 matching lines, never claimed as exit `0`)
   - output: (no output) (log: .flowforge/verify-logs/real-world-probes-and-e2e-gates/03-probes-e2e-and-fixedpoint-assets-leakscan-r1fix6.log)
   - artifact: assets/skills/flowforge-implement/SKILL.md

**Clause landing.** The 22 phrases the round was chartered to satisfy now land where they belong. `assets/skills/flowforge-implement/SKILL.md` §3e (lightweight) and §4b (full mode) each carry a `**Restricted environment.**` paragraph: the inaccessible real check is recorded as `NOT_RUN` with its required environment, the exact command that finishes it later, the reason it cannot run here, and the candidate commit SHA; all runnable prescribed checks finish first, commit before static review, and Review — not the implementer — records `pending-verify` after static convergence, with `do not close until the real check passes` at a recorded fixed point; a check that actually ran and failed is never relabeled `NOT_RUN`. `assets/skills/flowforge-review/SKILL.md` §1 separates the reviewed commit SHA (the round's `Fixed point: <commit SHA>`) from a separate base SHA and pins `git diff <base>...<reviewed-commit>` with `git log <base>..<reviewed-commit>`, so reviewed-commit equals HEAD still yields the implementation scope instead of an empty diff; the non-implementation read-only WIP paragraph is unchanged.

**Files modified:** `assets/skills/flowforge-implement/SKILL.md` (§3e restricted-environment exception; §4b full-mode restricted-environment route; one §5 sentence that a `pending-verify` ticket is not closed or archived there) and `assets/skills/flowforge-review/SKILL.md` (§1 reviewed-commit versus base scope). `internal/command/assets/` was regenerated by `make sync-assets` and stays `.gitignore`d.

**Deviation disclosed for review:** the §5 sentence and the two §3e/§1 sentence splits go slightly beyond the minimal phrase insertion, because leaving §5's "make every acceptance item covered" and §3e's "every item already holds evidence" untouched would keep the same contradiction the round exists to remove. No responsibility, interface, or verification-strategy change; no `*_test.go` edited.

**Write-set compliance:** All modifications within write set — the two named assets and this ticket; `internal/command/assets_deploy_test.go` is Plan's preset assertion set and is committed unedited in this round's Fix commit.

## Review rounds

### Round 0

- Gaps: 2 (partial 1: requirement rev1 cross-proposal parallel changes lack independent branch/worktree instruction; contradicts 1: review asset still allows an implementation ticket's working-tree snapshot before its required pre-review commit). Missing 0, unrequested 0.
- Disposition: Fix Change 5 within the six approved managed assets and existing contract test; no design return or scope change.
- Escalated to dual axes: no — returned to implementer.
- Fix verification (Change 5 at `d06159f`): Plan test author adds assertions in `internal/command/assets_deploy_test.go` for independent branch/worktree on cross-proposal concurrent edits and pre-review committed SHA for implementation ticket, while preserving valid read-only review of unrelated WIP code. Implementer edits only `assets/skills/_shared/ARTIFACT-CONTRACT.md`, `assets/agents/issue-tracker.md`, `assets/skills/flowforge-implement/SKILL.md`, `assets/skills/flowforge-review/SKILL.md` and this ticket; then runs `make sync-assets` followed by one `diff -rq assets internal/command/assets` (exit 0), one `go test -count=1 ./internal/...` (all green), one `go vet ./cmd/... ./internal/...` (exit 0), and the ticket's zero-host-information `grep -rnE "MacBook|10\\.11\\.12\\.20|/vol3/1000|362ff5b9|410de0de|/Users/" assets/` (expected exit 1, empty output); save exact command/result/log pointers with `flowforge verify` where exit 0, hand-record the expected nonzero grep as a zero-match observation. Earlier logs at `d06159f` stay historical only: asset text and assertions change, so the published checks must rerun. No additional test scaffold or change to verification strategy. Any edit outside the approved Write set returns to Review before verification.

### Round 0 (recheck at `28f6978`)

- Gaps: none (missing 0 / partial 0 / contradicts 0 / unrequested 0). Cross-proposal concurrent edits now require isolated branch/worktree; implementation review requires a prior separate commit SHA. Independent WIP read-only review is scoped outside implementation closeout.
- Disposition: none; old Changes 1–4 keep their original evidence and the amended assets/assertions have fresh full test, vet, sync and zero-leak results.
- Escalated to dual axes: yes.

### Round 1 (dual axis at `28f6978`)

- Fixed point: `28f6978`; complete committed scope is `bad5ca6...d06159f` plus `d06159f...28f6978`, with separate base `bad5ca6`.
- Standards: none; no hard breach or unsuppressed smell. The repeated handoff clauses have distinct audience/asset responsibility.
- Spec: 2 [High] contradictions. (1) Implement §3e insists every acceptance item already has executable or reusable evidence before review, blocking the design's `NOT_RUN` → static review → `pending-verify` route when a real environment is unavailable. (2) Review §1 uses its `Fixed point` as `git diff <fixed-point>...HEAD` base, so a reviewed implementation SHA equal to HEAD yields an empty diff and stops review. Both reproduced by following the published instructions; 50 contract phrases do not establish the missing semantics.
- Fix changes: Change 6 within Implement and Review managed assets plus existing Plan-authored test. No requirement/design revision or CLI signature change; the fix restores the stated pending-verify and commit-review strategy.
- Deferred: none. Counts: 1 dual-axis invocation / 1 Fix batch / 0 recurrences. Round 2 is the final dual-axis convergence round.
- Fix verification (Change 6 at `28f6978`): test author adds explicit contract assertions for limited-environment `NOT_RUN` static review handoff (including exact command/environment/reason and no early close) and separate `base` vs reviewed commit SHA in the Review diff/log commands. Implementer edits only `assets/skills/flowforge-implement/SKILL.md`, `assets/skills/flowforge-review/SKILL.md` and ticket, commits the Plan-authored test unedited. Re-run `make sync-assets`, `diff -rq assets internal/command/assets` (exit 0), `go test -count=1 ./internal/...` (exit 0), `go vet ./cmd/... ./internal/...` (exit 0), and host-leak grep (expected exit 1 with empty output) with real command/log/results; no new scaffold or modified verification strategy. Preserve original Changes 1–5 evidence as historical, while this new run verifies the current packaged asset text.

### Round 2 (final dual axis at `85e6c00`)

- Fixed point: `85e6c00` (reviewed commit); separate base `bad5ca6`. Cumulative committed scope is the original `bad5ca6...d06159f` delivery plus Fix 5 `d06159f...28f6978` and Fix 6 `28f6978...85e6c00`.
- Standards: none; no hard breach and no unsuppressed smell. Host-identifying strings stay absent from `assets/` (independent recheck: zero matches).
- Spec: none; the two Round 1 [High] contradictions are resolved. Restricted-environment `NOT_RUN` checks now reach static review, commit-before-review and `pending-verify` in both lightweight and full modes, with failed runs never relabeled; Review separates the reviewed commit SHA from the base SHA (`git diff <base>...<reviewed-commit>`), so a reviewed commit equal to `HEAD` keeps a non-empty scope. Non-implementation read-only WIP scope is unchanged.
- Fix changes: none; Change 6 landed at `85e6c00`.
- Deferred: 2 [Low] ticket-text inaccuracies in the Fix 5/6 Implementation notes (the `22` phrase count on lines 228/260 vs. 15 distinct phrases/24 assertions; the Fix 5 note calling Change 5 a delivery item while the Changes list marks it `Fix:`). Neither affects an acceptance clause, the write set, or packaged asset behavior; recorded here instead of a third Fix batch.
- Counts: 2 dual-axis invocations / 1 Fix batch (Change 6) / 0 recurrences. No third dual-axis round is opened: Round 2 found no blocking finding.

## Completion evidence

- Delivered at `d06159f`, repaired by Fix 5 `28f6978` and Fix 6 `85e6c00`: the six managed assets now carry the design rev 1 clauses — `external-runtime`/`internal-only` runtime boundary with real-constraint probes and `flowforge-prototype` before Plan, a named end-to-end acceptance ticket, progressive waves (`plan.max_active_tickets` default 6), `pending-verify` entry/exit, the write-set guard (exit `4`, `--allow-outside-writeset`, `[head=<sha>]`), commit-before-review with a separate base SHA, cross-proposal branch/worktree isolation, and the restricted-environment `NOT_RUN` route in both Implement modes. `TestRealWorldProbesAndE2EGatesContracts` (Plan-authored, implementer-committed unedited) pins these clauses per owning file.
- Checks actually run: Fix 6 group at `28f6978` working bytes, committed as `85e6c00` — `make sync-assets` + `diff -rq assets internal/command/assets` exit 0 (log `…-20261203-180103.log`); `go test -count=1 ./internal/...` exit 0, 6 `ok` packages, 0 `FAIL` (log `…-180104.log`); `go vet ./cmd/... ./internal/...` exit 0 (log `…-180115.log`); host-leak `grep -rnE "MacBook|10\\.11\\.12\\.20|/vol3/1000|362ff5b9|410de0de|/Users/" assets/` exit 1 with empty output, recorded by hand (log `…-leakscan-r1fix6.log`), and re-run with zero matches by two independent reviewers. Earlier groups at `bad5ca6` and `d06159f` stay historical. `flowforge check --strict --full` at `85e6c00`: 5 issues checked, zero diagnostics.
- Review: Round 0 found 2 gaps (missing cross-proposal isolation; review permitted a pre-commit working-tree snapshot) → Fix 5; recheck zero. Round 1 dual axis: Standards none, Spec 2 [High] (restricted-environment flow unreachable; reviewed commit reused as diff base) → Fix 6. Round 0 recheck zero. Round 2 dual axis: Standards none, Spec none; 2 [Low] ticket-text notes deferred above. No open blocking finding.
- Deviations: Fix 5/6 edited adjacent sentences beyond minimal phrase insertion to remove the same contradiction; recorded in the Implementation notes and accepted by both axes as within the Write set with no responsibility, interface, or verification-strategy change.
