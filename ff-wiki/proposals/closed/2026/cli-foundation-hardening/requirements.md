---
flowforge:
  schema: 1
  role: requirement
  id: cli-foundation-hardening-requirements
  revision: 1
---
<a id="cli-foundation-hardening-requirements"></a>
# CLI 核心缺陷与安全边界止血

来源方向：[FlowForge 自治工程](../../../../roadmap/flowforge-self.md) — **CLI 核心缺陷与安全边界止血**

## 问题与证据

在 `v5.15.0` 审计与双机（MacBook / NUC）实战中，现行 CLI、受管资产与宿主编译链存在 8 项直接触发误拦、破坏脚本管道、丢失用户内容、泄露写权限或污染发版的实锤缺陷：

1. **规范标记契约冲突**：`flowforge-plan` / `flowforge-implement` 技能指引写作 `standards: none found`，但 CLI 仅接受 `standards: none found per guide`，导致按技能书写的合法票据在 `check`/`frontier` 被当作 `standards-marker-missing` blocker 拦截。
2. **CLI 输出流错位**：未绑定标准输出流，导致 `--json`、`--quiet`、`--pi-workflow` 等主输出全部写往 `stderr`（`stdout` 为 0 字节），破坏管道消费，且 `frontier --quiet` 将可执行路径与诊断混在同一流中。
3. **`AGENTS.md` 尾部用户内容被截断**：`init`/`upgrade` 刷新 `<!-- FLOWFORGE:START -->` 至 `<!-- FLOWFORGE:END -->` 区块时，丢弃结束标记之后的全部文本。
4. **`flowforge-frontend-reviewer` 只读边界失效与归属漂移**：该角色声明 `permission: review-read-only` 且明确不可编辑代码，但 PI 与 Codex 编译目标仅识别字面 `read-only`，导致其获得完整写权限；同时其正文仍保留已过时的「回传 `flowforge-reviewer` 聚合」描述，与当前「主会话为工作流 Owner」契约不一致。
5. **托管 `.gitignore` 遗漏与重复标记头**：`init`/`upgrade` 自动托管的每机产物列表缺少 `.flowforge/test-author-grants/` 与 `.flowforge/model-set.active`（导致测试授权目录反复污染下游仓库工作区）；后续版本新增托管条目时还会重复追加注释头。
6. **PI 扩展默认目录漂移**：`assets/pi/flowforge.ts` 在未配置 `docs_dir` 时的回退值仍为 `docs`，与 CLI 默认值 `ff-wiki` 不一致。
7. **配置保存丢字段、列表不对称与升级静默吞错**：`Config.Save()` 结构体缺失 `agents.disable_raw_script_model_guard`，任何写回配置的操作都会抹掉该配置；`config list` 遗漏已支持的 `journal.migrated`；`upgrade` 在受管资产部署失败时静默返回不报任何警告或错误。
8. **发版打包资产嵌套隐患**：`.goreleaser.yml` 的 `before.hooks` 执行 `cp -R assets internal/command/assets` 前未先清理目标目录，在已有该目录的工作区重复构建会产生 `internal/command/assets/assets/` 嵌套并打包陈旧嵌入资产。

## 可观察目标与验收行为

1. **无适用规范标记兼容并统一**：
   - CLI 规范门禁（票据 `Constraints` 与设计 `Standards clauses` 检查）同时接受 `standards: none found` 与 `standards: none found per guide`（大小写不敏感、容忍常规空白），两者均不再触发 `standards-marker-missing` 或 `standards-clauses-missing`。
   - 既有未声明规范标记的 Write-set 票据仍按原规则触发 blocker；`standards: pending` 仍按原规则触发 warning。
   - 受管技能与模板文档（`assets/skills/`、`assets/agents/standards.md`、`assets/agents/issue-tracker.md`）统一推荐简短写法 `standards: none found`，并在模板中说明旧写法继续兼容。
2. **CLI 输出流分离**：
   - 正常命令主输出（含 `check --json`、`frontier --json`、`frontier --quiet` 的就绪路径、`frontier --pi-workflow`、`agents status --json` 及常规文本输出）写往 `stdout`。
   - 警告、诊断提示与错误信息写往 `stderr`；`frontier --quiet` 在有警告或诊断时，`stdout` 仅包含就绪票据路径，不包含诊断文本。
3. **`AGENTS.md` 受管区块安全更新**：
   - 当 `AGENTS.md` 在 `<!-- FLOWFORGE:START -->` 之前和 `<!-- FLOWFORGE:END -->` 之后均有用户内容时，执行 `init`/`upgrade` 仅替换标记之间的受管内容，前后用户内容完整保留。
   - 当文件不存在、或存在但无标记时，保持现有新建/追加语义不变。
4. **`flowforge-frontend-reviewer` 只读权限生效且归属一致**：
   - 编译为 PI 与 Codex 产物时，`flowforge-frontend-reviewer` 获得与其他只读审查角色等价的只读工具/沙箱限制（PI 仅保留只读工具白名单、Codex 为 `sandbox_mode = "read-only"`）。
   - `assets/subagents/flowforge-frontend-reviewer.md` 正文同步为当前「主会话为工作流 Owner、只读叶子返回带引用发现」契约，不再声称回传给 `flowforge-reviewer` 聚合。
   - 同步更新 `ff-wiki/CONTEXT.md` 中 `Permission label` 词条，使词汇表与实际只读编译语义一致。
5. **托管 `.gitignore` 完整且幂等无重复头**：
   - 托管每机产物清单新增 `.flowforge/test-author-grants/` 与 `.flowforge/model-set.active`，保持 `.flowforge/config.yaml` 单文件忽略（不整目录忽略 `.flowforge/`，以便 `.flowforge/subagents/` 可入库）。
   - 对已包含受管注释头的 `.gitignore` 追加新增条目时，不重复写入 `# flowforge: managed deploy artifacts (per-machine)` 注释头；已存在条目不重复追加，用户既有内容保持原样。
6. **PI 扩展默认 `docs_dir` 对齐**：
   - 当 `.flowforge/config.yaml` 缺失或未声明 `docs_dir` 时，`assets/pi/flowforge.ts` 的 `readFlowForgeConfig` 默认返回 `ff-wiki`；显式配置 `docs_dir` 时仍以配置值为准。
7. **配置保存不丢字段、`config list` 对称、升级错误可见**：
   - `Config.Save()` 往返保存时完整保留 `agents.disable_raw_script_model_guard`（true/false 语义正确）。
   - `flowforge config list` 包含 `journal.migrated`，与 `config get/set` 支持键集合一致。
   - `flowforge upgrade` 中受管资产同步失败时向 `stderr` 输出明确警告/错误信息，不再静默返回。
8. **发版钩子防资产嵌套**：
   - `.goreleaser.yml` 在复制 `assets` 到 `internal/command/assets` 前先清理目标目录，确保本地或 CI 重复执行时不会产生嵌套目录或残留旧嵌入资产。

## 范围边界（Out of Scope）

以下事项明确**不纳入**本提案，留待后续路线图节点独立推进：

- `Config.Save()` 的 YAML AST 节点级注释保真与未知字段保留（本提案仅补齐缺失字段与 `config list` 对称性）。
- `init --force` 空参数处理以及 `agents deploy` / `cleanupRemovedSkillDirs` 自动清理废弃内置角色或废弃子文件。
- 归档链接重写（`artifact:` 路径、跨年回修）、`journal init` 跳过 `closed/`、`roadmap.go` 英文/轻量提案解析与 `status` 视图排序/隐藏归档（归属后续节点「归档、Roadmap 与状态视图加固」）。
- 本仓历史 lint 债、`parser-prototype/*.throwaway.go`、`docs/` 24 处死链与 `ff-wiki/agents/standards.md` 狗粮化（归属后续节点「本仓工程卫生与文档对齐」）。
- 修改 Issue Schema 头规范或变更现有 CLI 参数签名。

## 代表性与边界场景

1. **旧票兼容与新票通行**：一张历史票写 `standards: none found per guide`、一张新票写 `standards: none found`，执行 `flowforge check` 两者均零 `standards-marker-missing`；一张 Write-set 票缺失标记仍报 blocker。
2. **管道消费验证**：执行 `flowforge check --json | jq .` 与 `flowforge frontier --quiet` 时，`stdout` 仅产出合法 JSON 或纯路径列表，诊断信息只出现在 `stderr`。
3. **`AGENTS.md` 三段结构**：文件含「顶部项目说明 + FlowForge 受管区块 + 底部团队补充说明」，多次执行受管区块刷新后，顶部与底部文本字节级保留，中间区块更新为最新版本。
4. **二次升级增量追加 `.gitignore`**：已有旧版托管块（含 8 条）的项目升级后，仅补齐 `.flowforge/test-author-grants/` 与 `.flowforge/model-set.active` 两条，且全文仅保留一个托管注释头。
5. **配置往返保存**：`.flowforge/config.yaml` 设置 `agents.disable_raw_script_model_guard: true` 后执行任意触发 `Config.Save()` 的命令（如 `config set`），重新读取配置该布尔值仍为 `true`。

## 识别到的适用项目规范（供 Solution Design 转换）

经核查 `ff-wiki/agents/standards.md`（当前为默认模板，本仓无独立 `CODING_STANDARDS.md` / `CONTRIBUTING.md`）及仓库级长期约束，本提案适用以下规范来源：

- `AGENTS.md#boundaries` 与 `AGENTS.md#Commands`：严禁向 `assets/` 写入本仓专用双机拓扑或本机路径；修改 `assets/` 后必须同步 `internal/command/assets/`（`make sync-assets`）并验证 `go test ./internal/...`；不变更 Issue Schema 头规范与 CLI 参数签名。
- `ff-wiki/adr/0002-deploy-artifact-localization-and-model-chain.md`：托管 `.gitignore` 必须保持对 `.flowforge/config.yaml` 及具体 per-machine 产物的精确忽略，不得整目录忽略 `.flowforge/`，以保留 `.flowforge/subagents/` 入库能力。
- `ff-wiki/CONTEXT.md#Glossary`：`Permission label` 词汇定义需与编译层对 `read-only` / `review-read-only` 的真实行为一致。
