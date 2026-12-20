# FlowForge Agent 配置

> 本文档约束 Agent 如何在 FlowForge 本地优先 Issue Tracker & DAG 引擎体系下协作。

## Commands

- Build (当前平台): `make dev` 或 `go build -trimpath -o bin/flowforge ./cmd/flowforge`
- Build (所有平台): `make build` 或 `./scripts/build.sh <version> all`
- Test: `GOPROXY=https://goproxy.cn,direct go test -v ./internal/...`（若 `assets/` 有改动，先执行 `rm -rf internal/command/assets && cp -R assets internal/command/assets` 或 `make sync-assets`）
- Lint: `golangci-lint run ./...`（NUC 已安装；MacBook 若未安装可在 NUC 验证）
- Multi-host Orca: `make sync-check`（跨机切换闸门体检）、`./scripts/orca-sync.sh handoff-nuc <slug> [--worktree main|new] [--dry-run]`（Full Handoff 交接 NUC）

## 核心设计原则

1. **文件负责内容（零摩擦）**：
   - 所有 Spec、Ticket、Map 均直接通过 Markdown 文件读写（`<docs_dir>/proposals/`）。
   - 严禁设计通过 CLI 传大文本长文本的 API。
2. **CLI 负责图计算（高确定性）**：
   - 使用 `flowforge frontier` 获取无阻塞就绪任务队列。
   - 使用 `flowforge check` 进行 DAG 依赖与循环死锁检查。
3. **方法论原装集成**：
   - 采用成熟的敏捷工程方法论体系（`flowforge-*` 命名空间）。

## boundaries

- ✅ **Always**: 直接使用文件工具操作 `<docs_dir>/proposals/` 下的 Markdown；使用 `flowforge frontier` 校验执行顺序；变更后运行 `go test ./internal/...`；**任何 code review / 实施审查工作必须加载 `flowforge-review` SKILL 执行，不得自由格式 review**
- ⚠️ **Ask first**: 修改 Issue Schema 头规范、变更 CLI 接口签名
- 🚫 **Never**: 引入通过 CLI 传长文本的接口；在 `assets/` 中放不部署的内容（双机主机拓扑/本机路径只写在本仓库 `AGENTS.md` 与 `ff-wiki/agents/`，绝不写入 `assets/AGENTS.md`）

## 双机协作与 Orca 工作台约定（MacBook ↔ NUC）

完整操作手册、命令模板与排障见 [ff-wiki/agents/orca-multi-host-workflow.md](ff-wiki/agents/orca-multi-host-workflow.md)。

### 1. 主机拓扑与职责分工

| 主机 | Orca Selector（对端称呼） | 仓库路径 | Repo ID | 可用 Agent CLI | 推荐分工 |
|---|---|---|---|---|---|
| **MacBook（本地）** | `MacBook` | `/Users/qiangbi/develop/projects/Syl/tangram/flowforge` | `410de0de-89a0-4e5b-8123-54e2f0c24eaa` | `pi`（默认）、`claude`、`codex`、`opencode`、`opencode2`、`antigravity` | 需求对齐（`flowforge-align`）、方案设计（`flowforge-solution-design`）、切票规划（`flowforge-plan`）、Roadmap 规划（`flowforge-roadmap`）、桌面 GUI / `ui/card-viewer` 验收、最终审查与发版决策 |
| **NUC（fnOS `10.11.12.20`）** | `NUC` | `/vol3/1000/develop/flowforge` | `362ff5b9-3acf-4b57-819d-a8a6492679cf` | `pi`（默认）、`claude`、`claude-agent-teams`、`codex`、`opencode`、`opencode2`（**无 `antigravity`**） | 长时间/无人值守批量执行（`flowforge-implement` / TDD / Review）、全量 Go 测试与 `golangci-lint run ./...`（NUC 已预装）、全平台交叉编译验证（`make build`） |

> **关键约束**：从本地往 NUC 派单或启动会话时，**必须显式指定 NUC 已安装的 `--agent`**（默认用 `pi`，按需用 `codex` / `claude`），严禁将本地 `antigravity` 透传给 NUC。

### 2. 分支与 Worktree 策略

- **本地默认**：未经用户特别说明，本地不私建分支和 worktree，直接在当前工作区工作。
- **单线接力（同一时间仅一台机器写代码）**：可复用两端 `main` 主工作区，但严格遵守「单一写主权」——交接给对端后，原端禁止继续往 `main` 提交，直到对端收口并 `git pull --ff-only` 同步回来。
- **NUC 隔离长跑 / 双机并行**：经用户明确指令将需求交给 NUC 后台执行、或本地与 NUC 需同时推进不同工作时，**授权在 NUC 创建独立分支与隔离 worktree**（如 `feat/<proposal-slug>`），禁止双机并发改写 `main`。新 worktree 通过仓库根 `orca.yaml` 自动执行 `scripts/orca-worktree-setup.sh` 初始化 FlowForge（复制 `.flowforge/config.yaml` 与 `model-set.active`、同步 `internal/command/assets/`、执行 `flowforge init && flowforge agents deploy` 并按需软链 `.env*`）。

### 3. 跨机切换闸门（Git Sync & Handoff 协议）

- **切出前（Hand-off Out）**：
  1. 确认目标需求/设计/票面（`ff-wiki/proposals/<slug>/`）与代码已全部 `commit + push` 到 `origin`（可运行 `make sync-check` 或 `./scripts/orca-sync.sh sync-check` 校验）；
  2. **跨机交接禁止写本机 OS `/tmp`**（覆盖 `flowforge-handoff` 默认路径：持久上下文增量写入 `ff-wiki/proposals/<slug>/journal.md` 随 Git 推送，临时任务单通过 `--prompt` / `--body-file` / `--spec-file` 传入）；
  3. 交接指令必须包含 5 要素：`branch + commit SHA`、`proposal slug + 目标范围（ticket/阶段）`、`指定 agent 与 model-set`、`Git 动作边界（是否允许自动 commit/push）`、`完成定义与落盘产物`。
- **切入后（Hand-off In）**：
  1. 检查 `git status` 工作区干净；
  2. 执行 `git pull --ff-only`（独立分支则 `git fetch && git checkout <branch>`）；
  3. 核对当前 `HEAD` 与交接 SHA 一致；
  4. 若 `assets/` 有更新或 `internal/command/assets/` 缺失，先执行 `make sync-assets`（同步 `//go:embed` 资产）；
  5. 执行 `flowforge frontier` 确认可执行队列后再开工。

### 4. Orca 跨机协作模式与操作约束

- **长耗时 / 过夜 / MacBook 可能休眠** → 使用 **Full Handoff**（`./scripts/orca-sync.sh handoff-nuc <slug>`，或 `orca agent launch --environment NUC --agent pi --worktree <selector> --prompt "<brief>"`、`orca worktree create --environment NUC --repo id:362ff5b9-3acf-4b57-819d-a8a6492679cf --name <name> --no-parent --setup run --agent pi --prompt "<brief>"`、`orca orchestration send --on NUC --to <handle> --type handoff --body-file <file>`）：控制权完全交给 NUC 侧主会话，由 NUC 自主编排本机子代理完成并 push，不依赖 MacBook 保持在线。
- **短中程实时协同（MacBook 在线监看/汇总）** → 使用 **Supervised Orchestration**（`orca orchestration worker-start --on NUC --repo id:362ff5b9-3acf-4b57-819d-a8a6492679cf --worktree new-child|new-top-level --agent <pi|codex|claude> --spec-file <file>`）。
- **四条操作铁律**：
  1. 跨机给运行中的 Agent 发消息必须使用 `orca orchestration send --on <NUC|MacBook>`，**禁止**用 `--environment` 发消息（收不到回信）或用 `orca terminal send` 往 Agent 终端灌入文本；
  2. 远程托管 worker 仅通过 `dispatch:<id>` 通信与查看，**禁止**用 `orca terminal close` 强杀远程 worker；
  3. 本地普通临时终端保持「平级开 tab、用完即关」（确认工作落盘后 `orca terminal close --terminal <handle> --tab`），不留悬挂 tab；
  4. 需要回溯另一台机器的会话细节时，使用 `orca search "<关键词>" --environment <NUC|MacBook> --json`。

<!-- FLOWFORGE:START -->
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
<!-- FLOWFORGE:END -->
