# Issue Tracker: FlowForge v6

Proposals live at immutable paths: `<docs_dir>/proposals/<YYYY>/<MM>/<slug>/`. Never move directories when closing.

## Layout
- `README.md`: YAML metadata (`id`, `title`, `status`, `phase`, `module`, `owner`, `runtime`, `open_questions`, `created_at`, `updated_at`, `completed_at`, `superseded_by`).
- `requirements.md` / `design.md` (standard mode): carry YAML `revision: N`.
- `EVIDENCE.md`: auto-generated Git-tracked delivery summary (<= 5 KiB).
- `tickets/NN-<slug>.md`: self-contained YAML + Markdown execution contract (2–4 KiB, read-only during execution).

## Ticket Statuses
`draft` | `open` | `in_progress` | `verifying` | `blocked` | `pending_verify` | `needs_repair` | `done` | `superseded` | `cancelled`.

## Commands
- `flowforge proposal new|list|show|set|index`
- `flowforge ticket repair <id> [--blocks ...] [--reason ...]`
- `flowforge ticket resolve <id> --accept-deferred --reason "..."`
- `flowforge frontier` / `flowforge check` / `flowforge status`
- `flowforge brief <ticket> [--role implement|review]`
- `flowforge verify <ticket> [--workdir <dir>] [--base-sha <sha>] [--manual-pass --note ... | --manual-fail --reason ...]`
- `flowforge routing show|check` / `flowforge run <proposal>` / `flowforge handoff <proposal> --on <env>`

Schema details: `.agents/skills/_shared/CONTRACT.md`.
