#!/bin/bash
set -e

echo "================================"
echo "Headlamp 安装脚本"
echo "================================"
echo ""

# 检查 Docker 是否安装
if ! command -v docker &> /dev/null; then
    echo "❌ Docker 未安装，正在安装..."
    curl -fsSL https://get.docker.com -o get-docker.sh
    sudo sh get-docker.sh
    sudo usermod -aG docker $USER
    echo "✅ Docker 安装完成，请重新登录后再次运行此脚本"
    exit 0
fi

echo "✅ Docker 已安装"

# 检查 kubeconfig
if [ ! -f "$HOME/.kube/config" ]; then
    echo "⚠️  警告：未找到 ~/.kube/config"
    echo "请确保 Kubernetes 配置文件存在"
    exit 1
fi

echo "✅ 找到 kubeconfig"

# 停止并删除旧容器（如果存在）
if docker ps -a | grep -q headlamp; then
    echo "🔄 停止旧的 Headlamp 容器..."
    docker stop headlamp 2>/dev/null || true
    docker rm headlamp 2>/dev/null || true
fi

# 拉取最新镜像
echo "📦 拉取 Headlamp 镜像..."
docker pull ghcr.io/headlamp-k8s/headlamp:latest

# 运行 Headlamp 容器
echo "🚀 启动 Headlamp 容器..."
docker run -d \
  --name headlamp \
  --restart=unless-stopped \
  -p 4466:4466 \
  -v $HOME/.kube/config:/root/.kube/config:ro \
  ghcr.io/headlamp-k8s/headlamp:latest

# 等待容器启动
echo "⏳ 等待容器启动..."
sleep 3

# 检查容器状态
if docker ps | grep -q headlamp; then
    echo ""
    echo "================================"
    echo "✅ Headlamp 安装成功！"
    echo "================================"
    echo ""
    echo "访问地址: http://113.44.70.194:4466"
    echo ""
    echo "管理命令："
    echo "  查看日志: docker logs headlamp"
    echo "  停止服务: docker stop headlamp"
    echo "  启动服务: docker start headlamp"
    echo "  重启服务: docker restart headlamp"
    echo "  删除服务: docker stop headlamp && docker rm headlamp"
    echo ""
else
    echo "❌ 容器启动失败，请检查日志："
    docker logs headlamp
    exit 1
fi
