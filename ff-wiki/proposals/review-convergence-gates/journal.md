---
flowforge:
  schema: 1
  role: journal
  id: review-convergence-gates-journal
  events:
    - {round: 1, stage: align, action: done, ts: "2026-12-03T02:57:20Z", by: flowforge-align, artifacts: [requirements.md]}
    - {round: 1, stage: design, action: done, ts: "2026-12-03T02:57:20Z", by: flowforge-solution-design, artifacts: [design.md]}
    - {round: 1, stage: plan, action: done, ts: "2026-12-03T03:00:21Z", by: flowforge-plan, artifacts: [issues/01-cli-convergence-and-bloat-gates.md, issues/02-convergence-rules-and-plain-comms-assets.md]}
    - {round: 1, stage: review, action: done, ts: "2026-12-03T03:43:30Z", by: flowforge-review, artifacts: [issues/01-cli-convergence-and-bloat-gates.md]}
    - {round: 1, action: round-close, source: review, ts: "2026-12-03T03:43:30Z", by: flowforge-review}
    - {round: 1, stage: review, action: done, ts: "2026-12-03T04:11:29Z", by: flowforge-review, artifacts: [issues/02-convergence-rules-and-plain-comms-assets.md]}
    - {round: 1, action: round-close, source: review, ts: "2026-12-03T04:11:29Z", by: flowforge-review}
---
# Journal: review-convergence-gates

## 2026-12-03 — 跨机 Full Handoff 切入（MacBook → NUC）

- 执行位置：NUC 隔离 worktree `feat/review-convergence-gates`，基线 `origin/main @ 362596d`；切入时 `git status` 干净、`HEAD == 362596d`。
- `.flowforge/config.yaml` 与 `model-set.active` 复制后权限为 000，已 `chmod 600` 后执行 `flowforge init`（`docs_dir: ff-wiki`，active model-set `magpie`）；本机 CLI `v5.15.1-8-g6c92716`。
- `make sync-assets` 后 `diff -rq assets internal/command/assets` 退出码 0。
- `flowforge frontier`：票 01 READY；票 02 BLOCKED（Waiting on 01）。
- 基线固化（供终闸门零新增比对，日志见 `.flowforge/verify-logs/review-convergence-gates/lint-baseline-*-362596d.txt`）：`golangci-lint run ./cmd/... ./internal/...` 46 条历史诊断（errcheck/staticcheck/unused 等，分布在 update/、command/、subagent/ 等既有文件）；`go vet` 0 条；`flowforge check --dir ff-wiki/proposals --full` 基线 270 条 warning，其中不含 `review-round-cap` / `fix-change-sprawl` / `verification-artifact-bloat`。
- 约束确认：不修改仓库根 `.gitignore` 与根 `AGENTS.md`；票 02 只改 `assets/AGENTS.md`；所有改动严格留在票面 Write set 内。

## 2026-12-03 — 票 01 实施期主会话裁决（supervisor adjudication）

- **test-author grant**：implementer 写 `*_test.go` 被 FlowForge test guard 拦截（`protected test file … no test-author grant`）。按 `closed/2026/cost-aware-verification-planning/design/test-authority.md`「主会话签发、实际会话实例消费」路径，签发精确授权记录 `.flowforge/test-author-grants/<sessionId>.json`（gitignored，2 小时有效，仅票面 Write set 内 4 个测试文件）；不采用 `agents.disable_test_guard` 全局开关（设计权威明确否决）。implementer 曾用 bash heredoc 误写 `config_test.go` 一次，发现后已 `git checkout --` 完整回退。
- **`review-round-cap` 的 `Diagnostic.Area`**：票面 Verified contracts 与 design §1.2 原假定「Artifact + Code 即进入精确 waiver 匹配链」，但 `internal/tracker/catalog_semantics.go` `applyWaiver` 实际要求 `d.Area == w.Target`（`target: '*'`/空 均判 `invalid-waiver`）。裁决：沿用仓库既有语义（`Area` = 被消费的权威身份；先例 `upstream-changed` 的 Area = design id），将 `review-round-cap` / `fix-change-sprawl` 的 `Area` 绑定为票面 `consumes.design` 的 area anchor `cli-convergence-gates`，精确 waiver 写 `target: cli-convergence-gates`；`verification-artifact-bloat` 面向提案目录文件，Area 留空。该偏差记入票 01 Implementation note 并交 reviewer 复核。

## 2026-12-03 — 票 01 收口（closed @ dfbded2）

- 提交链：`ab5c85c`（Changes 1–4）→ `bf4f1a2`（Round 0/1 记录 + Fix Change 5）→ `29ef24a`（Fix 5 实现）→ `dfbded2`（Round 2 + Completion evidence + closed + journal 事件）。
- 审查：Round 0 收敛审计零 gap；Round 1 双轴——Standards 0 硬违规 / 4 Low，Spec 0 Critical-High-Medium / 2 Low；Fix Change 5（`max_fix_changes` 端到端断言 + `warning()` helper 复用）；Spec (c) 与 Standards ②③④ 记入 Deferred 并写明理由；Round 2 复审两项 RESOLVED、零新发现。本提案的「Low 不无限复审」规则首次用于自身：1 轮修复后收敛。
- 主会话事实更正：Round 0 驳回候选 #1 时引用的 `IsExecutable()` 前提错误（`artifact.Executable` 对 `issues/` 下所有票无条件为 true）；Spec 轴指出后经源码 + 实测确认实现正确（`needs-repair`/`claimed`/`ready-for-agent` 触发，`closed`/`wontfix`/`resolved` 静默），结论不变、理由已在票面更正。
- 验证：全量 `go test -count=1 ./internal/...` 6 包 ok / 0 FAIL；`go vet` 清洁；lint 用**干净 `GOLANGCI_LINT_CACHE`** 对基线与 HEAD 各跑一次，46/46 在 file+rule+message 级一致（热缓存下 errcheck 结果不稳定，已记录为终闸门比对方法）；本仓 `check --full` 270 条与基线逐行 IDENTICAL。
- 门禁自检：票 01 关闭后（2 个正整数轮次、1 条 Fix、含 `## Blocked evidence`）新门禁全部静默；票 02 解锁进入 READY。

## 流程教训（供后续派单）

- **test-author grant 握手**：grant 以子会话 `instanceId` 为键，而 `instanceId` 在每次 `session_start`（含 resume）时 `randomUUID()` 重掷，主会话分派前无法预知。正确做法：任务单内置「阶段 0 先报 `flowforge_test_authority` 回执 → 主会话签发 → 阶段 1 再写」两阶段握手，而不是分派前预签。票 01 Fix 批次因此产生一条 `## Blocked evidence`（已在票面标注 Resolved 保留为审计痕迹）。
- **只读审查员无 shell**：`flowforge-investigator` / `flowforge-reviewer*` 在本环境只有 read/grep/find/ls，无法跑 `git diff`；Write set 合规、lint 增量等需 shell 的核验项由主会话亲自收口。
- **`flowforge init` 会改写根 `AGENTS.md` 受管区块**：用本分支新构建的二进制（`go build -o bin/flowforge`）执行 `flowforge init` 以重新部署 skills 时，它把本提案 `assets/AGENTS.md` 新增的 `## Human-facing communication` 同步进了**仓库根** `AGENTS.md` 的 `FLOWFORGE:START/END` 区块（+10 行），触碰交接约束 (1)。已 `git checkout -- AGENTS.md` 立即回退，未进入任何 commit。教训：在本分支上不要用新二进制跑 `init`；部署版 `.agents/skills/` 与全局 CLI（基线版）内嵌的 assets 均为旧文案，审查/执行请以 `assets/` 源文件为准。根 `AGENTS.md` 的受管区块更新应随发版由 MacBook 侧 `flowforge init` 完成。
- **部署版 skill 滞后于 `assets/`**：`.agents/skills/` 来自 CLI 二进制的 `//go:embed`，全局 v5.15.1-8 内嵌旧 assets（`Deferred` 0 处），本分支 `5ba8f45` 构建版才有新文案（3 处）。这是预期的发版前状态，不是缺陷。
