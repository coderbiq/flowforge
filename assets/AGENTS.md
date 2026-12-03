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

Two language layers, one rule each:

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
