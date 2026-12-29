#!/bin/bash
# 切换环境配置脚本

set -e

ENV=${1:-local}

case $ENV in
    local)
        echo "🔄 切换到本地开发环境"
        cat > backend/.env.active <<EOF
# 本地开发环境
PORT=8000
DATABASE_URL=sqlite://./assistant.db
APP_ENV=development
DEBUG=true
CORS_ORIGINS=http://localhost:5173,http://127.0.0.1:5173
EOF
        echo "✅ 已切换到本地环境（使用 SQLite）"
        ;;

    remote)
        echo "🔄 切换到远程数据库环境"
        # 从 .env 读取远程配置
        if [ -f "backend/.env" ]; then
            cp backend/.env backend/.env.active
            echo "✅ 已切换到远程环境（使用远程 PostgreSQL）"
        else
            echo "❌ backend/.env 不存在"
            exit 1
        fi
        ;;

    *)
        echo "用法: ./switch-env.sh [local|remote]"
        echo ""
        echo "  local  - 本地开发（SQLite）"
        echo "  remote - 连接远程数据库（PostgreSQL）"
        exit 1
        ;;
esac

echo ""
echo "当前配置:"
grep "^DATABASE_URL=" backend/.env.active || echo "DATABASE_URL=未设置"
grep "^PORT=" backend/.env.active || echo "PORT=未设置"
