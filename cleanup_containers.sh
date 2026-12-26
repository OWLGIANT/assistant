#!/bin/bash
# 清理服务器不需要的 Docker 容器
# 服务器: 47.99.42.180
# 日期: $(date)

set -e

echo "=========================================="
echo "开始清理不需要的 Docker 容器"
echo "=========================================="

# 停止容器
echo ""
echo "[1/5] 停止容器..."
docker stop tempo promtail grafana apisix loki feishu-shim node_exporter || true

# 删除容器
echo ""
echo "[2/5] 删除容器..."
docker rm tempo promtail grafana apisix loki feishu-shim node_exporter || true

# 清理 volumes
echo ""
echo "[3/5] 清理未使用的 volumes..."
docker volume prune -f

# 清理镜像
echo ""
echo "[4/5] 清理未使用的镜像..."
docker image prune -a -f

# 验证
echo ""
echo "[5/5] 验证剩余容器..."
echo "=========================================="
docker ps --format "table {{.Names}}\t{{.Image}}\t{{.Status}}"

echo ""
echo "=========================================="
echo "Docker 磁盘使用情况:"
echo "=========================================="
docker system df

echo ""
echo "=========================================="
echo "清理完成！"
echo "保留的容器: owl-mongodb, owl-redis, assistant-postgres, etcd, prometheus"
echo "=========================================="
