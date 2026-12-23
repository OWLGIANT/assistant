"""问答轨迹服务:链路追踪的查询编排，按用户隔离。"""

from fastapi import HTTPException, status

from app.core.logging import get_logger
from app.schemas.trace import TraceDetailOutput, TraceListItem, TraceListOutput
from app.services.user import get_store

logger = get_logger(__name__)


def _tools_count(trace) -> int:
    """统计工具调用次数，tools 为 JSON 列表。"""
    return len(trace.tools or [])


async def list_traces(
    user_id: str,
    session_id: str | None = None,
    limit: int = 50,
) -> TraceListOutput:
    """列出当前用户的运行轨迹，可按会话过滤。"""
    rows = await get_store().list_agent_traces(user_id, session_id, limit)
    items = [
        TraceListItem(
            run_id=row.run_id,
            session_id=row.session_id,
            question=row.question or "",
            status=row.status or "ok",
            steps_count=row.steps_count or 0,
            tools_count=_tools_count(row),
            tokens_in=row.tokens_in or 0,
            tokens_out=row.tokens_out or 0,
            duration_ms=row.duration_ms or 0,
            created_at=row.created_at,
        )
        for row in rows
    ]
    return TraceListOutput(items=items, total=len(items))


async def get_trace(run_id: str, user_id: str) -> TraceDetailOutput:
    """查询当前用户的单次运行轨迹详情；跨用户访问一律按不存在处理。"""
    row = await get_store().get_agent_trace(run_id)
    if row is None or row.user_id != user_id:
        raise HTTPException(
            status_code=status.HTTP_404_NOT_FOUND, detail="运行轨迹不存在"
        )
    return TraceDetailOutput(
        run_id=row.run_id,
        session_id=row.session_id,
        question=row.question or "",
        answer=row.answer or "",
        status=row.status or "ok",
        steps=row.steps or [],
        tools=row.tools or [],
        steps_count=row.steps_count or 0,
        tokens_in=row.tokens_in or 0,
        tokens_out=row.tokens_out or 0,
        duration_ms=row.duration_ms or 0,
        knowledge_citations=row.knowledge_citations or [],
        created_at=row.created_at,
    )
