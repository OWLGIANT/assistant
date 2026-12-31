#!/usr/bin/env bash
# 仅在线上服务器准备 Ollama，不在当前电脑安装或启动模型服务。
set -euo pipefail

DEPLOY_HOST=$(printenv DEPLOY_HOST || true)
DEPLOY_DIR=$(printenv DEPLOY_DIR || true)
EMBEDDING_MODEL=$(printenv EMBEDDING_MODEL || true)
[ -n "$DEPLOY_HOST" ] || DEPLOY_HOST=root@43.131.226.176
[ -n "$DEPLOY_DIR" ] || DEPLOY_DIR=/root/assistant
[ -n "$EMBEDDING_MODEL" ] || EMBEDDING_MODEL=bge-m3

remote_command=$(printf 'bash -s -- %q %q' "$DEPLOY_DIR" "$EMBEDDING_MODEL")
ssh "$DEPLOY_HOST" "$remote_command" <<'REMOTE'
set -euo pipefail
cd -- "$1"
docker compose --profile embedding up -d --no-deps ollama
docker compose exec -T ollama ollama pull "$2"
docker compose exec -T ollama ollama list
printf '\n线上模型已就绪。后端通过 Docker 内网访问 http://ollama:11434/v1。\n'
printf '切换模型后必须迁移旧索引，不能仅因维度相同而混用向量。\n'
REMOTE
