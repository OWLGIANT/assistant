"""本地工具包:工具声明、注册表白名单与执行入口。

用法:
    from app.tool import all_specs, execute_tool
    specs = all_specs()                       # 注入 LLMRequest.tools
    result = await execute_tool(name, args)   # 执行模型声明的工具调用

新增本地工具:在本目录新建 xxx.py(定义 ToolDefinition + register()),
然后在 _register_builtin() 里注册。博查搜索等 MCP 工具由 app.mcp 提供,
同样注册进这张表,对 LLM 和运行器保持透明。
"""

from app.mcp import bocha_search

from . import ask_user
from .base import ToolDefinition, all_specs, execute_tool, register_tool


def _register_builtin() -> None:
    """注册全部内置工具(按名字判重,重复 import 不会重复注册)。"""
    from .base import _REGISTRY

    definitions = (
        ToolDefinition(
            spec=bocha_search.WEB_SEARCH_SPEC,
            handler=bocha_search.search,
        ),
        ask_user.ASK_USER,
    )
    for definition in definitions:
        if definition.spec.name not in _REGISTRY:
            register_tool(definition)


_register_builtin()

__all__ = [
    "ToolDefinition",
    "all_specs",
    "execute_tool",
    "register_tool",
]
