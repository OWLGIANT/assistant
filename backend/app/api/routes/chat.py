"""聊天路由:对话与问题作答接口,只做 HTTP/SSE 协议适配。

- POST /chat/run:新对话,返回 SSE 事件流;
- GET /chat/sessions、GET /chat/sessions/{id}/messages:查询历史;
- DELETE /chat/sessions/{id}:删除单个会话;
- POST /chat/sessions/delete:批量删除会话;
- POST /chat/questions/{question_id}/answer:提交答案并恢复 Agent;
- 参数校验、答案规则、暂停点恢复均在 services 层。
"""

from fastapi import APIRouter, HTTPException  # FastAPI:路由与可预期 HTTP 错误
from fastapi.responses import StreamingResponse  # FastAPI:SSE 响应
from pydantic import BaseModel  # 外部:请求体校验

from app.schemas.chat import (  # 内部:聊天与历史记录契约
    ChatMessageListOutput,
    ChatRunRequest,
    ChatSessionListOutput,
)
from app.schemas.question import QuestionAnswer  # 内部:答题请求
from app.services import chat as chat_service  # 内部:新对话业务
from app.services import question_run as question_run_service  # 内部:答题恢复业务
from app.services.question import QuestionFlowError  # 内部:答题业务错误

router = APIRouter()


class DeleteSessionsRequest(BaseModel):
    """批量删除会话请求。"""
    session_ids: list[str]
    user_id: str = ""


class DeleteSessionsResponse(BaseModel):
    """批量删除会话响应。"""
    deleted_count: int


def _sse_frame(event) -> str:
    """把结构事件序列化为 SSE 帧(event + data,双换行结尾)。"""
    return f"event: {event.event.value}\ndata: {event.data.model_dump_json()}\n\n"


def _streaming_response(events) -> StreamingResponse:
    """把业务事件异步迭代器包装为统一 SSE 响应。"""

    async def event_generator():
        async for event in events:
            yield _sse_frame(event)

    return StreamingResponse(
        event_generator(),
        media_type="text/event-stream",
        headers={"Cache-Control": "no-cache", "X-Accel-Buffering": "no"},
    )


@router.post(
    "/run",
    response_class=StreamingResponse,
    responses={200: {"content": {"text/event-stream": {}}}},
    summary="对话(SSE 流式)",
)
async def run_chat(req: ChatRunRequest):
    """发起新对话;Agent 提问时以 QuestionRequested 事件返回。"""
    await chat_service.preflight_chat_access(req)
    return _streaming_response(chat_service.stream_chat(req))


@router.get(
    "/sessions",
    response_model=ChatSessionListOutput,
    summary="查询当前用户的历史会话",
)
async def list_sessions(user_id: str = "") -> ChatSessionListOutput:
    """按更新时间倒序返回会话；正式鉴权接入前由调用方传 user_id。"""
    return await chat_service.list_sessions(user_id)


@router.get(
    "/sessions/{session_id}/messages",
    response_model=ChatMessageListOutput,
    summary="查询历史会话消息",
)
async def list_session_messages(
    session_id: str, user_id: str = ""
) -> ChatMessageListOutput:
    """校验 user_id 与会话归属后，按时间正序返回可展示消息。"""
    return await chat_service.list_session_messages(session_id, user_id)


@router.post(
    "/questions/{question_id}/answer",
    response_class=StreamingResponse,
    responses={200: {"content": {"text/event-stream": {}}}},
    summary="回答 Agent 的结构化问题并续跑(SSE)",
)
async def answer_question(question_id: str, req: QuestionAnswer):
    """校验答案;建立 SSE 前完成抢占,业务错误可直接返回 HTTP 状态码。"""
    try:
        context = await question_run_service.prepare_answer(question_id, req)
    except QuestionFlowError as exc:
        raise HTTPException(status_code=exc.status_code, detail=exc.message) from exc
    return _streaming_response(question_run_service.resume_answer_stream(context))


@router.delete(
    "/sessions/{session_id}",
    summary="删除单个会话",
)
async def delete_session(session_id: str, user_id: str = "") -> dict:
    """删除指定会话及其所有消息;需校验用户归属。"""
    await chat_service.delete_session(session_id, user_id)
    return {"success": True}


@router.post(
    "/sessions/delete",
    response_model=DeleteSessionsResponse,
    summary="批量删除会话",
)
async def delete_sessions_batch(req: DeleteSessionsRequest) -> DeleteSessionsResponse:
    """批量删除会话;只删除属于该用户的会话,返回实际删除数量。"""
    deleted_count = await chat_service.delete_sessions_batch(
        req.session_ids, req.user_id
    )
    return DeleteSessionsResponse(deleted_count=deleted_count)
