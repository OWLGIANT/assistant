"""网页搜索工具:Bing 国内版(零 key,国内直连)优先,DuckDuckGo 兜底。

- Bing:抓 cn.bing.com 搜索结果页并解析(b_algo),需要 BeautifulSoup;
- DuckDuckGo:ddgs 库,作为 Bing 无结果时的备用(国内网络可能超时)。
返回 JSON 文本给模型:{searched_at, query, engine, results:[{title, href, body}]}。
"""

import asyncio  # 标准库:同步 DDG 搜索放线程池
import json  # 标准库:结果序列化
from datetime import datetime, timedelta, timezone  # 标准库:标注检索时间(UTC+8)
from urllib.parse import quote_plus  # 标准库:拼搜索 URL

import httpx  # 外部:异步 HTTP(抓 Bing)

from app.core.logging import get_logger  # 内部:统一日志
from app.llm import LLMToolSpec  # 内部:工具 Schema

from .base import ToolDefinition, register_tool

logger = get_logger(__name__)

_UTC8 = timezone(timedelta(hours=8))
_UA = (
    "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) "
    "AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0 Safari/537.36"
)


async def _bing_search(query: str, n: int) -> list[dict]:
    """抓 Bing 国内版结果页,解析前 n 条 [{title, href, body}]。"""
    from bs4 import BeautifulSoup  # 延迟导入:仅搜索时需要

    url = f"https://cn.bing.com/search?q={quote_plus(query)}&setlang=zh-CN"
    async with httpx.AsyncClient(timeout=10, follow_redirects=True) as client:
        resp = await client.get(url, headers={"User-Agent": _UA})
        resp.raise_for_status()
        html = resp.text

    soup = BeautifulSoup(html, "html.parser")
    results: list[dict] = []
    for item in soup.select("li.b_algo"):
        link = item.select_one("h2 a")
        if link is None:
            continue
        # 摘要:优先 b_caption 下的 p,没有则取整个卡片文本
        snippet = item.select_one(".b_caption p") or item.select_one("p")
        results.append(
            {
                "title": link.get_text(strip=True),
                "href": link.get("href", ""),
                "body": snippet.get_text(" ", strip=True) if snippet else "",
            }
        )
        if len(results) >= n:
            break
    return results


def _ddg_search_sync(query: str, n: int) -> list[dict]:
    """DuckDuckGo 备用搜索(同步库放线程池执行)。"""
    from ddgs import DDGS

    with DDGS(timeout=10) as ddgs:
        return list(ddgs.text(query, max_results=n) or [])


async def _handle(arguments: dict) -> str:
    """web_search 执行器:Bing → DDG 依次降级,全部失败返回 error JSON。"""
    query = str(arguments.get("query", "")).strip()
    if not query:
        return json.dumps({"error": "query 不能为空"}, ensure_ascii=False)
    try:
        n = min(max(int(arguments.get("max_results", 5) or 5), 1), 10)
    except (TypeError, ValueError):
        n = 5

    engine = "bing"
    try:
        results = await _bing_search(query, n)
    except Exception as exc:
        logger.warning("Bing 搜索失败,降级 DDG: %s: %s", type(exc).__name__, exc)
        results = []

    if not results:
        engine = "duckduckgo"
        try:
            results = await asyncio.to_thread(_ddg_search_sync, query, n)
        except Exception as exc:
            return json.dumps(
                {"error": f"搜索失败(Bing 与 DDG 均不可用): {type(exc).__name__}: {exc}"},
                ensure_ascii=False,
            )

    return json.dumps(
        {
            "searched_at": datetime.now(_UTC8).strftime("%Y-%m-%d %H:%M UTC+8"),
            "query": query,
            "engine": engine,
            "results": results[:n],
        },
        ensure_ascii=False,
    )


# 工具声明:description 是给模型看的"什么时候该用它"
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
