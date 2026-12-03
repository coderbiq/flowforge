---
flowforge:
  schema: 1
  role: requirement
  id: review-convergence-gates-requirements
  revision: 1
---
<a id="review-convergence-gates-requirements"></a>
# 审查收敛闸门、防验证膨胀与人机去黑话

来源方向：[FlowForge 自治工程](../../../../roadmap/flowforge-self.md) — **审查收敛闸门、防验证膨胀与人机去黑话**

## 问题与证据

在 `bytes-ai-space`、`giis` 与 `tangram-v2` 等双机实战（含 `v5.14.0` 之后）中，即便实现代码本身已基本就绪，以下三类摩擦仍反复吞噬交付效率：

1. **「修对后仍无限复审」尾旋**：现有 `5 failed repair rounds` 仅限制修复失败，对“每轮都修成功、但双轴审查继续冒出新的 `[Low]` 代码异味/注释/缩进小发现”没有收敛上限或延期出口；曾出现 8 秒单测的修复任务跑出 195 分钟 / 10 轮 Round 0，或 4 项纯注释 Low 触发 22 分钟完整复审。
2. **验证工程喧宾夺主与证据膨胀**：执行或审查 Agent 在票面 `Done and verify` 约定之外临时自造几百项扩展检查脚本、比较器与 GB 级临时证据目录（如 `bytes-ai-space` 3 天 / $113 / 213 临时目录 / 10GB 证据垃圾），且 `flowforge check` 既不限制单票 `Fix:` 蔓延，也不告警提案目录内异常膨胀的证据文件。
3. **人机沟通“工程黑话过载”**：在 4 个独立长会话（`01a1d80b`、`01a19523`、`01a1be27`、`01a14ce5`）中，Agent 向用户汇报进度或请示决策时直接堆砌内部工件术语（如“人工清单回填”“四元组”“固定点”“等待预算”“糜烂路径”），屡次被迫中断解释。

## 可观察目标与验收行为

### 1. 非阻塞 `[Low]` 发现的收敛与批量延期规则

- 在不削弱 `[Critical]` / `[High]` / `[Medium]` 缺陷拦截的前提下，建立分轮次的 `[Low]` 收敛契约：
  - **Round 1**：如存在其他需要修复的发现，`[Low]` 可同批顺手合并修复；若全票仅剩纯 `[Low]` 非阻塞发现，主会话可直接将其记入票面本轮 `- Deferred:` 列表并放行关票（不强制另开 Fix 轮次）。
  - **Round 2 及之后**：任何新冒出的非阻塞 `[Low]` 发现（不违背需求验收或硬规范的风格/注释/轻微异味）一律记入 `- Deferred:` 列表并在 `Completion evidence` 汇总留痕，**不再创建新的 `Fix:` Change 或触发新一轮复审**。
- 严禁静默豁免任何发现：每一条 `[Low]` 延期均须在 `Review rounds` 的 `- Deferred:` 字段留下明确条目与简明理由。

### 2. CLI 审查收敛上限与验证膨胀诊断门禁

- **`review-round-cap`（`gap` 级，仅针对未关闭的非终态票）**：
  - 默认收敛上限为 **2 轮**（初审 Round 1 + 1 轮修复复审 Round 2，可通过 `.flowforge/config.yaml` 的 `review.max_rounds` 覆盖，默认 `2`）。
  - 仅计 `## Review rounds` 中正整数轮次标题（`### Round 1`、`### Round 2`……；不计 `### Round 0`）。
  - 当一张非终态票满足以下任一条件时，`flowforge check` 报出 `review-round-cap`（`gap` 级）：
    1. 已记录的审查轮次 `> max_rounds`（例如已进入 `### Round 3`）；
    2. 已记录的审查轮次 `>= max_rounds`（如已跑完 Round 2）且 `## Changes` 中仍存在未勾选的 `Fix:` Change（意味着即将滑入第 3 轮）。
  - 因属于非 `execution-contract-incomplete` 的 `gap`，`flowforge frontier` 自动将该票从 `READY` 与 `NEEDS REFINE` 摘出并归入 `GAPS`，强制暂停自动循环，交由用户裁决、升级 `needs-repair` / 设计回流或使用精确 waiver 显式放行。
  - 已关闭/终态票不触发此诊断（保护全部历史归档提案零新增噪音）。
- **`fix-change-sprawl`（`warning` 级，仅针对非终态票）**：
  - 当一张非终态票的 `## Changes` 中累计 `Fix:` Change 数量超过阈值（默认 `5`，可通过 `review.max_fix_changes` 覆盖）时，`flowforge check` 报出 `fix-change-sprawl` 警告，提示考虑拆分为 repair 票或回流设计。
- **`verification-artifact-bloat`（`warning` 级，仅针对活跃未归档提案）**：
  - 扫描活跃提案目录（跳过 `closed/` 归档目录）内的全部文件（含 `.md` 及非 `.md` 临时数据/脚本文件），凡单文件体积超过阈值（默认 `256 KiB`，可通过 `review.max_artifact_bytes` 覆盖）时，`flowforge check` 报出 `verification-artifact-bloat` 警告，指引将原始命令日志统一交由 `flowforge verify` 落盘到 `.flowforge/verify-logs/`。

### 3. 防验证膨胀的 Skill 与合同禁令

- 在共享工件合同、`flowforge-implement`、`flowforge-review` 与 `assets/agents/issue-tracker.md` 中明确写入防验证膨胀红线：
  - 验证范围严格以票面 `Done and verify`、`Verification schedule` 与当轮 `Fix verification` 为准，禁止在未获需求/设计权威批准的情况下临时自造额外验证脚手架、百项扩展比较器或大体积离线证据转储；
  - 原始测试/检查日志统一走 `flowforge verify` 写入 `.flowforge/verify-logs/`（托管忽略目录），不在提案目录内堆积海量临时产物。

### 4. 人机沟通去黑话（双层语言规范）

- 在 `assets/AGENTS.md` 确立明确的双层通信原则：
  - **工件与 CLI 层**（提案 Markdown、YAML 元数据、CLI 参数、子代理内部指令）：保留精确的 FlowForge 专业术语，保障确定性解析；
  - **面向用户对话层**（进度汇报、阻塞原因说明、方案对比与裁决请示）：必须转译为业务与工程大白话——说清做了什么用户可见变化、卡在什么真实问题、各选项的实际取舍是什么，禁止在面向用户的总结里未经解释裸抛内部工程黑话。
- 将该规则同步到全部用户交互型 Skill（`flowforge-align`、`flowforge-solution-design`、`flowforge-plan`、`flowforge-review`、`flowforge-roadmap`、`flowforge-handoff`）。

## 范围边界（Out of Scope）

- 不削弱 `[Critical]`、`[High]` 与实质性 `[Medium]` 缺陷的拦截与 `needs-repair` 升级规则。
- 不修改 Issue Schema 头规范，不破坏既有 CLI 参数签名，不新增针对已归档 `closed/` 历史提案的回溯报错。
- 不在本提案实现基于 `git diff` 的自动历史验证失效计算，也不涵盖跨 proposal 真机端到端验收门（归属下一节点「真实约束前置探针与端到端可用性验收」）。

## 代表性与边界场景

1. **Round 2 仅剩 Low 发现顺利收敛**：某票 Round 1 修完 1 个 Medium 与 1 个 Low 后进入 Round 2，Round 2 仅新发现 1 个 `[Low]` 命名异味——主会话将其记入 Round 2 `- Deferred:` 并在 `Completion evidence` 留痕后直接关票，不触发 Round 3。
2. **Round 2 仍有未修 Fix 被 CLI 拦截**：某未关闭票已含 `### Round 1` 与 `### Round 2` 且 `## Changes` 仍有未勾选的 `- [ ] 6. Fix: ...`，执行 `flowforge check` 报出 `gap: review-round-cap`，`flowforge frontier` 将其移出 `READY` 放入 `GAPS`（不进 `NEEDS REFINE`）；若为该票加上精确 `waiver` 或关闭为 `closed`，`review-round-cap` 消失。
3. **Round 0 不计入轮次上限**：某票含 `### Round 0`、`### Round 1`、`### Round 2` 且无未勾选 Fix 时，计数为 `2`（不超过默认上限 `2`），不误报 `review-round-cap`。
4. **Fix 蔓延与大体积证据告警**：非终态票累计 6 条 `Fix:` Change 触发 `warning: fix-change-sprawl`；活跃提案目录内放入 300 KiB 的 `evidence/dump.json` 触发 `warning: verification-artifact-bloat`；但 `closed/2026/` 下任何历史文件不触发该告警。
5. **配置自定义阈值**：`.flowforge/config.yaml` 配置 `review.max_rounds: 3`、`review.max_fix_changes: 8`、`review.max_artifact_bytes: 524288` 后，`Config.Load`/`Save` 往返保真且 `check`/`frontier` 立即生效新阈值。

## 识别到的适用项目规范（供 Solution Design 转换）

- `AGENTS.md#核心设计原则` 与 `AGENTS.md#boundaries`：不修改 Issue Schema 头规范、不破坏现有 CLI 参数签名、严禁在 `assets/` 中写入本仓专用双机拓扑或本机路径；修改 `assets/` 后必须执行 `make sync-assets` 并保证 `go test ./internal/...` 全绿。
- `internal/command/cost_aware_assets_test.go` 与 `internal/command/assets_deploy_test.go`：更新受管 Skill、共享合同与 `assets/AGENTS.md` 时不得破坏既有契约条款与相对锚点指针断言。
- `internal/command/output_budget.go`：`check` 与 `frontier` 默认紧凑输出仍须满足 `MaxAgentOutputBytes = 16KB` 预算约束。
- `internal/command/root.go`：主输出写 `cmd.OutOrStdout()` / `stdout`，诊断与错误写 `cmd.ErrOrStderr()` / `stderr`。
