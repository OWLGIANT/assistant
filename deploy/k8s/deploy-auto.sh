#!/bin/bash
# 自适应部署脚本 - 自动检测网络并选择部署策略

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"

echo "================================"
echo "🔍 自适应 K8s 部署"
echo "================================"

# 读取版本信息
GIT_COMMIT=$(git rev-parse --short HEAD 2>/dev/null || echo "unknown")
GIT_TAG=$(git describe --tags --always --dirty 2>/dev/null || echo "dev")
BUILD_TIME=$(date -u +%Y-%m-%dT%H:%M:%SZ)

echo "版本: $GIT_TAG ($GIT_COMMIT)"
echo ""

# 检测跨节点网络连通性
echo "🔍 检测集群网络..."
WORKER_NODES=$(kubectl get nodes -o jsonpath='{.items[?(@.spec.taints[*].key!="node-role.kubernetes.io/control-plane")].status.addresses[?(@.type=="InternalIP")].address}')

NETWORK_OK=true
for NODE_IP in $WORKER_NODES; do
    echo "  测试连接到 $NODE_IP:10250 ..."
    if timeout 3 bash -c "echo > /dev/tcp/$NODE_IP/10250" 2>/dev/null; then
        echo "    ✅ $NODE_IP 可达"
    else
        echo "    ❌ $NODE_IP 不可达"
        NETWORK_OK=false
    fi
done

echo ""

# 根据网络情况选择部署文件
if [ "$NETWORK_OK" = true ]; then
    echo "✅ 网络良好，使用多节点部署（自动调度）"
    BACKEND_DEPLOYMENT="backend-deployment-multinode.yaml"
    FRONTEND_DEPLOYMENT="frontend-deployment-multinode.yaml"
else
    echo "⚠️  跨节点网络不通，使用主节点部署"
    BACKEND_DEPLOYMENT="backend-deployment.yaml"
    FRONTEND_DEPLOYMENT="frontend-deployment.yaml"
fi

echo ""
echo "📦 构建镜像..."
cd "$PROJECT_ROOT/backend"
docker build \
  --build-arg GIT_COMMIT="$GIT_COMMIT" \
  --build-arg GIT_TAG="$GIT_TAG" \
  --build-arg BUILD_TIME="$BUILD_TIME" \
  -t assistant-backend:latest \
  -t assistant-backend:$GIT_TAG \
  .

cd "$PROJECT_ROOT/frontend"
docker build \
  -t assistant-frontend:latest \
  -t assistant-frontend:$GIT_TAG \
  .

echo ""
echo "🔧 应用 K8s 配置..."
cd "$PROJECT_ROOT/deploy/k8s"

kubectl apply -f namespace.yaml
kubectl apply -f configmap.yaml
kubectl apply -f secret.yaml
kubectl apply -f backend-task-runner-rbac.yaml
kubectl apply -f $BACKEND_DEPLOYMENT
kubectl apply -f backend-service.yaml
kubectl apply -f $FRONTEND_DEPLOYMENT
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
kubectl get pods -n assistant -o wide
echo ""
echo "🌐 访问地址: http://$(kubectl get nodes -o jsonpath='{.items[0].status.addresses[?(@.type=="InternalIP")].address}'):30080"
echo ""
