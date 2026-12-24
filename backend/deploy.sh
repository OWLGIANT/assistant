#!/bin/bash
# 一键部署脚本 - 蓝绿部署方案

set -e

echo "=================================="
echo "Assistant Go 一键部署脚本"
echo "=================================="
echo ""

# 颜色定义
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
RED='\033[0;31m'
NC='\033[0m' # No Color

# 配置
APP_NAME="assistant"
GO_PORT=8001
PYTHON_PORT=8000
DEPLOY_DIR="/opt/assistant-go"
SERVICE_NAME="assistant-go"

# 检查是否为 root
if [ "$EUID" -ne 0 ]; then
    echo -e "${RED}请使用 root 权限运行此脚本${NC}"
    echo "sudo ./deploy.sh"
    exit 1
fi

# 步骤 1: 编译
echo -e "${YELLOW}[1/8] 编译 Go 程序...${NC}"
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build \
    -ldflags="-w -s" \
    -o ${APP_NAME} \
    ./cmd/server

echo -e "${GREEN}✓ 编译完成${NC}"
ls -lh ${APP_NAME}
echo ""

# 步骤 2: 创建部署目录
echo -e "${YELLOW}[2/8] 创建部署目录...${NC}"
mkdir -p ${DEPLOY_DIR}
echo -e "${GREEN}✓ 目录创建完成${NC}"
echo ""

# 步骤 3: 复制文件
echo -e "${YELLOW}[3/8] 复制文件...${NC}"
cp ${APP_NAME} ${DEPLOY_DIR}/
cp .env ${DEPLOY_DIR}/ || echo "警告: .env 文件不存在"
cp -r uploads ${DEPLOY_DIR}/ 2>/dev/null || mkdir -p ${DEPLOY_DIR}/uploads

# 设置权限
chown -R www-data:www-data ${DEPLOY_DIR}
chmod +x ${DEPLOY_DIR}/${APP_NAME}

echo -e "${GREEN}✓ 文件复制完成${NC}"
echo ""

# 步骤 4: 创建 systemd 服务
echo -e "${YELLOW}[4/8] 创建 systemd 服务...${NC}"

cat > /etc/systemd/system/${SERVICE_NAME}.service <<EOF
[Unit]
Description=Assistant API Go
After=network.target

[Service]
Type=simple
User=www-data
WorkingDirectory=${DEPLOY_DIR}
Environment="PORT=${GO_PORT}"
EnvironmentFile=${DEPLOY_DIR}/.env
ExecStart=${DEPLOY_DIR}/${APP_NAME}
Restart=always
RestartSec=5

# 安全加固
NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=strict
ProtectHome=true
ReadWritePaths=${DEPLOY_DIR}

# 资源限制
MemoryLimit=512M
CPUQuota=50%

[Install]
WantedBy=multi-user.target
EOF

systemctl daemon-reload
echo -e "${GREEN}✓ systemd 服务创建完成${NC}"
echo ""

# 步骤 5: 启动服务
echo -e "${YELLOW}[5/8] 启动 Go 服务...${NC}"
systemctl enable ${SERVICE_NAME}
systemctl restart ${SERVICE_NAME}

# 等待服务启动
sleep 3

if systemctl is-active --quiet ${SERVICE_NAME}; then
    echo -e "${GREEN}✓ Go 服务启动成功${NC}"
else
    echo -e "${RED}✗ Go 服务启动失败${NC}"
    echo "查看日志: sudo journalctl -u ${SERVICE_NAME} -f"
    exit 1
fi
echo ""

# 步骤 6: 健康检查
echo -e "${YELLOW}[6/8] 健康检查...${NC}"
sleep 2

if curl -f http://localhost:${GO_PORT}/health > /dev/null 2>&1; then
    echo -e "${GREEN}✓ 健康检查通过${NC}"
else
    echo -e "${RED}✗ 健康检查失败${NC}"
    systemctl status ${SERVICE_NAME}
    exit 1
fi
echo ""

# 步骤 7: 配置 Nginx
echo -e "${YELLOW}[7/8] 配置 Nginx 负载均衡...${NC}"

# 备份原配置
if [ -f /etc/nginx/sites-available/assistant ]; then
    cp /etc/nginx/sites-available/assistant /etc/nginx/sites-available/assistant.backup.$(date +%Y%m%d%H%M%S)
fi

cat > /etc/nginx/sites-available/assistant <<'EOF'
upstream assistant_backend {
    # 初始流量分配: Python 90%, Go 10%
    server 127.0.0.1:8000 weight=90;  # Python
    server 127.0.0.1:8001 weight=10;  # Go

    keepalive 32;
}

server {
    listen 80;
    server_name _;

    client_max_body_size 20M;

    location / {
        proxy_pass http://assistant_backend;
        proxy_http_version 1.1;

        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header X-Request-ID $request_id;

        # SSE 支持
        proxy_set_header Connection '';
        proxy_buffering off;
        proxy_cache off;
        chunked_transfer_encoding on;

        proxy_connect_timeout 60s;
        proxy_send_timeout 60s;
        proxy_read_timeout 300s;
    }

    location /health {
        proxy_pass http://assistant_backend;
        access_log off;
    }
}
EOF

# 启用站点
ln -sf /etc/nginx/sites-available/assistant /etc/nginx/sites-enabled/ 2>/dev/null || true

# 测试 Nginx 配置
if nginx -t > /dev/null 2>&1; then
    systemctl reload nginx
    echo -e "${GREEN}✓ Nginx 配置完成${NC}"
else
    echo -e "${RED}✗ Nginx 配置错误${NC}"
    nginx -t
    exit 1
fi
echo ""

# 步骤 8: 显示状态
echo -e "${YELLOW}[8/8] 部署状态${NC}"
echo "=================================="
echo -e "Go 服务状态: $(systemctl is-active ${SERVICE_NAME})"
echo -e "Go 端口: ${GO_PORT}"
echo -e "Python 端口: ${PYTHON_PORT}"
echo -e "流量分配: Python 90% | Go 10%"
echo "=================================="
echo ""

echo -e "${GREEN}🎉 部署完成！${NC}"
echo ""
echo "后续步骤:"
echo "1. 观察监控指标 (内存/CPU/响应时间)"
echo "2. 检查错误日志: sudo journalctl -u ${SERVICE_NAME} -f"
echo "3. 逐步调整流量权重 (10% -> 30% -> 50% -> 100%)"
echo ""
echo "切换流量权重:"
echo "  sudo nano /etc/nginx/sites-available/assistant"
echo "  修改 upstream 中的 weight 值"
echo "  sudo systemctl reload nginx"
echo ""
echo "完全切换到 Go:"
echo "  将 upstream 改为只有 Go:"
echo "    server 127.0.0.1:${GO_PORT};"
echo "  sudo systemctl reload nginx"
echo "  sudo systemctl stop assistant-python"
echo ""
echo "回滚到 Python:"
echo "  sudo systemctl stop ${SERVICE_NAME}"
echo "  将 upstream 改回 Python"
echo "  sudo systemctl reload nginx"
