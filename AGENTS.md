# FlowForge Agent 配置

> 本文档约束 Agent 如何在 FlowForge 本地优先 Issue Tracker & DAG 引擎体系下协作。

## Commands

- Build (当前平台): `make dev` 或 `go build -trimpath -o bin/flowforge ./cmd/flowforge`
- Build (所有平台): `make build` 或 `./scripts/build.sh <version> all`
- Test: `GOPROXY=https://goproxy.cn,direct go test -v ./internal/...`（若 `assets/` 有改动，先执行 `rm -rf internal/command/assets && cp -R assets internal/command/assets` 或 `make sync-assets`）
- Lint: `golangci-lint run ./...`（NUC 已安装；MacBook 若未安装可在 NUC 验证）
- Multi-host Orca: `make sync-check`（跨机切换闸门体检）、`./scripts/orca-sync.sh handoff-nuc <slug> [--worktree main|new] [--dry-run]`（Full Handoff 交接 NUC）

## 核心设计原则

1. **文件负责内容（零摩擦）**：
   - 所有 Spec、Ticket、Map 均直接通过 Markdown 文件读写（`<docs_dir>/proposals/`）。
   - 严禁设计通过 CLI 传大文本长文本的 API。
2. **CLI 负责图计算（高确定性）**：
   - 使用 `flowforge frontier` 获取无阻塞就绪任务队列。
   - 使用 `flowforge check` 进行 DAG 依赖与循环死锁检查。
3. **方法论原装集成**：
   - 采用成熟的敏捷工程方法论体系（`flowforge-*` 命名空间）。

## boundaries

- ✅ **Always**: 直接使用文件工具操作 `<docs_dir>/proposals/` 下的 Markdown；使用 `flowforge frontier` 校验执行顺序；变更后运行 `go test ./internal/...`；**任何 code review / 实施审查工作必须加载 `flowforge-review` SKILL 执行，不得自由格式 review**
- ⚠️ **Ask first**: 修改 Issue Schema 头规范、变更 CLI 接口签名
- 🚫 **Never**: 引入通过 CLI 传长文本的接口；在 `assets/` 中放不部署的内容（双机主机拓扑/本机路径只写在本仓库 `AGENTS.md` 与 `ff-wiki/agents/`，绝不写入 `assets/AGENTS.md`）

## 双机协作与 Orca 工作台约定（MacBook ↔ NUC）

完整操作手册、命令模板与排障见 [ff-wiki/agents/orca-multi-host-workflow.md](ff-wiki/agents/orca-multi-host-workflow.md)。

### 1. 主机拓扑与职责分工

| 主机 | Orca Selector（对端称呼） | 仓库路径 | Repo ID | 可用 Agent CLI | 推荐分工 |
|---|---|---|---|---|---|
| **MacBook（本地）** | `MacBook` | `/Users/qiangbi/develop/projects/Syl/tangram/flowforge` | `410de0de-89a0-4e5b-8123-54e2f0c24eaa` | `pi`（默认）、`claude`、`codex`、`opencode`、`opencode2`、`antigravity` | 需求对齐（`flowforge-align`）、方案设计（`flowforge-solution-design`）、切票规划（`flowforge-plan`）、Roadmap 规划（`flowforge-roadmap`）、桌面 GUI / `ui/card-viewer` 验收、最终审查与发版决策 |
| **NUC（fnOS `10.11.12.20`）** | `NUC` | `/vol3/1000/develop/flowforge` | `362ff5b9-3acf-4b57-819d-a8a6492679cf` | `pi`（默认）、`claude`、`claude-agent-teams`、`codex`、`opencode`、`opencode2`（**无 `antigravity`**） | 长时间/无人值守批量执行（`flowforge-implement` / TDD / Review）、全量 Go 测试与 `golangci-lint run ./...`（NUC 已预装）、全平台交叉编译验证（`make build`） |

> **关键约束**：从本地往 NUC 派单或启动会话时，**必须显式指定 NUC 已安装的 `--agent`**（默认用 `pi`，按需用 `codex` / `claude`），严禁将本地 `antigravity` 透传给 NUC。

### 2. 分支与 Worktree 策略

- **本地默认**：未经用户特别说明，本地不私建分支和 worktree，直接在当前工作区工作。
- **单线接力（同一时间仅一台机器写代码）**：可复用两端 `main` 主工作区，但严格遵守「单一写主权」——交接给对端后，原端禁止继续往 `main` 提交，直到对端收口并 `git pull --ff-only` 同步回来。
- **NUC 隔离长跑 / 双机并行**：经用户明确指令将需求交给 NUC 后台执行、或本地与 NUC 需同时推进不同工作时，**授权在 NUC 创建独立分支与隔离 worktree**（如 `feat/<proposal-slug>`），禁止双机并发改写 `main`。新 worktree 通过仓库根 `orca.yaml` 自动执行 `scripts/orca-worktree-setup.sh` 初始化 FlowForge（复制 `.flowforge/config.yaml` 与 `model-set.active`、同步 `internal/command/assets/`、执行 `flowforge init && flowforge agents deploy` 并按需软链 `.env*`）。

### 3. 跨机切换闸门（Git Sync & Handoff 协议）

- **切出前（Hand-off Out）**：
  1. 确认目标需求/设计/票面（`ff-wiki/proposals/<slug>/`）与代码已全部 `commit + push` 到 `origin`（可运行 `make sync-check` 或 `./scripts/orca-sync.sh sync-check` 校验）；
  2. **跨机交接禁止写本机 OS `/tmp`**（覆盖 `flowforge-handoff` 默认路径：持久上下文增量写入 `ff-wiki/proposals/<slug>/journal.md` 随 Git 推送，临时任务单通过 `--prompt` / `--body-file` / `--spec-file` 传入）；
  3. 交接指令必须包含 5 要素：`branch + commit SHA`、`proposal slug + 目标范围（ticket/阶段）`、`指定 agent 与 model-set`、`Git 动作边界（是否允许自动 commit/push）`、`完成定义与落盘产物`。
- **切入后（Hand-off In）**：
  1. 检查 `git status` 工作区干净；
  2. 执行 `git pull --ff-only`（独立分支则 `git fetch && git checkout <branch>`）；
  3. 核对当前 `HEAD` 与交接 SHA 一致；
  4. 若 `assets/` 有更新或 `internal/command/assets/` 缺失，先执行 `make sync-assets`（同步 `//go:embed` 资产）；
  5. 执行 `flowforge frontier` 确认可执行队列后再开工。

### 4. Orca 跨机协作模式与操作约束

- **长耗时 / 过夜 / MacBook 可能休眠** → 使用 **Full Handoff**（`./scripts/orca-sync.sh handoff-nuc <slug>`，或 `orca agent launch --environment NUC --agent pi --worktree <selector> --prompt "<brief>"`、`orca worktree create --environment NUC --repo id:362ff5b9-3acf-4b57-819d-a8a6492679cf --name <name> --no-parent --setup run --agent pi --prompt "<brief>"`、`orca orchestration send --on NUC --to <handle> --type handoff --body-file <file>`）：控制权完全交给 NUC 侧主会话，由 NUC 自主编排本机子代理完成并 push，不依赖 MacBook 保持在线。
- **短中程实时协同（MacBook 在线监看/汇总）** → 使用 **Supervised Orchestration**（`orca orchestration worker-start --on NUC --repo id:362ff5b9-3acf-4b57-819d-a8a6492679cf --worktree new-child|new-top-level --agent <pi|codex|claude> --spec-file <file>`）。
- **四条操作铁律**：
  1. 跨机给运行中的 Agent 发消息必须使用 `orca orchestration send --on <NUC|MacBook>`，**禁止**用 `--environment` 发消息（收不到回信）或用 `orca terminal send` 往 Agent 终端灌入文本；
  2. 远程托管 worker 仅通过 `dispatch:<id>` 通信与查看，**禁止**用 `orca terminal close` 强杀远程 worker；
  3. 本地普通临时终端保持「平级开 tab、用完即关」（确认工作落盘后 `orca terminal close --terminal <handle> --tab`），不留悬挂 tab；
  4. 需要回溯另一台机器的会话细节时，使用 `orca search "<关键词>" --environment <NUC|MacBook> --json`。

<!-- FLOWFORGE:START -->
## Agent skills

When asked to work on a feature, bug, refactor, or complex task in FlowForge, invoke the appropriate skill:

| Phase / Intent | Skill | Role & Responsibility |
|:---|:---|:---|
| **Triage** | `/flowforge-triage` | Categorize incoming requests/bugs, check out-of-scope, create crisp brief |
| **External Material** | `/flowforge-import` | Classify local PRDs, old proposals, briefs, or notes before their facts enter requirement or design authority |
| **Align & Requirements** | `/flowforge-align` | When requirement outcomes, scope, scenarios, constraints, or terms are unsettled, persist accepted facts and hand design decisions to Solution Design |
| **Solution Design** | `/flowforge-solution-design` | Own module responsibilities, interfaces, seams, flows, migration, and verification strategy after requirements settle |
| **Spec Navigation** | `/flowforge-to-spec` | For multi-session/external review or multiple authorities needing one entry point, create optional non-authoritative navigation; skip compact work |
| **Plan & Slicing** | `/flowforge-plan` | Vertical tracer-bullet slicing with explicit DAG blocking edges (`issues/`) |
| **Implement & TDD** | `/flowforge-implement` | TDD delivery on pre-agreed seams; close out with dual-axis code review |
| **Wayfinding** | `/flowforge-wayfinder` | Fog-of-war decision mapping (`map.md`) for high-uncertainty efforts |
| **Roadmap** | `/flowforge-roadmap` | Intent-layer direction files with unlimited node hierarchy; hatch nodes into proposals; aggregate via status tree view |
| **Dual-Axis Review** | `/flowforge-review` | Dual-axis (Standards vs Spec) review of implementation completeness, correctness, and standards conformance |
| **Session Handoff** | `/flowforge-handoff` | Compact session memory into cross-agent handoff artifact |
| **Architecture Probe** | `/flowforge-codebase-design` | Deep module design scan and architectural surface analysis |
| **Bug Diagnosis** | `/flowforge-diagnose` | Structured hypothesis-driven bug investigation |
| **Deep Refactoring** | `/flowforge-improve-architecture` | Comprehensive codebase scan and progressive architecture refinement |

## Generic capability dispatch

Match work to a role by capability key first; when a flowforge workflow state
owns the next step, consult the process table below (`## Subagent delegation`).

| Capability key (the work at hand) | Role | Suggested tier |
|:---|:---|:---|
| Targeted probing of one bounded question (source structure, environment, existing behavior) to close a fact gap | `flowforge-investigator` | flash pinnable |
| Batch extract + compare + summarize, split in parallel by group | `flowforge-batch-analyst` | flash pinnable |
| Write or backfill a structured document from a given template | `flowforge-scribe` | flash pinnable |
| Mechanically execute a batch of existing commands or tools | `flowforge-executor` | tool-capable |
| Frontend/UI ticket delivery with screenshot self-review loop (needs vision-capable model) | `flowforge-frontend-implementer` | tool-capable + vision pin |
| Frontend Spec+visual axis review — screenshots vs ticket clauses, quantified-output cross-check (needs vision-capable model) | `flowforge-frontend-reviewer` | read-only + vision pin |
| Standards-axis findings (build/test/convention conformance, cited) | `flowforge-reviewer-lite` | flash pinnable |
| Decision-material brief (research output contract) | `flowforge-investigator` (brief form; contract in `flowforge-research`) | flash pinnable |

Task-chain protocol (distilled from GIIS): the orchestrating session plans the
task chain, dispatches each task with the structured template below,
batch-dispatches the parallelizable tasks in one wave, Review converges the
outputs, and the session plans the next batch.

```
你是<角色>。项目根：<绝对路径>。
【目标】<一句话可验收目标>
【输入】<精确文件/目录路径与参照物>
【输出】<输出文档路径；每条结论带引用（文件路径+行号或命令输出）>
```

Dispatch boundary: only mechanically completable work goes down to a flash
tier; task-chain planning, cross-group synthesis, decisions, and Review
convergence stay in the orchestrating session.

Host note (pi): dispatched subagents fork and inherit the orchestrating
session's context as read-only reference, so workers do not need to re-read
the background; batch tasks may be dispatched asynchronously in parallel and
collected on completion wake-up; model and thinking settings can be overridden
per name via user-level `agentOverrides`.

Research landing: discussion-stage outputs land in
`<docs_dir>/research/YYYY-MM-DD-<slug>.md` with citations; before creating a
proposal, check `<docs_dir>/research/` for unconsumed notes and route them
through `/flowforge-import`.

## Subagent delegation

### Proactive split duty (persistent authorization)

This section is a standing authorization: delegation does NOT need the user to
re-authorize it in each request. When you receive a substantive task (new
feature, bug fix, refactor, batch analysis, review, bulk document generation),
make a split decision BEFORE starting work:

1. If delegation tools are not yet active in this host, activate them first.
   On pi call `subagents_enable`, then `subagent({action:"list",capabilities:true})`
   to see available roles. Claude Code (Agent tool / `@mention`), OpenCode (Task
   tool / `@mention`), and Codex (sub-session) have them by default.
2. Map delegable units with the capability table under
   `## Generic capability dispatch` above; keep decisions, requirement
   alignment, cross-group synthesis, and user dialogue in the leading session.
3. Dispatch parallelizable independent units in one wave — do not serialize.
4. Do NOT delegate when the task is compact: single-threaded, well under ~10
   tool calls, no parallel units, direct Q&A. Delegation has overhead; the split
criteria are independently verifiable + parallelizable + or needs fresh context.

The leading session must not work a large delegable task end-to-end inline
just because it can — that path is a policy violation, not efficiency.

### Workflow-state delegation

When the current session can delegate (Claude Code Agent tool / `@mention`,
OpenCode Task tool / `@mention`, Codex sub-session), prefer delegating the next
unresolved-owner step to the matching subagent instead of doing the work inline.
Consult `flowforge frontier` before choosing. Subagents do not call each other;
return to this session and re-delegate based on each subagent's `Next Action`.

| Next unresolved owner | Subagent | Bound Skill |
|:---|:---|:---|
| Requirement outcome, scope, scenario, constraint, or term unsettled | `flowforge-analyst` | `flowforge-align` |
| Requirement settled; responsibility, interface, seam, or verification strategy unsettled | `flowforge-architect` | `flowforge-solution-design` |
| Requirement and design settled; needs ticket slicing with DAG edges | `flowforge-planner` | `flowforge-plan` |
| An executable frontier ticket exists | `flowforge-implementer` | `flowforge-implement` |
| An executable frontend/UI ticket exists (JSX, styles, layout, component layer) | `flowforge-frontend-implementer` | `flowforge-frontend-implement` |
| A frontend ticket needs the visual review axis (screenshot evidence exists) | `flowforge-frontend-reviewer` | `flowforge-review` |
| Any code review, implementation audit, or completed-work review | `flowforge-reviewer` | `flowforge-review` |
| A bounded research/diagnosis question blocks a decision | `flowforge-investigator` | `flowforge-diagnose` / `flowforge-research` |

A `flowforge frontier` run also reports a separate `NEEDS REFINE` queue
(`"needs_refine"` in `--json`): tickets whose only unwaived gap is
`execution-contract-incomplete`. It is not implementation work — dispatch
`flowforge-refine-ticket` for it so the missing Execution detail (verified
contracts, execution scenarios, expected tests, generated artifacts,
conventions) is filled from repository evidence before any implementer is
launched; sending an implementer there only hits its execution-contract
preflight. A ticket that also carries another unwaived gap
(`verification-unselected`, `design-decision-missing`) stays in `GAPS` and
returns to the design or planning owner instead.

The main session is the workflow owner: it selects and dispatches these roles,
aggregates their findings, adjudicates, and writes the resulting ticket
artifacts back. A dispatched read-only role — Round 0 audit, Standards axis,
Spec axis — returns cited findings only: it does not spawn another role, write
files, or close a ticket. Short mechanical records — a Review round line, a
journal event, a disposition — are written back directly by the main session,
not delegated for the backfill.

## Execution unit policy

**One ticket, one fresh execution context.** When executing frontier tickets in
batches, dispatch each ticket to a fresh subagent or a new session — never
continue a whole proposal inside one long-lived session. Within one batch keep
the same model and tool set for all tickets (cache-friendly). Cross-ticket
state travels via artifacts, not conversation history: the ticket file, the
`STATUS:` result contract, and `flowforge frontier` — a new execution context
loses nothing it needs.

**Entry reading list.** A fresh execution context starts from artifacts, not
free exploration: this AGENTS.md, the ticket, its linked requirement/design
authorities, and the evidence left by prior tickets in the same proposal.

**Test separation.** Acceptance tests are preset by Plan/refine-ticket
(`Expected tests`); a lightweight executor must not modify preset test files
unless a Change explicitly targets them. Host-level enforcement examples:

- opencode agent definition (`.opencode/agent/*.md`):
  `permission: {edit: {"**/*_test.go": "deny", "**/src/test/**": "deny"}}`
- Claude Code: `disallowedTools` restrictions or a PostToolUse/Stop hook that
  runs the preset tests.

**Verification timing.** A new ticket normally publishes one continuous group in
its `Verification schedule`: its related Changes are implemented first and
checked once at the group's end, so an intermediate Change is not an acceptance
event. A ticket without a schedule keeps the per-Change build and full verify
rules — old tickets are never migrated by inference.

## Human-facing communication

Two language layers, three rules:

- **Artifacts and CLI stay exact.** Proposal Markdown, YAML metadata, CLI flags, and subagent instructions keep the precise FlowForge terms; deterministic parsing depends on them.
- **User-facing prose turns plain.** Progress reports, blocker explanations, option comparisons, and acceptance summaries say what visibly changed, what is actually blocked, and what each option costs, in business and engineering language.
- Never hand the user an unexplained internal term: translate it, or define it in one short clause the first time it appears.

Delegated roles inherit this rule: a subagent's result prose is relayed to the user by the main session.

## Per-machine deploy artifacts

Deploy artifacts (`.claude/agents/`, `.opencode/agent/`, `.codex/agents/`, `.pi/agents/`, `.pi/extensions/`, `.agents/`) and `.flowforge/config.yaml` are per-machine files: `flowforge init` records them in `.gitignore` automatically; user-authored agents meant for the repository opt in with `git add -f`.

Configure per-machine models in `.flowforge/config.yaml`: `agents.models` (profile), `models_by_name` (role), and sparse `models_by_host` overrides. Values accept a model string or `{model: ..., reasoning_effort: ...}`; each field resolves independently in host-name > host-profile > name > profile > local deployed field > host-default order. Declare only `models_by_host.codex` when other hosts should share the unified configuration. Named `model_sets` merge only declared fields. `reasoning_effort: inherit` omits the native effort field and prevents lower-layer/local fallback. Native effort keys: Codex `model_reasoning_effort`, Claude `effort`, OpenCode `reasoningEffort`, PI `thinking`. `model-set show` reports independent configuration sources; deploy/status share active-set resolution and local YAML/TOML preservation. A failed switch restores its active pointer; an I/O failure during artifact writes can leave partial updates.

```yaml
agents:
  models_by_name:
    flowforge-investigator: {model: cpa/deepseek-v4.1-flash, reasoning_effort: high}
  models_by_host:
    codex:
      flowforge-investigator: gpt-6-luna
```

Here Codex uses its model override and inherits the unified effort; PI/OpenCode use the unified model and effort. Uncovered roles continue to inherit the unified configuration.
<!-- FLOWFORGE:END -->
