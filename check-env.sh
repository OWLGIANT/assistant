#!/bin/bash
# 环境配置检查脚本

set -e

echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "🔍 环境配置检查"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""

# 检查后端配置
echo "📋 后端配置 (backend/.env)"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"

if [ -f "backend/.env" ]; then
    BACKEND_PORT=$(grep "^PORT=" backend/.env | cut -d'=' -f2)
    DATABASE_URL=$(grep "^DATABASE_URL=" backend/.env | cut -d'=' -f2)
    CORS_ORIGINS=$(grep "^CORS_ORIGINS=" backend/.env | cut -d'=' -f2)

    echo "✓ 配置文件存在"
    echo "  端口: ${BACKEND_PORT:-未设置}"
    echo "  数据库: ${DATABASE_URL:-未设置}"
    echo "  CORS: ${CORS_ORIGINS:-未设置}"

    # 检查端口是否为 8000
    if [ "$BACKEND_PORT" != "8000" ]; then
        echo ""
        echo "⚠️  警告: 后端端口不是 8000，可能导致前端连接失败"
        echo "   当前值: $BACKEND_PORT"
        echo "   建议值: 8000"
    fi
else
    echo "❌ 配置文件不存在"
    echo "   运行: cp backend/.env.example backend/.env"
    exit 1
fi

echo ""
echo "📋 前端配置 (frontend/.env.development)"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"

if [ -f "frontend/.env.development" ]; then
    PROXY_TARGET=$(grep "^VITE_PROXY_TARGET=" frontend/.env.development | cut -d'=' -f2)
    API_BASE=$(grep "^VITE_API_BASE_URL=" frontend/.env.development | cut -d'=' -f2)

    echo "✓ 配置文件存在"
    echo "  API 基础路径: ${API_BASE:-未设置}"
    echo "  代理目标: ${PROXY_TARGET:-未设置}"

    # 检查代理目标是否匹配后端端口
    if [ "$PROXY_TARGET" != "http://127.0.0.1:$BACKEND_PORT" ]; then
        echo ""
        echo "⚠️  警告: 前端代理目标与后端端口不匹配"
        echo "   当前值: $PROXY_TARGET"
        echo "   应该是: http://127.0.0.1:$BACKEND_PORT"
    fi
else
    echo "❌ 配置文件不存在"
    exit 1
fi

echo ""
echo "📋 端口占用检查"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"

# 检查 8000 端口
if lsof -i :8000 >/dev/null 2>&1; then
    echo "⚠️  端口 8000 已被占用"
    lsof -i :8000 | tail -n +2
else
    echo "✓ 端口 8000 可用"
fi

# 检查 5173 端口
if lsof -i :5173 >/dev/null 2>&1; then
    echo "⚠️  端口 5173 已被占用"
    lsof -i :5173 | tail -n +2
else
    echo "✓ 端口 5173 可用"
fi

echo ""
echo "📋 依赖检查"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"

# 检查 Go
if command -v go >/dev/null 2>&1; then
    echo "✓ Go $(go version | awk '{print $3}')"
else
    echo "❌ Go 未安装"
fi

# 检查 Node.js
if command -v node >/dev/null 2>&1; then
    echo "✓ Node.js $(node --version)"
else
    echo "❌ Node.js 未安装"
fi

# 检查 npm
if command -v npm >/dev/null 2>&1; then
    echo "✓ npm $(npm --version)"
else
    echo "❌ npm 未安装"
fi

echo ""
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "✅ 检查完成"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
