---
flowforge:
  schema: 1
  role: requirement
  id: real-world-probes-and-e2e-gates-req
  revision: 1
  areas:
    pending-verify-and-batch-req: {revision: 1, anchor: pending-verify-and-batch-req}
    probes-and-e2e-assets-req: {revision: 1, anchor: probes-and-e2e-assets-req}
---

# 需求权威：真实约束前置探针与端到端可用性验收

## 问题与实证

近期下游实战复盘（见 [2026-10-26-flowforge-problem-and-approach.md](../../../../research/2026-10-26-flowforge-problem-and-approach.md)、[2026-11-05-giis-execution-root-causes.md](../../../../research/2026-11-05-giis-execution-root-causes.md)、[2026-11-05-plan-verification-handoff-causal-analysis.md](../../../../research/2026-11-05-plan-verification-handoff-causal-analysis.md) 及跨机 PI 会话审计）集中暴露了四类「流程全绿但未做对产品」的问题：

1. **Mock 全绿、真机崩盘**：局部单测与夹具测试 100% 通过，但真机一启动即断流、启动崩溃或采集失效，根因在于开工前未对真实表结构/外部依赖/服务入口做实测探针，且收口允许全靠 mock 宣告交付。
2. **受限环境无合法中间态**：在内网或受限开发机上，8 张票双轴静态审查均 0 问题，却因当前环境无法运行真机/集成验证而只能全挂 `open`，既不能关票归档，又反复出现在待执行队列里干扰调度。
3. **一次性大批量切票引发全盘返工**：复杂改造一次切出十几张票，做到一半发现方向或接口前提不成立，前面大量票面规划与代码全部作废。
4. **未提交脏树混杂与写集越界**：多个提案的未提交改动长期堆在同一工作区，`Fixed point` 留空，或实施过程中顺手改脏 `Write set:` 之外文件，直到人工肉眼 `git diff` 才发现。

## 范围边界

- **纳入范围（单提案四件套）**：
  1. 票据状态机新增合法中间态 `pending-verify` 及 `frontier`/`status`/`proposal close`/`check` 配套语义；
  2. `flowforge check` 渐进式切票预算告警 `ticket-batch-sprawl` 及 `.flowforge/config.yaml` 配置项；
  3. `flowforge verify` 的 Git 真实状态记录（`HEAD`/脏树）与 `Write set:` 越界校验拦截；
  4. 受管 Skill/契约资产中按风险分级触发的前置真机探针、端到端真机验收门、渐进拆票规则、受限环境 `pending-verify` 流转规范及明确 commit 固定点约束。
- **明确排除（Out of Scope）**：
  - 跨多个独立 Proposal 的总验收里程碑门（涉及 `roadmap` 方向文件语法与多提案状态派生，留待下一步「Roadmap × Wayfinder 协同」统一处理）；
  - 多人团队权限审批流或外部 CI/CD 平台集成。

## 适用项目规范（Align 识别结果）

已核查本仓规范指南 [standards.md](../../../../agents/standards.md) 及仓库根 [AGENTS.md](../../../../../AGENTS.md)：
- CLI 变更不得破坏现有未配置仓库的零值默认行为、stdout/stderr 分离及 16KB Agent 输出预算；
- 涉及票据状态机扩展与 `verify` 退出码扩展已获用户显式确认；
- 受管资产 `assets/` 严禁写入本机主机名、内网 IP、本仓绝对路径或 Orca Repo ID；改动 `assets/` 必须同步 `internal/command/assets/` 并通过全量 `go test ./internal/...`。

---

<a id="pending-verify-and-batch-req"></a>
## 域 1：合法中间态、渐进切票预算与提交边界核验

### 可观测结果

1. **`pending-verify` 合法中间态**：
   - 票据支持 `**Status:** pending-verify`，语义为「代码实现与静态双轴审查已收敛，但受限环境暂未完成真机/端到端验证」。
   - **非可执行**：不进入 `frontier` 的 `READY` / `READY WITH WARNINGS` / `NEEDS REFINE` / `GAPS` / `BLOCKED`，也不会被 `frontier --quiet` 或 `--pi-workflow` 派发给编码 Agent；同时不触发 `execution-contract-incomplete`、`blocked-evidence-present` 或 `review-round-cap`。
   - **非终态**：依赖该票的下游硬依赖票保持 `BLOCKED`；`flowforge proposal close <slug>` 将其视为未终态票并拒绝归档（错误信息明确列出 `(pending-verify)`），直到补跑真机验收通过后转为 `closed`。
   - **独立可见**：`flowforge frontier`（文本视图新增独立分组，JSON 视图新增 `pending_verify` 字段，均支持 `--feature` 过滤）与 `flowforge status` 清晰展示 `pending-verify` 票；当提案仅剩 `pending-verify` 票时，`frontier` 不得误报“All tasks are resolved/closed.”。
2. **渐进式切票预算告警（`ticket-batch-sprawl`）**：
   - `.flowforge/config.yaml` 支持配置 `plan.max_active_tickets`（默认 `6`，零值或缺失回退 `6`，完整经 `Load`/`Save` 往返保留）。
   - `flowforge check` 扫描活跃提案（跳过 `closed/` 归档目录）内非终态票数（`!Status.IsTerminal()`），超过 `max_active_tickets` 时对该提案发出 `warning` 级别诊断 `ticket-batch-sprawl`，提示按波次渐进拆票；不阻断 `frontier` 派发，不误报已归档提案。
3. **`flowforge verify` 提交边界与 `Write set` 越界校验**：
   - 在 Git 仓库内执行 `flowforge verify` 时，自动采集当前 `HEAD` 短 SHA、工作区脏文件数，以及票面 `## Constraints` 声明的 `Write set:` 规则。
   - 自动豁免系统与提案自身文件（`.flowforge/`、本票自身路径及本票所属提案文档目录）；其余脏文件（含未跟踪文件）若超出 `Write set:` 范围，即判定为写集越界：
     - 即使验收命令退出码为 `0` 且传入 `--check`，**禁止将 Change 勾选为 `- [x]`**（保持或重置为 `- [ ]`）；
     - 在 stderr 与 `--json` 中清晰列出越界文件列表，并以独立非零退出码 `4` 结束（与 `1` 用法错误、`2` 命令失败、`3` 熔断器触发明确区分）；
     - 提供显式逃生参数 `--allow-outside-writeset` 供人工确认的特殊联调场景放行；
     - 票面未声明 `Write set:`（如纯文档票）或非 Git 目录时跳过越界拦截。
   - 验证日志头（`.flowforge/verify-logs/.../*.log`）、`--json` 输出与写入票面的四元组 `output:` 摘要均附带可追溯的 Git 短提交锚点（如 `head=<sha>`，非 Git 目录省略），防止验收证据脱离版本基线。

---

<a id="probes-and-e2e-assets-req"></a>
## 域 2：按风险分级的前置探针、真机验收门与固定点资产契约

### 可观测结果

1. **风险分级触发机制（避免小改动背流程税）**：
   - 方案设计（`flowforge-solution-design`）显式声明当前提案的运行面分类：
     - `external-runtime`：涉及外部依赖、数据库/真实接口、服务进程入口、真实运行环境、UI 渲染或跨模块主链路；
     - `internal-only`：纯内部逻辑重构、纯文档或规则调整，一句话说明豁免理由，不增加前置探针与真机 E2E 负担。
2. **`external-runtime` 双硬门**：
   - **开工前真实约束前置探针**：进入切票与编码前，必须对关键真实约束（真实 Schema/表结构、真实外部接口响应、服务入口真实启动或依赖运行时版本）执行至少一次真实命令探针并留下简短可复现事实记录，禁止用 mock 或纸面假设替代探针；面对高不确定大改动，明确触发 `flowforge-prototype` 先行验证。
   - **收口前真机/端到端验收门**：提案内至少有一张票的 `Done and verify` 包含真实环境或端到端集成验收命令，禁止仅凭 mock 单测宣告整提案交付；若受限环境暂不可达，只能合法停留在 `pending-verify`，不得关闭并归档提案。
3. **渐进拆票、受限环境中间态与明确 commit 固定点规范**：
   - `flowforge-plan` 明确大需求按波次切票（活跃未完成票数默认不超过 `6` 张，对齐 `ticket-batch-sprawl`）：先切第 1 波打通最小可用端到端骨架并真机验通，再切后续波次。
   - `ARTIFACT-CONTRACT.md`、`issue-tracker.md`、`flowforge-implement`、`flowforge-review` 同步定义：
     - `pending-verify` 的进入条件（静态双轴审查 0 阻塞缺陷 + 票面记录待验环境、待补跑精确命令与静态固定点 SHA）与转 `closed` 闭环条件；
     - 每张票送审前须落盘为明确 commit，`Review rounds` 的 `Fixed point:` 须为具体 commit SHA，禁止拿长期未提交脏工作区充当固定点；跨提案并行修改须在独立分支/worktree 进行；
     - `flowforge verify` 写集越界拦截（退出码 `4`）与 `head=<sha>` 证据基线说明。
4. **受管资产契约回归保护**：
   - 新增自动化契约测试锁定上述规则条款在 `assets/` 中持续存在，且所有 Skill 内部锚点可解析、无宿主私有信息泄露。
