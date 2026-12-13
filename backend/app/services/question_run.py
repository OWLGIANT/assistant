"""结构化问题的答题恢复：校验、抢占暂停点并继续 Agent 运行。"""

from collections.abc import AsyncIterator

from app.core.logging import get_logger
from app.llm import LLMUsage
from app.schemas.chat import ChatRunOutput, ChatStreamEvent
from app.schemas.question import (
    ChatQuestion,
    QuestionAnswer,
    QuestionAnswerRequest,
    QuestionStatus,
)
from app.services import question as question_service
from app.services import runner
from app.services.user import get_store

logger = get_logger(__name__)


def _configured_model() -> str:
    """读取当前配置的模型名，作为续跑轨迹的默认模型。"""
    return runner._configured_model()


async def prepare_answer(
    question_id: str, answer: QuestionAnswer
) -> runner.RunContext:
    """校验并原子抢占问题，返回可恢复的运行上下文。"""
    store = get_store()
    row = await store.get_question_run(question_id)
    if row is None:
        raise question_service.QuestionFlowError("问题不存在", 404)
    if row.status != QuestionStatus.PENDING.value:
        raise question_service.QuestionFlowError("问题已回答或已失效,请勿重复提交", 409)
    if question_service.is_expired(row.expires_at):
        await store.update_question_run(row.run_id, status=QuestionStatus.EXPIRED.value)
        raise question_service.QuestionFlowError("问题已过期,请重新发起对话", 410)

    question = ChatQuestion.model_validate_json(row.question_json)
    question_service.validate_answer(question, answer)

    status = QuestionStatus.SKIPPED if answer.skipped else QuestionStatus.ANSWERED
    if not await store.claim_question_run(
        question_id,
        answer_json=answer.model_dump_json(),
        new_status=status.value,
    ):
        raise question_service.QuestionFlowError("问题已被处理,请勿重复提交", 409)

    messages = question_service.deserialize_messages(row.messages_json)
    messages = question_service.append_answer_to_messages(
        messages, row.tool_call_id, question_service.answer_tool_payload(answer)
    )
    trace = await store.get_agent_trace(row.run_id)
    context = runner.RunContext(
        run_id=row.run_id,
        session_id=row.session_id,
        messages=messages,
        turns=row.turns,
        tool_turns=row.turns,
        question_count=row.question_count,
        persisted=True,
        user_id=trace.user_id if trace else "",
        question=trace.question if trace else "",
        model=_configured_model(),
        steps=list(trace.steps) if trace else [],
        tools=list(trace.tools) if trace else [],
        prior_duration_ms=trace.duration_ms if trace else 0,
    )
    if trace:
        context.usage = LLMUsage(
            input_tokens=trace.tokens_in,
            output_tokens=trace.tokens_out,
            total_tokens=trace.tokens_in + trace.tokens_out,
        )
    await runner.persist_new_messages(context, messages[-1:])
    await store.update_question_run(
        row.run_id,
        status="running",
        messages_json=question_service.serialize_messages(messages),
    )
    return context


async def resume_answer_stream(
    context: runner.RunContext,
) -> AsyncIterator[ChatStreamEvent]:
    """答题成功后续跑；调用方先执行 prepare_answer。"""
    yield runner.started_event(context.run_id, context.session_id, "llm")
    async for stream_event in runner.stream_with_errors(
        context, error_prefix="恢复对话失败"
    ):
        yield stream_event


async def answer_question_once(
    question_id: str, req: QuestionAnswerRequest
) -> ChatRunOutput:
    """非流式答题：校验、续跑并汇总结果。"""
    context = await prepare_answer(question_id, req)
    try:
        return await runner.run_to_output(context)
    except Exception as exc:
        logger.info("答题续跑失败 run=%s", context.run_id, exc_info=True)
        context.status = runner.ChatRunStatus.ERROR
        context.error_message = str(exc)[:2000] or type(exc).__name__
        context.steps.append({"error": context.error_message})
        await get_store().update_question_run(context.run_id, status="error")
        await runner.persist_run(context)
        return ChatRunOutput(
            run_id=context.run_id,
            session_id=context.session_id,
            agent_id="llm",
            status="error",
        )
