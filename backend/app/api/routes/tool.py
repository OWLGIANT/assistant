"""工具与 MCP 配置路由：仅做 HTTP 参数适配，逻辑在 services 层。"""

from fastapi import APIRouter, Query

from app.schemas.tool import ToolConfigResponse, ToolConfigUpdateRequest
from app.services import tool_config as tool_config_service

router = APIRouter()


@router.get("", response_model=ToolConfigResponse, summary="查询工具与 MCP 配置")
async def get_tool_config(
    user_id: str = Query(default="", max_length=64),
) -> ToolConfigResponse:
    """返回三级开关、可用状态和工具 Schema，不返回任何密钥。"""
    return await tool_config_service.get_config(user_id)


@router.patch("/config", response_model=ToolConfigResponse, summary="更新工具开关")
async def update_tool_config(
    req: ToolConfigUpdateRequest,
) -> ToolConfigResponse:
    """局部更新分类、服务或单个工具开关。"""
    return await tool_config_service.update_config(req.user_id, req)


@router.delete("/config", response_model=ToolConfigResponse, summary="恢复默认工具配置")
async def reset_tool_config(
    user_id: str = Query(default="", max_length=64),
) -> ToolConfigResponse:
    """清除当前用户的全部工具偏好覆盖。"""
    return await tool_config_service.reset_config(user_id)
