#!/bin/bash
set -e

# 颜色定义
GREEN='\033[0;32m'
BLUE='\033[0;34m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

echo -e "${BLUE}📚 Generating Swagger documentation...${NC}"

# 检查 swag 是否安装
if ! command -v swag &> /dev/null; then
    echo -e "${YELLOW}⚠️  swag not found, installing...${NC}"
    go install github.com/swaggo/swag/cmd/swag@latest
fi

# 生成文档
swag init -g cmd/server/main.go --parseDependency --parseInternal --output ./docs

echo -e "${GREEN}✅ Swagger docs generated successfully!${NC}"
echo ""
echo -e "${BLUE}📝 Files created:${NC}"
echo "   - docs/docs.go"
echo "   - docs/swagger.json"
echo "   - docs/swagger.yaml"
echo ""
echo -e "${GREEN}🌐 Start the server and visit:${NC}"
echo -e "   ${BLUE}http://localhost:8080/swagger/index.html${NC}"
