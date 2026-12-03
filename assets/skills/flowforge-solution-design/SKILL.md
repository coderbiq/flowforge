---
name: flowforge-solution-design
description: Design how approved requirements will be realized when work changes module responsibility, an interface or seam, cross-module information flow or ordering, migration compatibility, or has multiple credible solutions. NOT for review-fix design — flowforge-review owns fix planning; come here only when a finding requires responsibility/interface/seam/migration changes. Route a local change that clearly reuses an existing seam directly to flowforge-plan.
---

# Solution design

Turn approved requirement authority into the implementation decisions Plan needs, without choosing ticket slices or changing production code.

Use the shared contract's [authority roles](../_shared/ARTIFACT-CONTRACT.md#roles-and-authority), [source intake and semantic rewrite](../_shared/ARTIFACT-CONTRACT.md#source-intake-and-semantic-rewrite), [packaging rules](../_shared/ARTIFACT-CONTRACT.md#packaging), [hand-offs](../_shared/ARTIFACT-CONTRACT.md#hand-offs), [diagnostics](../_shared/ARTIFACT-CONTRACT.md#diagnostics), and [information-value test](../_shared/ARTIFACT-CONTRACT.md#information-value).

## Inputs

Resolve the requirement authority and revision, applicable project context and ADRs, current repository responsibilities and seams, and the design area the caller needs advanced. If only a conversation request exists, label the output provisional and return creation or approval of requirement authority to `flowforge-align`; do not invent an ID or revision and do not prevent reversible fact discovery.

Return a question to Align only when different answers change the externally observable outcome, scope, scenario, constraint, or meaning. Choosing a module owner, interface shape, seam, internal flow, migration order, or verification seam remains solution design work.

The entry reading list may and is encouraged to include one **design fact brief** (设计事实简报) — the `flowforge-research` output that gathers pre-ruling facts. Rule on the brief plus targeted spot-checks of its cited sources instead of reading the codebase end to end; the brief's open items are exactly the ruling checklist for this run. The brief gathers facts only — decisions and design rulings stay here.

## Process

### 1. Establish the decision frontier

Identify which responsibility, interface, seam, flow, ordering, migration, or verification facts are unsettled. Do not inventory the whole codebase. A local change at an already approved seam returns directly to Plan with the reason this Skill adds no value.

Receive the standards identification list from Align (the applicable project standards Align identified for this requirement's scope). These standards constrain the design space—evaluate every design decision against them.

### 2. Resolve facts before choices

Inspect code and project authority for the current model. Invoke `flowforge-research` only for a named unavailable primary-source fact. Invoke `flowforge-prototype` only for one behavior hard to judge on paper. Resume the same decision after the verdict and retain only evidence that changed it.

Use `flowforge-domain-modeling` only for durable vocabulary or an ADR. Invoke `flowforge-codebase-design` whenever this work selects or moves a module responsibility, interface, or seam; it advises and does not own the artifact. Proposal fixtures are examples, never requirement or design authority for the current feature.

### 3. Compare credible designs

For consequential seams, sketch at least two materially different responsibility boundaries. Compare caller knowledge, hidden complexity, failure handling, compatibility order, test seam, change locality, and **standards compliance**—a design alternative that violates an applicable project standard is rejected unless the standard owner grants an explicit waiver. Select one and retain the decision-rich reason alternatives lost.

When repository facts are settled but a real product or engineering trade-off leaves a branching decision frontier, invoke `flowforge-grilling` with the alternatives, consequences, and decision owner. Resume after the choice and write it to design authority; do not use grilling to compensate for missing facts or requirement ambiguity.

### 4. Maintain authority incrementally

After each settled decision, update design authority. Treat current/target responsibilities, interfaces, information flow, migration, scoped constraints, verification, and decision-rich alternatives as a completeness checklist—not mandatory headings. Omit any section with no independent information.

**Runtime boundary.** Classify the proposal once, early, and keep the classification in authority:

- `external-runtime` — external dependencies, a database or real interface, a service process entry, a real runtime environment, rendered UI, or a cross-module main path.
- `internal-only` — internal logic, documentation, or rule change with no external surface: state the exemption reason in one sentence and carry no probe or real-environment gate.

`external-runtime` carries two hard gates. Run at least one real command probe against each decisive real constraint before Plan — real schema, real dependency response, a service entry that actually starts, the runtime version in use — and keep a short reproducible fact record; a mock or a paper assumption never stands in for that probe. When the probe leaves a behavior under high uncertainty, invoke `flowforge-prototype` before planning rather than guessing an interface. The verification strategy then names the ticket that proves the real end-to-end path, and a mock-only closeout never establishes delivery. Reclassifying to `internal-only` to avoid the gates is not a design option.

**Verification strategy check.** When a decision settles how this work is verified, carry: behavior or key risk → local proof → stage proof and its trigger, the owner of each stage proof, and what invalidates it. A local promise observed through a real environment keeps that environment; it is not deferred to a later stage. A heavy check states why it must exist here, whether it shares a stage run, and an unmeasured cost as unknown. Name existing seams. Settle verification necessity, not grouping: which behavior needs proof, and where an early gate protects an unverified assumption, an irreversible use step, or rework its failure would force, are your call and become the reason Plan carries into the ticket; how many Changes form one group is Plan's. Shared meaning: [verification ownership and reuse](../_shared/ARTIFACT-CONTRACT.md#verification-ownership-and-reuse).

Convert the standards received from Align into `must`/`must not` clauses and write them into the design authority as a `## Standards clauses` section. Each clause carries a semantic link to its source document and a tier tag: `[Constraints]` for hard invariants (violation means failure, affects completion) or `[Conventions]` for conventions (the implementer must follow but softer, not a direct completion gate). The design authority is the single authoritative source for these clauses; Plan transcribes them mechanically. Do not copy whole sections from the standard document—restate only the locally needed meaning and link.

**Frontend clause transcription:** when the requirement carries a `frontend scope:` manifest reference, transcribe the applicable frontend clauses (component-entry restrictions, token/color rules, layout-shell rules, relevant counter-example classes) from the manifest's slot slices into the same `## Standards clauses` section, citing each slot file and clause number as the semantic link. Additionally, when any change alters rendered UI, the design's verification strategy must declare the project's `verification-entry` command (the repeatable visual verification with grep-able PASS/FAIL output) as one of the verify methods.

Use a stable semantic area and increment only its semantic revision. Formatting or link repair does not increment it. Read [schema v1](../_shared/SCHEMA-V1.md) when writing machine metadata. Read [adaptive design packaging](DESIGN-PACKAGING.md) only when deciding whether the design should remain compact or split.

After creating or revising schema design authority, run `flowforge check --dir <feature-dir> --strict`; repair diagnostics caused by the edit before reporting it published. The command validates present document facts and does not create a state gate.

### 5. Record scoped unresolved facts

An unresolved required fact uses the [schema v1 open-item shape](../_shared/SCHEMA-V1.md) with a semantic ID, diagnostic code, `gap` or `blocker`, explanation anchor, and exact affected authority areas; add ticket targets later when Plan creates consumers. Split areas narrowly enough that an unresolved branch does not contaminate settled work. One incomplete area never becomes a global not-ready state. A missing exact command is a warning when the observable seam is settled; it is a gap when no feasible observation method has been selected.

### 6. Derive planning coverage

For every affected area, report only status, authority link/revision, and any diagnostic: resolved, warning, gap, or blocker. The design authority—not the coverage report—owns the decision details. Planning proceeds for resolved areas. Override keeps the fact visible and does not resolve it.

### 7. Compress

Delete synonymous headings, implementation commonplaces, exploration that changed no choice, copied project constraints, and repeated requirement prose. Every retained paragraph carries a design fact, decision, constraint, alternative, verification method, or named unknown.

### 8. Classify implementation returns

- Apply a factual correction to design authority, record its source, and revise semantics only when meaning changed.
- Let a ticket refine a local detail only when it preserves approved responsibility, interfaces, seams, DAG order, constraints, and acceptance behavior.
- Resume solution design when the discovery changes any of those approved facts; update affected authority and coverage before planning or implementation continues.

### 9. Record the journal event

After the settled design decisions are written to authority, append this run's event to the proposal journal `<docs_dir>/proposals/<feature>/journal.md` with `flowforge journal record` instead of hand-editing YAML:

```bash
flowforge journal record --proposal <feature> --stage design --action done --by flowforge-solution-design
```

The command validates the stage/action/source/reason combination against the same whitelist `flowforge check` uses, appends the event at the end of the `events` list, never rewrites or deletes a historical line, creates a missing `journal.md` from the schema v1 skeleton, infers the round from the existing events, and stamps a UTC `ts`. `--action skipped` requires a short `--reason` (a one-line value; long prose belongs in the proposal files). The skeleton below is the reference shape for the file the command maintains:

```markdown
---
flowforge:
  schema: 1
  role: journal
  id: <feature>-journal
  events:
    - {round: 1, stage: design, action: done, ts: 2026-10-12T09:00:00Z, by: flowforge-solution-design}
---
```

One event is one flow mapping in the `events` list; `journal record` appends it at the end, and no step removes or edits an earlier line. Hand-edit only when the command is unavailable, keeping the same shape.

- `round` — the journal's active round; a redo writes a fresh round's `design` `done` event (open that round with a stage-less `round-open` first) and never rewrites a historical entry
- `stage` — `design`
- `action` — `done`, or `skipped` with a mandatory `reason` when the requirement needed no design work
- `ts` — UTC timestamp of the append (`journal record` stamps it)
- `by` — `flowforge-solution-design`
- `reason` — required when `action` is `skipped`
- `source` — stage-less round events only; `round-open` requires `user`, `review`, or `verification`
- `artifacts` — optional artifact file names this event produced
- `backfill` — optional `true`; written by `flowforge journal init`, not by this step

## Completion

Return authority links, scoped diagnostics, areas Plan may consume, supporting verdict links, semantic titles/links for decisions added or changed this run, and material compression actions. Do not repeat decision bodies or assign a synthetic quality score. Every affected area has an explicit coverage result; every area recommended to Plan passes the responsibility/interface/seam/migration/verification completeness checklist applicable to it.

MUST NOT persist `design-ready`, publish tickets, change production code, or silently resolve requirement ambiguity.

Report the outcome to the user in plain business language: what visibly changed, what is actually blocked, and what each option costs. Keep FlowForge terms exact inside artifacts and CLI output; explain them when they appear in user-facing prose (`## Human-facing communication` in `AGENTS.md`).
