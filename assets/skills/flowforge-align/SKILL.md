---
name: flowforge-align
description: Clarify requirement truth (goal, scope, observable outcomes, scenarios, constraints, terms, applicable standards) before solution design. Use when requirements are unsettled or external docs/PRDs need fact extraction.
---

# Align Requirements

Own **what** and **why** — never choose modules, interfaces, seams, or ticket slices.

Schema reference: [CONTRACT.md](../_shared/CONTRACT.md).

## Process

1. **Locate or create proposal**: check `<docs_dir>/proposals/` with `flowforge proposal list`. Create a new one via `flowforge proposal new <slug> --module <mod> [--compact] [--runtime external|internal --exempt-reason "..."]` only once accepted facts exist.
2. **Intake external material as candidate facts**: when starting from a PRD, brief, or old notes, classify claims as *confirmed fact*, *requirement candidate*, *conflict*, or *unknown* with source location. Never blindly copy stale prose as authority.
3. **Resolve repo facts before asking**: inspect existing code, configs, and behavior first. Ask the user only for product intent, trade-offs, or external constraints the repo cannot answer.
4. **Identify applicable standards**: read `standards.guide` (default `<docs_dir>/agents/standards.md`) and check whether a frontend slots manifest (`.agents/references/frontend/manifest.md`) exists. List applicable standard docs; mark `frontend_scope` if UI is touched. Do not copy full standard documents.
5. **Work unsettled decisions**: clarify observable outcomes, in-scope / out-of-scope boundaries, key happy/boundary/failure scenarios, and terms (keep glossary in `CONTEXT.md` concise).
6. **Persist immediately**:
   - Standard proposals: update `requirements.md` (increment YAML `revision:` only when meaning changes).
   - Compact proposals: record summary and criteria directly in `README.md`.
   - Record unresolved items under `open_questions` in `README.md` so only affected tickets stay `draft`.
7. **Hand off**:
   - Seam/module/migration/verification decisions → `flowforge-design`.
   - Clear reuse of an existing seam → `flowforge-plan` (compact ticket).
   - Missing primary-source facts → `flowforge-research`.

## Completion

Report accepted decisions, updated file/revision, applicable standards, any remaining `open_questions`, and the next step in plain language.
