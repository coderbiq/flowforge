---
name: flowforge-implement
description: Execute one self-contained v6 ticket cleanly within its write_set and protected_tests using TDD, run deterministic verification, and commit without mutating ticket logs.
---

# Implement One Ticket

Execute strictly from the assigned ticket (or compiled brief from `flowforge brief`). Do not widen scope or invent architecture.

## Rules

1. **Modes**:
   - `guided`: follow exact coordinates and changes mechanically. If a symbol moved, a requirement contradicts reality, or a fix needs changes outside `write_set`, stop immediately and report `BLOCKED: <reason>`.
   - `autonomous`: own TDD red-green-refactor inside the ticket's seam and acceptance criteria.
2. **Respect boundaries**:
   - Modify **only** paths covered by `write_set`.
   - **Never** edit, delete, or weaken assertions in `protected_tests`.
   - Do **not** append implementation notes, logs, or review history into the ticket markdown.
3. **TDD & verification**:
   - Write/update allowed tests to prove both the happy path and the stated failure/boundary scenario.
   - Run `flowforge verify <ticket> [--base-sha <sha>]` (or the ticket's `verify_cmd`).
   - Retry a failing command at most 2 times with a concrete code change; stop on breaker trip (exit 3) or guard violation (exit 4).
4. **Commit & hand back**:
   - Commit changes cleanly on the assigned branch before returning (in multi-git workspaces, commit inside the ticket's target Git checkout repo, not the outer shell repo).
   - Do **not** mark the ticket `done` in `guided` mode or when run by `flowforge run` — the Go orchestrator owns verification gates, independent review, rebase, and closeout.
   - Return a concise summary: status (`COMPLETED` or `BLOCKED`), commit SHA, commands run + exit codes, and any blocker.
