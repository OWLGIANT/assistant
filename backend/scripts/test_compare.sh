#!/bin/bash
# 双引擎对比测试脚本

set -e

BASE_URL="http://localhost:8000/api/v1/tools"

echo "=== 双引擎对比测试 ==="
echo ""

# 创建测试目录和文件
TEST_DIR="/tmp/assistant-test-$$"
mkdir -p "$TEST_DIR"

echo "📁 测试目录: $TEST_DIR"

# 测试脚本 1: 简单任务
cat > "$TEST_DIR/test_simple.py" <<'EOF'
print("Hello from Python!")
print("Test completed successfully")
EOF

# 测试脚本 2: CPU 密集型
cat > "$TEST_DIR/test_cpu.py" <<'EOF'
import time
start = time.time()
result = sum(range(1000000))
elapsed = time.time() - start
print(f"Sum: {result}")
print(f"Time: {elapsed:.3f}s")
EOF

# 测试脚本 3: 内存分配
cat > "$TEST_DIR/test_memory.py" <<'EOF'
data = [i for i in range(100000)]
print(f"Created list with {len(data)} elements")
print(f"Memory allocated successfully")
EOF

echo ""
echo "=========================================="
echo "[测试 1] 简单 Python 任务"
echo "=========================================="
curl -s -X POST "$BASE_URL/compare_run" \
  -H "Content-Type: application/json" \
  -d "{
    \"work_dir\": \"$TEST_DIR\",
    \"command\": [\"python\", \"test_simple.py\"]
  }" | jq '{
    winner: .winner,
    docker_status: .docker_result.status,
    docker_duration: .docker_result.duration_ms,
    k3s_status: .k3s_result.status,
    k3s_duration: .k3s_result.duration_ms
  }'

sleep 2

echo ""
echo "=========================================="
echo "[测试 2] CPU 密集型任务"
echo "=========================================="
curl -s -X POST "$BASE_URL/compare_run" \
  -H "Content-Type: application/json" \
  -d "{
    \"work_dir\": \"$TEST_DIR\",
    \"command\": [\"python\", \"test_cpu.py\"],
    \"cpu\": 1
  }" | jq '{
    winner: .winner,
    docker_status: .docker_result.status,
    docker_duration: .docker_result.duration_ms,
    k3s_status: .k3s_result.status,
    k3s_duration: .k3s_result.duration_ms
  }'

sleep 2

echo ""
echo "=========================================="
echo "[测试 3] 内存分配任务"
echo "=========================================="
curl -s -X POST "$BASE_URL/compare_run" \
  -H "Content-Type: application/json" \
  -d "{
    \"work_dir\": \"$TEST_DIR\",
    \"command\": [\"python\", \"test_memory.py\"],
    \"memory_gb\": 1
  }" | jq '{
    winner: .winner,
    docker_status: .docker_result.status,
    docker_duration: .docker_result.duration_ms,
    k3s_status: .k3s_result.status,
    k3s_duration: .k3s_result.duration_ms
  }'

sleep 2

echo ""
echo "=========================================="
echo "[统计] 累计对比"
echo "=========================================="
curl -s "$BASE_URL/compare_stats" | jq '{
  docker: {
    total: .docker.total_runs,
    success_rate: (.docker.success_rate * 100 | tostring + "%"),
    avg_duration: (.docker.avg_duration_ms | tostring + "ms")
  },
  k3s: {
    total: .k3s.total_runs,
    success_rate: (.k3s.success_rate * 100 | tostring + "%"),
    avg_duration: (.k3s.avg_duration_ms | tostring + "ms")
  }
}'

echo ""
echo "=========================================="
echo "[历史] Docker 最近运行"
echo "=========================================="
curl -s "$BASE_URL/sandbox_history?limit=3" | jq '.runs[] | {
  run_id: .run_id,
  status: .status,
  duration_ms: .duration_ms
}'

echo ""
echo "=========================================="
echo "[历史] K3s 最近运行"
echo "=========================================="
curl -s "$BASE_URL/k3s_history?limit=3" | jq '.runs[] | {
  run_id: .run_id,
  status: .status,
  duration_ms: .duration_ms
}'

echo ""
echo "=========================================="
echo "✅ 测试完成！"
echo "=========================================="
echo ""
echo "测试文件保存在: $TEST_DIR"
echo "清理: rm -rf $TEST_DIR"
