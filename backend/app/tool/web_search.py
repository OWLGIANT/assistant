"""网页搜索工具：使用 DuckDuckGo 获取实时网页信息。

返回 JSON 文本给模型：{searched_at, query, engine, results:[{title, href, body}]}。
"""

import asyncio
import json
from datetime import datetime, timedelta, timezone

from app.llm import LLMToolSpec

from .base import ToolDefinition, register_tool

_UTC8 = timezone(timedelta(hours=8))


def _ddg_search_sync(query: str, n: int) -> list[dict]:
    """DuckDuckGo 同步搜索，由异步执行器放到线程池运行。"""
    from ddgs import DDGS

    with DDGS(timeout=10) as ddgs:
        return list(ddgs.text(query, max_results=n) or [])


async def _handle(arguments: dict) -> str:
    """执行网页搜索；失败时返回 error JSON，让模型可以降级回答。"""
    query = str(arguments.get("query", "")).strip()
    if not query:
        return json.dumps({"error": "query 不能为空"}, ensure_ascii=False)
    try:
        n = min(max(int(arguments.get("max_results", 5) or 5), 1), 10)
    except (TypeError, ValueError):
        n = 5

    try:
        results = await asyncio.to_thread(_ddg_search_sync, query, n)
    except Exception as exc:
        return json.dumps(
            {"error": f"DuckDuckGo 搜索失败: {type(exc).__name__}: {exc}"},
            ensure_ascii=False,
        )

    return json.dumps(
        {
            "searched_at": datetime.now(_UTC8).strftime("%Y-%m-%d %H:%M UTC+8"),
            "query": query,
            "engine": "duckduckgo",
            "results": results[:n],
        },
        ensure_ascii=False,
    )


# 工具声明：description 是给模型看的“什么时候该用它”。
WEB_SEARCH = ToolDefinition(
    spec=LLMToolSpec(
        name="web_search",
        description=(
            "搜索互联网网页,获取实时/时效性信息(天气、新闻、资讯、概念解释等)。"
            "回答'某地今天天气/最近发生了什么'类问题时优先调用;"
            "需要具体地点时 query 里带地点和时间。"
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
    ),
    handler=_handle,
)


def register() -> None:
    """注册本模块工具(由 app.tool 包统一调用)。"""
    register_tool(WEB_SEARCH)
