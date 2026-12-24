---
name: flowforge-plan
description: Slice settled requirements and design into progressive waves of self-contained v6 tickets with verified code coordinates, DAG dependencies, write sets, protected tests, and executable verification commands.
---

# Plan Progressive Waves & Self-Contained Tickets

Convert settled design into minimal, independently verifiable v6 tickets (`tickets/NN-<slug>.md`).

Schema reference: [CONTRACT.md](../_shared/CONTRACT.md).

## Process

1. **Progressive waves**: keep active unfinished tickets per proposal ≤ 6 (`plan.max_active_tickets`). Draft Wave 1 as the smallest real end-to-end slice; draft later waves after Wave 1 passes real verification.
2. **Verify coordinates first**: inspect the actual repo files and symbols before writing each ticket. For `mode: guided` tickets, fill exact `file:symbol` references so the executing worker needs only **one document** — zero guesswork.
3. **Draft each ticket (2–4 KiB, read-only during execution)**:
   - Frontmatter: `id`, `title`, `status` (`open`, or `draft` with `blocked_reason` if tied to an `open_question`), `blocked_by`, `capability`, `mode` (`guided` | `autonomous`), `verify_env` (`auto` | `real-auto` | `local-physical`), `standards_checked: true`, `design_rev`, `ticket_rev: 1`, `write_set`, `protected_tests`, `verify_cmd`.
   - Body sections: `## Goal`, `## Context & Verified Contracts`, `## Changes`, `## Constraints & Standards` (transcribe applicable `must`/`must not` clauses from `design.md`), `## Scenarios & Expected Tests` (happy path + failure/boundary counterexample), `## Verification`.
   - Keep `write_set` tight and disjoint across parallel tickets where possible. Put preset/contract tests that workers must not weaken in `protected_tests`.
   - Each ticket must target at most **one** Git repository; in multi-git workspaces, split cross-repo changes into separate tickets linked via `blocked_by`.
4. **Ensure real-runtime coverage**: if proposal `runtime: external`, include at least one `real-auto` or `local-physical` ticket.
5. **Validate DAG & contracts**: run `flowforge check` and `flowforge frontier`. Fix cycles, dangling refs, missing capabilities, and `upstream-changed` warnings before dispatching.

## Completion

Update proposal phase (`flowforge proposal set <id> --phase implementing`), summarize the wave DAG, parallelizable ready tickets, `write_set` overlaps (if any), and next dispatch command (`flowforge run <id>` or `flowforge handoff <id> --on <env>`).
