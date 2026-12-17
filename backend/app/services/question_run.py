"""结构化问题的答题恢复：校验、抢占暂停点并继续 Agent 运行。"""

from collections.abc import AsyncIterator

from app.core.logging import get_logger
from app.llm import LLMUsage
from app.schemas.chat import ChatStreamEvent
from app.schemas.question import (
    ChatQuestion,
    QuestionAnswer,
    QuestionStatus,
)
from app.services import question as question_service
from app.services import runner
from app.services.tool_config import load_policy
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
    user_id = trace.user_id if trace else ""
    if not user_id:
        chat_session = await store.get_chat_session_by_id(row.session_id)
        if chat_session is not None:
            user_id = chat_session.user_id
    tool_policy = await load_policy(user_id)
    context = runner.RunContext(
        run_id=row.run_id,
        session_id=row.session_id,
        messages=messages,
        turns=row.turns,
        tool_turns=row.turns,
        question_count=row.question_count,
        persisted=True,
        user_id=user_id,
        tool_policy=tool_policy,
        question=trace.question if trace else "",
        model=_configured_model(),
        steps=list(trace.steps) if trace else [],
        tools=list(trace.tools) if trace else [],
        prior_duration_ms=trace.duration_ms if trace else 0,
        knowledge_citations=(
            list(trace.knowledge_citations or []) if trace else []
        ),
    )
    if trace:
        context.usage = LLMUsage(
            input_tokens=trace.tokens_in,
            output_tokens=trace.tokens_out,
            total_tokens=trace.tokens_in + trace.tokens_out,
        )
    chat_session = await store.get_chat_session(row.session_id, user_id=user_id)
    if chat_session is not None and chat_session.knowledge_bases_configured:
        session_kb_ids = await store.list_session_knowledge_base_ids(row.session_id)
    else:
        session_kb_ids = await store.list_agent_knowledge_base_ids(
            user_id, "llm"
        )
    if session_kb_ids:
        from app.rag.domains import KnowledgeDomain
        from app.rag.medical_safety import (
            check_medical_safety,
            get_safety_response,
        )

        domain_map = await store.map_knowledge_base_domains(session_kb_ids)
        if KnowledgeDomain.MEDICAL_HEALTH.value in domain_map.values():
            option_by_value = {option.value: option for option in question.options}
            answer_parts = []
            for value in answer.selected_values:
                option = option_by_value.get(value)
                answer_parts.append(value)
                if option is not None:
                    answer_parts.extend([option.label, option.description])
            answer_parts.append(answer.custom_text or "")
            answer_text = " ".join(answer_parts)
            decision = check_medical_safety(answer_text)
            if decision.blocked:
                from app.schemas.chat import ChatRunStatus

                context.final_text = get_safety_response(decision.action)
                context.knowledge_citations = []
                context.status = ChatRunStatus.COMPLETED
                context.steps.append(
                    {
                        "type": "medical_safety_block",
                        "reason": decision.reason,
                        "source": "question_answer",
                        "model_called": False,
                    }
                )
                await store.add_chat_message(
                    row.session_id, "assistant", context.final_text
                )
                await runner.persist_run(context, record_usage=False)
                await store.update_question_run(row.run_id, status="completed")
                return context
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
    """答题成功后续跑；安全拦截上下文直接返回固定提示。"""
    yield runner.started_event(context.run_id, context.session_id, "llm")
    if any(step.get("type") == "medical_safety_block" for step in context.steps):
        from app.schemas.chat import ChatStreamEventName, RunContentData

        yield runner.event(
            ChatStreamEventName.RUN_CONTENT,
            RunContentData(delta=context.final_text),
        )
        yield runner.completed_event(
            context.run_id,
            context.session_id,
            context.final_text,
            context.knowledge_citations,
        )
        return
    async for stream_event in runner.stream_with_errors(
        context, error_prefix="恢复对话失败"
    ):
        yield stream_event
