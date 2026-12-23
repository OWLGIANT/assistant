# Go 后端开发与发布命令(在 backend-go/ 目录执行 make <target>)
#
#   make setup           首次初始化:安装前端依赖 + 下载 Go 模块
#   make backend         启动 Go 后端 http://127.0.0.1:8000 (读取本目录 .env)
#   make frontend        启动前端 http://localhost:5173
#   make dev             同时启动前后端(Ctrl-C 一起停止)
#   make build           编译 Go 后端二进制(bin/assistant,注入版本信息)
#   make build-frontend  构建前端产物(类型检查 + 打包)
#
# 线上发布命令(Go 后端直接替换 Python,回滚只需把 compose 的 build 改回 ./backend):
#   make deploy-backend   发布 Go 后端到线上服务器
#   make deploy-frontend  发布前端到线上服务器
#   make deploy           前后端一起发布
#   make deploy-logs      查看线上容器日志
#   make deploy-status    查看线上容器状态

FRONTEND    ?= ../frontend
HOST        ?= 127.0.0.1
PORT        ?= 8000
GO_BIN      ?= bin/assistant

# 线上服务器(信息见 .claude/servers.local.md)
DEPLOY_HOST ?= root@113.44.70.194
DEPLOY_DIR  ?= /root/assistant

# 版本信息(构建时注入二进制;部署时写入服务器 .env 供镜像构建引用)
GIT_COMMIT := $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
GIT_TAG    := $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
BUILD_TIME := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS    := -X github.com/OWLGIANT/assistant/internal/version.GitCommit=$(GIT_COMMIT) \
              -X github.com/OWLGIANT/assistant/internal/version.GitTag=$(GIT_TAG) \
              -X github.com/OWLGIANT/assistant/internal/version.BuildTime=$(BUILD_TIME)

.PHONY: help setup backend frontend dev build build-frontend \
        test test-coverage fmt lint clean deploy deploy-backend deploy-frontend \
        deploy-logs deploy-logs-backend deploy-logs-frontend deploy-status

help:
	@echo "用法: make <target>"
	@echo "  setup           首次初始化(Go 模块 + 前端依赖)"
	@echo "  backend         启动 Go 后端 (http://$(HOST):$(PORT))"
	@echo "  frontend        启动前端 (http://localhost:5173)"
	@echo "  dev             同时启动前后端"
	@echo "  build           编译 Go 后端二进制"
	@echo "  build-frontend  构建前端"
	@echo "  deploy          前后端一起发布到线上"

setup: deps frontend-deps

frontend-deps:
	cd $(FRONTEND) && npm install

# 启动 Go 后端;config.LoadSettings 会自动加载本目录 .env(含本地 SQLite 配置)
backend:
	go run ./cmd/server

frontend:
	cd $(FRONTEND) && npm run dev

dev:
	$(MAKE) -j2 backend frontend

build:
	@echo "Building... (git=$(GIT_COMMIT) tag=$(GIT_TAG))"
	go build -ldflags "$(LDFLAGS)" -o $(GO_BIN) ./cmd/server

build-frontend:
	cd $(FRONTEND) && npm run build

test:
	go test ./...

test-coverage:
	go test -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out -o coverage.html
	@echo "Coverage report: coverage.html"

fmt:
	go fmt ./...

lint:
	@if command -v golangci-lint > /dev/null; then \
		golangci-lint run; \
	else \
		echo "golangci-lint 未安装，跳过 lint"; \
	fi

clean:
	rm -rf bin/ coverage.out coverage.html
	rm -f assistant.db assistant.db-shm assistant.db-wal

deps:
	go mod download
	go mod tidy


# ---------- 线上发布(Go 后端直接替换 Python) ----------

# 流程:rsync 同步 backend-go 到服务器 /root/assistant/backend-go → docker compose up -d --build backend
# 环境配置直接使用本地 ../backend/.env,发布时上传合并(服务器侧保留 POSTGRES_PASSWORD),
# 并写入 GIT_COMMIT/GIT_TAG/BUILD_TIME 供镜像构建注入版本信息(前端左上角展示)
deploy: deploy-backend deploy-frontend

deploy-backend:
	@rsync -az --delete \
		--exclude '.env' --exclude 'bin' \
		./ $(DEPLOY_HOST):$(DEPLOY_DIR)/backend-go/
	@rsync -az ../deploy/docker-compose.yml $(DEPLOY_HOST):$(DEPLOY_DIR)/docker-compose.yml
	@rsync -az ../backend/.env $(DEPLOY_HOST):$(DEPLOY_DIR)/.env.uploaded
	@ssh $(DEPLOY_HOST) "cd $(DEPLOY_DIR) && \
		grep '^POSTGRES_PASSWORD=' .env 2>/dev/null | head -1 > .env.pg; \
		awk '!/^POSTGRES_PASSWORD=/' .env.uploaded > .env && cat .env.pg >> .env && rm .env.uploaded .env.pg && chmod 600 .env && \
		grep -v '^GIT_COMMIT=' .env > .env.tmp && mv .env.tmp .env && \
		grep -v '^GIT_TAG=' .env > .env.tmp && mv .env.tmp .env && \
		grep -v '^BUILD_TIME=' .env > .env.tmp && mv .env.tmp .env && \
		echo 'GIT_COMMIT=$(GIT_COMMIT)' >> .env && \
		echo 'GIT_TAG=$(GIT_TAG)' >> .env && \
		echo 'BUILD_TIME=$(BUILD_TIME)' >> .env"
	ssh $(DEPLOY_HOST) "cd $(DEPLOY_DIR) && docker compose up -d --build backend"

deploy-frontend:
	cd $(FRONTEND) && rsync -az --delete \
		--exclude 'node_modules' --exclude 'dist' \
		Dockerfile nginx.conf index.html vite.config.ts tsconfig*.json package.json \
		.env.production public src $(DEPLOY_HOST):$(DEPLOY_DIR)/frontend/
	ssh $(DEPLOY_HOST) "cd $(DEPLOY_DIR) && docker compose up -d --build frontend"


# 查看线上日志: make deploy-logs(全部) / deploy-logs-backend / deploy-logs-frontend
deploy-logs:
	ssh $(DEPLOY_HOST) "cd $(DEPLOY_DIR) && docker compose logs -f --tail=100"

deploy-logs-backend:
	ssh $(DEPLOY_HOST) "cd $(DEPLOY_DIR) && docker compose logs -f --tail=100 backend"

deploy-logs-frontend:
	ssh $(DEPLOY_HOST) "cd $(DEPLOY_DIR) && docker compose logs -f --tail=100 frontend"

deploy-status:
	ssh $(DEPLOY_HOST) "cd $(DEPLOY_DIR) && docker compose ps"
