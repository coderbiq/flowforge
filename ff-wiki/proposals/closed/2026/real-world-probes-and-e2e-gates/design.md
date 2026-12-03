---
flowforge:
  schema: 1
  role: design
  id: real-world-probes-and-e2e-gates-design
  revision: 3
  consumes:
    requirement:
      pending-verify-and-batch-req: 1
      probes-and-e2e-assets-req: 1
  areas:
    pending-verify-and-batch-design: {revision: 1, anchor: pending-verify-and-batch-design}
    verify-writeset-guard-design: {revision: 3, anchor: verify-writeset-guard-design}
    probes-and-e2e-assets-design: {revision: 1, anchor: probes-and-e2e-assets-design}
---

# 方案设计：真实约束前置探针与端到端可用性验收

**Runtime boundary:** `external-runtime` — 本提案改造 `flowforge verify` 的真实 `git` 子进程探测与 `flowforge frontier`/`status`/`proposal close` CLI 入口，开工前已实测仓库内既有 `git` 辅助路径（`internal/verify/breaker.go`）与真实 `Write set:` 写法变体（逗号/顿号/分号/花括号/尾部中文注释），收口验收将在真实临时 Git 仓库与真实 CLI 二进制上跑通端到端验证。

## Standards clauses

- `[Constraints]` must 保持未配置 `.flowforge/config.yaml` 的零值默认行为（`max_active_tickets` 默认 `6`），不得破坏已有配置字段的 `Load`/`Save` 往返 — [AGENTS.md](../../../../../AGENTS.md)
- `[Constraints]` must 将 Git 工作区探测失败作为验收错误传播；`--allow-outside-writeset` 只放行已确认的越界路径，不能放行探测失败；文本越界详情只进 stderr，JSON 路径数组只进结构化 stdout — [AGENTS.md](../../../../../AGENTS.md#boundaries)
- `[Constraints]` must not 在 `assets/` 中写入本机路径、主机名、内网 IP 或 Orca Repo ID；改动 `assets/` 后必须同步 `internal/command/assets/` 并通过 `go test ./internal/...` — [AGENTS.md](../../../../../AGENTS.md#boundaries)
- `[Conventions]` must 复用 `internal/tracker`、`internal/verify`、`internal/command` 现有接缝（`discoverProposalCatalog`、`isGitWorkTree`/`gitOutput`、`ExitError`、`TestConvergenceAndPlainCommsContracts` 同构断言模式），不引入多余新子命令 — [standards.md](../../../../agents/standards.md)

---

<a id="pending-verify-and-batch-design"></a>
## 域 1：合法中间态与渐进切票预算

消费需求域：[合法中间态、渐进切票预算与提交边界核验](requirements.md#pending-verify-and-batch-req)。

### 1.1 `pending-verify` 状态机与视图接缝

- **数据模型（`internal/tracker/model.go`）**：
  - 新增常量 `StatusPendingVerify Status = "pending-verify"`。
  - 保持 `IsTerminal()` 仅包含 `resolved`/`closed`/`wontfix`（`pending-verify` 为非终态）；保持 `IsExecutable()` 仅包含 `open`/`ready-for-agent`（`pending-verify` 为非可执行）。
  - `FrontierResult` 新增字段 `PendingVerify []*Issue`（JSON tag `"pending_verify"`）。
- **DAG 路由（`internal/tracker/dag.go`）**：
  - `ComputeFrontier()` 中在 `StatusClaimed` 同级位置捕获 `issue.Status == StatusPendingVerify`，写入 `res.PendingVerify` 并跳过可执行队列计算；对 `res.PendingVerify` 按 `(Feature, ID)` 稳定排序。
  - 因 `StatusPendingVerify.IsTerminal() == false`，任何 `Blocked by:` 指向该票的下游票自动留在 `res.Blocked`。
- **收敛诊断豁免（`internal/tracker/catalog_convergence.go`、`internal/tracker/catalog.go`）**：
  - `discoverConvergenceDiagnostics` 接收 `status Status`（替代原 `bool terminal`），当 `status.IsTerminal() || status == StatusPendingVerify` 时返回 `nil`，避免静态审查已收敛的 `pending-verify` 票继续触发 `review-round-cap` 或 `fix-change-sprawl`。
  - `catalog.go` 中 `execution-contract-incomplete` 与 `blocked-evidence-present` 已以 `issue.Status.IsExecutable()` 守卫，天然跳过 `pending-verify`。
- **CLI 展示与归档阻断（`internal/command/frontier.go`、`status.go`、`proposal.go`）**：
  - `frontier.go`：
    - `--feature` 投影同步过滤 `frontier.PendingVerify`；
    - `--json` 紧凑与 `--full` 模式均输出 `"pending_verify"` 字段（紧凑模式用 `ticketRefs(frontier.PendingVerify)`）；
    - 空队列提示条件新增 `&& len(frontier.PendingVerify) == 0`，杜绝存在 `pending-verify` 票时误报“All tasks are resolved/closed.”；
    - 文本模式新增 `=== PENDING VERIFY (Static-Reviewed, Awaiting Real-Env Check) ===` 分组，行格式 `⏸ %s#%s %s (%s)\n`。
  - `status.go`：
    - 当 `len(frontier.PendingVerify) > 0` 时在顶部摘要行展示 `Pending Verify: %d`（为 0 时保持原格式不变，零回归风险）；
    - 单票图标对 `StatusPendingVerify` 使用 `⏸`。
  - `proposal.go`：
    - `requireAllTicketsTerminal` 已通过 `!issue.Status.IsTerminal()` 拒绝归档并输出 `<rel> (pending-verify)`，通过单元测试锁定该契约。

### 1.2 渐进式切票预算告警（`ticket-batch-sprawl`）

- **配置模型（`internal/config/config.go`、`internal/command/catalog_discovery.go`）**：
  - 新增 `PlanConfig{ MaxActiveTickets int `yaml:"max_active_tickets,omitempty" mapstructure:"max_active_tickets"` }` 并挂入 `Config.Plan` 与 `Config.Save()` 的 `fileConfig`。
  - `tracker.Options`（`internal/tracker/catalog_evidence.go`）新增 `MaxActiveTickets int`，由 `discoverProposalCatalog` 透传 `cfg.Plan.MaxActiveTickets`。
- **目录级诊断（`internal/tracker/catalog.go`、`catalog_convergence.go`）**：
  - 新增诊断码 `DiagnosticTicketBatchSprawl DiagnosticCode = "ticket-batch-sprawl"` 及默认值 `DefaultMaxActiveTickets = 6`。
  - 新增 `discoverBatchSprawlDiagnostics(root string, catalog *Catalog, opts Options) []Diagnostic`，由 `DiscoverArtifactsWithConfig` 在发现全部工件后调用：
    - 若 `root` 自身位于 `closed/` 路径内直接返回 `nil`；
    - 统计每个活跃提案目录（排除路径含 `closed` 段者）中 `artifact.Executable && artifact.Ticket != nil && !artifact.Ticket.Status.IsTerminal()` 的票数；
    - 超过 `maxActiveTickets` 时，按提案目录排序发出 `SeverityWarning` 诊断 `ticket-batch-sprawl`（`Artifact` 为提案目录路径），仅提示分波渐进拆票，不阻断 `frontier`。

<a id="verify-writeset-guard-design"></a>
### 1.3 `flowforge verify` 提交边界与 `Write set` 越界校验

- **核心探测模块（新建 `internal/verify/git_guard.go`）**：
  - `WorkspaceStatus` 结构体：`InGitRepo bool`、`HeadSHA string`、`DirtyFiles []string`、`WriteSet []string`、`OutOfWriteSet []string`。
  - `ParseWriteSet(ticketContent string) []string`：
    - 在 `## Constraints` 段落内匹配 `(?mi)^\s*-\s*Write\s+set\s*:\s*(.+)$`；
    - 仅在反引号外部截断尾部 `。`、`（`、`(` 注释；提取反引号内路径，无反引号时按 `,`、`、`、`;`、`；` 切分；
    - 展开简单花括号表达式 `dir/{a.go,b.go}`，规范化为 `/` 分隔并去除前导 `./`。
  - `InspectWorkspace(projectRoot, ticketPath string) (WorkspaceStatus, error)`：`internal/verify` 独占 Git 探测、原始路径解析、票面读取和写集判定；`internal/command` 只消费完整快照或带阶段上下文的错误，不以空 `DirtyFiles`/`OutOfWriteSet` 表示失败。不改变公开 CLI 参数或签名。
    - 明确非 Git 工作区才返回 `InGitRepo: false, nil`；已识别 Git 工作区后 `git status --porcelain -z -uall` 非零、票面读取失败、HEAD 采集失败（经确认的无提交仓库保留 `HeadSHA == ""`）均返回 error。必要时区分“非 Git”与 Git 探测本身异常，不能让 `isGitWorkTree` 的 bool 失败分支吞掉异常。失败时部分快照不得用于验收或 JSON 成功报告。
    - 保留两次探测：前置完整快照成功后才能运行命令并给日志固定 HEAD；后置完整快照成功后才能计算越界和勾选。前置失败停止执行、不写本次验收证据，stderr 说明探测阶段与原因，退出既有用法/IO 错误码 `1`；后置失败保留真实命令日志，所选 Change 用 `Check: false` 重置/保持 `- [ ]` 并记录“工作区无法核验”的本次证据，stderr 说明探测阶段与原因，退出 `1`，不输出误导性成功 JSON。若写证据本身失败，也返回既有 IO 错误码 `1`。这类错误与已成功采集后算出的“确有越界”退出 `4` 不同；即使命令退出非零或带 `--allow-outside-writeset`，探测失败仍返回 `1`，命令失败及熔断统计保留自身真实结果。
    - `git status -z` 给出未经 Git 引号转义的仓库相对路径：Unix 中原始 `\\` 是文件名字符，`internal\\foo.go` 不等于 `internal/foo.go`；匹配和豁免均不得把原始反斜杠改为 `/`。仅对声明的写集路径按宿主平台规则规范化目录分隔符（Windows 声明的 `\\` 可转 `/`，Unix 声明中的 `\\` 保留字面值），用 Git 的 `/` 分隔路径语义完成精确、目录与 glob 匹配；Windows Git 报出的 `/` 仍是目录分隔符。
- **日志、摘要与退出码接缝（`internal/verify/runner.go`、`internal/command/exit_error.go`、`internal/command/verify.go`）**：
  - `exit_error.go` 新增 `exitCodeWriteSetViolation = 4`。
  - `verify.Options` 新增可选 `GitHead string`，`writeLog` 在日志头记录 `git_head: <sha>`（非空时）；新增 `FormatSummaryWithHead(raw, logRelPath, headSHA string, maxLen int) string`（保留原 `FormatSummary` 签名向后兼容），在有 `headSHA` 时输出 `<line> [head=<sha>] (log: <path>)`。
  - `verify.go`：
    - 新增布尔参数 `--allow-outside-writeset`（默认 `false`）；
    - `verifyOutput` 新增 `git_head`、`git_dirty`、`out_of_write_set` JSON 字段；
    - 执行前采集 `preWS.HeadSHA` 供日志头使用；命令执行后再次调用 `InspectWorkspace`（连同命令运行产生的越界副产物一并捕获）；
    - 当完整探测成功且 `len(ws.OutOfWriteSet) > 0 && !opts.AllowOutsideWriteSet` 时：强制 `effectiveCheck = false` 传给 `verify.WriteEvidence`（绝不勾选 `- [x]`），向 stderr 输出完整越界文件列表与 `--allow-outside-writeset` 说明；`--allow-outside-writeset` 仅对已确认的越界路径生效，对探测错误不起作用；
    - 普通文本 `emitVerifyOutput` 仅给出越界数量等摘要，不重复具体路径；路径清单及逃生提示只由 stderr 的 `reportWriteSetViolation` 输出。`--json` 的 `out_of_write_set` 保持数组并只在 stdout 的结构化报告中呈现，stderr 仍可报告人类可读的越界原因；
    - 完整探测成功后的退出码优先级：熔断触发 `3` > 命令失败 `2` > 写集越界 `4` > 成功 `0`；探测/IO 失败独立返回 `1`，不进入这条成功探测的优先级链。

### 备选方案权衡

- **为何把探测错误放在 `InspectWorkspace` 的 error 返回值，并复用退出码 `1`？** 调用方只需知道快照是否可信，Git 子进程和票面 IO 的复杂度留在探测模块；命令 `2`/熔断 `3`/已确认越界 `4` 各有既定含义。备选的 `WorkspaceStatus` 内增设 `Failed`/`Reason` 并复用 `4` 会让调用方猜测半成品字段且混淆“未知”与“已越界”；仅在 CLI 增加 `git status` 探测则重复解析和职责。错误 `1` 复用现有 IO 故障语义，不扩展公开 CLI。
- **为何在 `Write set` 校验中自动豁免本票所属提案目录而非只豁免本票文件？**
  - 实施与验收过程中经常同步更新同提案下的 `journal.md` 或关联票面记录，自动豁免 `<proposal>/` 与 `.flowforge/` 既能精准拦住跨模块代码越界和跨提案脏树，又不制造误报摩擦。

---

<a id="probes-and-e2e-assets-design"></a>
## 域 2：按风险分级的前置探针、真机验收门与固定点资产契约

消费需求域：[按风险分级的前置探针、真机验收门与固定点资产契约](requirements.md#probes-and-e2e-assets-req)。

### 2.1 受管 Skill 与契约文档改造清单（`assets/`）

1. **`assets/skills/flowforge-solution-design/SKILL.md`**：
   - 在 Process / Verification strategy 中新增 **Runtime boundary** 声明（`external-runtime` vs `internal-only`）与双硬门要求：
     - `external-runtime` 必须在进入 Plan 前运行至少一次真实命令约束探针（真实 Schema/外部依赖/服务入口/运行时版本）并留存简短可复现事实记录，禁止拿 mock 替代探针，高不确定架构改动显式触发 `flowforge-prototype`；
     - 验证策略必须指明承担真实环境/端到端集成验收的票，禁止纯 mock 收口；
     - `internal-only` 一句话声明豁免理由，零额外流程税。
2. **`assets/skills/flowforge-plan/SKILL.md`**：
   - 在 Draft tracer increments 新增 **渐进式拆票（Progressive waves）** 规则：大需求先切第 1 波（活跃未完成票数默认 `≤ 6`，对齐 `ticket-batch-sprawl` 告警）打通最小可用端到端骨架并真机验通，再切后续波次；
   - 对 `external-runtime` 提案，要求至少有一张票的 `Done and verify` 携带真实环境/端到端集成验收命令。
3. **`assets/skills/_shared/ARTIFACT-CONTRACT.md` & `assets/agents/issue-tracker.md`**：
   - 完整定义 `pending-verify` 合法中间态语义、进入/退出条件、与 `frontier`/`proposal close` 交互；
   - 记录 `ticket-batch-sprawl`（默认 `6`）诊断与 `flowforge verify` 写集越界拦截（退出码 `4`、`--allow-outside-writeset`、`[head=<sha>]`）；
   - 固化提交边界规则：送审前必须落盘明确 commit，`Fixed point` 须为真实 commit SHA，禁止跨提案长期脏工作区。
4. **`assets/skills/flowforge-implement/SKILL.md` & `assets/skills/flowforge-review/SKILL.md`**：
   - `flowforge-implement`：补充 `flowforge verify` 退出码 `4` 写集越界拦截说明及送审前落盘独立 commit 要求；
   - `flowforge-review`：明确 `Fixed point:` 须填写具体 commit SHA；补充受限环境静态双轴审查零阻塞缺陷但动态真机 `NOT_RUN` 时置 `**Status:** pending-verify`（附待验环境、待补跑精确命令与静态固定点 SHA）并保留待真机补验闭环的合法路径。

### 2.2 资产同步与契约回归测试

- 在 `internal/command/assets_deploy_test.go` 新增 `TestRealWorldProbesAndE2EGatesContracts`，按条款短语锁定上述 6 份资产文件中的核心契约（`external-runtime` / `internal-only`、真实约束前置探针、`ticket-batch-sprawl`、`pending-verify`、退出码 `4`、`Fixed point` commit SHA）。
- 同步 `make sync-assets` 保证 `internal/command/assets/` 与 `assets/` 完全一致，并执行宿主私有信息零泄露检查。

---

## 验证策略

| 风险 / 行为 | 本地单测（`go test`） | 真实环境 / 端到端验收（`external-runtime`） | 负责票 |
|---|---|---|---|
| `pending-verify` 路由、`proposal close` 阻断、`status`/`frontier` 展示 | `internal/tracker` + `internal/command` 表格单测 | 编译真实 `flowforge` 二进制在临时提案库实跑 `frontier --json`、`status`、`proposal close` 验证 | Ticket 01 |
| `plan.max_active_tickets` 往返 + `ticket-batch-sprawl` 跳过 `closed/` | `internal/config` + `internal/tracker` + `internal/command` 单测 | 真实 CLI 扫描全仓 `ff-wiki/proposals --full` 确认零误报 | Ticket 01 |
| `flowforge verify` 写集解析（逗号/顿号/花括号/注释）、脏树拦截（exit 4）、`--allow-outside-writeset`、`[head=<sha>]` | `internal/verify` + `internal/command` 在 `t.TempDir()` 真实 `git init` 仓库端到端单测 | 真实 `git` 仓库中验证未跟踪越界文件阻断勾选、合集改动放行勾选与 JSON/日志头输出 | Ticket 02；修复接缝 Ticket 04 |
| Git 状态采集失败与 Unix 字面反斜杠、文本/JSON 输出隔离 | `internal/verify` 在真实临时 Git 仓库分别证明 Git 身份探测成功而损坏索引致 `git status --porcelain -z -uall` exit 128、原始 `internal\\foo.go` 不匹配 `internal/foo.go`；`internal/command` 通过前后两次探测失败、已勾选重置、override 不绕过、文本/JSON 双通道测试 | Ticket 04 用真实 CLI 二进制在临时 Git 仓库复现索引损坏 exit 1 且不执行命令/不勾选；仅在该临时仓库删除损坏的 `.git/index` 后 `git reset --mixed HEAD` 重建索引，并以 `git status --porcelain -z -uall` exit 0 确认恢复，再验证文本 exit 4 的越界路径只在 stderr、JSON stdout 数组完整；命令或测试改动、Git/平台行为差异使证明失效须复跑 | Ticket 04（本地与阶段实测均归其负责；复用票 02 的干净、越界与命令失败验证） |

**验证方法勘误（verify-writeset-guard-design revision 3）：** 在独立临时 Git 仓库中提交夹具文件后将 `.git/index` 写为 `broken-index`，实测 `git status --porcelain -z -uall` exit 128，直接 `git reset --mixed HEAD` 也 exit 128；因此先前票 04 脚本的直接 reset 会使 `bash -eu` 提前终止，无法验收后续文本/JSON 通道。只在该临时仓库内删除损坏的 `.git/index`，随后 `git reset --mixed HEAD` exit 0、`git status --porcelain -z -uall` exit 0 且索引已重建。票 04 的真实 CLI 验收采用此恢复顺序；完整验收仍由票 04 实施时执行，错误语义、退出码和各验收项不变。
| 6 份 Skill/契约资产条款完整、锚点有效、无宿主泄露、嵌入式同步 | `TestRealWorldProbesAndE2EGatesContracts` + `TestPackagedSkillPointersResolve` | `make sync-assets && diff -rq assets internal/command/assets` + 全仓 `go test -count=1 ./internal/...` | Ticket 03 |
