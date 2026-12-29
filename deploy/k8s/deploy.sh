#!/bin/bash
# K8s 部署脚本 - 在服务器上构建镜像并部署

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"

echo "================================"
echo "🚀 K8s 部署脚本"
echo "================================"

# 读取版本信息
GIT_COMMIT=$(git rev-parse --short HEAD 2>/dev/null || echo "unknown")
GIT_TAG=$(git describe --tags --always --dirty 2>/dev/null || echo "dev")
BUILD_TIME=$(date -u +%Y-%m-%dT%H:%M:%SZ)

echo "版本信息:"
echo "  GIT_COMMIT: $GIT_COMMIT"
echo "  GIT_TAG: $GIT_TAG"
echo "  BUILD_TIME: $BUILD_TIME"
echo ""

# 1. 构建后端镜像
echo "📦 构建后端镜像..."
cd "$PROJECT_ROOT/backend"
docker build \
  --build-arg GIT_COMMIT="$GIT_COMMIT" \
  --build-arg GIT_TAG="$GIT_TAG" \
  --build-arg BUILD_TIME="$BUILD_TIME" \
  -t assistant-backend:latest \
  -t assistant-backend:$GIT_TAG \
  .

# 2. 构建前端镜像
echo "📦 构建前端镜像..."
cd "$PROJECT_ROOT/frontend"
docker build \
  -t assistant-frontend:latest \
  -t assistant-frontend:$GIT_TAG \
  .

# 3. 应用 K8s 资源
echo "🔧 应用 K8s 配置..."
cd "$PROJECT_ROOT/deploy/k8s"

# 创建命名空间
kubectl apply -f namespace.yaml

# 应用 ConfigMap 和 Secret
kubectl apply -f configmap.yaml
kubectl apply -f secret.yaml
kubectl apply -f backend-task-runner-rbac.yaml

# 部署后端
kubectl apply -f backend-deployment.yaml
kubectl apply -f backend-service.yaml

# 部署前端
kubectl apply -f frontend-deployment.yaml
kubectl apply -f frontend-service.yaml

echo ""
echo "⏳ 等待 Pod 启动..."
kubectl wait --for=condition=ready pod -l app=assistant-backend -n assistant --timeout=120s || true
kubectl wait --for=condition=ready pod -l app=assistant-frontend -n assistant --timeout=120s || true

echo ""
echo "================================"
echo "✅ 部署完成！"
echo "================================"
echo ""
echo "📊 查看状态:"
echo "  kubectl get pods -n assistant"
echo "  kubectl get svc -n assistant"
echo ""
echo "🌐 访问地址:"
echo "  http://113.44.70.194:30080"
echo ""
echo "📝 查看日志:"
echo "  kubectl logs -f -l app=assistant-backend -n assistant"
echo "  kubectl logs -f -l app=assistant-frontend -n assistant"
echo ""
