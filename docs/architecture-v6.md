# FlowForge v6 Architecture Specification

> Status: Approved baseline for v6 implementation (M1–M4).
> Strategy: **Subtraction-first + Orca-native** — preserve the deterministic Go core, eliminate heavy Markdown/CLI ceremony, and move scheduling, verification, and guardrails into 0-token Go code.

## 1. Engineering Goals

- **Multi-subscription optimization**: Primary bottleneck is scarce coordinator reasoning model quota (`agy Neon / Carbon`), while other paid subscriptions (`Codex`, `PI`, etc.) execute work. FlowForge v6 maximizes throughput by keeping coordinators strictly on high-leverage decisions (Align, Design, Plan, escalation adjudication, physical acceptance) and offloading execution through deterministic Go orchestration.
- **Two-layer flat topology**:
  - **Outer layer (Go CLI + Orca)**: coarse-grained, cross-subscription, cross-host dispatch with isolated Git worktrees.
  - **Inner layer (native subagents)**: fine-grained execution inside a worker's own subscription (low coordination overhead).
  - No 3–4 layer LLM coordinator chains running deterministic DAG loops.
- **Separation of contract and logs**:
  - Proposals and tickets are **immutable-path, concise contracts** (2–4 KiB per ticket, read-only during execution).
  - Transient runtime logs, retries, dispatch IDs, and circuit-breaker states live under `.flowforge/runs/<proposal-id>/` (gitignored).
  - Cross-host / PR-reviewable audit summaries live in `<proposal>/EVIDENCE.md` (≤ 5 KiB, auto-generated and committed to Git).

---

## 2. Five-Layer Architecture

| Layer | Responsibility | Key Packages / Assets |
|---|---|---|
| **L1 · Slim Skills & Templates** | Human/coordinator workflow guidance for Align, Design, Plan, Implement, Review + 4 optional specialists (`diagnose`, `roadmap`, `triage`, `research`) | `assets/skills/` (≤ 38 KiB), `assets/subagents/` (4 inner roles), `assets/AGENTS.md` |
| **L2 · Immutable Contract & DAG Engine** | Immutable proposal storage, YAML-driven Ticket v6 contract, Tarjan cycle detection, parallel frontier, `write_set` overlap detection, 8–10 hard checks | `internal/tracker` |
| **L3 · Brief Compiler & Capability Router** | Compiles self-contained execution/review briefs (`<2 KiB` envelope + ticket) and resolves `capability → (env, agent, model, effort, worktree, limits, fallback)` | `internal/brief`, `internal/config` |
| **L4 · Zero-Token Orca Orchestrator** | Dual-mode deterministic loop (`MacBook` live or `NUC` unattended Full Handoff): dispatch, wait, infra/429 handling, Verify → Review → Rebase+Re-verify gates, evidence summary | `internal/orca`, `internal/orchestrator` |
| **L5 · Deterministic Gate & Breaker** | Direct command execution, log persistence, fail-closed `git_guard` (`write_set` + `protected_tests` across dirty + committed diff), SHA-256 tree-fingerprint breaker | `internal/verify` |

---

## 3. Immutable Proposal Storage & Multi-Maintainer Governance

Physical path **never changes** across status transitions (eliminates broken external links and removes `link_rewrite.go`):

```text
<docs_dir>/proposals/
├── INDEX.md                                   # Auto-generated multi-view index (Active / Module / Owner / Historical)
└── <YYYY>/<MM>/<slug>/
    ├── README.md                              # YAML frontmatter metadata + concise summary (single source of truth)
    ├── requirements.md                        # Optional (standard proposals; carries revision: N)
    ├── design.md                              # Optional (standard proposals; carries revision: N)
    ├── EVIDENCE.md                            # Auto-generated Git-tracked summary (≤ 5 KiB)
    └── tickets/
        ├── 01-example-slice.md                # Self-contained YAML + concise Markdown contract
        └── 02-real-env-stage-check.md
```

- **Two adaptive shapes**:
  - `standard`: `README.md` + `requirements.md` + `design.md` + `tickets/*.md`.
  - `compact`: `README.md` + `tickets/01-*.md` (small fixes, single-ticket changes).
- **Proposal statuses**: `draft | active | paused | completed | cancelled | superseded`.
- **Proposal phases**: `align | design | plan | implementing | verifying | done`.
- **Runtime modes**: `external` (default; requires at least one `real-auto` or `local-physical` verification ticket before marking `completed`) vs `internal` (requires `runtime_exempt_reason`).
- **Default scoping**: `frontier` and `check` scan only `status: active` proposals by default (pass `--all` to include historical proposals).
- **CLI surface**: `flowforge proposal new | list | show | set | index`.

---

## 4. Preserved & Upgraded v5 Mechanisms

### 4.1 Adaptive Project Standards Extraction (`standards.guide`)
Retained across all three stages without fragile prose regex gates:
1. **Align**: reads `standards.guide` (default `<docs_dir>/agents/standards.md`) and detects optional frontend slots manifest; records applicable standards and `frontend_scope`.
2. **Design**: constrains alternatives against applicable standards and distills locally relevant `must` / `must not` clauses into `## Standards clauses`.
3. **Plan → Ticket**: transcribes applicable clauses into the ticket's `## Constraints & Standards` and stamps `standards_checked: true` in YAML frontmatter.

### 4.2 Single-Document Self-Contained Ticket (2–4 KiB, Read-Only During Execution)
An executing worker reads one document containing everything needed for the task:
- **YAML frontmatter**: `id`, `title`, `status`, `blocked_by`, `capability`, `mode` (`guided` | `autonomous`), `verify_env` (`auto` | `real-auto` | `local-physical`), `standards_checked`, `design_rev`, `ticket_rev`, `repair_of`, `repaired_by`, `superseded_by`, `blocked_reason`, `write_set`, `protected_tests`, `verify_cmd`, `commit_sha`, `verified_at`.
- **Body sections**: `## Goal`, `## Context & Verified Contracts`, `## Changes`, `## Constraints & Standards`, `## Scenarios & Expected Tests`, `## Verification`.
- No `Implementation note` / `Review rounds` / command output logs are appended into the ticket body during execution. Only terminal metadata (`status`, `commit_sha`, `verified_at`, `repaired_by`, `blocked_by`) is updated by Go commands.

### 4.3 Six Anti-Drift Hard Defenses
1. **Verified symbol coordinates**: `guided` tickets include verified `file:symbol` references populated during `flowforge-plan` (no separate `refine-ticket` stage).
2. **`write_set` enforcement**: Go runs `verify/git_guard` over the **union** of `git status --porcelain -z -uall` and `git diff --name-only -z <base_sha>..HEAD`. Out-of-write-set edits fail with exit code `4`.
3. **Per-ticket `protected_tests` guard**: Replaces host-specific `assets/pi/flowforge.ts`. Any edit to a path matching `protected_tests` fails verification across all hosts (`Codex`, `PI`, `Claude`, `agy`), even if covered by a broad `write_set` glob.
4. **Orchestrator-monopolized state transitions + SHA-256 circuit breaker**: Workers cannot close tickets or skip review. Consecutive identical failures with an unchanged Git tree fingerprint trip `verify/breaker` (exit code `3`).
5. **`Prior Failed Attempts` auto-injection**: Failures (command exit, log tail, guard violations, reviewer blockers) are stored in `.flowforge/runs/<id>/state.json` and automatically injected into the next attempt's brief.
6. **Capability routing + review cap**: Explicit `--model` and `--effort` flags are always passed to Orca `worker-start` (preventing silent drift to expensive defaults). Independent review is hard-capped at `max_rounds: 2` with anti-Goalpost-Moving clause anchoring.

---

## 5. Complete Ticket Lifecycle & 10 Exception Protocols

### Ticket Statuses
- `draft`: waiting on an unsettled `open_question` (non-executable, non-terminal).
- `open`: contract complete, eligible when DAG blockers are terminal.
- `in_progress` / `verifying`: owned by orchestrator (non-executable, non-terminal).
- `blocked`: hit breaker, write-set violation, human question, design return, or review cap.
- `pending_verify`: automated + static review passed; awaiting `local-physical` check (blocks dependents & proposal completion).
- `needs_repair`: already-`done` or `pending_verify` ticket requiring follow-up via `<id>-r<N>` repair ticket.
- Terminal: `done` (aliases `closed`/`resolved`), `superseded`, `cancelled` (alias `wontfix`).

### 10 Exception & Evolution Protocols
1. **Progressive Waves & Shape**: `compact` vs `standard` proposals; active unfinished tickets warned above `plan.max_active_tickets` (default `6`).
2. **Scoped Unknowns (`draft`)**: Unsettled questions keep only affected tickets in `draft` with `blocked_reason`; settled `open` tickets proceed concurrently.
3. **External Runtime Gate**: Proposals with `runtime: external` must include at least one `real-auto` or `local-physical` ticket before completion.
4. **Four-Branch Mid-Flight Change**:
   - *A. Local detail drift*: update ticket (`ticket_rev++`), reset counters, resume.
   - *B. Missing prerequisite*: pause ticket, insert new prerequisite ticket, add to `blocked_by`, resume after it merges.
   - *C. Defect in already-`done` ticket*: run `flowforge ticket repair <id> --blocks <downstream>`, transitioning `<id>` to `needs_repair` and spawning `<id>-r<N>`. Once `<id>-r<N>` reaches `done`, `<id>` heals back to `done`.
   - *D. Flawed design/requirement*: stop in-flight workers, update `design.md` (`revision++`), let `check`/`frontier` freeze all non-terminal tickets with `design_rev < design.revision` as `upstream-changed`, perform 4-way triage (bump `design_rev` / spawn repair-migration / revise unfinished / mark `superseded`), then `run --resume`.
5. **Pre-Merge Rebase + Post-Rebase Re-Verify**: When parallel disjoint-`write_set` workers race and integration branch advances, rebase before fast-forward and re-run `verify_cmd`. Abort and adapt on conflict/failure; integration branch stays green at every commit.
6. **Durable Cross-Host Evidence Split**: Transient state in `.flowforge/runs/` (gitignored) + compact `<proposal>/EVIDENCE.md` (committed to Git) + terminal YAML stamps on tickets.
7. **`pending_verify` Closure / Rejection Loop**:
   - `flowforge verify <ticket> --manual-pass --note "..."` → `done` + updates `EVIDENCE.md`.
   - `flowforge verify <ticket> --manual-fail --reason "..."` → `needs_repair` + spawns `<id>-r<N>`.
8. **Dual-Axis + Vision Frontend Review**: Regular tickets run one independent Reviewer worker (dual-axis `Standards` + `Spec` inside its own subscription). `capability: frontend` routes to `frontend_reviewer` (vision-capable) with screenshot checks. Round `>= 2` auto-defers non-blocking `[Low]` items.
9. **Infra / HTTP 429 Separation & Idempotent Resume**: `429`, rate limits, SSH/network errors, `agent_readiness`, and `runtime_timeout` are classified as `ErrKindInfra` — never penalized against `Attempt` or `Breaker`. Uses `Fallback` route if configured; otherwise enters `paused_infra` for hot subscription switch (`flowforge model-set use <backup> && flowforge run <proposal> --resume`).
10. **Human Adjudication CLI Exits**:
    - `flowforge ticket resolve <id> --accept-deferred --reason "..."`
    - `flowforge run <proposal> --resume --reset-ticket <id>`
    - `flowforge ticket repair <id> [--blocks ...] [--reason ...]`
    - Revise `design.md` (`revision++`) for design-level changes.

---

## 6. CLI Command Surface

- **Lifecycle & Query**: `init [--orca] [--core-only]`, `sync [--core-only]`, `proposal (new|list|show|set|index)`, `ticket (repair|resolve)`, `status`, `frontier`, `check`
- **Compilation & Verification**: `brief`, `verify`
- **Routing & Orchestration**: `routing (show|check)`, `model-set (list|use|show)`, `run`, `handoff`
- **Maintenance**: `agents (deploy|remove|status)`, `config`, `upgrade`, `version`

### `flowforge verify` Exit Codes
- `0`: PASS (all commands exited 0, no guard violations)
- `1`: Usage / missing file / git-probe / I/O error
- `2`: Verification command exited non-zero (pre-breaker)
- `3`: Circuit breaker tripped or refused
- `4`: Dirty or committed files outside `write_set` or touching `protected_tests`

---

## 7. Implementation Milestones

- **M1**: Remove v5 bureaucracy, implement immutable `Proposal` & YAML `Ticket` v6, `write_set` overlap detection, 8–10 deterministic checks, standalone `verify` gate with `BaseSHA..HEAD` + `protected_tests` + `--manual-pass/--manual-fail`, `proposal`/`ticket`/`frontier`/`check`/`status` commands.
- **M2**: Slim `assets/skills/` (5 Core + 4 Optional + `_shared/CONTRACT.md`, ≤ 38 KiB), 4 inner `assets/subagents/`, slim `assets/AGENTS.md`, `internal/brief` + `flowforge brief`.
- **M3**: Cross-subscription `routing` config + `model_sets` overlay, `internal/orca` CLI adapter + `ErrKindInfra` classification, `flowforge routing`, `flowforge handoff`, `init --orca`.
- **M4**: `internal/orchestrator` state ledger, `<proposal>/EVIDENCE.md`, pre-merge rebase + re-verify, review verdict parser, `flowforge run`, 10-scenario fault-injection test suite, full build/test/sync smoke verification.
