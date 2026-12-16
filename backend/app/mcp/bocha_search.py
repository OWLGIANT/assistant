"""博查搜索 MCP 客户端：通过官方 Streamable HTTP 端点执行网页搜索。

模块只依赖配置与 LLM 工具协议，不依赖 app.tool 注册表；每次调用建立短会话，
避免在 FastAPI 生命周期外维护后台 MCP 连接。
"""

import asyncio
import json
from datetime import datetime, timedelta, timezone
from enum import StrEnum
from typing import Any

from mcp import ClientSession
from mcp.client.streamable_http import streamablehttp_client
from mcp.types import CallToolResult

from app.core.config import get_settings
from app.llm import LLMToolSpec

_UTC8 = timezone(timedelta(hours=8))
_MAX_RESULT_CHARS = 20000


class BochaRemoteTool(StrEnum):
    """博查 MCP 服务端提供的工具名。"""

    WEB_SEARCH = "bocha_web_search"


def _json_error(message: str) -> str:
    """统一的工具错误结果，供运行器识别并标记调用失败。"""
    return json.dumps({"error": message}, ensure_ascii=False)


def _result_text(result: CallToolResult) -> str:
    """提取 MCP 文本内容；忽略图片等非文本分片。"""
    return "\n\n".join(
        item.text.strip()
        for item in result.content
        if getattr(item, "type", "") == "text" and getattr(item, "text", "").strip()
    ).strip()


async def search(arguments: dict[str, Any]) -> str:
    """调用博查网页搜索，并将结果转换为现有工具链使用的 JSON 文本。"""
    query = str(arguments.get("query", "")).strip()
    if not query:
        return _json_error("query 不能为空")

    try:
        count = min(max(int(arguments.get("max_results", 5) or 5), 1), 10)
    except (TypeError, ValueError):
        count = 5

    settings = get_settings()
    if not settings.bocha_api_key:
        return _json_error("BOCHA_API_KEY 未配置")

    headers = {"Authorization": f"Bearer {settings.bocha_api_key}"}
    try:
        async with asyncio.timeout(settings.bocha_mcp_timeout):
            async with streamablehttp_client(
                settings.bocha_mcp_url,
                headers=headers,
                timeout=settings.bocha_mcp_timeout,
            ) as (read_stream, write_stream, _get_session_id):
                async with ClientSession(read_stream, write_stream) as session:
                    await session.initialize()
                    result = await session.call_tool(
                        BochaRemoteTool.WEB_SEARCH.value,
                        {"query": query, "count": count},
                    )
    except Exception as exc:
        return _json_error(f"博查 MCP 搜索失败: {type(exc).__name__}: {exc}")

    text = _result_text(result)
    if result.isError:
        return _json_error(text or "博查搜索返回错误")
    if not text:
        return _json_error("博查搜索未返回文本结果")

    return json.dumps(
        {
            "searched_at": datetime.now(_UTC8).strftime("%Y-%m-%d %H:%M UTC+8"),
            "query": query,
            "engine": "bocha",
            "result": text[:_MAX_RESULT_CHARS],
        },
        ensure_ascii=False,
    )


# 对模型保留 web_search 名称，兼容历史工具消息与 runner 中的搜索去重逻辑。
WEB_SEARCH_SPEC = LLMToolSpec(
    name="web_search",
    description=(
        "搜索互联网网页,获取实时/时效性信息(天气、新闻、资讯、概念解释等)。"
        "回答'某地今天天气/最近发生了什么'类问题时优先调用;"
        "需要具体地点时 query 里带地点和时间。"
        "搜索结果由博查提供,包含网页标题、链接、摘要和发布时间。"
    ),
    parameters={
        "type": "object",
        "properties": {
            "query": {
                "type": "string",
                "description": "搜索词(中文具体描述要查的内容,可含地点/时间)",
            },
            "max_results": {
                "type": "integer",
                "description": "返回条数 1~10,默认 5",
                "default": 5,
            },
        },
        "required": ["query"],
    },
)
