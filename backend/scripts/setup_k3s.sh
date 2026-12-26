#!/bin/bash
# K3s 快速安装脚本（macOS）

set -e

echo "=== K3s 集成快速安装 ==="

# 检查依赖
echo -e "\n[1/5] 检查依赖..."

if ! command -v docker &> /dev/null; then
    echo "❌ 请先安装 Docker Desktop: https://www.docker.com/products/docker-desktop"
    exit 1
fi
echo "✅ Docker 已安装"

if ! command -v kubectl &> /dev/null; then
    echo "🔧 安装 kubectl..."
    brew install kubectl
fi
echo "✅ kubectl 已安装"

if ! command -v k3d &> /dev/null; then
    echo "🔧 安装 k3d..."
    brew install k3d
fi
echo "✅ k3d 已安装"

# 创建 K3s 集群
echo -e "\n[2/5] 创建 K3s 集群..."

if k3d cluster list | grep -q "assistant-cluster"; then
    echo "⚠️  集群已存在，跳过创建"
else
    echo "🚀 创建集群 assistant-cluster..."
    k3d cluster create assistant-cluster \
        --agents 0 \
        --volume "$(pwd):/work@agent:*" \
        --port "8080:80@loadbalancer"
    echo "✅ 集群创建成功"
fi

# 验证集群
echo -e "\n[3/5] 验证集群..."
kubectl cluster-info
kubectl get nodes

# 预拉取镜像
echo -e "\n[4/5] 预拉取镜像..."
if docker images | grep -q "python.*3.13-slim"; then
    echo "✅ 镜像已存在"
else
    echo "📥 拉取 python:3.13-slim..."
    docker pull python:3.13-slim
fi

echo "📦 导入镜像到 K3s..."
k3d image import python:3.13-slim -c assistant-cluster

# 配置 Backend
echo -e "\n[5/5] 配置 Backend..."

if [ ! -f ".env" ]; then
    echo "⚠️  .env 文件不存在，从 .env.example 复制"
    cp .env.example .env
fi

if grep -q "K3S_ENABLED=true" .env; then
    echo "✅ K3s 已启用"
else
    echo "🔧 启用 K3s..."
    if grep -q "K3S_ENABLED=" .env; then
        sed -i.bak 's/K3S_ENABLED=false/K3S_ENABLED=true/' .env
    else
        echo -e "\n# K3s 配置" >> .env
        echo "K3S_ENABLED=true" >> .env
        echo "K3S_NAMESPACE=default" >> .env
        echo "K3S_JOB_IMAGE=python:3.13-slim" >> .env
    fi
    echo "✅ K3s 已启用（.env 已更新）"
fi

# 完成
echo -e "\n=========================================="
echo "✅ K3s 集成安装完成！"
echo "=========================================="
echo ""
echo "下一步："
echo "  1. 启动 Backend: make run"
echo "  2. 测试 K3s 状态:"
echo "     curl http://localhost:8000/api/v1/tools/k3s_status | jq"
echo ""
echo "对比测试："
echo "  创建测试脚本 test.py，然后运行："
echo "  curl -X POST http://localhost:8000/api/v1/tools/compare_run \\"
echo "    -H 'Content-Type: application/json' \\"
echo "    -d '{\"work_dir\":\"$(pwd)/test\",\"command\":[\"python\",\"test.py\"]}' | jq"
echo ""
echo "查看文档: backend/docs/K3S_INTEGRATION.md"
echo ""
echo "卸载集群: k3d cluster delete assistant-cluster"
echo "=========================================="
