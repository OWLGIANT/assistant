#!/bin/bash
# API 测试脚本

set -e

BASE_URL="http://localhost:8000"
API_URL="$BASE_URL/api/v1"

echo "==================================="
echo "Assistant API 测试脚本"
echo "==================================="
echo ""

# 颜色输出
GREEN='\033[0;32m'
RED='\033[0;31m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

# 测试函数
test_endpoint() {
    local method=$1
    local endpoint=$2
    local data=$3
    local desc=$4

    echo -n "测试: $desc ... "

    if [ "$method" = "GET" ]; then
        response=$(curl -s -w "\n%{http_code}" "$endpoint")
    else
        response=$(curl -s -w "\n%{http_code}" -X "$method" "$endpoint" \
            -H "Content-Type: application/json" \
            -d "$data")
    fi

    http_code=$(echo "$response" | tail -n1)
    body=$(echo "$response" | head -n-1)

    if [ "$http_code" -ge 200 ] && [ "$http_code" -lt 300 ]; then
        echo -e "${GREEN}✓ 通过${NC} (HTTP $http_code)"
        echo "$body" | jq '.' 2>/dev/null || echo "$body"
    else
        echo -e "${RED}✗ 失败${NC} (HTTP $http_code)"
        echo "$body"
    fi
    echo ""
}

# 1. 健康检查
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "1. 健康检查"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
test_endpoint "GET" "$BASE_URL/health" "" "健康检查"
test_endpoint "GET" "$BASE_URL/" "" "根路由"
test_endpoint "GET" "$API_URL/ping" "" "Ping"

# 2. 用户注册和登录
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "2. 用户管理"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"

# 生成随机邮箱
RANDOM_EMAIL="test$(date +%s)@example.com"
PASSWORD="password123"

echo "注册邮箱: $RANDOM_EMAIL"
register_response=$(curl -s -X POST "$API_URL/user/register" \
    -H "Content-Type: application/json" \
    -d "{\"email\":\"$RANDOM_EMAIL\",\"password\":\"$PASSWORD\",\"lang\":\"zh\"}")

echo -e "${GREEN}注册响应:${NC}"
echo "$register_response" | jq '.'

USER_ID=$(echo "$register_response" | jq -r '.id')

if [ "$USER_ID" != "null" ] && [ -n "$USER_ID" ]; then
    echo -e "${GREEN}✓ 用户注册成功，ID: $USER_ID${NC}"
else
    echo -e "${RED}✗ 用户注册失败${NC}"
    exit 1
fi
echo ""

# 登录
login_response=$(curl -s -X POST "$API_URL/user/login" \
    -H "Content-Type: application/json" \
    -d "{\"email\":\"$RANDOM_EMAIL\",\"password\":\"$PASSWORD\"}")

echo -e "${GREEN}登录响应:${NC}"
echo "$login_response" | jq '.'
echo ""

# 3. 会话管理
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "3. 会话管理"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"

# 创建会话
session_response=$(curl -s -X POST "$API_URL/chat/sessions?user_id=$USER_ID" \
    -H "Content-Type: application/json" \
    -d '{"title":"测试会话"}')

echo -e "${GREEN}创建会话响应:${NC}"
echo "$session_response" | jq '.'

SESSION_ID=$(echo "$session_response" | jq -r '.id')

if [ "$SESSION_ID" != "null" ] && [ -n "$SESSION_ID" ]; then
    echo -e "${GREEN}✓ 会话创建成功，ID: $SESSION_ID${NC}"
else
    echo -e "${RED}✗ 会话创建失败${NC}"
    exit 1
fi
echo ""

# 获取会话列表
test_endpoint "GET" "$API_URL/chat/sessions?user_id=$USER_ID" "" "获取会话列表"

# 4. 发送消息
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "4. 聊天消息"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"

message_response=$(curl -s -X POST "$API_URL/chat/message" \
    -H "Content-Type: application/json" \
    -d "{\"session_id\":\"$SESSION_ID\",\"message\":\"你好，Go 助手！\"}")

echo -e "${GREEN}发送消息响应:${NC}"
echo "$message_response" | jq '.'
echo ""

# 获取会话历史
test_endpoint "GET" "$API_URL/chat/sessions/$SESSION_ID/history" "" "获取会话历史"

# 5. 工具配置
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "5. 工具系统"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
test_endpoint "GET" "$API_URL/tools" "" "列出可用工具"

# 6. 知识库
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "6. 知识库（占位功能）"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
test_endpoint "GET" "$API_URL/knowledge/bases" "" "列出知识库"

# 7. 链路追踪
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "7. 链路追踪"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
test_endpoint "GET" "$API_URL/traces?session_id=$SESSION_ID" "" "获取链路追踪"

# 8. 清理（可选）
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "8. 清理测试数据"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
read -p "是否删除测试会话？(y/N) " -n 1 -r
echo
if [[ $REPLY =~ ^[Yy]$ ]]; then
    test_endpoint "DELETE" "$API_URL/chat/sessions/$SESSION_ID" "" "删除测试会话"
fi

echo ""
echo "==================================="
echo -e "${GREEN}✓ 测试完成！${NC}"
echo "==================================="
echo ""
echo "测试用户: $RANDOM_EMAIL"
echo "用户 ID: $USER_ID"
echo "会话 ID: $SESSION_ID"
echo ""
