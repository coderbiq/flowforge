---
flowforge:
  schema: 1
  role: ticket
  consumes:
    requirements:
      review-convergence-hardening-requirements: 1
    design:
      review-anti-drift-assets: 1
---

# 02: 受管资产反目标漂移、复验范围锁、单节纪律与契约测试

**Blocked by:** None
**Status:** closed
**Mode:** lightweight

## Delivery

在受管审查与实现 Skill、Subagent 与共享文档合同中补齐原文条款锚定（反外部标准蔓延）、Round 0 复验范围锁与上限、收窄后的 `[Medium]` 严重度定义、单节 `## Implementation note` 纪律，以及 `round0-recheck-cap`、`fix-change-cap`、`64 KiB` 单票预算与 `flowforge verify` 退出码 `5` 文档说明；同步内嵌资产并用子句级契约测试锁定全部新增规则。

## Design context

本票仅修改 `assets/` 受管文档、同步后的 `internal/command/assets/` 及 `internal/command/assets_deploy_test.go`，与票 01 的 Go 业务代码写集完全正交，可独立并行交付。更新时须完整保留 `TestConvergenceAndPlainCommsContracts`、`TestCostAwareContinuousDeliveryContracts` 与 `TestPackagedSkillPointersResolve` 已锁定的既有条款与锚点。

See the design authority at [review-anti-drift-assets](../design.md#review-anti-drift-assets) and requirements at [requirements.md](../requirements.md#review-convergence-hardening-requirements).

## Touch points

- `assets/skills/flowforge-review/SKILL.md` — §3b Round 0 复验范围锁/原文锚定/2 次上限与 `### Round 0 (recheck N)`、§5 收窄 `[Medium]` 定义、§6 `round0-recheck-cap` / `fix-change-cap` / `verify` 退出码 `5`
- `assets/subagents/flowforge-reviewer.md` — `## Severity labels` 同步收窄 `[Medium]` 定义与外部标准/RFC 原文锚定禁令
- `assets/subagents/flowforge-reviewer-lite.md` — `## Severity labels` 同步收窄 `[Medium]` 定义与原文锚定禁令
- `assets/skills/flowforge-implement/SKILL.md` — §3b 补充退出码 `5`、64 KiB 单票阈值与 `fix-change-cap`；§3d 确立单一 `## Implementation note`（位于 `## Review rounds` 之前）及 `###` 子节追加纪律
- `assets/skills/_shared/ARTIFACT-CONTRACT.md` — 同步双轨轮次上限、两级 Fix 上限、64 KiB/256 KiB 分轨体积、退出码 `5`、`pending-verify` 豁免与单节 `Implementation note` 规则
- `assets/agents/issue-tracker.md` — 同步 `### Review convergence and anti-bloat diagnostics` 新诊断码、阈值、精确 waiver 写法与退出码 `5`
- `internal/command/assets/` — `make sync-assets` 同步镜像
- `internal/command/assets_deploy_test.go` — 新增子句级契约测试锁定全部新增反漂移与硬门禁条款

## Changes

- [x] 1. 更新 `assets/skills/flowforge-review/SKILL.md`：在 §3b 加入 Round 0 复验范围锁（第 2 次及以后复验记为 `### Round 0 (recheck N)`，只核对上轮缺口关闭与回归，禁止升格新标准）、原文条款锚定（规格外外部标准/RFC 边角无安全/数据损坏/真实故障反例时不得标为 Round 0 `partial`，转 `[Low]` / `- Deferred:`）与 Round 0 复验默认 2 次上限（对齐 `round0-recheck-cap`）；在 §5 收窄 `[Medium]` 定义为影响已声明验收场景或契约边界的功能/边界缺陷并将规格外防御性边角归 `[Low]`；在 §6 同步 `round0-recheck-cap`、`fix-change-cap`（>10 阻断）、`flowforge verify` 退出码 `5` 与 `### Round 0 (recheck N)` 模板，保留既有被测试锁定的全部短语。
  - cmd: sh -c make sync-assets && diff -rq assets internal/command/assets
  - exit: 0
  - output: cp -R assets internal/command/assets [head=a74dcf5] (log: .flowforge/verify-logs/review-convergence-hardening/02-anti-drift-rules-and-asset-contracts-20261212-005735.log)
  - artifact: internal/command/assets/skills/flowforge-review/SKILL.md
- [x] 2. 更新 `assets/subagents/flowforge-reviewer.md` 与 `assets/subagents/flowforge-reviewer-lite.md` 的 `## Severity labels` 小节：同步收窄 `[Medium]` 定义并明确规格外外部标准/RFC 边角细节在无具体安全/数据损坏/故障反例时必须标 `[Low]` 供主会话延期，不得上调为 `[Medium]`/`[High]`。
  - cmd: sh -c make sync-assets && diff -rq assets internal/command/assets
  - exit: 0
  - output: cp -R assets internal/command/assets [head=a74dcf5] (log: .flowforge/verify-logs/review-convergence-hardening/02-anti-drift-rules-and-asset-contracts-20261212-005735.log)
  - artifact: internal/command/assets/skills/flowforge-review/SKILL.md
- [x] 3. 更新 `assets/skills/flowforge-implement/SKILL.md`：在 §3b 补充 `flowforge verify` 退出码 `5`（命中未豁免收敛硬上限 `review-round-cap` / `round0-recheck-cap` / `fix-change-cap` 时立即停止并返回 `STATUS: BLOCKED` 交主会话裁决）、单票 `64 KiB`（`review.max_ticket_bytes`）与非票面 `256 KiB` 阈值及 `fix-change-cap`（>10）说明；在 §3d 确立单节 `## Implementation note` 纪律（整票仅在 `## Review rounds` 之前维护一个 `## Implementation note`，多轮 Fix 回验只更新或追加紧凑的 `###` 子节，严禁在 `## Review rounds` 之后新建 `## Implementation note ...` 二级标题）。
  - cmd: sh -c make sync-assets && diff -rq assets internal/command/assets
  - exit: 0
  - output: cp -R assets internal/command/assets [head=a74dcf5] (log: .flowforge/verify-logs/review-convergence-hardening/02-anti-drift-rules-and-asset-contracts-20261212-005735.log)
  - artifact: internal/command/assets/skills/flowforge-review/SKILL.md
- [x] 4. 更新 `assets/skills/_shared/ARTIFACT-CONTRACT.md` 与 `assets/agents/issue-tracker.md`：同步双轨上限（`review-round-cap` + `round0-recheck-cap`）、Fix 两级阶梯（`fix-change-sprawl` >5 警告 + `fix-change-cap` >10 阻断）、单票 `64 KiB` / 非票面 `256 KiB` 体积阈值、`flowforge verify` 退出码 `5`、`pending-verify` 豁免列表、精确 waiver 写法（`target: cli-convergence-gates`）及单节 `## Implementation note` 放置规则。
  - cmd: sh -c make sync-assets && diff -rq assets internal/command/assets
  - exit: 0
  - output: cp -R assets internal/command/assets [head=a74dcf5] (log: .flowforge/verify-logs/review-convergence-hardening/02-anti-drift-rules-and-asset-contracts-20261212-005735.log)
  - artifact: internal/command/assets/skills/flowforge-review/SKILL.md
- [x] 5. 执行 `make sync-assets` 同步 `assets/` 到 `internal/command/assets/`，并在 `internal/command/assets_deploy_test.go` 新增 `TestConvergenceHardeningAntiDriftContracts`（保留既有 `TestConvergenceAndPlainCommsContracts` 零破坏），子句级断言 Round 0 复验范围锁、原文条款锚定、收窄 `[Medium]` 定义、`round0-recheck-cap`、`fix-change-cap`、`64 KiB`、`exit code 5` 及单节 `## Implementation note` 纪律。
  - cmd: sh -c GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run 'TestConvergence|TestPackagedSkill|TestCostAware|TestAgentRules' && GOPROXY=https://goproxy.cn,direct go test ./internal/... && go vet ./cmd/... ./internal/...
  - exit: 0
  - output: ? flowforge/internal/version [no test files] [head=a74dcf5] (log: .flowforge/verify-logs/review-convergence-hardening/02-anti-drift-rules-and-asset-contracts-20261212-005746.log)
  - artifact: internal/command/assets_deploy_test.go
- [x] 6. Fix: 在 `assets/skills/flowforge-implement/SKILL.md` §3d 删去 `(or any other level-2 ##)` 括号扩展，使单节禁令严格限定为 `## Implementation note ...` 二级标题而不与 `## Blocked evidence`/`## Completion evidence` 冲突；在 `assets/skills/flowforge-review/SKILL.md` §3b 将 `record the second and any subsequent Round 0 recheck` 改为 `record every Round 0 recheck (the second and any subsequent Round 0 pass after the initial ### Round 0)` 消除首轮复验 off-by-one 歧义；同步执行 `make sync-assets` 并跑资产契约与全量回归。
  - cmd: sh -c make sync-assets && diff -rq assets internal/command/assets && GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run 'TestConvergence|TestPackagedSkill|TestCostAware|TestAgentRules' && GOPROXY=https://goproxy.cn,direct go test ./internal/... && go vet ./cmd/... ./internal/...
  - exit: 0
  - output: ? flowforge/internal/version [no test files] [head=1f9f109] (log: .flowforge/verify-logs/review-convergence-hardening/02-anti-drift-rules-and-asset-contracts-20261212-010435.log)
  - artifact: internal/command/assets/skills/flowforge-implement/SKILL.md

## Constraints

- must not 修改 Issue Schema 头规范或破坏现有 CLI 参数签名与既有 `0/1/2/3/4` 退出码语义 — [AGENTS.md](../../../../../../AGENTS.md#boundaries)
- must not 在 `assets/` 中写入本仓库专用的双机拓扑、本机路径或 Repo ID — [AGENTS.md](../../../../../../AGENTS.md#boundaries)
- must 修改 `assets/` 后同步 `internal/command/assets/`（`make sync-assets`）并保证 `go test ./internal/...` 全绿 — [AGENTS.md](../../../../../../AGENTS.md#commands)
- must 保持 `check` 与 `frontier` 默认紧凑输出满足 `MaxAgentOutputBytes = 16KB` 预算锁定约束 — [output_budget.go](../../../../../../internal/command/output_budget.go)
- must 保留 `TestConvergenceAndPlainCommsContracts`、`TestCostAwareContinuousDeliveryContracts` 与 `TestPackagedSkillPointersResolve` 锁定的既有受管资产条款与锚点指针 — [assets_deploy_test.go](../../../../../../internal/command/assets_deploy_test.go)
- Write set: `assets/skills/flowforge-review/SKILL.md`, `assets/skills/flowforge-implement/SKILL.md`, `assets/skills/_shared/ARTIFACT-CONTRACT.md`, `assets/agents/issue-tracker.md`, `assets/subagents/flowforge-reviewer.md`, `assets/subagents/flowforge-reviewer-lite.md`, `internal/command/assets/`, `internal/command/assets_deploy_test.go`

## Done and verify

- 内嵌资产镜像完全一致：`make sync-assets && diff -rq assets internal/command/assets` — 退出码 0、零差异。
- 受管资产契约与指针测试通过：`GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run "TestConvergence|TestPackagedSkill|TestCostAware|TestAgentRules"` — 0 失败。
- 全量回归与静态检查通过：`GOPROXY=https://goproxy.cn,direct go test ./internal/... && go vet ./cmd/... ./internal/...` — 0 失败。

### Verification schedule

本票 5 项 Changes 组成 1 个连续实现组：完成全部文档编辑、执行 `make sync-assets` 并补齐 `assets_deploy_test.go` 后，在组末集中运行上述三条验收命令，结果一并记录在 `## Implementation note`。

---

## Execution detail

### Verified contracts

- `assets/skills/flowforge-review/SKILL.md`：
  - §3b（L78-90）定义 Round 0 审计、输出分类与进入双轴条件；
  - §5（L111-120）定义 `## Standards`/`## Spec` 汇总与 `[Critical]`/`[High]`/`[Medium]`/`[Low]` 严重度标签（L115 当前写 `**[Medium]** (edge case/boundary)`）；
  - §6（L121-198）定义 Fix planning、非阻塞 `[Low]` 收敛规则（L150-156）与 Review rounds 模板（L160-179）。
- `assets/subagents/flowforge-reviewer.md:28-35` 与 `assets/subagents/flowforge-reviewer-lite.md:30-37`：均含 `## Severity labels` 小节，当前将 `[Medium]` 写为 `(edge case/boundary)`。
- `assets/skills/flowforge-implement/SKILL.md`：
  - §3b（L73-90）定义 `flowforge verify` 退出码（L83 当前列出 `1`/`2`/`3`/`4`）与防验证膨胀红线（L85 当前写 `256 KiB` 与 `fix-change-sprawl`）；
  - §3d（L95-105）定义 `## Implementation note` 写作要求（L97 当前仅写 `(after the --- separator, before Review rounds if present)`，未明文禁止多轮 Fix 追加新二级标题）。
- `assets/skills/_shared/ARTIFACT-CONTRACT.md`：
  - L84-85 定义 `Implementation note` 与 `Review rounds` 角色；
  - L99 定义非阻塞 `[Low]` 收敛与 `review-round-cap`；
  - L116 定义 `pending-verify` 对收敛诊断的豁免；
  - L128 定义 `flowforge verify` 退出码 `1`/`2`/`3`/`4`。
- `assets/agents/issue-tracker.md`：
  - L46 定义 `pending-verify` 对收敛诊断的豁免；
  - L50 定义 `flowforge verify` 写集守卫与退出码 `4`；
  - L87-95 定义 `### Review convergence and anti-bloat diagnostics`（含 `review-round-cap`、`fix-change-sprawl`、`verification-artifact-bloat` 与精确 waiver `target: cli-convergence-gates`）。
- `Makefile:15-17`：`sync-assets` 目标执行 `rm -rf internal/command/assets && cp -R assets internal/command/assets`。
- `internal/command/assets_deploy_test.go:1003-1070`：`TestConvergenceAndPlainCommsContracts` 锁定了 `flowforge-review/SKILL.md` 的 `**Round 1**`、`**Round 2 and later**`、`**Round cap**`、`one-line reason`、`- Deferred:`、`**If zero blocking findings` 等短语，以及 6 个资产文件的既有子句（修改时必须保留）。

### Execution scenarios

- **受管文档子句完备**：6 个受管资产文件全部包含设计权威要求的新条款（原文条款锚定、Round 0 复验范围锁与 2 次上限、`### Round 0 (recheck N)`、收窄 `[Medium]` 定义、`round0-recheck-cap`、`fix-change-cap`、单票 `64 KiB` / 非票面 `256 KiB`、`flowforge verify` 退出码 `5`、单节 `## Implementation note` 纪律），且不引入任何本仓双机拓扑/本机路径/Repo ID。
- **内嵌资产同步一致**：执行 `make sync-assets` 后 `diff -rq assets internal/command/assets` 返回退出码 `0` 且无任何差异。
- **既有与新增契约测试全绿**：`TestConvergenceAndPlainCommsContracts`、`TestCostAwareContinuousDeliveryContracts`、`TestPackagedSkillPointersResolve` 与新增 `TestConvergenceHardeningAntiDriftContracts` 全部通过；删掉任一新增核心条款都会导致新增契约测试失败。

### Expected tests

- `internal/command/assets_deploy_test.go`：新增 `TestConvergenceHardeningAntiDriftContracts(t *testing.T)`，子句级验证：
  - `assets/skills/flowforge-review/SKILL.md` 含 Round 0 复验范围锁、原文条款锚定（外部标准/RFC 边角需具体安全/数据损坏/故障反例否则归 `[Low]`）、`round0-recheck-cap`、`### Round 0 (recheck N)`、收窄 `[Medium]` 定义、`fix-change-cap` 与 `exit code 5`（或 `exit 5`）；
  - `assets/subagents/flowforge-reviewer.md` 与 `assets/subagents/flowforge-reviewer-lite.md` 含收窄 `[Medium]` 定义与外部标准/RFC 原文条款锚定要求；
  - `assets/skills/flowforge-implement/SKILL.md` 含退出码 `5`、`round0-recheck-cap`、`fix-change-cap`、`64 KiB` 单票预算及单节 `## Implementation note` 纪律（禁止在 `## Review rounds` 后新建 `## Implementation note` 二级标题）；
  - `assets/skills/_shared/ARTIFACT-CONTRACT.md` 与 `assets/agents/issue-tracker.md` 含 `round0-recheck-cap`、`fix-change-cap`、`64 KiB`、退出码 `5` 与单节 `## Implementation note` 说明。
- 全量既有资产与包回归：`TestConvergence|TestPackagedSkill|TestCostAware|TestAgentRules` 与 `go test ./internal/... && go vet ./cmd/... ./internal/...` 全部通过。

### Generated artifacts

- 生产者：`assets/` 下 6 个受管 Markdown 文件 → 同步命令：`make sync-assets` → 产物：`internal/command/assets/` 全量镜像 → 消费者：`internal/command/embed.go`（`//go:embed`）与 `internal/command/assets_deploy_test.go`。验收断言：`diff -rq assets internal/command/assets` 退出码 `0` 且无输出。

### Conventions

- must 主输出写往 `cmd.OutOrStdout()` / `stdout`，诊断、警告与错误写往 `cmd.ErrOrStderr()` / `stderr` — [root.go](../../../../../../internal/command/root.go)
- 所有受管 `assets/` 文件使用英文撰写以与既有资产保持一致，严禁写入本仓主机拓扑（MacBook/NUC）、本机绝对路径或 Repo ID。
- 修改 `assets/skills/flowforge-review/SKILL.md`、`ARTIFACT-CONTRACT.md`、`flowforge-implement/SKILL.md`、`issue-tracker.md`、`flowforge-reviewer*.md` 时，保留 `TestConvergenceAndPlainCommsContracts`、`TestCostAwareContinuousDeliveryContracts` 与 `TestPackagedSkillPointersResolve` 断言的所有既有短语与相对锚点。

## Implementation note

### Execution confirmation

- **Verification group**: 1 continuous group covering Changes 1–5 per `### Verification schedule`, verified at group end via `flowforge verify`:
  - Changes 1–4: `make sync-assets && diff -rq assets internal/command/assets` (exit 0, zero diff)
  - Change 5: `GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run 'TestConvergence|TestPackagedSkill|TestCostAware|TestAgentRules' && GOPROXY=https://goproxy.cn,direct go test ./internal/... && go vet ./cmd/... ./internal/...` (exit 0, 0 failures)
- **Write set & failure conditions**: Strictly limited to `## Constraints` `Write set:` (`assets/skills/flowforge-review/SKILL.md`, `assets/skills/flowforge-implement/SKILL.md`, `assets/skills/_shared/ARTIFACT-CONTRACT.md`, `assets/agents/issue-tracker.md`, `assets/subagents/flowforge-reviewer.md`, `assets/subagents/flowforge-reviewer-lite.md`, `internal/command/assets/`, `internal/command/assets_deploy_test.go`) plus this ticket. Must honor all `## Constraints` and `### Conventions` (English managed assets, zero repo-specific host topology/paths/Repo IDs in `assets/`, preserve all existing locked clauses/anchors in `TestConvergenceAndPlainCommsContracts`, `TestCostAwareContinuousDeliveryContracts`, `TestPackagedSkillPointersResolve`; preset existing test functions are not modified—only adding `TestConvergenceHardeningAntiDriftContracts`).
- **Exceptions**: None; all 5 Changes execute in order within this single group.

### Delivery and verification summary

- **Completed Changes**: 1, 2, 3, 4, 5 (all completed; none unfinished).
- **Verification group run (single group covering Changes 1–5)**:
  - Changes 1–4 (shared run via `flowforge verify`): `sh -c "make sync-assets && diff -rq assets internal/command/assets"` → exit `0`, zero diff between `assets/` and `internal/command/assets/` (`log: .flowforge/verify-logs/review-convergence-hardening/02-anti-drift-rules-and-asset-contracts-20261212-005735.log`).
  - Change 5 (via `flowforge verify`): `sh -c "GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run 'TestConvergence|TestPackagedSkill|TestCostAware|TestAgentRules' && GOPROXY=https://goproxy.cn,direct go test ./internal/... && go vet ./cmd/... ./internal/..."` → exit `0`; `TestConvergenceAndPlainCommsContracts`, `TestConvergenceHardeningAntiDriftContracts`, `TestCostAwareRulePackageSourceEmbeddedDeployed`, `TestCostAwareContinuousDeliveryContracts`, `TestCostAwareRoleContracts`, `TestCostAwareRolesSourceEmbeddedDeployed`, `TestPackagedSkillPointersResolve`, `TestAgentRules*`, all `./internal/...` packages, and `go vet ./cmd/... ./internal/...` passed with 0 failures (`log: .flowforge/verify-logs/review-convergence-hardening/02-anti-drift-rules-and-asset-contracts-20261212-005746.log`).
- **Files modified**:
  - `assets/skills/flowforge-review/SKILL.md`
  - `assets/subagents/flowforge-reviewer.md`
  - `assets/subagents/flowforge-reviewer-lite.md`
  - `assets/skills/flowforge-implement/SKILL.md`
  - `assets/skills/_shared/ARTIFACT-CONTRACT.md`
  - `assets/agents/issue-tracker.md`
  - `internal/command/assets/` (synced mirror via `make sync-assets`, gitignored)
  - `internal/command/assets_deploy_test.go`
  - `ff-wiki/proposals/review-convergence-hardening/issues/02-anti-drift-rules-and-asset-contracts.md`
- **Write-set compliance**: All modifications within write set.

### Fix round 1 (Change 6)

- 修正 `assets/skills/flowforge-implement/SKILL.md` §3d 单节禁令范围与 `assets/skills/flowforge-review/SKILL.md` §3b Round 0 复验标题表述，执行 `make sync-assets` 并经 `flowforge verify --changes 6` 完成同步校验与全量测试。

## Review rounds

### Round 0

- Gaps: none（missing 0 / partial 0 / contradicts 0 / unrequested 0；2 份 `.flowforge/verify-logs/` 实跑日志与 `diff -rq assets internal/command/assets` 均核实吻合）
- Disposition: none
- Escalated to dual axes: yes

### Round 1

- Fixed point: `1f9f109763922c8ee87d5eb43df049da989bf733`（diff base `a74dcf501137dac265d56722945b07af15ad8c24`）
- Fix verification: 覆盖 Fix Change 6（写集限定为 `assets/skills/flowforge-implement/SKILL.md`、`assets/skills/flowforge-review/SKILL.md` 与 `internal/command/assets/` 同步镜像）；须实跑 `make sync-assets && diff -rq assets internal/command/assets` 与 `GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run 'TestConvergence|TestPackagedSkill|TestCostAware|TestAgentRules' && GOPROXY=https://goproxy.cn,direct go test ./internal/... && go vet ./cmd/... ./internal/...`（预期全部 exit 0）；未改动的 4 个资产与 `assets_deploy_test.go` 沿用 `1f9f109` 既有验证。
- Standards: 0 hard violations; 2 `[Low]` judgement calls（与 Spec 两项同源：L104 过度禁止其他二级标题与 `## Blocked evidence` 矛盾；L88 Round 0 复验 off-by-one 措辞歧义）
- Spec: 0 Critical/High/Medium; 2 `[Low]`（同上 2 处提示词措辞精确度改进）
- Fix changes: 6（合并消除上述 2 处同源提示词自相矛盾）
- Design returns: none
- Repair: none
- Deferred: none
- Counts: 3 review invocations (Round 0 + Standards + Spec) / 1 Fix batch dispatched / 0 recurrences

### Round 2

- Fixed point: `d04a49ebfd8edad3d91ccd381c719cbb67f8ae33`（diff `1f9f109...d04a49e`）
- Fix verification: none, no Fix this round
- Standards: RESOLVED（0 violations, 0 new findings；`SKILL.md:104` 已移除过宽括号禁令，票面维持单一 `## Implementation note`，`diff -rq assets internal/command/assets` 零差异）
- Spec: RESOLVED（0 findings；`SKILL.md:88` 已消除首轮 Round 0 复验 off-by-one 歧义，与 L89 及 `issue-tracker.md:92` 一致）
- Fix changes: none
- Design returns: none
- Repair: none
- Deferred: none
- Counts: 1 review invocation (Round 2 dual-axis recheck) / 0 Fix batches dispatched / 0 recurrences

## Completion evidence

- **Delivered behavior**: 在 6 个受管英文资产（`flowforge-review/SKILL.md`、`flowforge-implement/SKILL.md`、`flowforge-reviewer.md`、`flowforge-reviewer-lite.md`、`_shared/ARTIFACT-CONTRACT.md`、`agents/issue-tracker.md`）中补齐原文条款锚定（反外部标准/RFC 蔓延）、Round 0 复验范围锁与默认 2 次上限（`round0-recheck-cap`、`### Round 0 (recheck N)`）、收窄后的 `[Medium]` 严重度定义、单节 `## Implementation note` 纪律、`fix-change-cap`（>10 阻断）、单票 `64 KiB` / 非票面 `256 KiB` 阈值、`pending-verify` 四项豁免与 `flowforge verify` 退出码 `5` 说明；同步 `internal/command/assets/` 并新增 `TestConvergenceHardeningAntiDriftContracts` 子句级契约测试。
- **Commands run & observed results**:
  - `sh -c "make sync-assets && diff -rq assets internal/command/assets"` — exit `0`（零差异，log `.flowforge/verify-logs/review-convergence-hardening/02-anti-drift-rules-and-asset-contracts-20261212-005735.log`）
  - `sh -c "GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run 'TestConvergence|TestPackagedSkill|TestCostAware|TestAgentRules' && GOPROXY=https://goproxy.cn,direct go test ./internal/... && go vet ./cmd/... ./internal/..."` — exit `0`（全部契约测试、全量 `./internal/...` 与 `go vet` 0 失败，log `.flowforge/verify-logs/review-convergence-hardening/02-anti-drift-rules-and-asset-contracts-20261212-005746.log`）
  - Fix 6 联合回归：`sh -c "make sync-assets && diff -rq assets internal/command/assets && GOPROXY=https://goproxy.cn,direct go test -v ./internal/command -run 'TestConvergence|TestPackagedSkill|TestCostAware|TestAgentRules' && GOPROXY=https://goproxy.cn,direct go test ./internal/... && go vet ./cmd/... ./internal/..."` — exit `0`（log `.flowforge/verify-logs/review-convergence-hardening/02-anti-drift-rules-and-asset-contracts-20261212-010435.log`）
- **Review axes & dispositions**: Round 0 审计 `ROUND_0_GAPS=0`；Round 1 Standards/Spec 两轴均 0 阻塞缺陷、发现 2 处同源 `[Low]` 提示词内部措辞矛盾，经 Fix Change 6 修复后 Round 2 双轴全部 RESOLVED、0 新发现、0 Deferred。
- **Deviations**: 无设计或规格偏差。
- **Implementation reference**: commits `1f9f109763922c8ee87d5eb43df049da989bf733`（Changes 1–5）与 `d04a49ebfd8edad3d91ccd381c719cbb67f8ae33`（Fix Change 6）。
