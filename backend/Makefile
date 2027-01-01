# Go 后端开发与发布命令(在 backend/ 目录执行 make <target>)
#
# 本地开发:
#   make setup           首次初始化:安装前端依赖 + 下载 Go 模块
#   make dev             同时启动前后端(本地模式)
#   make dev-local       同上(显式指定本地环境)
#   make backend         只启动 Go 后端 http://127.0.0.1:8000
#   make frontend        只启动前端 http://localhost:5173
#
# 远程测试(前端连接远程后端):
#   make dev-remote      前端连远程后端 http://113.44.70.194:8000
#
# 构建:
#   make build           编译 Go 后端二进制(bin/assistant)
#   make build-frontend  构建前端产物
#
# 线上发布:
#   make deploy          前后端一起发布到线上
#   make deploy-backend  只发布 Go 后端
#   make deploy-frontend 只发布前端
#   make deploy-logs     查看线上容器日志
#   make deploy-status   查看线上容器状态

# ---------- 本地开发配置 ----------
FRONTEND    ?= ../frontend
LOCAL_HOST  ?= 127.0.0.1
LOCAL_PORT  ?= 8000
GO_BIN      ?= bin/assistant

# ---------- 远程服务器配置 ----------
REMOTE_HOST ?= 43.131.226.176
REMOTE_PORT ?= 8000
DEPLOY_USER ?= root
DEPLOY_HOST ?= $(DEPLOY_USER)@$(REMOTE_HOST)
DEPLOY_DIR  ?= /root/assistant

# 版本信息通过构建参数注入，不写入或覆盖线上 .env。
GIT_COMMIT := $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
GIT_TAG    := $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
BUILD_TIME := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS    := -X github.com/OWLGIANT/assistant/internal/version.GitCommit=$(GIT_COMMIT) \
              -X github.com/OWLGIANT/assistant/internal/version.GitTag=$(GIT_TAG) \
              -X github.com/OWLGIANT/assistant/internal/version.BuildTime=$(BUILD_TIME)

.PHONY: help setup backend frontend dev dev-local dev-remote build build-frontend \
        test test-coverage test-deploy fmt lint clean deploy deploy-backend deploy-frontend \
        deploy-logs deploy-logs-backend deploy-logs-frontend deploy-status \
        env-info env-check env-local env-remote \
        eval eval-compare eval-sample eval-help

help:
	@echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
	@echo "📦 本地开发"
	@echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
	@echo "  make setup          首次初始化(Go 模块 + 前端依赖)"
	@echo "  make dev            同时启动前后端(本地模式)"
	@echo "  make dev-local      同上(显式指定本地环境)"
	@echo "  make backend        只启动后端 → http://$(LOCAL_HOST):$(LOCAL_PORT)"
	@echo "  make frontend       只启动前端 → http://localhost:5173"
	@echo ""
	@echo "🌐 远程测试"
	@echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
	@echo "  make dev-remote     前端连远程后端 → http://$(REMOTE_HOST):$(REMOTE_PORT)"
	@echo ""
	@echo "⚙️  环境管理"
	@echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
	@echo "  make env-check      检查环境配置是否正确"
	@echo "  make env-info       显示当前环境配置"
	@echo "  make env-local      切换到本地环境（SQLite）"
	@echo "  make env-remote     切换到远程环境（PostgreSQL）"
	@echo ""
	@echo "🔨 构建"
	@echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
	@echo "  make build          编译 Go 后端二进制"
	@echo "  make build-frontend 构建前端产物"
	@echo ""
	@echo "🚀 线上发布"
	@echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
	@echo "  make deploy         前后端一起发布 → $(DEPLOY_HOST)"
	@echo "  make deploy-backend 只发布后端"
	@echo "  make deploy-frontend 只发布前端"
	@echo "  make deploy-logs    查看线上日志"
	@echo "  make deploy-status  查看容器状态"
	@echo ""
	@echo "🧪 测试 & 工具"
	@echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
	@echo "  make test           运行单元测试"
	@echo "  make eval           运行知识库检索测评"
	@echo "  make eval-compare   对比模式测评（查看进步/退步）"
	@echo "  make eval-help      查看测评系统帮助"
	@echo "  make clean          清理构建产物"
	@echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"

env-info:
	@echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
	@echo "📋 当前环境配置"
	@echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
	@echo "本地后端:  http://$(LOCAL_HOST):$(LOCAL_PORT)"
	@echo "本地前端:  http://localhost:5173"
	@echo "远程后端:  http://$(REMOTE_HOST):$(REMOTE_PORT)"
	@echo "部署主机:  $(DEPLOY_HOST)"
	@echo "部署路径:  $(DEPLOY_DIR)"
	@echo ""
	@if [ -f .env ]; then \
		echo "当前 .env 配置:"; \
		echo "  端口: $$(grep '^PORT=' .env | cut -d'=' -f2 || echo '未设置')"; \
		echo "  数据库: $$(grep '^DATABASE_URL=' .env | cut -d'=' -f2 | sed 's/:.*/:[密码已隐藏]/' || echo '未设置')"; \
	else \
		echo "⚠️  .env 文件不存在"; \
	fi
	@echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"

env-check:
	@echo "🔍 运行环境检查..."
	@cd .. && ./check-env.sh

env-local:
	@echo "🔄 切换到本地开发环境（SQLite）"
	@if [ -f .env.local ]; then \
		cp .env .env.backup.$$(date +%Y%m%d_%H%M%S) 2>/dev/null || true; \
		cp .env.local .env; \
		echo "✅ 已切换到本地环境"; \
		echo "   数据库: SQLite (./assistant.db)"; \
		echo "   端口: 8000"; \
	else \
		echo "❌ .env.local 不存在"; \
		exit 1; \
	fi

env-remote:
	@echo "🔄 切换到远程数据库环境"
	@if [ -f .env.backup.* ]; then \
		LATEST=$$(ls -t .env.backup.* | head -1); \
		cp .env .env.local.backup.$$(date +%Y%m%d_%H%M%S) 2>/dev/null || true; \
		cp $$LATEST .env; \
		echo "✅ 已切换到远程环境"; \
		echo "   数据库: PostgreSQL (远程)"; \
	else \
		echo "⚠️  没有找到备份的远程配置"; \
		echo "   请手动编辑 .env 文件"; \
	fi

setup: deps frontend-deps

deps:
	go mod download
	go mod tidy

frontend-deps:
	cd $(FRONTEND) && npm install

# ---------- 本地开发 ----------

# 启动 Go 后端(本地模式)
backend:
	@echo "🚀 启动后端: http://$(LOCAL_HOST):$(LOCAL_PORT)"
	@echo "   配置文件: .env"
	@echo "   数据库: SQLite (./assistant.db)"
	go run ./cmd/server

# 启动前端(本地模式,通过 Vite 代理到本地后端)
frontend:
	@echo "🚀 启动前端: http://localhost:5173"
	@echo "   后端代理: http://$(LOCAL_HOST):$(LOCAL_PORT)"
	@echo "   配置文件: $(FRONTEND)/.env.development"
	cd $(FRONTEND) && npm run dev

# 同时启动前后端(本地模式)
dev: dev-local

dev-local:
	@echo "🚀 本地开发模式"
	@echo "   前端: http://localhost:5173"
	@echo "   后端: http://$(LOCAL_HOST):$(LOCAL_PORT)"
	@echo "   按 Ctrl-C 停止"
	$(MAKE) -j2 backend frontend

# ---------- 远程测试 ----------

# 前端连接远程后端(用于测试远程API)
dev-remote:
	@echo "🌐 远程测试模式"
	@echo "   前端: http://localhost:5173"
	@echo "   后端: http://$(REMOTE_HOST):$(REMOTE_PORT) (远程)"
	@echo "   按 Ctrl-C 停止"
	@echo ""
	@echo "⚠️  确保远程后端已启动并允许跨域访问"
	cd $(FRONTEND) && VITE_PROXY_TARGET=http://$(REMOTE_HOST):$(REMOTE_PORT) npm run dev

# ---------- 构建 ----------

build:
	@echo "🔨 构建后端二进制 (git=$(GIT_COMMIT) tag=$(GIT_TAG))"
	go build -ldflags "$(LDFLAGS)" -o $(GO_BIN) ./cmd/server
	@echo "✅ 构建完成: $(GO_BIN)"

build-frontend:
	@echo "🔨 构建前端产物"
	cd $(FRONTEND) && npm run build
	@echo "✅ 构建完成: $(FRONTEND)/dist"

# ---------- 测试 ----------

test:
	go test ./...

test-deploy:
	python3 scripts/test_deploy.py

test-coverage:
	go test -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out -o coverage.html
	@echo "✅ 覆盖率报告: coverage.html"

# ---------- 知识库测评 ----------

eval:
	@echo "🧪 运行知识库检索测评"
	@./scripts/quick-eval.sh docs/knowledge_eval.jsonl

eval-compare:
	@echo "🧪 运行知识库检索测评（对比模式）"
	@./scripts/quick-eval.sh docs/knowledge_eval.jsonl --compare

eval-sample:
	@echo "🧪 运行示例测评（20条样本）"
	@./scripts/quick-eval.sh docs/knowledge_eval_sample.jsonl

eval-help:
	@echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
	@echo "📚 知识库检索测评系统"
	@echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
	@echo ""
	@echo "快速开始："
	@echo "  make eval          运行完整测评（194条样本）"
	@echo "  make eval-compare  对比上次测评结果"
	@echo "  make eval-sample   运行示例测评（20条样本）"
	@echo ""
	@echo "自定义阈值："
	@echo "  THRESHOLD_RECALL=0.80 make eval"
	@echo "  THRESHOLD_NDCG=0.75 make eval"
	@echo ""
	@echo "详细文档："
	@echo "  📖 docs/README-EVAL.md"
	@echo ""
	@echo "测评文件："
	@echo "  📄 docs/knowledge_eval.jsonl        (194条完整测试集，51篇语料全覆盖)"
	@echo "  📄 docs/knowledge_eval_sample.jsonl (20条示例)"
	@echo ""
	@echo "输出目录："
	@echo "  📁 eval_results/                    (历史报告)"
	@echo "  📄 eval_results/latest.json         (最新报告)"
	@echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"

fmt:
	go fmt ./...

lint:
	@if command -v golangci-lint > /dev/null; then \
		golangci-lint run; \
	else \
		echo "⚠️  golangci-lint 未安装，跳过 lint"; \
	fi

clean:
	@echo "🧹 清理构建产物"
	rm -rf bin/ coverage.out coverage.html
	rm -f assistant.db assistant.db-shm assistant.db-wal
	@echo "✅ 清理完成"


# ---------- 线上发布(Go 后端直接替换 Python) ----------

# 发布同步源码与版本管理的 Compose/Nginx 配置。
# backend/.env 是生产配置来源，单独上传并备份替换线上 .env。
# 环境备份、数据库、上传资料和运行数据不随源码同步。
# 版本信息仅作为镜像构建参数传入；只更新指定服务，不重启 Ollama 或清理模型卷。

# 查看线上日志: make deploy-logs(全部) / deploy-logs-backend / deploy-logs-frontend
deploy-logs:
	ssh $(DEPLOY_HOST) "cd $(DEPLOY_DIR) && docker compose logs -f --tail=100"

deploy-logs-backend:
	ssh $(DEPLOY_HOST) "cd $(DEPLOY_DIR) && docker compose logs -f --tail=100 backend"

deploy-logs-frontend:
	ssh $(DEPLOY_HOST) "cd $(DEPLOY_DIR) && docker compose logs -f --tail=100 frontend"

deploy-status:
	ssh $(DEPLOY_HOST) "cd $(DEPLOY_DIR) && docker compose ps"


# 即使使用 make -j deploy，也按后端、前端顺序发布。
deploy: deploy-backend
	$(MAKE) deploy-frontend

deploy-backend:
	@test -s .env || { echo '本地 backend/.env 不存在或为空，停止发布'; exit 1; }
	@chmod 600 .env
	@ssh $(DEPLOY_HOST) "mkdir -p '$(DEPLOY_DIR)/backend'"
	@rsync -az --delete \
		--exclude '.env*' --exclude '/bin/' --exclude '/data/' \
		--exclude '/uploads/' --exclude '/eval_results/' --exclude '/logs/' \
		--exclude '*.db*' --exclude '*.log' --exclude '/server' --exclude '/assistant' \
		./ $(DEPLOY_HOST):$(DEPLOY_DIR)/backend/
	@rsync -az ../deploy/docker-compose.yml $(DEPLOY_HOST):$(DEPLOY_DIR)/docker-compose.yml
	@rsync -az .env $(DEPLOY_HOST):$(DEPLOY_DIR)/.env.uploaded
	@ssh $(DEPLOY_HOST) 'set -eu; cd "$(DEPLOY_DIR)"; test -s .env.uploaded; if [ -f .env ]; then backup=$$(mktemp .env.backup.XXXXXX); cp -p .env "$$backup"; chmod 600 "$$backup"; fi; chmod 600 .env.uploaded; mv -f .env.uploaded .env'
	@ssh $(DEPLOY_HOST) "cd '$(DEPLOY_DIR)' && \
		docker compose build \
			--build-arg GIT_COMMIT='$(GIT_COMMIT)' \
			--build-arg GIT_TAG='$(GIT_TAG)' \
			--build-arg BUILD_TIME='$(BUILD_TIME)' backend && \
		docker compose up -d --no-deps --no-build backend"

deploy-frontend:
	@ssh $(DEPLOY_HOST) "test -f '$(DEPLOY_DIR)/.env' || { echo '线上 .env 不存在，请先在服务器初始化配置'; exit 1; }"
	cd $(FRONTEND) && rsync -az --delete \
		--exclude '.env*' --exclude 'node_modules' --exclude 'dist' \
		Dockerfile nginx.conf index.html vite.config.ts tsconfig*.json package.json package-lock.json \
		public src $(DEPLOY_HOST):$(DEPLOY_DIR)/frontend/
	@ssh $(DEPLOY_HOST) "cd '$(DEPLOY_DIR)' && \
		docker compose build frontend && \
		docker compose up -d --no-deps --no-build frontend"
