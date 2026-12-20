---
name: flowforge-triage
description: Categorize and verify incoming bugs, issues, or external requests before creating a proposal or ticket.
---

# Triage Incoming Work

1. **Classify**: `bug` | `feature` | `chore` | `question` | `out-of-scope`.
2. **Verify against current code**: confirm whether the issue reproduces on `HEAD` and identify the affected module/owner.
3. **Request missing facts only once**: if non-reproducible, list the exact missing inputs (version, command, expected vs actual, log excerpt).
4. **Route**:
   - Confirmed small bug/chore → `flowforge proposal new <slug> --compact --module <mod>`
   - Non-trivial feature/change → `flowforge-align`
   - Duplicate/out-of-scope → record rationale and close
   - Hard root cause → `flowforge-diagnose`
