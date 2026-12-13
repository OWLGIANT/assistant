"""工具基类:工具声明 + 执行器 + 注册表。

一个本地工具 = 一份给模型看的 JSON Schema(LLMToolSpec) + 一个异步执行函数。
与 MCP 工具的区别仅在执行位置:本地进程内函数 vs MCP server 远程调用;
对 LLM 来说两者都是同一份 tools[] 声明。
"""

from dataclasses import dataclass, field
from typing import Any, Awaitable, Callable

from app.llm import LLMToolSpec  # 业务层工具声明(name/description/parameters)


@dataclass
class ToolDefinition:
    """一个已注册的本地工具:模型声明 + 执行函数。"""

    spec:    LLMToolSpec                              # 给模型的工具 Schema
    handler: Callable[[dict[str, Any]], Awaitable[str]]  # 入参 dict → 返回给模型的文本(JSON 字符串)


# 全局工具表:工具名 → 定义(权限白名单,只允许执行这里注册的工具)
_REGISTRY: dict[str, ToolDefinition] = {}


def register_tool(definition: ToolDefinition) -> None:
    """注册工具;重名直接报错,避免静默覆盖。"""
    name = definition.spec.name
    if name in _REGISTRY:
        raise ValueError(f"工具已注册: {name}")
    _REGISTRY[name] = definition


def all_specs() -> list[LLMToolSpec]:
    """返回全部已注册工具的 Schema(用于注入 LLMRequest.tools)。"""
    return [d.spec for d in _REGISTRY.values()]


async def execute_tool(name: str, arguments: dict[str, Any]) -> str:
    """按名字执行工具(白名单分派)。

    参数:name 模型声明的工具名;arguments 已解析的参数 dict。
    返回:工具结果文本(通常是 JSON 字符串,回传给模型)。
    异常不抛出:统一转成 {"error": ...} 文本,让模型知道工具失败并降级回答。
    """
    definition = _REGISTRY.get(name)
    if definition is None:
        return f'{{"error": "未知工具: {name}"}}'
    try:
        return await definition.handler(arguments)
    except Exception as exc:
        return f'{{"error": "工具 {name} 执行失败: {type(exc).__name__}: {exc}"}}'
