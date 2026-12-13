# 本地开发命令(在 backend/ 目录执行 make <target>)
#
#   make setup     首次初始化:创建虚拟环境 + 安装前后端依赖
#   make backend   启动后端 http://127.0.0.1:8000 (热重载)
#   make frontend  启动前端 http://localhost:5173
#   make dev       同时启动前后端(Ctrl-C 一起停止)
#   make build     构建前端产物(类型检查 + 打包)

PYTHON      ?= .venv/bin/python
PIP         ?= .venv/bin/pip
UVICORN     ?= .venv/bin/uvicorn
FRONTEND    ?= ../frontend
HOST        ?= 127.0.0.1
PORT        ?= 8000

.PHONY: help setup setup-backend setup-frontend backend frontend dev build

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
