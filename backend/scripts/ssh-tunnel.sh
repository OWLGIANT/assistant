#!/bin/bash
# SSH 隧道连接远程数据库
# 用法: ./ssh-tunnel.sh start|stop

case $1 in
    start)
        echo "🔗 创建 SSH 隧道到远程数据库..."
        ssh -f -N -L 5433:47.99.42.180:5432 root@113.44.70.194
        echo "✅ 隧道已建立"
        echo ""
        echo "修改 backend/.env 中的数据库地址为:"
        echo "DATABASE_URL=postgres://postgres:密码@localhost:5433/assistant?sslmode=disable"
        ;;
    stop)
        echo "🔌 关闭 SSH 隧道..."
        pkill -f "ssh.*5433:47.99.42.180:5432"
        echo "✅ 隧道已关闭"
        ;;
    *)
        echo "用法: $0 start|stop"
        exit 1
        ;;
esac
