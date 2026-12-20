## FlowForge v6 Workflow

FlowForge uses immutable Markdown contracts (`<docs_dir>/proposals/<YYYY>/<MM>/<slug>/`) plus deterministic Go orchestration and verification gates.

### Core Skills
| Phase | Skill | Responsibility |
|---|---|---|
| Align | `flowforge-align` | Clarify outcomes, scope, scenarios, `open_questions`, and locate applicable project standards |
| Design | `flowforge-design` | Modules, seams, runtime probe (`external`/`internal`), `## Standards clauses`, `revision` |
| Plan | `flowforge-plan` | Progressive waves (<= 6 active), self-contained v6 tickets (`write_set`, `protected_tests`, `verify_cmd`) |
| Implement | `flowforge-implement` | Execute within `write_set`, keep `protected_tests` untouched, verify, commit |
| Review | `flowforge-review` | Read-only fixed-commit review (Standards + Spec + Visual), anti-Goalpost-Moving JSON verdict |

Optional skills: `flowforge-diagnose`, `flowforge-roadmap`, `flowforge-triage`, `flowforge-research`.

### Key CLI Commands
- Proposals: `flowforge proposal new|list|show|set|index`
- Tickets: `flowforge ticket repair|resolve`
- Graph & checks: `flowforge status`, `flowforge frontier`, `flowforge check`
- Execution & gates: `flowforge brief <ticket>`, `flowforge verify <ticket> [--base-sha <sha>] [--manual-pass|--manual-fail]`
- Routing & Orca: `flowforge routing show|check`, `flowforge model-set list|use|show`, `flowforge run <proposal>`, `flowforge handoff <proposal> --on <env>`

### Operating Rules
- Keep tickets concise and read-only during execution; never append logs or review prose into ticket files.
- Never touch files outside `write_set` or weaken `protected_tests`.
- Prefer deterministic orchestration (`flowforge run`) over multi-layer LLM coordinator loops.
- When `design.md` `revision` advances, triage all `upstream-changed` tickets before resuming execution.
- Per-machine files (`.flowforge/config.yaml`, `.flowforge/model-set.active`, `.flowforge/runs/`, `.agents/`, `.claude/agents/`, `.codex/agents/`, `.opencode/agent/`, `.pi/agents/`) stay gitignored.
