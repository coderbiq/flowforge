#!/usr/bin/env bash
# Orca 新建 Worktree 自动初始化脚本（幂等、跨 macOS / Linux）
# 用途：
#   1. 将主工作区中 gitignored 的本机 FlowForge 配置与环境变量同步到隔离 worktree；
#   2. 同步 assets/ -> internal/command/assets/（满足 //go:embed all:assets，确保 go test ./internal/... 开箱可用）；
#   3. 触发 flowforge init && flowforge agents deploy 使各宿主 agents / skills 就位。
set -euo pipefail

WORKTREE_DIR="${ORCA_WORKTREE_PATH:-$(pwd)}"

resolve_root_path() {
    if [ -n "${ORCA_ROOT_PATH:-}" ] && [ -d "${ORCA_ROOT_PATH}" ]; then
        printf '%s\n' "${ORCA_ROOT_PATH}"
        return 0
    fi
    # 兜底：git worktree list 第一条即主工作区路径
    git -C "${WORKTREE_DIR}" worktree list --porcelain 2>/dev/null \
        | awk '/^worktree /{print substr($0, 10); exit}'
}

ROOT_DIR="$(resolve_root_path || true)"

log() {
    printf '[orca-setup] %s\n' "$*"
}

if [ -z "${ROOT_DIR}" ] || [ ! -d "${ROOT_DIR}" ]; then
    log "无法定位主工作区路径（ORCA_ROOT_PATH 未设置且 git worktree 解析失败），跳过跨工作区同步。"
    exit 0
fi

# 规范化路径避免软链/尾斜杠误判
REAL_WT="$(cd "${WORKTREE_DIR}" && pwd -P)"
REAL_ROOT="$(cd "${ROOT_DIR}" && pwd -P)"

if [ "${REAL_WT}" = "${REAL_ROOT}" ]; then
    log "当前即为主工作区 (${REAL_WT})，无需从主工作区同步配置。"
else
    log "初始化隔离 worktree: ${REAL_WT} (主工作区: ${REAL_ROOT})"

    # 1. 同步 FlowForge 本机模型路由配置（复制而非软链，避免隔离工作区切换 model-set 误改主工作区）
    if [ -f "${REAL_ROOT}/.flowforge/config.yaml" ] && [ ! -f "${REAL_WT}/.flowforge/config.yaml" ]; then
        mkdir -p "${REAL_WT}/.flowforge"
        cp "${REAL_ROOT}/.flowforge/config.yaml" "${REAL_WT}/.flowforge/config.yaml"
        log "已复制 .flowforge/config.yaml"
    elif [ -f "${REAL_WT}/.flowforge/config.yaml" ]; then
        log "保留既有 .flowforge/config.yaml"
    else
        log "主工作区无 .flowforge/config.yaml（可参考 scripts/flowforge-config.example.yaml 创建）"
    fi

    # 同步激活的 model-set 指针（如 magpie），让隔离 worktree 自动沿用主工作区当前激活方案
    if [ -f "${REAL_ROOT}/.flowforge/model-set.active" ] && [ ! -f "${REAL_WT}/.flowforge/model-set.active" ]; then
        mkdir -p "${REAL_WT}/.flowforge"
        cp "${REAL_ROOT}/.flowforge/model-set.active" "${REAL_WT}/.flowforge/model-set.active"
        log "已复制 .flowforge/model-set.active"
    fi

    # 2. 按需软链本机 .env 运行凭据（不复制明文副本，不污染 git status）
    link_if_exists() {
        local rel="$1"
        local src="${REAL_ROOT}/${rel}"
        local dst="${REAL_WT}/${rel}"
        if [ -f "${src}" ] && [ ! -e "${dst}" ]; then
            mkdir -p "$(dirname "${dst}")"
            ln -s "${src}" "${dst}"
            log "已软链 ${rel}"
        fi
    }

    link_if_exists ".env"
    link_if_exists ".env.local"
fi

# 3. 同步 //go:embed 资产目录（internal/command/assets 在 .gitignore 中，缺失会导致 go test/build 失败）
if [ -d "${REAL_WT}/assets" ] && [ -d "${REAL_WT}/internal/command" ]; then
    rm -rf "${REAL_WT}/internal/command/assets"
    cp -R "${REAL_WT}/assets" "${REAL_WT}/internal/command/assets"
    log "已同步 assets/ -> internal/command/assets/"
fi

# 4. 部署 FlowForge per-machine artifacts（.agents/.pi/.claude/.codex/.opencode）
if [ -f "${REAL_WT}/.flowforge/config.yaml" ]; then
    if command -v flowforge >/dev/null 2>&1; then
        FF_VER="$(flowforge version 2>/dev/null || echo unknown)"
        log "检测到 flowforge CLI (${FF_VER})，执行 flowforge init && flowforge agents deploy ..."
        (cd "${REAL_WT}" && flowforge init && flowforge agents deploy) \
            && log "flowforge init && agents deploy 完成" \
            || log "⚠️ flowforge init/deploy 执行失败，请进入该 worktree 手动排查"
    else
        log "⚠️ 未找到 flowforge CLI，跳过 deploy；该 worktree 缺少 .agents/.pi/.claude/.codex 部署产物"
    fi
fi

log "Worktree 初始化完成。"
