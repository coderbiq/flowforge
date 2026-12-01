#!/usr/bin/env bash
# FlowForge 双机协作辅助脚本（MacBook ↔ NUC）
# 详细协作约定见 ff-wiki/agents/orca-multi-host-workflow.md
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

# ── 双机协作常量（ff-wiki/agents/orca-multi-host-workflow.md）──
NUC_ORCA_ENV="NUC"
NUC_REPO_ID="362ff5b9-3acf-4b57-819d-a8a6492679cf"
NUC_MAIN_WORKTREE="id:${NUC_REPO_ID}::/vol3/1000/develop/flowforge"

GREEN='\033[0;32m'
YELLOW='\033[0;33m'
RED='\033[0;31m'
NC='\033[0m'

log_info() { echo -e "${GREEN}[INFO]${NC}  $*"; }
log_warn() { echo -e "${YELLOW}[WARN]${NC}  $*" >&2; }
log_err()  { echo -e "${RED}[ERR]${NC}   $*" >&2; }

sync_check() {
    local fetch_flag="${1:-fetch}"
    local ok=0
    local branch head_short head_full dirty_cnt ahead=0 behind=0

    branch="$(git -C "${REPO_ROOT}" rev-parse --abbrev-ref HEAD 2>/dev/null || echo 'DETACHED')"
    head_short="$(git -C "${REPO_ROOT}" rev-parse --short HEAD 2>/dev/null || echo '?')"
    head_full="$(git -C "${REPO_ROOT}" rev-parse HEAD 2>/dev/null || echo '?')"
    dirty_cnt="$(git -C "${REPO_ROOT}" status --porcelain 2>/dev/null | wc -l | tr -d ' ')"

    echo "── 双机跨环境切换闸门体检（flowforge）──"
    echo "宿主机        $(uname -s) ($(hostname -s 2>/dev/null || hostname))"
    echo "仓库路径      ${REPO_ROOT}"
    echo "当前分支      ${branch}"
    echo "HEAD          ${head_short} (${head_full})"

    if [ "${dirty_cnt}" -eq 0 ]; then
        echo "工作区        干净"
    else
        echo "工作区        ❌ 有 ${dirty_cnt} 项未提交变更"
        ok=1
    fi

    if [ "${fetch_flag}" != "--no-fetch" ]; then
        if git -C "${REPO_ROOT}" fetch --quiet origin 2>/dev/null; then
            if git -C "${REPO_ROOT}" rev-parse --verify "origin/${branch}" >/dev/null 2>&1; then
                read -r ahead behind < <(git -C "${REPO_ROOT}" rev-list --left-right --count "HEAD...origin/${branch}")
                if [ "${ahead}" -eq 0 ] && [ "${behind}" -eq 0 ]; then
                    echo "远端同步      ✅ 与 origin/${branch} 完全对齐"
                else
                    echo "远端同步      ❌ 领先 origin/${branch} ${ahead} 个提交，落后 ${behind} 个提交"
                    ok=1
                fi
            else
                echo "远端同步      ⚠️ 远端尚无 origin/${branch}（如需交接请先 git push -u origin ${branch}）"
                ok=1
            fi
        else
            echo "远端同步      ⚠️ git fetch origin 失败（网络或 SSH 异常）"
            ok=1
        fi
    fi

    if command -v go >/dev/null 2>&1; then
        local go_ver lint_note="未安装"
        go_ver="$(go version 2>/dev/null | awk '{print $3, $4}')"
        command -v golangci-lint >/dev/null 2>&1 && lint_note="已安装"
        echo "Go 工具链     ${go_ver} · golangci-lint: ${lint_note}"
    else
        echo "Go 工具链     未安装"
    fi

    if [ -d "${REPO_ROOT}/internal/command/assets" ]; then
        if diff -rq "${REPO_ROOT}/assets" "${REPO_ROOT}/internal/command/assets" >/dev/null 2>&1; then
            echo "Embed 资产    ✅ internal/command/assets 与 assets 同步"
        else
            echo "Embed 资产    ⚠️ internal/command/assets 滞后（建议执行 make sync-assets）"
        fi
    else
        echo "Embed 资产    ⚠️ internal/command/assets 缺失（建议执行 make sync-assets）"
    fi

    if command -v flowforge >/dev/null 2>&1; then
        echo "FlowForge     $(flowforge version 2>/dev/null | tr '\n' ' ')"
        if [ -f "${REPO_ROOT}/.flowforge/config.yaml" ]; then
            local docs_dir
            docs_dir="$(awk -F': *' '/^docs_dir:/{print $2; exit}' "${REPO_ROOT}/.flowforge/config.yaml" | tr -d "\"' \r")"
            if [ "${docs_dir}" = "ff-wiki" ]; then
                echo "Docs Dir      ✅ ${docs_dir}"
            else
                echo "Docs Dir      ⚠️ ${docs_dir:-未配置}（本仓库应为 ff-wiki，可参考 scripts/flowforge-config.example.yaml）"
            fi
        else
            echo "Docs Dir      ⚠️ 缺少 .flowforge/config.yaml"
        fi
        local ms
        ms="$(cd "${REPO_ROOT}" && flowforge model-set show 2>&1 | awk 'NR==1{print}' || true)"
        [ -n "${ms}" ] && echo "Model-Set     ${ms}"
    else
        echo "FlowForge     未安装"
    fi

    if command -v orca >/dev/null 2>&1; then
        local envs
        envs="$(orca environment list --json 2>/dev/null | python3 -c 'import sys,json; d=json.load(sys.stdin); print(", ".join(e["name"] for e in d.get("result",{}).get("environments",[])) or "无")' 2>/dev/null || echo '不可用')"
        echo "Orca 已配对   ${envs}"
    else
        echo "Orca CLI      未安装"
    fi

    if [ "${ok}" -eq 0 ]; then
        log_info "闸门通过：当前工作区干净且已与远端对齐，可安全切出/切入。"
    else
        log_warn "闸门未通过：请先提交并 push（或拉取远端更新）后再跨机交接。"
    fi
    return "${ok}"
}

handoff_nuc() {
    local slug=""
    local agent="pi"
    local wt_mode="main"
    local branch_name=""
    local note=""
    local dry_run=0

    while [ $# -gt 0 ]; do
        case "$1" in
            --agent)    agent="${2:-}"; shift 2 ;;
            --worktree) wt_mode="${2:-}"; shift 2 ;;
            --branch)   branch_name="${2:-}"; shift 2 ;;
            --note)     note="${2:-}"; shift 2 ;;
            --dry-run)  dry_run=1; shift ;;
            -h|--help)
                cat <<'EOF'
Usage: ./scripts/orca-sync.sh handoff-nuc <proposal-slug> [options]

将本地已完成分析/设计的 proposal 经 Orca Full Handoff 交接给 NUC 长时间执行（MacBook 休眠不影响）。

Options:
  --agent <pi|codex|claude>   NUC 执行使用的 agent（默认 pi；禁止 antigravity）
  --worktree <main|new>       main=复用 NUC 主工作区（单线接力）；new=在 NUC 新建隔离 worktree（默认 main）
  --branch <name>             仅 --worktree new 生效，指定新分支名（默认 feat/<slug>）
  --note "<text>"             追加给 NUC 的额外说明/验收约束
  --dry-run                   仅校验闸门并打印交接 brief 与待执行命令，不实际启动远程会话
EOF
                return 0
                ;;
            -*)
                log_err "未知参数：$1（运行 ./scripts/orca-sync.sh handoff-nuc --help 查看用法）"
                return 1
                ;;
            *)
                if [ -z "${slug}" ]; then
                    slug="$1"
                else
                    note="${note:+${note} }$1"
                fi
                shift
                ;;
        esac
    done

    if [ -z "${slug}" ]; then
        log_err "请指定 proposal-slug，例如：./scripts/orca-sync.sh handoff-nuc <proposal-slug>"
        return 1
    fi
    if [ ! -d "${REPO_ROOT}/ff-wiki/proposals/${slug}" ]; then
        local closed_hit=""
        closed_hit="$(find "${REPO_ROOT}/ff-wiki/proposals/closed" -maxdepth 2 -type d -name "${slug}" 2>/dev/null | head -n 1 || true)"
        if [ -n "${closed_hit}" ]; then
            log_err "proposal ${slug} 已归档于 ${closed_hit#${REPO_ROOT}/}，不可作为活跃交接目标（如需重开请先 flowforge proposal reopen）。"
        else
            log_err "未找到活跃 proposal 目录：ff-wiki/proposals/${slug}"
        fi
        return 1
    fi
    case "${agent}" in
        pi|codex|claude|opencode|opencode2) ;;
        *)
            log_err "不允许对 NUC 使用 --agent ${agent}（NUC 可用：pi / codex / claude / opencode / opencode2；无 antigravity）"
            return 1
            ;;
    esac
    if [ "${wt_mode}" != "main" ] && [ "${wt_mode}" != "new" ]; then
        log_err "--worktree 仅支持 main 或 new（收到：${wt_mode}）"
        return 1
    fi
    command -v orca >/dev/null 2>&1 || { log_err "缺少 orca CLI"; return 1; }

    # 1. 强闸门检查：未 push / 工作区脏一律拒绝交接
    sync_check || return 1

    local cur_branch head_full head_short target_branch wt_label
    cur_branch="$(git -C "${REPO_ROOT}" rev-parse --abbrev-ref HEAD)"
    head_full="$(git -C "${REPO_ROOT}" rev-parse HEAD)"
    head_short="$(git -C "${REPO_ROOT}" rev-parse --short HEAD)"
    target_branch="${branch_name:-feat/${slug}}"

    if [ "${wt_mode}" = "new" ]; then
        wt_label="NUC 隔离 worktree（分支 ${target_branch}，基线 origin/${cur_branch} @ ${head_short}）"
    else
        wt_label="NUC 主工作区（分支 ${cur_branch} @ ${head_short}）"
    fi

    local prompt=""
    IFS= read -r -d '' prompt <<EOF || true
【跨机 Full Handoff：MacBook → NUC】
- Proposal: ff-wiki/proposals/${slug}
- 基线分支与提交: ${cur_branch} @ ${head_full} (${head_short})
- 执行位置: ${wt_label}
- 额外约束: ${note:-按 ff-wiki/proposals/${slug} 既定权威与 AGENTS.md 推进全部可执行 frontier tickets}

请严格按以下切入闸门与流程执行：
1. 切入核验：检查 git status 干净；若在主工作区先 git pull --ff-only 并核对 HEAD == ${head_short}；若在隔离 worktree 先确认基线包含 ${head_short}（如未包含则执行 git fetch origin && git merge --ff-only origin/${cur_branch}）；确认 .flowforge/config.yaml（docs_dir: ff-wiki）与 skills 已就位，并执行 make sync-assets 确保 internal/command/assets 与 assets/ 一致。
2. 入口盘点：运行 flowforge frontier 定位 proposal ${slug} 的可执行队列，按 AGENTS.md 执行单元策略（One ticket, one fresh execution context）推进实现、TDD 验证、双轴审查（必须加载 flowforge-review skill）与证据落盘。
3. 交付收口：每完成一阶段或全部收口后更新 ff-wiki/proposals/${slug}/journal.md 及票面证据，运行 GOPROXY=https://goproxy.cn,direct go test ./internal/... 与 golangci-lint run ./...，commit 并 push 到 origin（若为独立分支 push 到 ${target_branch}）。
4. 禁止越界：不要尝试在 NUC 操作桌面 GUI 专属验证（如 ui/card-viewer 桌面渲染）或写入本机 OS /tmp 跨机交接文件；需要 MacBook 人工/GUI 验收或发版决策的项请在 journal.md 明确列出。
EOF

    if [ "${dry_run}" -eq 1 ]; then
        echo ""
        echo "── DRY-RUN 交接 Brief ──"
        echo "${prompt}"
        echo ""
        echo "── DRY-RUN 将执行的 Orca 命令 ──"
        if [ "${wt_mode}" = "new" ]; then
            echo "orca worktree create --environment ${NUC_ORCA_ENV} --repo id:${NUC_REPO_ID} --name ${slug} --branch ${target_branch} --base-branch origin/${cur_branch} --no-parent --setup run --agent ${agent} --prompt '<brief>' --json"
        else
            echo "orca agent launch --environment ${NUC_ORCA_ENV} --agent ${agent} --worktree ${NUC_MAIN_WORKTREE} --prompt '<brief>' --json"
        fi
        return 0
    fi

    if [ "${wt_mode}" = "new" ]; then
        log_info "在 NUC 创建隔离 worktree（branch: ${target_branch}）并启动 ${agent} ..."
        orca worktree create \
            --environment "${NUC_ORCA_ENV}" \
            --repo "id:${NUC_REPO_ID}" \
            --name "${slug}" \
            --branch "${target_branch}" \
            --base-branch "origin/${cur_branch}" \
            --no-parent \
            --setup run \
            --agent "${agent}" \
            --prompt "${prompt}" \
            --json
    else
        log_info "向 NUC 主工作区派发 Full Handoff（agent: ${agent}）..."
        orca agent launch \
            --environment "${NUC_ORCA_ENV}" \
            --agent "${agent}" \
            --worktree "${NUC_MAIN_WORKTREE}" \
            --prompt "${prompt}" \
            --json
    fi
}

show_help() {
    cat <<'EOF'
Usage: ./scripts/orca-sync.sh <command> [options]

Multi-host Orca workflow (ff-wiki/agents/orca-multi-host-workflow.md):
  sync-check [--no-fetch]              跨机切换闸门体检（工作区洁净度 / origin 对齐 / embed 资产 / FlowForge / Orca 配对）
  handoff-nuc <slug> [options]         校验闸门并将 proposal 经 Full Handoff 交接给 NUC 长时间执行（支持 --dry-run）
EOF
}

case "${1:-}" in
    sync-check)  sync_check "${2:-}" ;;
    handoff-nuc) shift; handoff_nuc "$@" ;;
    -h|--help|"") show_help ;;
    *)
        log_err "未知命令：$1"
        show_help
        exit 1
        ;;
esac
