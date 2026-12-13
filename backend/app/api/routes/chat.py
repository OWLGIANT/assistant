"""聊天路由:对话与问题作答接口,只做 HTTP/SSE 协议适配。

- POST /chat/run:新对话,stream=true 返回 SSE;
- POST /chat/questions/{question_id}/answer:提交答案并恢复 Agent;
- 参数校验、答案规则、暂停点恢复均在 services 层。
"""

from fastapi import APIRouter, HTTPException  # FastAPI:路由与可预期 HTTP 错误
from fastapi.responses import StreamingResponse  # FastAPI:SSE 响应

from app.schemas.chat import ChatRunOutput, ChatRunRequest  # 内部:聊天契约
from app.schemas.question import QuestionAnswerRequest  # 内部:答题请求
from app.services import chat as chat_service  # 内部:聊天业务编排
from app.services.question import QuestionFlowError  # 内部:答题业务错误

router = APIRouter()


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


@router.post("/run", response_model=ChatRunOutput, summary="对话(SSE 流式 / JSON 非流式)")
async def run_chat(req: ChatRunRequest):
    """发起新对话;Agent 提问时以 QuestionRequested 事件或 waiting_input 返回。"""
    if req.stream:
        return _streaming_response(chat_service.stream_chat(req))
    return await chat_service.chat_once(req)


@router.post(
    "/questions/{question_id}/answer",
    response_model=ChatRunOutput,
    summary="回答 Agent 的结构化问题并续跑",
)
async def answer_question(question_id: str, req: QuestionAnswerRequest):
    """校验答案;流式模式在建立 SSE 前完成抢占,业务错误可直接返回 HTTP 状态码。"""
    if req.stream:
        try:
            context = await chat_service.prepare_answer(question_id, req)
        except QuestionFlowError as exc:
            raise HTTPException(status_code=exc.status_code, detail=exc.message) from exc
        return _streaming_response(chat_service.resume_answer_stream(context))

    try:
        return await chat_service.answer_question_once(question_id, req)
    except QuestionFlowError as exc:
        raise HTTPException(status_code=exc.status_code, detail=exc.message) from exc
