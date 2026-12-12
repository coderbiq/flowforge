---
flowforge:
  schema: 1
  role: requirement
  id: review-convergence-hardening-requirements
  revision: 1
---
<a id="review-convergence-hardening-requirements"></a>
# 审查收敛硬加固与防目标漂移

来源方向：[FlowForge 自治工程](../../../../roadmap/flowforge-self.md) — **审查收敛硬加固与防目标漂移**

## 问题与证据

在 `tangram-v2` 提案 `shopping-cart-delegated-capture`（分支 `origin/feat/shopping-cart-delegated-capture`，提交 `0760b3f..c14b0e2`，运行已部署 `review-convergence-gates` 的 **`flowforge 5.17.0`**）的真实长跑中，票 `#06`（`06-02-repair-1.md`）仍然滚到 **Round 7、Fix 22（16 个 `Fix:` Change）、104.5 KB**，票 `#03` 连续跑出 4 段 Round 0 复验。对 Round 6 / Fix 22 快照（`d245d96`）直接重跑 `flowforge check` 与 `flowforge frontier`，确认 `review-round-cap` **一次未触发**、`#06` 仍停留在 `READY WITH WARNINGS` 可执行队列。

根因拆解为 FlowForge 防失控体系自身的 5 个独立结构性缺口（独立于外部模型路由与网关问题）：

1. **`review-round-cap` 解析器截断失明**：实现者每轮 Fix 都在文末新建 `## Implementation note — Fix XX 回验` 二级标题，主会话随后在其后追加 `### Round 2`~`### Round 7`；而 `discoverConvergenceDiagnostics` 只读取首个 `## Review rounds` 到下一个任意 `## ` 标题之间的切片，导致 Round 2–7 全部不可见，`roundCount` 恒等于 `1`，唯一能移出 `READY` 的硬门禁彻底哑火。
2. **Round 0 复验无限免计数且脱离严重度控制**：`review-round-cap` 刻意跳过 `### Round 0`，而 `flowforge-review` 要求 Round 0 必须 `0 gap` 才进双轴且不打严重度标签；结果 `#06` 连跑 6 轮 Round 0、`#03` 连跑 4 段 Round 0，均不受轮次上限约束，且边角词法挑刺被标成 `partial` 彻底绕过 `[Low]` 延期规则。
3. **Fix 蔓延纯软警告无执行力**：`fix-change-sprawl`（>5）仅为 `warning`，即使累计到 16 个 Fix（超预算 3 倍）仍退出 `0` 且留在可执行队列，在默认折叠输出中极易被忽视。
4. **目标漂移与 `[Medium]` 定义过宽**：`[Medium]` 被泛泛定义为 `(edge case/boundary)` 且强制阻断收口，同时缺少“锚定需求/设计原文条款”与“Round 0 复验范围锁”约束，审查员在 Round 3–6 持续引入外部 RFC 边角词法要求（如 `trim()` vs `SP/HTAB`）并逐轮升格。
5. **票面体积告警滞后 + `flowforge verify` 无收敛拦截**：`verification-artifact-bloat` 默认 256 KiB 对单张票面过大（104.5 KB 票面已约 3.5–5 万 token，急剧放大 O(N²) 缓存读取），且主会话若跳过 `frontier` 直接派发下一轮 Fix，`flowforge verify` 仍会照常执行并写回证据。

## 可观察目标与验收行为

### 1. 收敛解析修复与双轨轮次硬上限（`gap` 级，仅非终态与非 `pending-verify` 票）

- **抗交错标题截断**：轮次识别必须覆盖整张票面在 `## Review rounds` 之后的所有有效轮次记录，不再因中间穿插 `## Implementation note ...` 等二级标题而漏扫后续轮次。
- **双轨轮次硬上限（分轨计数、互不挤压）**：
  - **Round 0 复验上限**：默认允许 **2 次复验**（初查 + 最多 2 次复验，即累计超过 2 次 Round 0 复验，或已达上限 2 次复验且 `## Changes` 仍有未勾选 `Fix:` Change 时触发阻断 `gap`）；可通过 `.flowforge/config.yaml` 的 `review.max_round0_rechecks` 覆盖（默认 `2`）。
  - **双轴审查上限**：维持默认 **2 轮**（初审 Round 1 + 1 轮修复复审 Round 2，逻辑与既有 `review-round-cap` 一致，可通过 `review.max_rounds` 覆盖，默认 `2`）。
  - 任一轨道触发硬上限时，`flowforge check` 报出 `gap` 级诊断，`flowforge frontier` 将该票从 `READY` 与 `NEEDS REFINE` 摘出并归入 `GAPS`，强制暂停自动循环，交由用户裁决、升级 `needs-repair`、回流 `flowforge-solution-design` 或添加精确 `waiver` 显式放行。
  - 已关闭/终态票、`pending-verify` 票与 `closed/` 归档提案不触发上述诊断。

### 2. Fix 数量两级阶梯门禁与单票体积预警收紧

- **Fix 数量两级阶梯（仅非终态与非 `pending-verify` 票）**：
  - **软警告层**：保留既有 `fix-change-sprawl`（`warning` 级，默认 `> 5`，可通过 `review.max_fix_changes` 覆盖），提示考虑拆 repair 票或回流设计。
  - **硬阻断层**：当单票 `## Changes` 中累计 `Fix:` Change 数量超过硬上限（默认 `> 10`，可通过 `review.max_fix_changes_hard` 覆盖）时，`flowforge check` 报出 `gap` 级阻断诊断（`fix-change-cap`），`flowforge frontier` 将其移出 `READY`/`NEEDS REFINE` 放入 `GAPS`；支持精确 `waiver` 放行。
- **单票体积收紧（`warning` 级，仅活跃未归档提案）**：
  - 活跃提案下的**单张票面文件（`issues/*.md`）**采用独立较严阈值，默认 **`64 KiB`**（可通过 `review.max_ticket_bytes` 覆盖），超限报出 `verification-artifact-bloat` 警告；
  - 活跃提案下的**非票面文件**维持既有默认 **`256 KiB`**（`review.max_artifact_bytes`）；
  - `closed/` 归档目录一律跳过。

### 3. `flowforge verify` 前置收敛硬上限联动拦截

- 在 `flowforge verify` 执行验证命令与写回证据之前，检查目标票面是否已存在**未豁免的收敛硬上限 `gap`**（双轴轮次超限、Round 0 复验超限或 Fix 数量超硬上限）。
- 一旦目标票已触发任一未豁免收敛硬上限，`flowforge verify` 必须**拒绝执行外部验证命令、不修改票面、不推进连续失败熔断器**，在 `stderr` 输出清晰阻断原因与解除路径（用户裁决 / 拆 repair 票 / 回设计 / 添加精确 `waiver`），并在 `--json` 模式下返回结构化拒绝结果与明确非零退出码（不与既有 `1`/`2`/`3`/`4` 语义混淆）。
- 若目标票已携带匹配该诊断码与目标区域的精确 `waiver`，或已关闭/不在收敛硬上限状态，`flowforge verify` 照常放行。

### 4. 反目标漂移、复验范围锁与票面结构纪律（受管 Skill / Subagent 资产）

- **原文条款锚定（反外部标准蔓延）**：在 `flowforge-review` 与 `flowforge-reviewer` 中明文规定，超出需求、设计与票面原文条款的外部标准细节（如 RFC/协议边角词法），除非给出明确的安全漏洞、数据损坏或真实业务故障反例，否则不得标为 Round 0 `partial` 或阻断级 `[Medium]`，一律归 `[Low]` 走 `- Deferred:`。
- **Round 0 复验范围锁**：在 `flowforge-review` 中规定，第 2 次及以后的 Round 0 复验严格限定为核对上一轮列出的缺口是否关闭及是否引入回归，禁止在已通过部件上逐轮升格新的词法或范围标准；同时将 Round 0 复验硬上限与 CLI 诊断对齐。
- **`[Medium]` 严重度定义收窄**：在 `flowforge-review`、`flowforge-reviewer` 与 `flowforge-reviewer-lite` 中将 `[Medium]` 从泛泛的 `edge case/boundary` 收窄为“影响已声明验收场景或契约边界的明确功能/边界缺陷”；未在规格中要求且无明确故障路径的防御性边角显式归为 `[Low]`。
- **`Implementation note` 单节纪律**：在 `flowforge-implement`、共享工件合同与 `issue-tracker.md` 中明文禁止实现者在多轮 Fix 回验时在 `## Review rounds` 之后新建 `## Implementation note ...` 二级标题；回验记录须紧凑更新/追加在既有单一 `## Implementation note` 下的 `###` 子节中（位于 `## Review rounds` 之前），保持票面在 64 KiB 预警线内。

## 范围边界（Out of Scope）

- 不纳入多宿主运行期子代理轮次编译（如 PI `maxTurns` / 跨宿主 `max_steps` 扩展，归属路线图「多宿主运行时护栏拉齐」节点）。
- 不修改下游项目（如 `tangram-v2`）的 Magpie 路由配置或 `.flowforge/config.yaml` 角色模型分配。
- 不修改 Issue Schema v1 头规范，不破坏现有 CLI 子命令参数签名与既有 `0/1/2/3/4` 退出码语义，不回溯报错 `closed/` 归档历史提案。
- 不削弱真实 `[Critical]`、`[High]` 与实质性 `[Medium]` 缺陷的阻断拦截。

## 代表性与边界场景

1. **交错 `## Implementation note` 不再致盲轮次计数**：复现 `06-02-repair-1.md` 式结构（`## Review rounds` 后穿插多个 `## Implementation note — Fix ...` 与 `### Round 2`~`### Round 6`），`flowforge check` 准确计数并报出 `gap: review-round-cap`，`flowforge frontier` 将其移入 `GAPS`。
2. **Round 0 连续复验触顶停机**：一张非终态票记录了初查 `### Round 0` 与 2 次 Round 0 复验且仍存在未勾选 `Fix:` Change（或出现第 3 次 Round 0 复验），触发 Round 0 硬上限 `gap`，被 `frontier` 移入 `GAPS`；若仅有初查 + 1 次复验并清零，不误报。
3. **Fix 两级阶梯**：单票累计 6 个 `Fix:` Change 时仅报 `warning: fix-change-sprawl`（仍可留在 `READY WITH WARNINGS`）；累计 11 个 `Fix:` Change 时额外报出 `gap: fix-change-cap`，`frontier` 移出 `READY`；添加精确 `waiver` 后放行。
4. **单票 64 KiB vs 非票面 256 KiB**：活跃提案中 `issues/01.md` 为 70 KiB 触发 `warning: verification-artifact-bloat`；同目录下 `evidence/note.txt` 为 100 KiB 不触发，为 300 KiB 触发；`closed/` 归档下 100 KiB 票面不触发。
5. **`flowforge verify` 联动拦截**：对已触发未豁免 `review-round-cap`、Round 0 复验上限或 `fix-change-cap` 的票运行 `flowforge verify`，外部命令零执行、票面零改动、熔断计数不变、返回明确拒绝退出码与 stderr/JSON 说明；给票加上匹配该诊断的精确 `waiver` 后，同一 `flowforge verify` 正常执行。
6. **配置往返保真**：`.flowforge/config.yaml` 自定义 `review.max_round0_rechecks`、`review.max_fix_changes_hard`、`review.max_ticket_bytes` 后，`Config.Load`/`Save` 往返不丢字段，且 `check`、`frontier`、`verify` 三命令共用同一套解析阈值。

## 识别到的适用项目规范（供 Solution Design 转换）

- `AGENTS.md#核心设计原则` 与 `AGENTS.md#boundaries`：不修改 Issue Schema 头规范、不破坏现有 CLI 参数签名、严禁在 `assets/` 中写入本仓专用主机拓扑或本机路径；修改 `assets/` 后必须执行 `make sync-assets` 并保证 `go test ./internal/...` 全绿。
- `internal/command/output_budget.go`：`check` 与 `frontier` 默认紧凑输出仍须满足 `MaxAgentOutputBytes = 16KB` 预算锁定约束。
- `internal/command/exit_error.go`：`flowforge verify` 既有 `0/1/2/3/4` 退出码语义不可破坏，新增拒绝场景须清晰区分且写入文档与测试。
- `internal/command/assets_deploy_test.go` 与 `internal/command/cost_aware_assets_test.go`：更新受管 Skill、Subagent 与共享合同时须保留既有契约条款与指针完整性。
- `internal/command/root.go`：主输出写 `cmd.OutOrStdout()` / `stdout`，告警与错误写 `cmd.ErrOrStderr()` / `stderr`。
