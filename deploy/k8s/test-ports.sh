#!/bin/bash
# K8s 跨云集群端口连通性测试

echo "================================"
echo "🔍 K8s 集群端口连通性测试"
echo "================================"
echo ""

MASTER_IP="113.44.70.194"
WORKER1_IP="43.134.189.161"
WORKER2_IP="vm-0-6-ubuntu"  # 需要替换为实际 IP

# 颜色
RED='\033[0;31m'
GREEN='\033[0;32m'
NC='\033[0m'

test_tcp() {
    local host=$1
    local port=$2
    local desc=$3

    echo -n "  测试 $host:$port ($desc) ... "
    if timeout 3 bash -c "cat < /dev/null > /dev/tcp/$host/$port" 2>/dev/null; then
        echo -e "${GREEN}✅ 通${NC}"
        return 0
    else
        echo -e "${RED}❌ 不通${NC}"
        return 1
    fi
}

test_udp() {
    local host=$1
    local port=$2
    local desc=$3

    echo -n "  测试 $host:$port/UDP ($desc) ... "
    if nc -u -z -w 2 $host $port 2>/dev/null; then
        echo -e "${GREEN}✅ 通${NC}"
        return 0
    else
        echo -e "${RED}❌ 不通或无法确定${NC}"
        return 1
    fi
}

echo "📌 从主节点测试 Worker 节点"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"

test_tcp $WORKER1_IP 10250 "Kubelet"
test_udp $WORKER1_IP 8472 "Flannel VXLAN"
test_tcp $WORKER1_IP 30080 "NodePort 示例"

echo ""
echo "📌 检查集群状态"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"

kubectl get nodes -o wide

echo ""
echo "📌 检查 Flannel 配置"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"

FLANNEL_BACKEND=$(kubectl -n kube-system get configmap kube-flannel-cfg -o jsonpath='{.data.net-conf\.json}' 2>/dev/null | grep -o '"Backend":{[^}]*}' || echo "未找到")
echo "  Flannel 后端: $FLANNEL_BACKEND"

echo ""
echo "📌 Pod 网络测试"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"

PODS=$(kubectl get pods -A -o wide | tail -n +2)
if [ -n "$PODS" ]; then
    echo "$PODS" | head -5
    echo ""
    echo "  尝试 Pod 间通信测试..."
    # 这里可以添加具体的 Pod ping 测试
else
    echo "  没有运行的 Pod"
fi

echo ""
echo "================================"
echo "✅ 测试完成"
echo "================================"
echo ""
echo "📝 建议："
echo "  1. 确保所有节点互相开放 8472/UDP（Flannel）"
echo "  2. Worker 节点开放 10250/TCP 给主节点"
echo "  3. 主节点开放 6443/TCP 给所有 Worker"
echo ""
