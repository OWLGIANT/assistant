"""工具基类:工具声明 + 执行器 + 注册表。

一个本地工具 = 一份给模型看的 JSON Schema(LLMToolSpec) + 一个异步执行函数。
与 MCP 工具的区别仅在执行位置:本地进程内函数 vs MCP server 远程调用;
对 LLM 来说两者都是同一份 tools[] 声明。
"""

from collections.abc import Awaitable, Callable
from dataclasses import dataclass
from enum import StrEnum
from typing import Any

from app.llm import LLMToolSpec  # 业务层工具声明(name/description/parameters)


class ToolSource(StrEnum):
    """工具执行来源，对应前端的本地工具与 MCP 服务筛选。"""

    LOCAL = "local"
    MCP   = "mcp"


class ToolServiceId(StrEnum):
    """工具所属服务；一个 MCP 服务可包含多个细粒度工具。"""

    INTERACTION  = "interaction"
    BOCHA_SEARCH = "bocha_search"
    SANDBOX      = "sandbox"


@dataclass
class ToolDefinition:
    """一个已注册的工具:模型声明、执行函数和管理台元数据。"""

    spec: LLMToolSpec                                    # 给模型的 Schema
    handler: Callable[[dict[str, Any]], Awaitable[str]]  # 参数 → 模型结果文本
    title: str = ""                                      # 管理台展示名称
    summary: str = ""                                    # 管理台用途说明
    source: ToolSource = ToolSource.LOCAL                # 本地或 MCP
    service: ToolServiceId = ToolServiceId.INTERACTION  # 所属服务
    required_setting: str = ""                           # 依赖的必填运行配置


# 全局工具表:工具名 → 定义(权限白名单,只允许执行这里注册的工具)
_REGISTRY: dict[str, ToolDefinition] = {}


def register_tool(definition: ToolDefinition) -> None:
    """注册工具;重名直接报错,避免静默覆盖。"""
    name = definition.spec.name
    if name in _REGISTRY:
        raise ValueError(f"工具已注册: {name}")
    _REGISTRY[name] = definition


def get_tool(name: str) -> ToolDefinition | None:
    """按模型工具名读取注册定义；不存在时返回 None。"""
    return _REGISTRY.get(name)


def all_tools() -> list[ToolDefinition]:
    """返回全部已注册工具定义，供管理台生成配置清单。"""
    return list(_REGISTRY.values())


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
