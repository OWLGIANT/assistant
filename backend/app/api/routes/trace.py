"""问答轨迹 HTTP 接口:链路追踪列表与详情，业务逻辑收敛在 services.trace。"""

from fastapi import APIRouter

from app.schemas.trace import TraceDetailOutput, TraceListOutput
from app.services import trace as trace_service

router = APIRouter()


@router.get("", response_model=TraceListOutput)
async def list_traces(
    user_id: str = "", session_id: str | None = None, limit: int = 50
) -> TraceListOutput:
    """列出当前用户的运行轨迹，可按会话过滤。"""
    return await trace_service.list_traces(user_id, session_id, limit)


@router.get("/{run_id}", response_model=TraceDetailOutput)
async def get_trace(run_id: str, user_id: str = "") -> TraceDetailOutput:
    """查询当前用户的单次运行轨迹详情。"""
    return await trace_service.get_trace(run_id, user_id)
