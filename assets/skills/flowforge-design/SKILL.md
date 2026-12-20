---
name: flowforge-design
description: Design how approved requirements are realized — modules, narrow seams, interfaces, flows, migration, runtime verification strategy, and distilled standards clauses. Use after requirements settle or when mid-flight changes require architecture revision.
---

# Solution Design

Own **how** — module responsibilities, interfaces, seams, data flow, migration order, and verification strategy. Do not slice tickets or edit production code.

Schema reference: [CONTRACT.md](../_shared/CONTRACT.md).

## Process

1. **Confirm inputs**: read `requirements.md` (or compact `README.md`), applicable standards list, and current code seams. Return requirement ambiguities to `flowforge-align`.
2. **Design deep modules**: prefer small, clean interfaces that hide complexity behind clear seams with high change locality and direct testability. Compare at least two materially different boundaries for non-trivial changes; keep the reason losing options were rejected.
3. **Classify runtime boundary & probe reality**:
   - `external`: touches DB, network, real CLI/API, service entrypoint, or rendered UI. Run at least one real probe command against decisive constraints before planning, and require at least one `real-auto` or `local-physical` verification ticket.
   - `internal`: pure internal logic/docs/rules — state the one-line `runtime_exempt_reason`.
4. **Distill `## Standards clauses`**: convert applicable rules from `standards.guide` (and frontend manifest slices if `frontend_scope` is set) into terse, source-linked rules:
   - `- must <behavior> — [source](path#anchor) [Constraint]`
   - `- must not <behavior> — [source](path#anchor) [Convention]`
5. **Persist `design.md`**: write responsibilities, interfaces/contracts, data flow, migration order, verification strategy, and `## Standards clauses`. Set/bump YAML `revision: N` when meaning changes.
6. **Mid-flight design revision (4-way triage)**: when bumping `design.md` `revision` during execution, `flowforge check`/`frontier` freeze all non-terminal tickets with older `design_rev` as `upstream-changed`. Triage every ticket:
   - `done` & still valid → bump `design_rev`
   - `done` & invalidated → run `flowforge ticket repair <id>` (or add migration ticket)
   - unfinished & affected → update contract and bump `design_rev`
   - unfinished & obsolete → set `status: superseded`

## Completion

Update proposal phase (`flowforge proposal set <id> --phase plan`), run `flowforge check`, and summarize settled seams, runtime probes, standards clauses, and any triage actions.
