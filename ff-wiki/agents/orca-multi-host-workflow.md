# Orca 双机协作与长时执行指南（MacBook ↔ NUC）

本文定义 FlowForge 仓库自身开发在 **本地 MacBook（分析/设计/规划/桌面 GUI 验收与发版决策）** 与 **远程 NUC / fnOS `10.11.12.20`（长时间后台执行/全量 Go 测试与 Lint/跨平台编译）** 之间基于 Orca 进行协作、交接与环境切换的标准工作流、配置机制与运维手册。简明强制约束已同步沉淀在仓库根 [AGENTS.md](../../AGENTS.md)。

> **边界说明**：本文件与仓库根 `AGENTS.md` 中的双机主机拓扑、路径与 Repo ID 仅作用于本仓库自身的开发协作，**严禁**写入 `assets/AGENTS.md`（后者是部署到其他用户项目的通用模板）。

---

## 一、环境拓扑与职责分工

```text
MacBook (本地 Desktop App · GUI/桌面验收/发版决策)        NUC / fnOS 10.11.12.20 (headless orca serve)
├── 需求对齐 (/flowforge-align)                         ├── 长时间批跑 (/flowforge-implement / TDD / Review)
├── 方案设计 (/flowforge-solution-design)               ├── 全量 Go 测试 (go test ./internal/...)
├── 切票与 Roadmap (/flowforge-plan / -roadmap)         ├── 静态检查 (golangci-lint run ./...)
├── 桌面端 ui/card-viewer GUI 视觉验收                  ├── 跨平台构建验证 (make build / scripts/build.sh)
└── 最终 Review 合并与打 Tag 发版                       └── 独立隔离 worktree 过夜执行（不依赖 MacBook 在线）
             │                                                     ▲
             └──── GitHub origin (单一真相源) + Orca 双向配对 ──────┘
                   MacBook 侧用 --environment NUC / --on NUC
                   NUC 侧用     --environment MacBook / --on MacBook
```

### 主机元数据表

| 属性 | MacBook（本地） | NUC（fnOS `10.11.12.20`） |
|---|---|---|
| 对端 Orca Selector | `MacBook` | `NUC`（Endpoint `ws://10.11.12.20:6768`） |
| 仓库路径 | `/Users/qiangbi/develop/projects/Syl/tangram/flowforge` | `/vol3/1000/develop/flowforge` |
| Orca Project ID | `github:coderbiq/flowforge` | `github:coderbiq/flowforge` |
| Orca Repo ID | `410de0de-89a0-4e5b-8123-54e2f0c24eaa` | `362ff5b9-3acf-4b57-819d-a8a6492679cf` |
| 可用 Agent CLI | `pi`（默认）、`claude`、`codex`、`opencode`、`opencode2`、`antigravity` | `pi`（默认）、`claude`、`claude-agent-teams`、`codex`、`opencode`、`opencode2`（**无 `antigravity`**） |
| 工具链与独有能力 | Go (`darwin/arm64`)、Orca Desktop 内置浏览器、Wails `ui/card-viewer` 桌面运行环境 | Go (`linux/amd64`)、已安装 `golangci-lint`、24/7 不休眠 headless runtime |

> **关键坑位**：在 MacBook 用 `antigravity` 往 NUC 派单时，**必须显式指定 NUC 已安装的 `--agent`**（如 `pi`/`codex`/`claude`）。`worker-start` 启动前不校验远程 CLI 是否安装，缺 CLI 会静默超时为 `agent_readiness` 失败。

---

## 二、两种 Orca 跨机协作模式选型

Orca 提供两套不同的跨机原语，需按**在线时长**和**控制权归属**严格区分：

| 维度 | 模式 A：Full Handoff（完全交接） | 模式 B：Supervised Orchestration（本地编排远程 Worker） |
|---|---|---|
| **典型场景** | 本地定稿设计/切票后交给 NUC **长时间/过夜执行**；随后 MacBook 合盖休眠或切换其他需求 | MacBook **持续在线**，本地主会话当 Coordinator，把耗时的单票实现/全量测试/`golangci-lint` 派给 NUC 并等待回传汇总 |
| **控制权与 Run 位置** | 控制权完全移交给 NUC 侧主会话，NUC 自主编排本机 subagent 跑完并 push | Run 与信箱驻留在 MacBook，NUC worker 通过 `ask`/`worker_done` 唤醒本地 |
| **MacBook 休眠影响** | **零影响**，NUC 常驻 headless runtime 持续跑完 | 会阻塞 `ask`/`worker_done` 回调直到 MacBook 唤醒 |
| **推荐命令** | `./scripts/orca-sync.sh handoff-nuc <slug>`（或 `orca agent launch --environment NUC` / `orca worktree create --environment NUC` / `orca orchestration send --on NUC --type handoff`） | `orca orchestration worker-start --on NUC --repo id:362ff5b9-3acf-4b57-819d-a8a6492679cf --worktree new-child --agent pi --spec-file <file>` |

### 三条跨机通信铁律

1. **给对端运行中的 Agent 发消息必须用 `--on <NUC|MacBook>`**：`orca orchestration send --on NUC --to <handle> --type handoff|question|dispatch --subject "..." --body-file <file>`。严禁使用 `--environment NUC` 发消息（回信不会路由回本机信箱），严禁用 `orca terminal send` 往 Agent 终端灌文本。
2. **远程托管 Worker 只按 `dispatch:<id>` 管理**：查看输出用 `orca orchestration worker-read --dispatch <id>`，追问/纠偏用 `orca orchestration send --to dispatch:<id>`，**禁止**用 `orca terminal close` 强杀远程 worker。
3. **跨机查历史对话用 `orca search`**：两端均已启用 Agent Session History，切环境后需确认对端某次执行细节时，可直接执行：
   ```bash
   orca search "<关键词或票号>" --environment NUC --json
   orca search "<关键词或票号>" --environment MacBook --json
   ```

---

## 三、端到端协作工作流（Runbook）

### 阶段 1：MacBook 本地分析、设计与规划

1. 在本地工作区与用户完成需求对齐（`/flowforge-align`）、方案设计（`/flowforge-solution-design`）、切票（`/flowforge-plan`）或 Roadmap 拆解（`/flowforge-roadmap`）。
2. 将全部权威产物（`ff-wiki/proposals/<slug>/requirements.md`、`design.md`、`issues/*.md`、`journal.md` 及同步修改的 `docs/`）提交并推送到 `origin`：
   ```bash
   git add -A && git commit -m "<slug>: 完成需求设计与切票" && git push
   make sync-check
   ```
   确认输出 `闸门通过`（工作区干净、本地与 `origin/<branch>` 0 ahead / 0 behind）。

### 阶段 2：切换至 NUC 长时间执行

**方式 1：单线接力（复用 NUC 主工作区 `main`，MacBook 期间不改 `main`）**

```bash
# 先 dry-run 预览交接 brief 与命令
./scripts/orca-sync.sh handoff-nuc <proposal-slug> --agent pi --worktree main --dry-run

# 确认无误后正式交接（MacBook 可立即合盖或切换其他项目）
./scripts/orca-sync.sh handoff-nuc <proposal-slug> --agent pi --worktree main
```

**方式 2：隔离长跑 / 双机并行（在 NUC 创建独立分支与隔离 worktree，互不阻塞）**

```bash
./scripts/orca-sync.sh handoff-nuc <proposal-slug> \
  --agent pi \
  --worktree new \
  --branch feat/<proposal-slug> \
  --note "全部 ticket 完成后跑 go test 与 golangci-lint，并 push 到 feat/<proposal-slug>"
```

> 说明：`--worktree new` 会触发 Orca 在 NUC 新建 worktree 并自动执行仓库根 [orca.yaml](../../orca.yaml) 中配置的 [scripts/orca-worktree-setup.sh](../../scripts/orca-worktree-setup.sh)，自动复制本机 `.flowforge/config.yaml` 与 `.flowforge/model-set.active`、同步 `assets/` → `internal/command/assets/`（满足 `//go:embed all:assets`）、运行 `flowforge init && flowforge agents deploy` 并按需软链 `.env*`。

### 阶段 3：切回 MacBook 审查、合并与发版

1. **查看 NUC 执行进展或结果**：
   - 查看 NUC 侧会话摘要：`orca agent list --environment NUC --json` 或 `orca search "<proposal-slug>" --environment NUC --json`；
   - 查看远端分支与提交：`git fetch origin && git log --oneline origin/main..origin/feat/<proposal-slug>`。
2. **切入 MacBook**：
   - 单线接力（`main`）：确认本地干净后执行 `git pull --ff-only && make sync-assets && make sync-check`；
   - 隔离分支（`feat/<slug>`）：执行 `git fetch origin && git checkout feat/<proposal-slug> && make sync-assets` 做本地 Review / `ui/card-viewer` GUI 验收，验收通过后合入 `main` 并清理 NUC 侧已完成 worktree（`orca worktree rm --environment NUC --worktree ...`）。
3. **发版与双机 CLI 对齐**：若发布新版本 Tag，在 MacBook 与 NUC 均同步升级本机 `flowforge` 二进制并在各项目执行一次 `flowforge init && flowforge agents deploy`。

---

## 四、跨机交接（Handoff）铁律：为什么禁止使用 `/tmp`

`flowforge-handoff` skill 默认将临时交接文档写到本机 OS 临时目录（macOS `/var/folders/...` 或 `/tmp`），另一台机器无法读取。跨机切换必须遵循以下双层载体约定：

1. **持久状态层（Git 权威）**：需求/设计/票面/验收证据、以及跨机阶段交接摘要全部落盘在 `ff-wiki/proposals/<slug>/journal.md` 及票面中，随 `git push` 同步。
2. **即时指令层（Orca 通道）**：切出指令直接随 `--prompt` / `--body-file` / `--spec-file` 发送给对端 Agent，包含固定 5 要素：
   - `branch + commit SHA`（防对端在旧 HEAD 上开工）
   - `proposal slug + 目标范围`
   - `指定 agent 与 model-set`
   - `Git 写边界`（允许 commit/push 到哪个分支）
   - `完成定义与需回流 MacBook 验收的清单`

---

## 五、Worktree 自动初始化与 FlowForge 双机配置对齐

### 1. Orca Worktree Setup 钩子

- 仓库根配置：[orca.yaml](../../orca.yaml)（两端 repo `hookSettings.mode` 均为 `auto`、`setupRunPolicy` 为 `run-by-default`，新建 worktree 时自动生效）。
- 初始化脚本：[scripts/orca-worktree-setup.sh](../../scripts/orca-worktree-setup.sh)（幂等，跨 macOS / Linux），自动执行：
  1. 从主工作区（`$ORCA_ROOT_PATH`）复制 `.flowforge/config.yaml` 与 `.flowforge/model-set.active` 到新 worktree（复制而非软链，避免隔离工作区切换 `model-set` 影响主工作区，同时保留当前激活方案）；
  2. 若主工作区存在 `.env`、`.env.local`，按需建立只读软链；
  3. 同步 `assets/` → `internal/command/assets/`（该目录位于 `.gitignore`，缺失或滞后会导致 `//go:embed all:assets` 在 `go test ./internal/...` 中失败）；
  4. 调用 `flowforge init && flowforge agents deploy` 生成 `.agents/`、`.pi/`、`.claude/`、`.codex/`、`.opencode/`，确保新 worktree 开箱即具备完整 FlowForge subagent 与 skill。

### 2. FlowForge 双机配置基线

`.flowforge/config.yaml` 与 `.flowforge/model-set.active` 属于 per-machine 文件（在 `.gitignore` 中，不随 Git 同步）。仓库提供基线模板 [scripts/flowforge-config.example.yaml](../../scripts/flowforge-config.example.yaml)，务必遵循：

- 两台机器的 `docs_dir` **必须统一为 `ff-wiki`**（切勿误配成 `docs`，否则 `flowforge init` 会在公开文档目录 `docs/` 下误生成 `docs/agents/` 与 `docs/CONTEXT.md`）；
- 两台机器保持 `flowforge version` 一致（当前基线 `5.15.0`）；
- 在 NUC 切入长耗时任务前，可用 `flowforge model-set show` 确认当前激活的 provider 方案（如双机主力方案 `magpie`），防止长跑中途命中不可用通道或限额；
- 更新 `.flowforge/config.yaml` 后务必在对应机器执行一次 `flowforge agents deploy`（升级 FlowForge CLI 版本后补跑一次 `flowforge init && flowforge agents deploy`）。

---

## 六、NUC 定期运维体检清单

以下检查需**在 NUC 本机终端**直接运行（注：`orca vm env doctor` 仅检查执行机本地目录，从 MacBook 加 `--environment NUC` 不会检查 NUC 磁盘与 git）：

```bash
# 1. NUC 本地环境自检（git fetch/push、go 工具链、agent 登录态、setup 脚本、磁盘空间）
cd /vol3/1000/develop/flowforge
orca vm env doctor --run-setup --json

# 2. 核对 Orca Agent 状态钩子是否启用
orca agent hooks status --json

# 3. 核对 FlowForge 版本、docs_dir 与激活的模型方案
flowforge version && flowforge model-set show

# 4. 对齐工作区、嵌入式资产与远端同步状态
make sync-check
```

### 常见问题排查

| 现象 | 原因 | 处置 |
|---|---|---|
| NUC `worker-start` 超时报 `agent_readiness` | 传了 NUC 未安装的 agent（如 `antigravity`）或 CLI 未登录 | 改用 `--agent pi` / `codex` / `claude`，并在 NUC 本机跑 `orca vm env doctor` 确认登录态 |
| 新 worktree 或 `git pull` 后 `go test ./internal/command` 报 embed 缺失或资产不匹配 | `internal/command/assets/` 在 `.gitignore` 中，未同步最新 `assets/` | 执行 `make sync-assets`（新建 worktree 时由 `orca.yaml` 自动执行） |
| NUC 新 worktree 找不到 `/flowforge-*` skill 或 subagent | `flowforge init && flowforge agents deploy` 未运行或 `.flowforge/config.yaml` 缺失 | 确认新建 worktree 时使用了 `--setup run`，或进入该 worktree 手动执行 `bash scripts/orca-worktree-setup.sh` |
| `flowforge init` 在 `docs/` 下生成了 `agents/` 或 `CONTEXT.md` | 本机 `.flowforge/config.yaml` 中 `docs_dir` 被误配为 `docs` 而非 `ff-wiki` | 参照 `scripts/flowforge-config.example.yaml` 修正 `docs_dir: ff-wiki` 并重新 `flowforge init && flowforge agents deploy` |
| 跨机 `git pull --ff-only` 失败 | 双机同时往 `main` 提交或原端未 push | 改用 `make sync-check` 核对差异；并行工作一律用 `--worktree new` 走独立分支 |
| NUC Orca 长期落后 MacBook 桌面版 | headless `orca serve` 不支持自动更新 | 定期在 NUC 手动升级 `orca` 二进制以保持大版本及 federation 能力一致 |
