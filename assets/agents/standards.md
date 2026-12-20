# Standards Extraction Guide

Define where this repository keeps its coding/architecture standards so `flowforge-align` and `flowforge-design` can extract only the rules relevant to each ticket.

## Where project standards live

- `CODING_STANDARDS.md` / `CONTRIBUTING.md` (if present)
- Architecture rules / ADRs (e.g. `docs/`, `<docs_dir>/adr/`)
- Optional frontend design-system manifest (`.agents/references/frontend/manifest.md`)

## How rules flow into v6 tickets

1. **Align**: locate applicable standard docs for the requirement's scope.
2. **Design**: distill locally applicable rules into `design.md` `## Standards clauses` as `- must / must not ... — [source](path#anchor)`.
3. **Plan**: copy applicable clauses into the ticket's `## Constraints & Standards` section and set `standards_checked: true` in YAML frontmatter.
