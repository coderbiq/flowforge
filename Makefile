# FlowForge CLI — Build & Development

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo "unknown")
DATE    ?= $(shell date -u +"%Y-%m-%dT%H:%M:%SZ")

LDFLAGS := -s -w
LDFLAGS += -X flowforge/internal/version.injected=$(VERSION)

.PHONY: build test lint clean dev sync-assets sync-check

# ── 开发 ──────────────────────────────────────────────

## 同步嵌入式资产（//go:embed all:assets）
sync-assets:
	rm -rf internal/command/assets
	cp -R assets internal/command/assets

## 当前平台快速构建
dev: sync-assets
	mkdir -p .tmp bin
	GOTMPDIR=$$(pwd)/.tmp go build -ldflags="$(LDFLAGS)" -trimpath -o bin/flowforge ./cmd/flowforge
	chmod +x bin/flowforge
	rm -rf .tmp

## 运行测试
test:
	GOPROXY=https://goproxy.cn,direct go test -v ./internal/...

## lint 检查
lint:
	golangci-lint run ./...

# ── 发布 ──────────────────────────────────────────────

## 交叉编译所有平台
build:
	@bash scripts/build.sh $(VERSION) all

## 打包发布（编译 + 打包 + checksum + 签名）
release:
	@bash scripts/build.sh $(VERSION) all
	@bash scripts/release.sh $(VERSION)

## 清理构建产物
clean:
	rm -rf bin/ dist/ .tmp

# ── 辅助 ──────────────────────────────────────────────

## 跨机切换闸门体检（MacBook ↔ NUC）
sync-check:
	@bash scripts/orca-sync.sh sync-check

## 查看帮助
help:
	@echo "Usage:"
	@echo "  make sync-assets  — 同步 assets/ 到 internal/command/assets/（//go:embed）"
	@echo "  make dev          — 构建当前平台（开发用）"
	@echo "  make test         — 运行测试"
	@echo "  make lint         — 代码检查"
	@echo "  make build        — 交叉编译所有平台"
	@echo "  make release      — 打包发布"
	@echo "  make sync-check   — 双机跨环境切换闸门体检（MacBook ↔ NUC）"
	@echo "  make clean        — 清理构建产物"
