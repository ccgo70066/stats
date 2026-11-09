# =============================================================================
# AI GO Admin 打包 Makefile
#
# 打包链路：vite 构建前端 -> 产物同步至 static/ui -> go:embed 内嵌（见 embed.go）
# -> 编译出自带后台页面的单二进制，运行时以虚拟目录 /ui 提供前端访问，
#    后台接口前缀仍为 config.yaml 的 server.admin_base_route_path（默认 /admin）。
#
# 三处路径需保持一致，改动时同步修改：
#   /ui          -> internal/router/ui.go 的 uiRoutePath（本文件 UI_PATH）
#   /ui/         -> web/.env.production 的 VITE_BASE_PATH
#   static/ui    -> embed.go 的 go:embed 与 internal/router/ui.go 的 uiEmbedDir
#
# 交叉编译示例：make build GOOS=linux GOARCH=amd64
# =============================================================================

SHELL := /bin/bash

# ---------- 可覆盖变量（make <target> VAR=value） ----------
APP         ?= aigo
VERSION     ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
GO          ?= go
PKG_MGR     ?= pnpm
GOOS        ?= $(shell $(GO) env GOOS)
GOARCH      ?= $(shell $(GO) env GOARCH)
# 前端产物对外访问的虚拟目录前缀，必须与 internal/router/ui.go 的 uiRoutePath 一致
# （资源引用已写入 index.html，仅覆盖本变量而不同步改常量会导致页面 404）
UI_PATH     ?= /ui
# Linux 交叉编译目标架构（供 make build-linux 使用）
LINUX_ARCH  ?= amd64

# ---------- 固定约定 ----------
WEB_DIR     := web
WEB_OUT_DIR := $(WEB_DIR)/dist
# go:embed 内嵌目录，须与 uiEmbedDir 一致
EMBED_DIR   := static/ui
BIN_DIR     := bin
# 非本机平台编译时自动附带 GOOS/GOARCH 后缀，避免覆盖本地产物
ifeq ($(GOOS)/$(GOARCH),$(shell $(GO) env GOOS)/$(shell $(GO) env GOARCH))
BIN         := $(BIN_DIR)/$(APP)
else
BIN         := $(BIN_DIR)/$(APP)-$(GOOS)-$(GOARCH)
endif
RELEASE_DIR := $(BIN_DIR)/$(APP)-$(VERSION)-$(GOOS)-$(GOARCH)
RELEASE_TGZ := $(RELEASE_DIR).tar.gz

.DEFAULT_GOAL := help
.PHONY: help build build-linux build-api embed-check web web-install web-build web-sync package run dev serve \
	migrate-up migrate-status swagger openapi3 test fmt fmt-api fmt-docs vet clean web-clean

# ---------- 帮助 ----------
help: ## 显示全部可用目标
	@awk -F'## ' '/^[a-zA-Z0-9_.-]+:.*## /{split($$1, t, ":"); printf "  \033[36m%-15s\033[0m %s\n", t[1], $$2}' $(MAKEFILE_LIST)
	@echo ""
	@echo "  产物: $(BIN)（内含前端页面，访问 http://127.0.0.1:8080$(UI_PATH)/）"

# ---------- 前端 ----------
web: web-build web-sync ## 构建前端并同步到内嵌目录

$(WEB_DIR)/node_modules: $(WEB_DIR)/pnpm-lock.yaml
	@command -v $(PKG_MGR) >/dev/null 2>&1 || { echo "缺少 $(PKG_MGR)，请先安装（corepack enable / npm i -g pnpm）"; exit 1; }
	cd $(WEB_DIR) && $(PKG_MGR) install --frozen-lockfile

web-install: $(WEB_DIR)/node_modules ## 安装前端依赖（lock 变化时自动触发）

web-build: web-install ## vite 构建前端到 web/dist
	@rm -rf $(WEB_OUT_DIR)
	cd $(WEB_DIR) && VITE_BASE_PATH=$(UI_PATH)/ $(PKG_MGR) run build
	@test -f $(WEB_OUT_DIR)/index.html || { echo "前端构建产物缺失: $(WEB_OUT_DIR)/index.html"; exit 1; }

web-sync: ## 将 web/dist 产物同步进 static/ui 供 go:embed 内嵌
	@rm -rf $(EMBED_DIR)
	@command -v rsync >/dev/null 2>&1 || { echo "缺少 rsync（macOS 自带，Linux 请安装 rsync）"; exit 1; }
	@mkdir -p $(EMBED_DIR)
	@touch  $(EMBED_DIR)/.gitkeep
	@rsync -a --delete --exclude '.gitkeep' $(WEB_OUT_DIR)/ $(EMBED_DIR)/
	@echo "已同步前端产物 -> $(EMBED_DIR)"

# ---------- 后端 ----------
embed-check:
	@test -f $(EMBED_DIR)/index.html \
		|| echo "[warn] $(EMBED_DIR) 无前端产物，二进制将不含后台页面（执行 make web 后重新编译）"

build-api: embed-check ## 仅编译后端，沿用当前 static/ui 内的前端产物
	@mkdir -p $(BIN_DIR)
	CGO_ENABLED=0 GOOS=$(GOOS) GOARCH=$(GOARCH) $(GO) build -trimpath \
		-ldflags "-s -w" -o $(BIN) ./cmd
	@echo "已编译: $(BIN)"

build: web build-api ## 完整打包：前端 + 后端 -> 单二进制

# 交叉编译产物名为 bin/<APP>-linux-<arch>（非本机架构自动附带后缀，不覆盖本地产物）
build-linux: web ## 完整打包 Linux 单二进制（默认 linux/amd64，可 make build-linux LINUX_ARCH=arm64）
	@$(MAKE) --no-print-directory build-api GOOS=linux GOARCH=$(LINUX_ARCH)

package: build ## 完整打包并生成发布归档 bin/<name>-<ver>-<os>-<arch>.tar.gz
	@rm -rf $(RELEASE_DIR)
	@mkdir -p $(RELEASE_DIR)
	@cp $(BIN) $(RELEASE_DIR)/
	@cp .env.yaml.example $(RELEASE_DIR)/
	@tar -czf $(RELEASE_TGZ) -C $(BIN_DIR) $(notdir $(RELEASE_DIR))
	@rm -rf $(RELEASE_DIR)
	@echo "已归档: $(RELEASE_TGZ)"

# ---------- 运行与开发 ----------
run: build ## 完整打包并前台运行
	./$(BIN) serve

dev: ## air 热重载开发（后端改动自动重编译；前端请另开 pnpm dev）
	@command -v air >/dev/null 2>&1 || { echo "缺少 air，请先执行: go install github.com/air-verse/air@latest"; exit 1; }
	air

serve: ## 源码方式直接运行服务
	$(GO) run ./cmd serve

# ---------- 数据库迁移 ----------
migrate-up: build-api ## 应用全部待执行迁移
	./$(BIN) migrate up

migrate-status: build-api ## 查看迁移状态
	./$(BIN) migrate status

# ---------- Swagger 文档 ----------
# 生成前格式化注解所在源码（fmt-api），生成后转出 OpenAPI 3 规格并回写模板（openapi3），最后格式化 swag 产物（fmt-docs）
swagger: fmt-api ## 重新生成业务员端(/api) Swagger 规格到 docs/ 并格式化 Go 代码（接口注解变更后执行）
	@command -v swag >/dev/null 2>&1 \
		|| { echo "缺少 swag，请先执行: go install github.com/swaggo/swag/cmd/swag@v1.16.6"; exit 1; }
	swag init -g docs.go -d internal/handler/api,internal/dto,internal/model,internal/model/biz \
		--parseDependency --parseInternal -o docs
	@$(MAKE) --no-print-directory openapi3
	@$(MAKE) --no-print-directory fmt-docs

openapi3: ## 由 docs/swagger.json 转出 OpenAPI 3 规格并回写 docs.go 内嵌模板（安全方案 http+bearer）
	$(GO) run ./tools/openapi -i docs/swagger.json -o docs/openapi.json -patch-docs docs/docs.go

# Apifox 定时同步地址保持 http://127.0.0.1:8080/swagger/doc.json 即可（模板已回写为 OpenAPI 3）
# 只跑 swag init 而不跑本目标时，内嵌模板仍是 Swagger 2.0，导出的鉴权会退化为 API Key

# ---------- 质量与清理 ----------
test: ## 运行 Go 测试
	$(GO) test ./...

fmt: ## 格式化 Go 代码
	$(GO) fmt ./...

# 后端源码与工具（不含 web/，避免递入 node_modules 里的杂包），由 make swagger 生成前调用
fmt-api:
	$(GO) fmt ./cmd/... ./internal/... ./pkg/... ./tools/...

# swag 产物目录，由 make swagger 生成后调用（此时 docs/ 必已存在）
fmt-docs:
	$(GO) fmt ./docs/...

vet: ## Go 静态检查
	$(GO) vet ./...

web-clean: ## 清理前端构建产物与内嵌内容（保留 .gitkeep 占位）
	@rm -rf $(WEB_OUT_DIR)
	@find $(EMBED_DIR) -mindepth 1 ! -name '.gitkeep' -delete
	@echo "已清理 $(WEB_OUT_DIR) 与 $(EMBED_DIR) 内容"

clean: web-clean ## 清理二进制、发布归档与前端依赖
	@rm -rf $(BIN_DIR)
	@rm -rf $(WEB_DIR)/node_modules
	@echo "已清理 $(BIN_DIR) 与 $(WEB_DIR)/node_modules"
