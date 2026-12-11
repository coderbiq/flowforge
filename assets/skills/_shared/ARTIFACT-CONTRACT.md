# FlowForge artifact contract

Use this reference when a Skill authors or consumes proposal artifacts.

## Roles and authority

- Requirement owns the problem, observable outcomes, scope, scenarios, constraints, terms, and requirement-changing unknowns.
- Solution design owns modules, responsibilities, interfaces, seams, flows, migration, alternatives, and verification strategy.
- Ticket owns one independently verifiable execution increment and its genuine DAG edges.
- Evidence owns delivered behavior, actual verification results, review dispositions, deviations, and implementation references.

Human semantic prose is authoritative. Machine IDs and revisions support deterministic traceability; links shown to people state their meaning.

## Packaging

Keep compact work in one ticket. Promote a role to its own file when it has independent consumers, review, lifecycle, cross-ticket scope, or would obscure the local increment. Omit empty sections.

Only `issues/*.md` can be executable. New physical artifacts use schema v1 under the `flowforge` YAML envelope. Existing v5 tickets without the envelope remain compatible.

## Hand-offs

Downstream artifacts summarize only the locally needed meaning and link to upstream authority. They do not copy rationale or settled decisions. A semantic consumer records the authority revision it reviewed.

A closed ticket carries a non-empty `Completion evidence` section, either inline proof or a semantic link to promoted evidence. Catalog reports absence as `missing-completion-evidence`; strict policy rejects it. Evidence quality remains an Implement/Review judgement rather than a persisted readiness state.

A ticket states, in this order near its title so legacy parsers can read it:

```markdown
**Blocked by:** 01, 02
**Status:** open
```

Then it provides three information tiers:

**Tier 1 — human-priority** (no file paths, readable in seconds):

- **Delivery:** the single observable increment, stated once.
- **Design context:** a locally sufficient design summary plus semantic authority links.

**Tier 2 — shared execution contract** (human and agent both read):

- **Touch points:** specific file paths and symbols needed to locate the work (e.g. `internal/tracker/catalog.go` — `Catalog` struct, `IdentityIndex` map).
- **Changes:** ordered, mechanical actions, each formatted as `- [ ] N. <action naming the target file and symbol>`. An action that still selects a responsibility, interface, seam, information flow, or ordering is a design gap, not implementation work. Fix Changes appended by review use a `Fix:` prefix and continue the numbering.
- **Constraints:** ticket-specific or easy-to-violate invariants, linked upstream when shared. Include a `Write set:` line listing the only directories or files the implementer may modify.
- **Done and verify:** pair each observable completion condition with an exact command and the expected result (e.g. "all pass, 0 failures" or named test cases that must pass).

**Standards clauses:** Solution Design converts applicable project standards into `must`/`must not` statements and writes them into the design authority as a `## Standards clauses` section. Each clause carries a semantic link to its source document and a tier tag (`[Constraints]` or `[Conventions]`). The design authority is the single authoritative source for these clauses; Plan transcribes them mechanically into the ticket without re-reading the standards guide or re-interpreting the rules.

Design authority format:

```markdown
## Standards clauses

- must not <forbidden behavior> — <source document link> [Constraints]
- must <required behavior> — <source document link> [Conventions]
```

Plan transcribes each clause into the ticket tier indicated by its tag—hard invariants (`[Constraints]`) into `## Constraints`, conventions (`[Conventions]`) into Tier 3 `### Conventions`—without modifying content or re-judging tier placement.

Ticket format (transcribed by Plan):

```markdown
## Constraints

- must not <forbidden behavior> — <source document link>

### Conventions

- must <required behavior> — <source document link>
```

The source link is a relative path with an anchor (e.g. `../docs/dependency-rules.md#section-anchor`). No revision is recorded; the ticket snapshots the standards at execution time.

**Tier 3 — agent execution detail** (after a `---` separator, skippable by humans):

- **Execution detail:** the machine execution contract, filled by `flowforge-refine-ticket` with verified repository evidence. Five required subsections:
  1. **Verified contracts** — precise contract facts with file/symbol/anchor evidence.
  2. **Execution scenarios** — at least one success and one failure path with observable results.
  3. **Expected tests** — runnable commands or named test cases with assertions.
  4. **Generated artifacts** — producer → artifact → consumer sync assertions, or an explicit `Not applicable` reason.
  5. **Conventions** — local non-obvious conventions and transcribed `[Conventions]` standards clauses.
  
  A schema-managed executable ticket missing any section or carrying only placeholder content is diagnosed `execution-contract-incomplete` (gap). Plan publishes the skeleton headings; Refine Ticket fills them with facts. Implement refuses to execute a ticket with this gap regardless of `--include-gaps`.
- **Implementation note:** written by the implementer after execution; records completed Changes, commands run and results, files modified, and write-set compliance. Not evidence—a status report for the review agent. Maintain exactly one `## Implementation note` section per ticket, placed after the `---` separator and strictly before `## Review rounds`: across multiple Fix rounds, update it in place or append compact `###` subsections inside it, and never create a new `## Implementation note ...` level-2 heading after `## Review rounds`.
- **Review rounds:** accumulates review history per round; each round records the fixed point (commit SHA), Standards/Spec findings, fix Changes created, the `Deferred:` list of non-blocking `[Low]` findings it postponed, and disposition. A clean round (zero findings) returns to the closeout owner defined below; it does not itself prove ticket closure.

## Execution and review loop

When the implementer is a lightweight model and review runs as a separate session, the ticket drives the loop:

1. **Plan** creates the ticket with all Changes unchecked.
2. **Implement** (lightweight mode) works continuously through the assigned group in Change order, runs the checks that group's verification entry publishes once its last Change is in place, checks off the group's Changes in the same edit as their recorded results, writes an Implementation note, and stops. It does not review, close the ticket, or make design decisions.
3. **Review** runs the dual-axis review on the fixed change set. If findings exist, it translates each fixable finding into a new unchecked `Fix:` Change appended to the ticket. If a finding requires an architecture/seam/interface change, it marks the finding as a design return instead. It records the round in Review rounds.
4. **Implement** re-executes the new fix Changes. Steps 3-4 repeat.
5. When a review round produces zero findings, the main session that owns the round writes Completion evidence and closes the ticket.

**Substantive finding → repair ticket:** If a finding is High/Critical, changes an execution contract or acceptance criterion, crosses the write set, or alters a boundary downstream work depends on, Review does not append it to the original ticket. Instead, it creates a new repair ticket (`**Repair of:** <original-id>`, `**Status:** open`), sets the original to `needs-repair`, rewires downstream `Blocked by` to the repair, and records the repair reference in the original's Review rounds. The repair ticket enters the frontier independently; the original stays non-executable until the repair passes its own clean review, after which the main session links the repair's evidence back to the original and closes both once their delivery conditions are satisfied. `Repair of:` is provenance, not a DAG edge.

**Non-blocking `[Low]` convergence.** Severity chooses the route and the round number decides whether a new `Fix:` is allowed: Round 1 lets a `[Low]` ride along in an existing Fix batch, or be deferred with a one-line reason when nothing blocking remains; from Round 2 a new non-blocking `[Low]` always goes into that round's `- Deferred:` and never opens a new `Fix:` Change or review round. Convergence enforces dual-track round caps and a two-tier Fix ladder: two recorded dual-axis rounds by default (`review.max_rounds`, aligned with the CLI `review-round-cap` gap), at most two Round 0 rechecks (`review.max_round0_rechecks`, aligned with `round0-recheck-cap`), a `fix-change-sprawl` warning above 5 `Fix:` Changes (`review.max_fix_changes`), and a blocking `fix-change-cap` gap above 10 `Fix:` Changes (`review.max_fix_changes_hard`). Unconverged defects past any hard cap stop the automated loop for a user decision, `needs-repair`, a design return, or an exact waiver (`target: cli-convergence-gates`). Deferral covers non-blocking `[Low]` only and never waives a `[Critical]`, `[High]`, or `[Medium]` finding.

**Ownership.** The main workflow session owns orchestration, adjudication, and write-back: it chooses and dispatches the independent roles, aggregates their findings, publishes the round's `Fix verification` and `Fix:` Changes, records the round, and owns closeout in both modes. Round 0 and the two axes are read-only leaf invocations: each runs only the audit or axis it was dispatched with, returns cited findings, and never writes an artifact, closes a ticket, or dispatches further roles. A leaf missing its fixed point, scope, or effective specification returns that gap instead of widening the job; an owner that cannot be established returns findings without closing.

Short mechanical records — a Review round line, a journal event, a disposition copied into the ticket — are written directly by the owning session, not dispatched to another role.

Review records its review event and round completion in the proposal journal for mutating reviews. A completed review round is distinct from a closed ticket: it carries findings and dispositions, and the owning session still decides closeout. The loop above applies when implement and review are separate sessions with asymmetric capability.

## Ticket lifecycle guards

Three guards keep a ticket's state and its evidence tied to real work: a legal intermediate state, a per-proposal wave budget, and a commit-anchored write set.

### The pending-verify state

`pending-verify` is the legal intermediate state of a ticket whose implementation and both static review axes have converged with zero blocking findings, while a dynamic real-environment check its Done and verify item needs has not run yet. It is non-executable and non-terminal by definition; the four clauses below make both facts checkable.

- **Entry:** the round reports no `[Critical]`/`[High]`/`[Medium]` finding, and the ticket records the environment the deferred check needs, the exact command that finishes it, and the commit SHA of the static fixed point. A missing static review or a deferred blocking finding never enters it.
- **Non-executable:** no frontier dispatch, coordinate queue, or agent hand-off selects it, and the convergence diagnostics (`review-round-cap`, `round0-recheck-cap`, `fix-change-sprawl`, `fix-change-cap`) skip it because its static review is already settled.
- **Non-terminal:** a dependent ticket stays blocked, and `flowforge proposal close <slug>` refuses the proposal and names the ticket as `(pending-verify)`.
- **Exit:** the deferred real check passes at a recorded fixed point and the round records it; the ticket then closes normally. Waiving that check is an authority decision on the acceptance item, never a state a ticket reaches on its own.

### Progressive waves and ticket-batch-sprawl

A proposal drafts one wave at a time: the first wave is a minimal end-to-end slice proved in a real environment, and later waves are written only from what that slice proved. `plan.max_active_tickets` in `.flowforge/config.yaml` (default `6`; zero falls back to that default) sets the per-proposal budget of unfinished tickets. `flowforge check` emits the `ticket-batch-sprawl` warning for an active proposal above the budget: it suggests slicing the work into waves, never blocks `frontier`, and never counts a `closed/` archive.

### Commits, fixed points, and the write-set guard

Review consumes a commit, not a worktree: an implementation ticket must have a separate commit before review, and every `- Fixed point:` line names a specific commit SHA. A long-lived dirty worktree spanning proposals is not a fixed point, and an independent WIP read-only review cannot serve as an implementation ticket's Fixed point, even as a complete captured snapshot with its untracked files listed — that snapshot covers a non-implementation deliverable only, and it still becomes a commit before closeout; concurrent cross-proposal edits require an independent branch or worktree, so two proposals never share one dirty tree.

`flowforge verify` turns that rule into a check. Before inspecting the workspace, checking the breaker, or running the command, it checks the target ticket for unwaived convergence hard-cap gaps (`review-round-cap`, `round0-recheck-cap`, `fix-change-cap`): if any fires, it refuses execution without running the command, modifying the ticket, or advancing the breaker, prints the gaps and escalation paths on stderr (and `convergence_gaps` in `--json`), and ends with exit code `5`. Otherwise, in a Git repository it records the short `HEAD` in the log header and appends `[head=<sha>]` to the evidence summary, so a quadruple names the baseline it was taken on. It also compares `git status --porcelain -z -uall` against the ticket's `Write set:`, exempting `.flowforge/`, the ticket, and its proposal directory. A confirmed path outside the write set is a violation: even an exit-`0` run with `--check` keeps the Change `- [ ]`, the paths are listed on stderr, and the run ends with exit code `4` — distinct from `1` usage/IO error, `2` verification command failure, `3` breaker tripped, and `5` convergence hard cap hit. `--allow-outside-writeset` records the run anyway for a deliberate, human-confirmed override and still reports the paths for audit; it never covers a failed workspace probe, which exits `1`.

## Verification ownership and reuse

**Verification stays inside the published entry.** A round verifies against the ticket's `Done and verify`, its `Verification schedule`, and its governing `Fix verification` — never a self-invented extension. An extra verification scaffold, a hundred-item comparator, or a large offline evidence dump needs the requirement or design authority to approve it first. Raw command output belongs in `.flowforge/verify-logs/` through `flowforge verify`; an active ticket file (`issues/*.md`) above `64 KiB` (`review.max_ticket_bytes`) or any other active proposal file above `256 KiB` (`review.max_artifact_bytes`) raises the CLI `verification-artifact-bloat` warning, more than five `Fix:` Changes on one ticket raise `fix-change-sprawl` (warning), and more than ten `Fix:` Changes (`review.max_fix_changes_hard`) raise `fix-change-cap` (blocking gap).

**Local proof** shows one ticket's own promised behavior. **Stage proof** shows a combination of independently delivered tickets, before a release or real use that needs the whole. Both are positive: an executed observation with its command, result, fixed point, and coverage. A passing structure check, `frontier` Ready, or a terminal ticket state is not evidence.

Owners: Solution Design selects the verification strategy, seams, and where a real environment is required; Plan assigns each proof to exactly one owning ticket in Done and verify; Refine verifies the exact command, environment, and counterexamples; Implement runs the published checks and records what actually ran; Review judges coverage and reuse for the fixed change set. No role moves proof a local promise needs to a later stage, and no role infers a stage pass from a local one.

A local ticket closes only its own contract. Cross-ticket proof belongs to a normal `role: ticket` stage ticket that depends on the delivered tickets; a release or use ticket needing combined proof depends on that stage ticket. A pure-verification ticket delivers a non-empty record naming the implementation fixed point, reproducible commands, actual results, and boundaries, and review receives the linked implementation scope with it. When a later Fix invalidates combined proof, the affected acceptance item returns through the existing repair path and the consumer waits for new valid proof; the old report stays history.

### Stage proof before dispatch

A ticket is under this gate only when the requirement, design, or ticket text names an existing stage's positive proof as its entry condition. An upstream local delivery alone adds no stage-proof requirement. Three cases settle the scope:

- **Stage ticket G** consumes local deliveries A and B and delivers their combined proof; it never names the proof it will produce as an entry condition of itself. A different, earlier proof that an authority names for G stays its own entry condition and is checked.
- **Release or real-use ticket P** that needs the whole depends on G, so it is dispatched only after G's positive record exists.
- **Plain local A→B** (B builds on A's interface) runs on B's own local proof; no stage proof is invented for it.

Before dispatching a ticket under the gate, the dispatching owner confirms that an actual positive acceptance record exists, matches the version being consumed or published and the environment its observation needs, and carries its own independent review. Proof that was never executed, a `wontfix`/`resolved`/`closed` stage ticket with no such record, and a record that is stale or for another version all fail that confirmation: do not dispatch. `frontier` Ready and terminal ticket state describe the graph only.

An executor that receives a ticket whose required stage proof is missing or mismatched blocks it with `## Blocked evidence` and returns it to the dispatching owner. Redefining that scope, waiving the proof, or substituting a cheaper check belongs to the requirement or design authority owning the acceptance item — never the executor, never the dispatcher.

### Verification schedule

A new ticket normally adopts a schedule by writing `### Verification schedule` inside `Done and verify`: by default one ticket's related Changes form one continuous group whose checks run once at the group's end, written as one compact paragraph that cites the commands the ticket already defines. The schedule is ticket prose, not a schema field or CLI capability: acceptance behavior and its exact commands stay in Done and verify, and the five Execution detail sections stay Refine's.

An adopted schedule answers, per group: which Changes and acceptance items it covers, when it runs, the exact command and expected result, and where the result is saved. A second group runs only as an early gate protecting a nameable risk — an unverified assumption the whole group depends on, an irreversible use step, or rework its failure would force — and states that risk in one line. A heavy check also states whether it shares a stage run; an unmeasured cost is written as unknown.

Three execution paths:

- **Complete authorized schedule** — Implement executes by group. A group's Changes stay unchecked until its checks pass at the group's end; one real run may cover several enumerated Changes. Work that finishes inside a group triggers no acceptance run of its own.
- **No schedule** — the previous per-Change rules apply unchanged: build after each Change and run every Done and verify command. Old tickets are never migrated by inference, and a ticket created after this rule still carries its own schedule rather than falling back silently.
- **Declared but incomplete, contradictory, or pointing at a missing command** — stop before touching files, record the failure as `## Blocked evidence`, and return it to the planning owner. No role completes the schedule by guessing.

A check the schedule already ran is not repeated because the same command also appears in another step; closeout confirms instead that every acceptance item holds valid evidence. When the ticket is executing a review round's Fix Changes, that round's `Fix verification` is resolved before this schedule, under [Effective verification entry](#effective-verification-entry).

### Shared runs and reused evidence

Each completed Change keeps its quadruple (`cmd` / `exit` / `output` / `artifact`). A run shared by a group writes its own quadruple under every Change it covers, naming that shared run; one execution is never counted as several. Original Change quadruples keep their original attribution and are never rewritten with a later run.

Reuse is a judgement about whether an earlier result still proves the current version. Review owns it for a fixed change set; Implement never selects it. A reused record names where the original execution is, what it proved, the implementation, test, configuration, and environment it proved it on, why the current diff leaves it intact, and who confirmed that. A fixed point for an implementation ticket is a commit, never a working-tree snapshot; a drifting HEAD alone identifies nothing.

Reuse is refused when the source or version is unknown, related code, assertions, configuration, dependencies, or environment changed with impact not excluded, the old evidence never covered the behavior, a real observation was replaced by a mock, or the acceptance tool changed and a false pass cannot be excluded. The owner then supplements the check or blocks the ticket; choosing the cheaper path is not an implementer decision.

Before dispatching a Fix, Review publishes the re-verification plan: what must actually run this round, what is proposed for reuse with its version and coverage, and what expands the check. After the Fix returns, an independent Round 0 tests the plan against the actual diff — new Fix Changes carry this round's evidence, older items carry traceable and still-valid proof — and reaches zero gaps before the dual axes start. A copied old quadruple, or an acceptance claim with no valid proof, fails that check even when the CLI format check passes.

#### Effective verification entry

One execution round consumes exactly one effective verification arrangement, resolved in this order:

1. **This round's `Fix verification`** in the ticket's `Review rounds`, when it names the Fix Changes being executed and its fixed point. It governs what runs this round and which earlier results are proposed for reuse. The latest entry covers only the Fixes it enumerates; the original acceptance items, observation methods, write set, and uncovered items stay in force, and no entry deletes a Done and verify item.
2. **The ticket's complete `Verification schedule`**, when no Fix verification governs the round.
3. **The per-Change build and full Done and verify rules**, when neither exists.

A Fix verification that is declared but incomplete, names an undefined command, addresses a different fixed point, or contradicts the ticket or its authorities is not completed by guessing: record it as `## Blocked evidence` and return it to the Review owner who published it. A defective schedule still returns to the planning owner who adopted it.

The executor consumes the resolution mechanically: it runs the published checks once, never selects, narrows, extends, or regroups them, and never judges whether an earlier result is reusable. Changing acceptance behavior, an observation method, the write set, or the verification strategy stays on the existing design-return or repair path.

## Diagnostics

- `warning`: work can proceed with a named risk; strict policy may filter it.
- `gap`: a required decision or feasible observation method is missing; normal frontier excludes affected work, while an explicit override may include it without hiding the fact.
- `blocker`: a DAG edge or external fact prevents work; override cannot make it executable.

Readiness is derived from current files and DAG facts. Never persist `design-ready`, `execution-ready`, or a comparable workflow phase.

An `open_items` entry names one unresolved fact, explanation anchor, severity, and affected tickets or authority areas. A persistent waiver matches one diagnostic and exact target, records a reason, and retains the original diagnostic. Blanket skips are invalid.

## Information value

Every retained statement contributes a fact, requirement, decision, constraint, action, verification method, unknown, or evidence. Delete template filler, implementation commonplaces, exploration that changed no decision, repeated upstream prose, and synonymous headings. Keep `MUST NOT` only for a concrete failure path and place the positive target behavior beside it.

## Source intake and semantic rewrite

External material is evidence and candidate input, not replacement authority. Classify retained content as source fact, requirement candidate, design decision, delivery/verification evidence, or unknown/conflict; preserve a human-readable file-and-heading location for each retained fact. Discard duplicated history and template text rather than carrying it forward.

Requirement authority owns accepted outcomes, scope, scenarios, constraints, and terminology. Solution design owns accepted responsibility, interface, seam, flow, migration, and verification decisions. Keep completed work as evidence or source fact. Preserve the source's validity unless the owner explicitly changes it.

Write in the requested target language by restating the settled meaning, not translating sentences. Preserve code identifiers and established glossary terms. Name a new concept once in the target language and use that name consistently. A requirement paragraph carries an outcome, scope, scenario, or constraint; a design paragraph carries responsibility, caller, seam information, a relevant boundary, or a verification method.
