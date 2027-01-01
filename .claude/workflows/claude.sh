#!/bin/bash
set +x
set -eu

endpoint=https://cc-vibe.com
token_file="$(dirname "$0")/.claude-token"
if [[ ${1:-} == --setup ]]; then
    umask 077
    read -rs -p 'cc-vibe Token: ' token
    echo
    [[ -n $token ]] || exit 1
    printf '%s\n' "$token" > "$token_file"
    exit 0
fi
command -v claude >/dev/null || { echo '未找到 Claude Code，请检查 PATH。' >&2; exit 1; }

[[ -r $token_file ]] || { echo "无法读取 $token_file，请运行 $0 --setup" >&2; exit 1; }
token=$(<"$token_file")
[[ -n $token ]] || { echo '专用令牌为空。' >&2; exit 1; }
unset ANTHROPIC_API_KEY CC_VIBE_AUTH_TOKEN
export ANTHROPIC_BASE_URL="$endpoint" ANTHROPIC_MODEL=claude-sonnet-4-5 API_TIMEOUT_MS=960000
export http_proxy=http://127.0.0.1:7897 https_proxy=http://127.0.0.1:7897 all_proxy=socks5://127.0.0.1:7897
export HTTP_PROXY="$http_proxy" HTTPS_PROXY="$https_proxy" ALL_PROXY="$all_proxy"
if [[ ${1:-} == --check ]]; then
    curl -q -sSf --noproxy '' --proxy "$https_proxy" --max-time 12 -o /dev/null "$endpoint" || {
        echo '代理或网关不可达，请检查 7897 端口和网络权限。' >&2
        exit 1
    }
    echo 'Claude 命令可用、令牌可读、网关可达。尚未验证 API 鉴权。'
    exit 0
fi
export ANTHROPIC_AUTH_TOKEN="$token"
exec claude "$@"
