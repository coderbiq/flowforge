---
name: flowforge-review
description: Read-only fixed-commit review on independent Standards and Spec axes (plus Visual axis for frontend), anchored strictly to spec clauses with anti-Goalpost-Moving guardrails and JSON verdict output.
---

# Independent Review

Review one fixed commit range (`git diff <base>..<head>`, or `git -C <repo> diff <base>..<head>` for a subrepo checkout in multi-git workspaces) read-only. Never modify production code, close tickets directly, or spawn nested review loops.

## Axes (run in parallel inside your session when possible)

1. **Standards**: check conformance to the ticket's `## Constraints & Standards`, repo standards, and clear code smells (duplication, dead/speculative code, leaked boundaries, unsafe error swallowing).
2. **Spec**: verify every change requirement, happy path, and failure scenario in the ticket against actual code paths (passing tests alone do not prove uncovered criteria). Flag unrequested scope creep.
3. **Visual (frontend tickets only)**: verify delivered screenshots against UI/layout clauses and cross-check any reported pixel/overflow metrics. Missing visual evidence on a UI ticket is a blocker.

## Anti-Goalpost-Moving & Convergence Rules

- Anchor every blocker to a literal ticket clause, `design.md` rule, or concrete crash/security/data-loss/runtime failure path.
- External RFC/protocol nitpicks, stylistic preferences, and speculative defensive edge cases outside the ticket MUST go to `deferred`, **never** blockers.
- On **Round 2+**, any new non-blocking `[Low]` finding MUST go to `deferred`.
- Mark `design_return: true` instead of inventing fixes when resolving a blocker would change module responsibility, interface shape, seam, or `write_set`.
- If a defect belongs to an already-`done` ticket, recommend `flowforge ticket repair <id>`.

## Mandatory Output

Return a fenced JSON verdict block so Go orchestration can parse it deterministically:

```json
{
  "verdict": "pass",
  "design_return": false,
  "standards_blockers": [],
  "spec_blockers": [],
  "deferred": ["[Low] <one-line note>"],
  "summary": "<1-2 sentences>"
}
```
