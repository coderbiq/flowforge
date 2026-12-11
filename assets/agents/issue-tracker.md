# Issue tracker: local Markdown + FlowForge DAG

Feature artifacts live under `<docs_dir>/proposals/<feature-slug>/` (default `docs/proposals/`).

## Authority and layout

- Requirement owns observable behavior and scope; design owns responsibilities, interfaces, seams, migration, and verification strategy.
- Human semantic prose is authoritative. Machine IDs and revisions support traceability.
- Only `issues/*.md` is executable. A ticket keeps `Blocked by` and `Status` directly below its title.
- Use `requirements.md`, `design.md`, `spec.md`, `map.md`, or `evidence/*.md` only when independent consumption, review, lifecycle, or readability requires them.
- The shared contract is the consuming project's `.agents/skills/_shared/ARTIFACT-CONTRACT.md`. Pointers in this file name only its section; the path is read from the project root, so it resolves at any `<docs_dir>` depth.

## Publishing

Write and edit Markdown files directly. A ticket carries three information tiers:

- **Tier 1 (human-priority):** Delivery, Design context, Blocked by — no file paths, readable in seconds.
- **Tier 2 (shared execution contract):** Touch points with file paths and symbols, Changes as `- [ ]` checkbox mechanical steps, Constraints including a `Write set:` line, Done and verify with exact commands and expected results.
- **`### Verification schedule`:** a new ticket adopts this schedule and writes it inside Done and verify, normally as one continuous group covering its related Changes and checked once at the group's end; an earlier group states the risk it protects. Each group states the Changes and acceptance items it covers, when it runs, the exact command with its expected result, and where the record is saved. A ticket without one keeps the previous per-Change execution rules only when it predates this default; grouping, its elements, and the three execution paths are defined in the shared contract's `Verification schedule` section.
- **Tier 3 (agent execution detail):** After a `---` separator, Execution detail with its five subsections (Verified contracts, Execution scenarios, Expected tests, Generated artifacts, Conventions), a single `## Implementation note` (written by implementer after execution and placed strictly before `## Review rounds`; subsequent Fix rounds update it in place or append compact `###` subsections inside it, never creating a new `## Implementation note ...` level-2 heading after `## Review rounds`), and `## Review rounds` (accumulated by reviewer).

Keep only real DAG dependencies and omit empty template sections.

Do not store readiness phases. Record scoped gaps and blockers on the authority they affect. A closed ticket includes non-empty `Completion evidence` with delivered behavior, observed verification, both review dispositions, deviations, and an implementation reference. The most recent review round must have zero findings.

## Execution and review loop

When the implementer is a lightweight model and review runs as a separate session:

1. **Plan** creates the ticket with all Changes unchecked.
2. **Implement (lightweight)** executes unchecked Changes mechanically — by the groups of the round's effective verification entry, resolved in the shared contract's `Effective verification entry` order; without one it keeps the per-Change rules — runs build and tests, checks off completed Changes, writes an Implementation note, and stops. It does not review, close, or make design decisions.
3. **Review** publishes the round's `Fix verification` — the checks that must run this round, the reuse proposed with its version and coverage, and the conditions that expand the check — together with any `Fix:` Changes, confirms reused evidence against the actual diff before the dual axes, then runs the dual-axis review. The entry governs only the Fixes it lists and keeps every original Done and verify item in force. If findings exist, it appends `Fix:` Changes to the ticket and records the round. If a finding needs an architecture change, it marks it as a design return instead.
4. **Implement** re-executes the fix Changes. Steps 3-4 repeat.
5. When a review round produces zero findings, the **main session** that owns the round writes Completion evidence and closes the ticket.

A `[Low]` finding follows the round: Round 1 may carry it in the same `Fix:` batch, or defer it once nothing blocking remains; from Round 2 a new non-blocking `[Low]` is recorded in that round's `- Deferred:` with a one-line reason and creates no new `Fix:` Change and no new round. Only unresolved `[Critical]`/`[High]`/`[Medium]` defects keep a ticket open.

**Ownership.** The main session is the workflow owner: it dispatches the independent read-only roles, aggregates and adjudicates their findings, and writes the Fix Changes and Review rounds back into the ticket. Round 0 and the two axes are read-only leaf invocations that return cited findings only — they do not spawn further roles, write files, or close a ticket.

**Substantive finding → repair ticket:** High/Critical, contract-changing, cross-write-set, or boundary-altering findings are not appended to the original ticket. Review creates a new repair ticket with `**Repair of:** <original-id>` (provenance, not a DAG edge) and `**Status:** open`, sets the original to `needs-repair` (nonterminal, non-executable), rewires downstream `Blocked by` to the repair, and records the repair reference in the original's Review rounds. The repair enters the frontier; the original does not. After the repair passes its own clean review, the main session writes the repair's evidence back to the original and closes both.

A capable agent may own the full turn (implement, review, evidence, close) in one session. See the shared contract's `Execution and review loop` section for details.

## Intermediate state, waves, and commit boundary

- **`pending-verify`:** a ticket whose implementation and both static review axes converged but whose dynamic real-environment check has not run. It is non-executable — never dispatched to an implementer, and its settled static review is exempt from `review-round-cap`, `round0-recheck-cap`, `fix-change-sprawl`, and `fix-change-cap` — and non-terminal: dependents stay blocked, and `flowforge proposal close` refuses the proposal while naming it. Entering it requires the frozen static review, the environment the deferred check needs, the exact command that finishes it, and the commit SHA of the static fixed point; it returns to `closed` only after that check passes.
- **Progressive waves:** a proposal drafts one wave at a time, and the first wave is a minimal end-to-end slice proved in a real environment. `plan.max_active_tickets` in `.flowforge/config.yaml` (default `6`) sets the unfinished-ticket budget per proposal; `flowforge check` emits the `ticket-batch-sprawl` warning above it, which suggests slicing into waves and never blocks `frontier`. `closed/` archives are never counted.
- **Commit boundary:** an implementation ticket must have a separate commit before review, and each `- Fixed point:` line names a specific commit SHA, never a long-lived dirty worktree mixing proposals; concurrent cross-proposal edits require an independent branch or worktree. An independent WIP read-only review cannot serve as an implementation ticket's Fixed point — a complete captured snapshot with its untracked files listed covers a non-implementation deliverable only.

`flowforge verify` gates execution before touching the workspace or breaker: if the target ticket carries any unwaived convergence hard-cap gap (`review-round-cap`, `round0-recheck-cap`, or `fix-change-cap`), it refuses to run the command, leaves the ticket and breaker untouched, prints the gaps on stderr (and `convergence_gaps` in `--json`), and exits with exit code `5` — distinct from `1` usage/IO error, `2` command failure, `3` breaker tripped, and `4` write-set violation. Otherwise it inspects the workspace twice: it records the short `HEAD` as `[head=<sha>]` in the evidence summary and log header, and compares dirty paths with the ticket's `Write set:`. A confirmed path outside the write set keeps the Change `- [ ]`, is listed on stderr, and ends with exit code `4`; `--allow-outside-writeset` records the run anyway for a deliberate override and never covers a failed probe.

## Proposal journal

A proposal may carry `journal.md` at its root (beside `requirements.md`): `frontmatter {schema: 1, role: journal, id: <proposal>-journal}` with an `events:` list. It is a log-only role — no DAG edge, no `consumes`, not executable.

```yaml
events:
  - {round: 1, stage: align,  action: done,    ts: 2026-10-12T09:00Z, by: flowforge-align, artifacts: [requirements.md], backfill: false}
  - {round: 1, stage: design, action: skipped, ts: ..., reason: "需求极小，用户裁决 fast-track"}
  - {round: 2, action: round-open, ts: ..., source: user, reason: "C7 口径重开"}
```

- Fields: `round`, `stage`, `action`, `ts`, `by`, `reason`, `source`, `artifacts`, `backfill`.
- `stage` ∈ {align, design, plan, review}; `action` ∈ {done, skipped}; a `skipped` event must carry `reason`.
- `round-open`, `round-close`, and `force-init` are stage-less round events: `round-open` must carry `source` ∈ {user, review, verification} and `reason`; `force-init` (the `journal init --force` audit) must carry `source: user` and `reason`.
- Folding: the last event for a `(round, stage)` pair wins; the active round is the highest round seen. A violating event yields a `journal-invalid-event` warning on the journal artifact.
- Stage skills append their own event with `flowforge journal record --proposal <slug> --stage <align|design|plan|review> --action <done|skipped> --by <actor>` (add `--reason` for `skipped`, `--artifacts a.md,b.md` when the event covers files): the command appends inside the frontmatter `events` list, validates the stage/action/source/reason combination with the same whitelist `flowforge check` uses, creates a missing `journal.md` from the skeleton, infers the round, stamps `ts`, and never rewrites or deletes a historical line. Reuse it instead of hand-editing the YAML; hand-edit only when the command is unavailable, keeping the same shape.

### Initialising and arming

- `flowforge journal init` backfills round 1 for every proposal without a `journal.md` (`requirements.md` → align done, `design.md` → design done, `issues/` → plan done, all tickets terminal → round-close), stamps `backfill: true` plus the run time, then records config `journal.migrated: true` (+ `migrated_at`).
- A migrated repository refuses a second init and lists the migration time; `--force --proposal <name> --reason <text>` re-runs one proposal and appends a `{action: force-init, source: user, reason}` audit entry, leaving the marker untouched.
- **Arming:** the stage pre-gate — `journal-missing` / `journal-stage-incomplete` blockers on every non-terminal ticket whose proposal has no `journal.md` or whose active round has not finished `align` and `design` — stays silent until `journal.migrated: true`.

### Standards marker states and frontier exclusion

A non-terminal ticket with a Write set must carry one of three markers in Constraints: a `must`/`must not` clause, `standards: none found`, or `standards: pending`. The older `standards: none found per guide` spelling continues to be accepted for compatibility. A missing marker is a `standards-marker-missing` blocker; `standards: pending` is a `standards-pending` warning. Frontier excludes both an unwaived `standards-marker-missing` ticket and a `standards: pending` ticket from Ready (repair guidance on stderr), as it excludes journal-gated tickets. Terminal tickets are not checked.

## Deterministic checks

- Run `flowforge check` after changing artifacts or dependencies.
- Run `flowforge frontier` to obtain the next unblocked executable tickets. Tickets whose only unwaived gap is `execution-contract-incomplete` leave the generic gap list and ride the separate `NEEDS REFINE` queue (`=== NEEDS REFINE (Run flowforge-refine-ticket) ===` in text, `"needs_refine"` in `--json`): dispatch `flowforge-refine-ticket` for them, not an implementer. A ticket that also carries another unwaived gap (e.g. `verification-unselected`) stays in `GAPS` so the pending design or verification decision is resolved first.
- Use `--strict` when warnings and gaps must fail policy; use `--include-gaps` only as an explicit risk acceptance. Diagnostics remain visible.
- Run `flowforge verify <ticket-path> --changes <spec> --artifact <repo-rel-path> --check -- <cmd...>` to execute an acceptance command: it runs the command once, persists the complete output under `.flowforge/verify-logs/<feature>/`, and writes the single-line evidence quadruple under every Change named by `--changes`, checking a box only for an exit-`0` run whose artifact exists. Repeated identical failures trip the per-ticket breaker, which appends `## Blocked evidence` and refuses further runs until the source changes or `--reset-breaker` is passed.
- These checks validate structure and graph facts. A clean `check`, a Ready frontier, or a terminal ticket state does not show that verification is sufficient or that evidence still applies; those stay Implement and Review judgements. Before dispatching a ticket that needs another ticket's stage proof, the dispatching owner confirms an actual positive acceptance record for the version being consumed, with its own independent review; never-passed work, a terminal state without a record, and stale or mismatched proof all mean no dispatch (shared contract, `Stage proof before dispatch`).

### Review convergence and anti-bloat diagnostics

Thresholds live in `.flowforge/config.yaml` under `review.*` and apply identically to `check`, `frontier`, and `verify`. All convergence diagnostics skip terminal and `pending-verify` tickets.

- `review-round-cap` (gap, non-terminal/non-`pending-verify` tickets): fires when a ticket records more positive dual-axis review rounds (`### Round N` across the full `## Review rounds` tail, resilient to interleaved `##` headings) than `review.max_rounds` (default `2`), or reaches the cap while `## Changes` still holds an unchecked `Fix:` Change. `### Round 0` is tracked separately below. It is not `execution-contract-incomplete`, so `frontier` moves the ticket from `READY`/`NEEDS REFINE` into `GAPS` and `flowforge verify` refuses execution with exit code `5`; pause for a user decision, `needs-repair`, or a design return, or release with an exact waiver — `waivers: [{diagnostic: review-round-cap, target: cli-convergence-gates, reason: ...}]` — never a blanket skip.
- `round0-recheck-cap` (gap, non-terminal/non-`pending-verify` tickets): tracks Round 0 rechecks (`### Round 0 (recheck N)` after the initial `### Round 0`) against `review.max_round0_rechecks` (default `2`). Fires when Round 0 rechecks exceed the cap, or reach the cap while `## Changes` still holds an unchecked `Fix:` Change before Round 1 starts. Moves the ticket into `GAPS` and triggers `flowforge verify` exit code `5`; release only with an exact waiver — `waivers: [{diagnostic: round0-recheck-cap, target: cli-convergence-gates, reason: ...}]`.
- `fix-change-sprawl` (warning, non-terminal/non-`pending-verify` tickets): the ticket carries more `Fix:` Changes than `review.max_fix_changes` (default `5`); consider a repair ticket or a design return.
- `fix-change-cap` (gap, non-terminal/non-`pending-verify` tickets): the ticket carries more `Fix:` Changes than `review.max_fix_changes_hard` (default `10`); `frontier` moves the ticket from `READY`/`NEEDS REFINE` into `GAPS` and `flowforge verify` refuses execution with exit code `5`. Release only with an exact waiver — `waivers: [{diagnostic: fix-change-cap, target: cli-convergence-gates, reason: ...}]`.
- `verification-artifact-bloat` (warning, active proposals): active ticket files (`issues/*.md`) exceeding `review.max_ticket_bytes` (default `64 KiB` — keep one compact `## Implementation note` before `## Review rounds` and append `###` subsections for Fix rounds), or any other regular file inside an active proposal directory exceeding `review.max_artifact_bytes` (default `256 KiB`); raw command output belongs in `.flowforge/verify-logs/` through `flowforge verify`. `closed/` archives are never scanned.

Verification itself stays inside the ticket's own entry — `Done and verify`, `Verification schedule`, or the round's `Fix verification`; an extra scaffold, comparator, or large evidence dump needs the requirement or design authority to approve it first.
