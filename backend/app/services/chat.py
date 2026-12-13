"""聊天业务：模型/工具循环、搜索去重与结构化提问的暂停恢复。"""

import asyncio
import json
import time
import uuid
from collections.abc import AsyncIterator
from dataclasses import dataclass, field

from app.core.config import get_settings
from app.core.logging import get_logger
from app.llm import (
    LLMClient,
    LLMMessage,
    LLMRequest,
    LLMResponse,
    LLMToolCall,
    LLMUsage,
)
from app.memory import build_context
from app.rag import retrieve, to_system_context
from app.schemas.chat import (  # 聊天事件与响应结构
    ChatMetrics,
    ChatMetricsDetails,
    ChatRunOutput,
    ChatRunRequest,
    ChatStreamEvent,
    ChatStreamEventName,
    ModelTokenUsage,
    RunCompletedData,
    RunContentData,
    RunErrorData,
    RunStartedData,
    ToolCallCompletedData,
    ToolCallStartedData,
    ToolCallStatus,
)
from app.schemas.question import (  # 问题、答案与题目状态结构
    ChatQuestion,
    QuestionAnswer,
    QuestionAnswerRequest,
    QuestionRequestedData,
    QuestionStatus,
)
from app.services import question as question_service
from app.services.user import get_store
from app.tool import all_specs, execute_tool

logger = get_logger(__name__)

_ECHO_CHAR_DELAY = 1
_llm_client = LLMClient.from_settings(get_settings())


@dataclass
class _RunContext:
    """一次运行的状态；答题恢复时从 question_runs 重建。"""

    run_id:             str
    session_id:         str
    messages:           list[LLMMessage]
    turns:              int = 0
    tool_turns:         int = 0
    question_count:     int = 0
    usage:              LLMUsage = field(default_factory=LLMUsage)
    pending_question:   ChatQuestion | None = None
    final_text:         str = ""
    last_had_tool_call: bool = False
    persisted:          bool = False
    stream_output:      bool = True
    search_cache:       dict[str, str] = field(default_factory=dict)
    search_cache_ready: bool = False


def get_llm_client() -> LLMClient:
    return _llm_client


def add_usage(a: LLMUsage, b: LLMUsage) -> LLMUsage:
    """累加多轮模型调用的 token 用量。"""
    return LLMUsage(
        input_tokens=a.input_tokens + b.input_tokens,
        output_tokens=a.output_tokens + b.output_tokens,
        total_tokens=a.total_tokens + b.total_tokens,
    )


def _new_ids(session_id: str = "") -> tuple[str, str]:
    run_id = f"run_{uuid.uuid4().hex[:16]}"
    return run_id, session_id or f"sess_{uuid.uuid4().hex[:12]}"


def _event(name: ChatStreamEventName, data) -> ChatStreamEvent:
    return ChatStreamEvent(event=name, data=data)


def _started_event(run_id: str, session_id: str, agent_id: str) -> ChatStreamEvent:
    return _event(
        ChatStreamEventName.RUN_STARTED,
        RunStartedData(run_id=run_id, session_id=session_id, agent_id=agent_id),
    )


def _tool_message(call: LLMToolCall, content: str) -> LLMMessage:
    return LLMMessage(
        role="tool", content=content, tool_call_id=call.id, name=call.name
    )


async def _initial_messages(message: str, session_id: str) -> list[LLMMessage]:
    """组装记忆、知识库、系统提示词和本轮用户消息。"""
    memory = await build_context(session_id, message)
    chunks = await retrieve(message)
    system = "\n\n".join(
        part for part in (memory.system_prompt, to_system_context(chunks)) if part
    )

    messages = list(memory.history)
    if system:
        messages.insert(0, LLMMessage(role="system", content=system))
    messages.append(LLMMessage(role="user", content=message))
    return messages


def _tool_error(result: str) -> str:
    """读取工具 JSON 中的 error；非 JSON 或成功结果返回空串。"""
    try:
        payload = json.loads(result)
    except (json.JSONDecodeError, TypeError):
        return ""
    if not isinstance(payload, dict):
        return ""
    error = payload.get("error")
    return str(error).strip() if error else ""


def _search_key(arguments: dict) -> str:
    query = str(arguments.get("query", "")).strip()
    return " ".join(query.split()).casefold()


def _restore_search_cache(context: _RunContext) -> None:
    """从历史 web_search 消息恢复缓存，避免答题续跑后重复搜索。"""
    if context.search_cache_ready:
        return
    context.search_cache_ready = True

    calls = {
        call.id: call
        for message in context.messages
        for call in message.tool_calls
        if call.name == "web_search"
    }
    for message in context.messages:
        if message.role != "tool" or message.name != "web_search":
            continue
        call = calls.get(message.tool_call_id or "")
        if call is None or _tool_error(message.content):
            continue
        key = _search_key(call.arguments)
        if key:
            context.search_cache[key] = message.content


def _usage_model(response: LLMResponse, usage: LLMUsage) -> ModelTokenUsage:
    return ModelTokenUsage(
        id=response.model or _llm_client.config.model,
        provider=_llm_client.provider,
        input_tokens=usage.input_tokens,
        output_tokens=usage.output_tokens,
        total_tokens=usage.total_tokens,
    )


async def _save_question(
    context: _RunContext,
    call_id: str,
    question: ChatQuestion,
    messages: list[LLMMessage],
) -> None:
    assert question.expires_at is not None
    await get_store().create_question_run(
        run_id=context.run_id,
        session_id=context.session_id,
        question_id=question.question_id,
        tool_call_id=call_id,
        question_json=question.model_dump_json(),
        messages_json=question_service.serialize_messages(messages),
        turns=context.turns,
        question_count=context.question_count,
        expires_at=question.expires_at,
    )
    context.persisted = True


async def _handle_ask_user(
    context: _RunContext,
    call: LLMToolCall,
    tool_calls: list[LLMToolCall],
    messages: list[LLMMessage],
) -> ChatStreamEvent | None:
    """处理 ask_user；合法问题保存暂停点并返回提问事件。"""
    context.question_count += 1

    # 同批每个 tool_call 都必须有 tool 结果；要求模型下轮单独提问。
    if len(tool_calls) > 1:
        messages.extend(
            _tool_message(item, "ask_user 必须单独调用,请下一轮只调用 ask_user")
            for item in tool_calls
        )
    elif context.question_count > question_service.MAX_QUESTIONS_PER_RUN:
        result = json.dumps(
            {"error": "提问次数已达上限,请基于已有信息继续或说明无法完成"},
            ensure_ascii=False,
        )
        messages.append(_tool_message(call, result))
    else:
        try:
            question = question_service.build_question(call.arguments)
        except Exception as exc:
            result = json.dumps({"error": f"提问参数无效: {exc}"}, ensure_ascii=False)
            messages.append(_tool_message(call, result))
        else:
            await _save_question(context, call.id, question, messages)
            context.messages = messages
            context.pending_question = question
            return _event(
                ChatStreamEventName.QUESTION_REQUESTED,
                QuestionRequestedData(
                    run_id=context.run_id,
                    session_id=context.session_id,
                    question=question,
                ),
            )

    context.messages = messages
    return None


async def _run_tool(
    context: _RunContext, call: LLMToolCall
) -> tuple[str, str, int, bool]:
    """返回工具结果、错误原因、耗时和是否命中搜索缓存。"""
    query = str(call.arguments.get("query", "")).strip()
    started_at = time.monotonic()
    if call.name == "web_search":
        _restore_search_cache(context)
    key = _search_key(call.arguments) if call.name == "web_search" else ""
    cached_result = context.search_cache.get(key) if key else None
    cached = cached_result is not None

    result = cached_result if cached else await execute_tool(call.name, call.arguments)
    duration_ms = round((time.monotonic() - started_at) * 1000)
    error = _tool_error(result)

    if error:
        logger.info(
            "工具调用失败 run=%s tool_call_id=%s name=%s query=%r "
            "duration_ms=%s error=%s",
            context.run_id,
            call.id,
            call.name,
            query,
            duration_ms,
            error[:500],
        )
    else:
        logger.info(
            "工具调用成功 run=%s tool_call_id=%s name=%s query=%r "
            "duration_ms=%s cached=%s result=%s",
            context.run_id,
            call.id,
            call.name,
            query,
            duration_ms,
                cached,
            result
        )

    if key and not error and not cached:
        context.search_cache[key] = result
    return result, error, duration_ms, cached


async def _run_llm_turn(
    context: _RunContext, *, allow_tools: bool = True
) -> AsyncIterator[ChatStreamEvent]:
    """执行一次模型调用及本轮工具，结果写回 context。"""
    context.pending_question = None
    context.last_had_tool_call = False
    request = LLMRequest(
        messages=context.messages,
        tools=all_specs() if allow_tools else [],
    )
    parts: list[str] = []
    tool_calls: list[LLMToolCall] = []
    response: LLMResponse | None = None

    if context.stream_output:
        config = getattr(_llm_client, "config", None)
        timeout = getattr(config, "stream_total_timeout", 120.0)
        try:
            async with asyncio.timeout(timeout):
                async for chunk in _llm_client.stream_events(request):
                    if chunk.text:
                        parts.append(chunk.text)
                        yield _event(
                            ChatStreamEventName.RUN_CONTENT,
                            RunContentData(delta=chunk.text),
                        )
                    if chunk.tool_calls:
                        tool_calls = chunk.tool_calls
        except TimeoutError as exc:
            raise TimeoutError(f"模型流式调用超过 {timeout:g} 秒未完成") from exc
    else:
        response = await _llm_client.invoke(request)
        parts.append(response.text)
        tool_calls = response.tool_calls
        context.usage = add_usage(context.usage, response.usage)

    context.turns += 1
    context.tool_turns += 1
    context.final_text = response.text if response else "".join(parts)
    context.last_had_tool_call = bool(tool_calls)
    if not tool_calls:
        return

    messages = [
        *context.messages,
        LLMMessage(role="assistant", content=context.final_text, tool_calls=tool_calls),
    ]

    ask_calls = [call for call in tool_calls if call.name == "ask_user"]
    if ask_calls:
        event = await _handle_ask_user(context, ask_calls[0], tool_calls, messages)
        if event is not None:
            yield event
        return

    for call in tool_calls:
        yield _event(
            ChatStreamEventName.TOOL_CALL_STARTED,
            ToolCallStartedData(
                tool_call_id=call.id,
                tool_name=call.name,
                tool_args=json.dumps(call.arguments, ensure_ascii=False),
            ),
        )
        result, error, duration_ms, cached = await _run_tool(context, call)
        yield _event(
            ChatStreamEventName.TOOL_CALL_COMPLETED,
            ToolCallCompletedData(
                tool_call_id=call.id,
                tool_name=call.name,
                content=result[:1000],
                status=ToolCallStatus.ERROR if error else ToolCallStatus.SUCCESS,
                error=bool(error),
                error_message=error[:1000],
                duration_ms=duration_ms,
                cached=cached,
            ),
        )
        messages.append(_tool_message(call, result))

    context.messages = messages


async def _stream_until_pause(context: _RunContext) -> AsyncIterator[ChatStreamEvent]:
    """运行工具循环，直到回答完成、等待用户输入或达到轮数上限。"""
    while context.tool_turns < question_service.MAX_TOOL_TURNS:
        async for event in _run_llm_turn(context):
            yield event

        if context.pending_question is not None:
            return
        if not context.last_had_tool_call:
            break
    else:
        context.messages.append(
            LLMMessage(
                role="user",
                content="工具调用轮数已达上限,请基于已有信息直接给出最终回答,不要再调用工具。",
            )
        )
        async for event in _run_llm_turn(context, allow_tools=False):
            yield event

    if context.persisted:
        await get_store().update_question_run(context.run_id, status="completed")


def _completed_event(run_id: str, session_id: str, content: str) -> ChatStreamEvent:
    return _event(
        ChatStreamEventName.RUN_COMPLETED,
        RunCompletedData(run_id=run_id, session_id=session_id, content=content),
    )


def _error_event(run_id: str, prefix: str, exc: Exception) -> ChatStreamEvent:
    reason = str(exc) if isinstance(exc, TimeoutError) else type(exc).__name__
    return _event(
        ChatStreamEventName.RUN_ERROR,
        RunErrorData(run_id=run_id, message=f"{prefix}: {reason}"),
    )


async def _stream_with_errors(
    context: _RunContext, *, error_prefix: str
) -> AsyncIterator[ChatStreamEvent]:
    """执行剩余流程，统一处理流式错误与完成事件。"""
    try:
        async for event in _stream_until_pause(context):
            yield event
        if context.pending_question is None:
            yield _completed_event(
                context.run_id, context.session_id, context.final_text
            )
    except Exception as exc:
        logger.info("Agent 运行失败 run=%s", context.run_id, exc_info=True)
        if context.persisted:
            await get_store().update_question_run(context.run_id, status="error")
        yield _error_event(context.run_id, error_prefix, exc)


def llm_enabled() -> bool:
    return _llm_client.config.is_configured


async def stream_chat(req: ChatRunRequest) -> AsyncIterator[ChatStreamEvent]:
    """新对话流式入口。"""
    run_id, session_id = _new_ids(req.session_id)
    agent_id = "llm" if llm_enabled() else "echo"
    yield _started_event(run_id, session_id, agent_id)

    if not llm_enabled():
        for char in req.message:
            await asyncio.sleep(_ECHO_CHAR_DELAY)
            yield _event(ChatStreamEventName.RUN_CONTENT, RunContentData(delta=char))
        yield _completed_event(run_id, session_id, req.message)
        return

    try:
        messages = await _initial_messages(req.message, session_id)
    except Exception as exc:
        logger.info("初始化聊天失败 run_id=%s", run_id, exc_info=True)
        yield _error_event(run_id, "模型调用失败", exc)
        return

    context = _RunContext(run_id=run_id, session_id=session_id, messages=messages)
    async for event in _stream_with_errors(context, error_prefix="模型调用失败"):
        yield event


async def prepare_answer(question_id: str, answer: QuestionAnswer) -> _RunContext:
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
    context = _RunContext(
        run_id=row.run_id,
        session_id=row.session_id,
        messages=messages,
        turns=row.turns,
        question_count=row.question_count,
        persisted=True,
    )
    await store.update_question_run(
        row.run_id,
        status="running",
        messages_json=question_service.serialize_messages(messages),
    )
    return context


async def resume_answer_stream(context: _RunContext) -> AsyncIterator[ChatStreamEvent]:
    """答题成功后续跑；调用方先执行 prepare_answer。"""
    yield _started_event(context.run_id, context.session_id, "llm")
    async for event in _stream_with_errors(context, error_prefix="恢复对话失败"):
        yield event


async def _run_to_output(
    context: _RunContext, *, with_usage: bool = False
) -> ChatRunOutput:
    """消费模型/工具循环并汇总为非流式响应。"""
    parts: list[str] = []
    async for event in _stream_until_pause(context):
        if event.event == ChatStreamEventName.RUN_CONTENT:
            parts.append(event.data.delta)

    if context.pending_question is not None:
        return ChatRunOutput(
            run_id=context.run_id,
            session_id=context.session_id,
            agent_id="llm",
            content="".join(parts),
            status="waiting_input",
            question=context.pending_question,
        )

    models = []
    if with_usage:
        response = LLMResponse(text=context.final_text)
        models = [_usage_model(response, context.usage)]
    return ChatRunOutput(
        run_id=context.run_id,
        session_id=context.session_id,
        agent_id="llm",
        content=context.final_text or "".join(parts),
        status="completed",
        metrics=ChatMetrics(details=ChatMetricsDetails(model=models)),
    )


async def answer_question_once(
    question_id: str, req: QuestionAnswerRequest
) -> ChatRunOutput:
    """非流式答题：校验、续跑并汇总结果。"""
    context = await prepare_answer(question_id, req)
    try:
        return await _run_to_output(context)
    except Exception:
        logger.info("答题续跑失败 run=%s", context.run_id, exc_info=True)
        await get_store().update_question_run(context.run_id, status="error")
        return ChatRunOutput(
            run_id=context.run_id,
            session_id=context.session_id,
            agent_id="llm",
            status="error",
        )


async def chat_once(req: ChatRunRequest) -> ChatRunOutput:
    """非流式新对话；遇到 ask_user 返回 waiting_input + question。"""
    run_id, session_id = _new_ids(req.session_id)
    if not llm_enabled():
        return ChatRunOutput(
            run_id=run_id,
            session_id=session_id,
            agent_id="echo",
            content=req.message,
        )

    messages = await _initial_messages(req.message, session_id)
    context = _RunContext(
        run_id=run_id,
        session_id=session_id,
        messages=messages,
        stream_output=False,
    )
    return await _run_to_output(context, with_usage=True)
