"""本地工具包:工具声明、注册表白名单与执行入口。

用法:
    from app.tool import all_specs, execute_tool
    specs = all_specs()                       # 注入 LLMRequest.tools
    result = await execute_tool(name, args)   # 执行模型声明的工具调用

新增工具:在本目录新建 xxx.py(定义 ToolDefinition + register()),
然后在 _register_builtin() 里调用它的 register()。
MCP 工具后续可注册进同一张表(执行器改为远程 MCP 调用),对 LLM 透明。
"""

from . import ask_user, web_search
from .base import ToolDefinition, all_specs, execute_tool, register_tool


def _register_builtin() -> None:
    """注册全部内置工具(按名字判重,重复 import 不会重复注册)。"""
    from .base import _REGISTRY

    for module, definition in (
        (web_search, web_search.WEB_SEARCH),
        (ask_user, ask_user.ASK_USER),
    ):
        if definition.spec.name not in _REGISTRY:
            module.register()


_register_builtin()

__all__ = [
    "ToolDefinition",
    "all_specs",
    "execute_tool",
    "register_tool",
]
