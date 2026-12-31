#!/bin/bash
# SSH 隧道管理脚本
# 用于连接 43.131.226.176 的 PostgreSQL 数据库

REMOTE_HOST="43.131.226.176"
REMOTE_PORT="5432"
LOCAL_PORT="15432"
SSH_USER="root"

case "$1" in
    start)
        echo "🚀 启动 SSH 隧道..."

        # 检查隧道是否已经在运行
        if pgrep -f "ssh.*${LOCAL_PORT}:localhost:${REMOTE_PORT}" > /dev/null; then
            echo "⚠️  SSH 隧道已经在运行"
            echo "   本地端口：${LOCAL_PORT}"
            echo "   远程地址：${REMOTE_HOST}:${REMOTE_PORT}"
            exit 0
        fi

        # 建立 SSH 隧道
        ssh -f -N -L ${LOCAL_PORT}:localhost:${REMOTE_PORT} ${SSH_USER}@${REMOTE_HOST} \
            -o ExitOnForwardFailure=yes \
            -o ServerAliveInterval=60 \
            -o ServerAliveCountMax=3

        # 等待隧道建立
        sleep 2

        # 验证隧道是否成功
        if nc -zv localhost ${LOCAL_PORT} 2>&1 | grep -q "succeeded"; then
            echo "✅ SSH 隧道启动成功！"
            echo "   localhost:${LOCAL_PORT} → ${REMOTE_HOST}:${REMOTE_PORT}"
            echo ""
            echo "现在可以在 DataGrip 中连接了"
        else
            echo "❌ SSH 隧道启动失败"
            exit 1
        fi
        ;;

    stop)
        echo "🛑 停止 SSH 隧道..."

        # 查找并杀死隧道进程
        PIDS=$(pgrep -f "ssh.*${LOCAL_PORT}:localhost:${REMOTE_PORT}")

        if [ -z "$PIDS" ]; then
            echo "⚠️  没有运行中的 SSH 隧道"
            exit 0
        fi

        echo "$PIDS" | xargs kill
        sleep 1

        echo "✅ SSH 隧道已停止"
        ;;

    status)
        echo "📊 SSH 隧道状态"
        echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"

        PIDS=$(pgrep -f "ssh.*${LOCAL_PORT}:localhost:${REMOTE_PORT}")

        if [ -z "$PIDS" ]; then
            echo "状态：❌ 未运行"
            echo ""
            echo "使用 './ssh-tunnel.sh start' 启动隧道"
        else
            echo "状态：✅ 运行中"
            echo "PID：  $PIDS"
            echo "本地：  localhost:${LOCAL_PORT}"
            echo "远程：  ${REMOTE_HOST}:${REMOTE_PORT}"
            echo ""

            # 测试连接
            if nc -zv localhost ${LOCAL_PORT} 2>&1 | grep -q "succeeded"; then
                echo "连接：  ✅ 正常"
            else
                echo "连接：  ⚠️  端口不通"
            fi
        fi
        ;;

    restart)
        echo "🔄 重启 SSH 隧道..."
        $0 stop
        sleep 1
        $0 start
        ;;

    test)
        echo "🧪 测试数据库连接..."

        # 检查隧道是否在运行
        if ! pgrep -f "ssh.*${LOCAL_PORT}:localhost:${REMOTE_PORT}" > /dev/null; then
            echo "❌ SSH 隧道未运行"
            echo "   请先运行: ./ssh-tunnel.sh start"
            exit 1
        fi

        # 测试端口
        if ! nc -zv localhost ${LOCAL_PORT} 2>&1 | grep -q "succeeded"; then
            echo "❌ 端口 ${LOCAL_PORT} 不通"
            exit 1
        fi

        echo "✅ 端口连接正常"

        # 如果安装了 psql，测试数据库
        if command -v psql >/dev/null; then
            echo ""
            echo "测试 PostgreSQL 连接..."
            PGPASSWORD=postgres psql -h localhost -p ${LOCAL_PORT} -U postgres -d assistant \
                -c "SELECT version();" 2>&1 | head -5
        else
            echo ""
            echo "💡 提示：安装 psql 可以测试完整的数据库连接"
            echo "   brew install postgresql"
        fi
        ;;

    *)
        echo "SSH 隧道管理脚本"
        echo ""
        echo "用法："
        echo "  $0 start     启动 SSH 隧道"
        echo "  $0 stop      停止 SSH 隧道"
        echo "  $0 restart   重启 SSH 隧道"
        echo "  $0 status    查看隧道状态"
        echo "  $0 test      测试数据库连接"
        echo ""
        echo "配置："
        echo "  本地端口：${LOCAL_PORT}"
        echo "  远程地址：${REMOTE_HOST}:${REMOTE_PORT}"
        echo "  SSH 用户：${SSH_USER}"
        exit 1
        ;;
esac
