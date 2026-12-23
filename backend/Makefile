# 本地开发命令(在 backend/ 目录执行 make <target>)
#
#   make setup     首次初始化:创建虚拟环境 + 安装前后端依赖
#   make backend   启动后端 http://127.0.0.1:8000 (热重载)
#   make frontend  启动前端 http://localhost:5173
#   make dev       同时启动前后端(Ctrl-C 一起停止)
#   make build     构建前端产物(类型检查 + 打包)
#
# 线上发布命令:
#   make deploy-backend   发布后端到线上服务器
#   make deploy-frontend  发布前端到线上服务器
#   make deploy           前后端一起发布
#   make deploy-logs      查看线上容器日志
#   make deploy-status    查看线上容器状态

PYTHON      ?= .venv/bin/python
PIP         ?= .venv/bin/pip
UVICORN     ?= .venv/bin/uvicorn
FRONTEND    ?= ../frontend
HOST        ?= 127.0.0.1
PORT        ?= 8000

# 线上服务器(信息见 .claude/servers.local.md)
DEPLOY_HOST ?= root@113.44.70.194
DEPLOY_DIR  ?= /root/assistant

# 版本信息（部署时写入服务器 .env，构建时注入二进制，供前端左上角展示）
GIT_COMMIT := $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
GIT_TAG    := $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
BUILD_TIME := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)

.PHONY: help setup setup-backend setup-frontend backend frontend dev build \
        deploy deploy-backend deploy-frontend deploy-logs deploy-logs-backend \
        deploy-logs-frontend deploy-status

help:
	@echo "用法: make <target>"
	@echo "  setup     首次初始化(虚拟环境 + 前后端依赖)"
	@echo "  backend   启动后端 (http://$(HOST):$(PORT), 文档 /docs)"
	@echo "  frontend  启动前端 (http://localhost:5173)"
	@echo "  dev       同时启动前后端"
	@echo "  build     构建前端"

setup: setup-backend setup-frontend

setup-backend:
	@test -x $(PYTHON) || python3 -m venv .venv
	$(PIP) install -r requirements.txt

setup-frontend:
	cd $(FRONTEND) && npm install

backend:
	$(UVICORN) app.main:app --reload --host $(HOST) --port $(PORT)

frontend:
	cd $(FRONTEND) && npm run dev

dev:
	$(MAKE) -j2 backend frontend

build:
	cd $(FRONTEND) && npm run build




# ---------- 线上发布 ----------

# 流程:rsync 同步代码到服务器 /root/assistant → docker compose up -d --build
# 环境配置直接使用本地 backend/.env,发布时上传合并(服务器侧保留 POSTGRES_PASSWORD)
deploy: deploy-backend deploy-frontend

deploy-backend:
	@rsync -az --delete \
		--exclude '.env' --exclude 'bin' \
		../backend-go/ $(DEPLOY_HOST):$(DEPLOY_DIR)/backend-go/
	@rsync -az ../deploy/docker-compose.yml $(DEPLOY_HOST):$(DEPLOY_DIR)/docker-compose.yml
	@rsync -az .env $(DEPLOY_HOST):$(DEPLOY_DIR)/.env.uploaded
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
