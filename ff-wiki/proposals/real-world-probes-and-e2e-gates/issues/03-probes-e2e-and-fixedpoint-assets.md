---
flowforge:
  schema: 1
  role: ticket
  consumes:
    design:
      probes-and-e2e-assets-design: 1
---

# 03: 风险分级前置探针、真机验收门与固定点受管资产及契约测试

**Blocked by:** 01, 04
**Status:** open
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

- [ ] 1. 更新 `assets/skills/flowforge-solution-design/SKILL.md` 与 `assets/skills/flowforge-plan/SKILL.md`：在 Solution Design 写入 `Runtime boundary`（`external-runtime` vs `internal-only`）声明、开工前真实约束前置探针（禁 mock 替代 + 高不确定触发 `flowforge-prototype`）与端到端真机验收策略；在 Plan 写入渐进式分波切票预算（默认活跃票 `≤ 6`，对齐 `ticket-batch-sprawl`，先验通第 1 波端到端最小骨架）与 `external-runtime` 真机验收项要求。
- [ ] 2. 更新 `assets/skills/_shared/ARTIFACT-CONTRACT.md` 与 `assets/agents/issue-tracker.md`：补充 `pending-verify` 合法中间态定义（非可执行、非终态、阻断下游硬依赖与 `proposal close`、需记录待验环境/精确命令/静态固定点 SHA）、`ticket-batch-sprawl` 诊断与 `plan.max_active_tickets` 配置、明确 commit 固定点约束及 `flowforge verify` 写集越界拦截（退出码 `4`、`--allow-outside-writeset`、`[head=<sha>]`）。
- [ ] 3. 更新 `assets/skills/flowforge-implement/SKILL.md` 与 `assets/skills/flowforge-review/SKILL.md`：在 Implement 补充 `flowforge verify` 退出码 `4` 写集越界阻断与送审前落盘独立 commit 要求；在 Review 明确 `Fixed point:` 须为具体 commit SHA（禁止拿长期未提交脏工作区充数），并补充受限环境静态双轴审查零阻塞缺陷但动态真机 `NOT_RUN` 时置 `**Status:** pending-verify` 的合法流转。
- [ ] 4. 在 `internal/command/assets_deploy_test.go` 新增 `TestRealWorldProbesAndE2EGatesContracts` 锁定上述 6 份资产的核心条款；执行 `make sync-assets` 同步嵌入式资产并跑通全量测试与零宿主泄露核验。

## Constraints

- must not 在 `assets/` 中写入本机路径、主机名、内网 IP 或 Orca Repo ID；改动 `assets/` 后必须同步 `internal/command/assets/` 并通过 `go test ./internal/...` — [AGENTS.md](../../../../AGENTS.md#boundaries)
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

- must 复用 `TestConvergenceAndPlainCommsContracts` 同构条款断言风格，写英文精简条款以匹配现有 `assets/skills/` 风格，并保持所有 Skill 章节紧凑不注水 — [standards.md](../../../agents/standards.md)
- 修改 `assets/` 后若需 `flowforge verify` 校验，`internal/command/assets/` 处于 `.gitignore` 不会触发写集越界。
