---
name: flowforge-align
description: Clarify and persist why a feature exists, its observable outcomes, scope, scenarios, constraints, and terminology, then hand the accepted facts and any standards clauses to flowforge-solution-design — align owns requirement truth, NOT for implementation architecture or ticket slicing — that's flowforge-solution-design and flowforge-plan. Use when the user says "需求澄清"/"why does this feature exist"/"scope"/"约束"/"术语", before solution design when different requirement answers would change the solution space.
---

# Align requirement authority

Own requirement truth without choosing implementation modules, interfaces, seams, migration, or ticket slices.

Use the shared contract's [authority roles](../_shared/ARTIFACT-CONTRACT.md#roles-and-authority), [source intake and semantic rewrite](../_shared/ARTIFACT-CONTRACT.md#source-intake-and-semantic-rewrite), [hand-offs](../_shared/ARTIFACT-CONTRACT.md#hand-offs), and [information-value test](../_shared/ARTIFACT-CONTRACT.md#information-value). Read [schema v1](../_shared/SCHEMA-V1.md) only when promoting requirements into an independently consumed artifact.

## Process

### 1. Locate the authority

Find the feature's current requirement authority and applicable project context/ADRs. Do not create a new authority file before the first accepted requirement fact exists. For a small change whose requirement can remain locally understandable in one compact ticket, keep it there. Create or promote `requirements.md` only when requirement information needs independent review, multiple consumers, a longer lifecycle, or protection from context compaction.

### 2. Resolve repository facts first

Inspect code, configuration, existing behavior, and durable project authority before asking the user. Ask only for product intent, trade-offs, or external facts the repository cannot answer. For example, whether missing configuration fails startup or selects a default is a requirement question when it changes observable behavior; the internal error-handling seam remains Solution Design's choice.

Read the project's standards extraction guide (configured at `standards.guide`, default `agents/standards.md` under `docs_dir`). Follow the logic described in that guide to identify which project standards apply to this requirement's scope and scenarios. Pass the identified standards to Solution Design as requirement constraints or as a standards identification list attached to the requirement authority. Align only identifies applicable standards—it does not convert them into `must`/`must not` statements or decide tier placement; that conversion is Solution Design's responsibility.

### 3. Work the requirement frontier

Invoke `flowforge-grilling` for the current branching requirement decisions. Invoke `flowforge-domain-modeling` only when a term needs durable glossary authority or the choice qualifies for an ADR.

Resolve or explicitly scope:

- the problem and evidence;
- observable outcomes and acceptance behavior;
- in-scope and out-of-scope behavior;
- representative and boundary scenarios;
- externally meaningful constraints and terminology;
- unknowns whose answers change the solution space.

**Frontend involvement check:** when an observable outcome touches UI, interaction,
or visual behavior, and the project declares a frontend slots manifest
(`.agents/references/frontend/manifest.md`), mark the requirement with a
`frontend scope:` line referencing that manifest. Do not read the full design
spec at this stage — the manifest reference is enough for Solution Design to
transcribe applicable clauses later. No manifest → no mark (the project has no
frontend standards system; nothing to route).

These are completeness checks, not mandatory headings. Omit empty roles and merge overlapping prose.

### 4. Persist accepted decisions immediately

After each settled requirement decision, edit the authority directly. Replace superseded meaning instead of appending interview history. Increment its semantic revision only when meaning changes. Keep machine identity in metadata and human-readable meaning in prose and semantic links.

When this edit creates or revises schema requirement authority, run `flowforge check --dir <feature-dir> --strict` before reporting publication. Repair diagnostics introduced by this edit; this is a document check, not a readiness phase or a reason to create tickets.

An unresolved requirement fact uses a scoped [schema v1 open item](../_shared/SCHEMA-V1.md). Name affected requirement/design areas; do not create a feature-wide readiness state.

### 5. Hand off by unresolved owner

- A local change that clearly reuses a seam identified by current design authority and revision may proceed to Plan as a compact ticket.
- Responsibility, interface, seam, cross-module flow/order, migration, or verification-strategy decisions go to `flowforge-solution-design` with the requirement authority link/revision.
- Missing primary-source facts may detour through Research, then return to the same requirement question.

### 6. Record the journal event

After the accepted requirement facts are persisted, append this run's event to the proposal journal `<docs_dir>/proposals/<feature>/journal.md` with `flowforge journal record` instead of hand-editing YAML:

```bash
flowforge journal record --proposal <feature> --stage align --action done --by flowforge-align
```

The command validates the stage/action/source/reason combination against the same whitelist `flowforge check` uses, appends the event at the end of the `events` list, never rewrites or deletes a historical line, creates a missing `journal.md` from the schema v1 skeleton, infers the round from the existing events, and stamps a UTC `ts`. `--action skipped` requires a short `--reason` (a one-line value; long prose belongs in the proposal files). The skeleton below is the reference shape for the file the command maintains:

```markdown
---
flowforge:
  schema: 1
  role: journal
  id: <feature>-journal
  events:
    - {round: 1, stage: align, action: done, ts: 2026-10-12T09:00:00Z, by: flowforge-align}
---
```

One event is one flow mapping in the `events` list; `journal record` appends it at the end, and no step removes or edits an earlier line. Hand-edit only when the command is unavailable, keeping the same shape.

- `round` — the journal's active round; a redo first opens a new round with a stage-less `round-open` event instead of rewriting an earlier entry
- `stage` — `align`
- `action` — `done`, or `skipped` when the requirement question was settled without this stage producing artifacts
- `ts` — UTC timestamp of the append (`journal record` stamps it)
- `by` — `flowforge-align`
- `reason` — required when `action` is `skipped`
- `source` — stage-less round events only; `round-open` requires `user`, `review`, or `verification`
- `artifacts` — optional artifact file names this event produced
- `backfill` — optional `true`; written by `flowforge journal init`, not by this step

## Completion

Return the authority link and revision, requirement decisions changed this run, scoped unknowns/waivers, affected areas, and the next owner. Every requirement question that changes the solution space is resolved, explicitly scoped, or waived with a reason.

Keep `CONTEXT.md` glossary-only and ADRs sparse. MUST NOT persist `requirements-ready`, choose implementation architecture, create ticket decomposition, or pad authority with template prose.

Report the outcome to the user in plain business language: what visibly changed, what is actually blocked, and what each option costs. Keep FlowForge terms exact inside artifacts and CLI output; explain them when they appear in user-facing prose (`## Human-facing communication` in `AGENTS.md`).
