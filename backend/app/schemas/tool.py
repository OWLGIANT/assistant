"""工具与 MCP 配置的 API 契约。

配置分三层保存：来源分类(category) → 服务(service) → 具体工具(tool)。
enabled 表示用户自己的选择；effective_enabled 还综合父级开关和运行条件，
只有 effective_enabled=true 的工具才会注入模型并允许执行。
"""

from datetime import datetime
from enum import StrEnum
from typing import Any

from pydantic import BaseModel, Field


class ToolConfigScope(StrEnum):
    """可独立配置的层级。"""

    CATEGORY = "category"  # 工具来源分类：local / mcp
    SERVICE  = "service"   # MCP 服务或内置能力分组
    TOOL     = "tool"      # 单个模型工具


class ToolConfigChange(BaseModel):
    """一项开关变更；target 分别对应来源、服务 ID 或工具名。"""

    scope:   ToolConfigScope
    target:  str = Field(min_length=1, max_length=100)
    enabled: bool


class ToolConfigUpdateRequest(BaseModel):
    """局部更新请求：一次可提交多个层级的开关。"""

    user_id: str = Field(default="", max_length=64)
    changes: list[ToolConfigChange] = Field(min_length=1, max_length=100)


class ToolCategoryItem(BaseModel):
    """工具来源分类及其汇总状态。"""

    source:        str
    name:          str
    description:   str
    enabled:       bool  # 用户保存的分类开关
    service_count: int
    tool_count:    int
    active_count:  int  # 分类内实际可调用的工具数


class ToolServiceItem(BaseModel):
    """一个本地能力分组或远程 MCP 服务。"""

    id:                str
    name:              str
    description:       str
    source:            str
    enabled:           bool  # 用户保存的服务开关
    available:         bool  # 密钥、端点等运行条件是否就绪
    unavailable_reason: str = ""
    tool_count:        int
    active_count:      int


class ToolItem(BaseModel):
    """单个可被模型调用的工具。"""

    name:               str
    title:              str
    description:        str
    source:             str
    service:            str
    enabled:            bool  # 用户保存的工具开关
    category_enabled:   bool
    service_enabled:    bool
    available:          bool
    effective_enabled:  bool  # 父级开关与运行条件全部满足时才为 true
    unavailable_reason: str = ""
    input_schema:       dict[str, Any] = Field(default_factory=dict)


class ToolConfigResponse(BaseModel):
    """完整工具清单与当前用户的配置快照。"""

    user_id:    str
    categories: list[ToolCategoryItem]
    services:   list[ToolServiceItem]
    tools:      list[ToolItem]
    updated_at: datetime | None = None  # 最近一次偏好更新时间；从未保存时为空
