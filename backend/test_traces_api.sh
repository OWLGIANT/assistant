#!/bin/bash
# 测试 traces API 修复

set -e

BASE_URL="http://localhost:8000"

echo "=== 测试 Traces API 修复 ==="
echo

# 1. 注册测试用户
echo "1. 注册测试用户..."
REGISTER_RESP=$(curl -s -X POST "$BASE_URL/api/v1/user/register" \
  -H "Content-Type: application/json" \
  -d '{
    "email": "test-traces@example.com",
    "password": "test123456"
  }')

USER_ID=$(echo "$REGISTER_RESP" | jq -r '.user.id // empty')
if [ -z "$USER_ID" ]; then
  echo "   注册失败，可能用户已存在，尝试登录..."
fi

# 2. 登录获取 token
echo "2. 登录获取 token..."
LOGIN_RESP=$(curl -s -X POST "$BASE_URL/api/v1/user/login" \
  -H "Content-Type: application/json" \
  -d '{
    "email": "test-traces@example.com",
    "password": "test123456"
  }')

TOKEN=$(echo "$LOGIN_RESP" | jq -r '.token // empty')
USER_ID=$(echo "$LOGIN_RESP" | jq -r '.user.id // empty')

if [ -z "$TOKEN" ]; then
  echo "   ❌ 登录失败"
  echo "$LOGIN_RESP" | jq .
  exit 1
fi

echo "   ✅ 登录成功"
echo "   User ID: $USER_ID"
echo

# 3. 测试 ListTraces API
echo "3. 测试 GET /api/v1/traces..."
TRACES_RESP=$(curl -s "$BASE_URL/api/v1/traces?user_id=$USER_ID" \
  -H "Authorization: Bearer $TOKEN")

echo "$TRACES_RESP" | jq .

if echo "$TRACES_RESP" | jq -e '.items' > /dev/null 2>&1; then
  echo "   ✅ traces API 正常工作"
  TOTAL=$(echo "$TRACES_RESP" | jq -r '.total // 0')
  echo "   总轨迹数: $TOTAL"
else
  echo "   ❌ traces API 返回错误"
  exit 1
fi

echo
echo "=== 修复验证完成 ==="
