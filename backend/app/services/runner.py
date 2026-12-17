"""Agent 运行器：模型/工具循环、搜索去重、提问暂停与结果汇总。"""

import asyncio
import json
import time
from collections.abc import AsyncIterator
from dataclasses import asdict, dataclass, field

from app.core.config import get_settings
from app.core.logging import get_logger
from app.llm import (
    LLMClient,
    LLMMessage,
    LLMRequest,
    LLMResponse,
    LLMToolCall,
    LLMUsage,
    MessageRole,
)
from app.schemas.chat import (
    ChatCitation,
    ChatMetrics,
    ChatMetricsDetails,
    ChatRunOutput,
    ChatRunStatus,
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
from app.schemas.question import ChatQuestion, QuestionRequestedData
from app.services import question as question_service
from app.services.tool_config import ToolPolicy
from app.services.user import get_store
from app.store.session import ChatMessageRecord
from app.tool import execute_tool

logger = get_logger(__name__)

_llm_client = LLMClient.from_settings(get_settings())


@dataclass
class RunContext:
    """一次运行的状态；答题恢复时从 question_runs 重建。"""

    run_id:             str                                           # 本次 Agent 运行的唯一标识，用于关联事件、日志和提问记录
    session_id:         str                                           # 所属会话 ID，用于消息归属和会话持久化
    messages:           list[LLMMessage]                              # 完整对话历史，包含工具调用及工具结果，作为下一轮模型输入
    turns:              int = 0                                       # 已完成的模型调用轮数，每收到一次模型响应加一
    tool_turns:         int = 0                                       # 已消耗的工具循环轮数，用于限制最大工具调用轮数
    question_count:     int = 0                                       # 本次运行已发起的 ask_user 提问次数，用于限制提问次数
    usage:              LLMUsage = field(default_factory=LLMUsage)    # 多轮模型调用累计的 token 用量
    pending_question:   ChatQuestion | None = None                    # 等待用户回答的问题；非空时表示运行暂停
    final_text:         str = ""                                      # 最近一轮模型生成的文本，运行结束时作为最终回答
    last_had_tool_call: bool = False                                  # 最近一轮模型响应是否包含工具调用，决定是否继续工具循环
    persisted:          bool = False                                  # 是否已关联 question_runs 持久化记录，用于更新运行状态
    stream_output:      bool = True                                   # 是否流式调用模型并向前端推送文本增量
    search_cache:       dict[str, str] = field(default_factory=dict)  # 规范化搜索词的结果缓存，避免重复搜索
    search_cache_ready: bool = False                                  # 是否已从历史工具消息恢复搜索缓存，确保只恢复一次
    user_id:            str = ""                                      # 归属用户 ID，仅用于数据归属和审计
    question:           str = ""                                      # 本次用户原始问题，用于轨迹和用量台账
    model:              str = ""                                      # 实际或配置的模型名，用于用量统计
    status:             ChatRunStatus = ChatRunStatus.RUNNING         # 当前持久化运行状态
    error_message:      str = ""                                      # 运行失败原因，成功时为空
    started_at:         float = field(default_factory=time.monotonic) # 本次进程内运行起点，用于计算耗时
    steps:              list[dict] = field(default_factory=list)      # 每轮模型决策与文本摘要
    tools:              list[dict] = field(default_factory=list)     # 每次工具调用的参数、结果和耗时
    prior_duration_ms:  int = 0                                       # 答题前已消耗的运行时长，续跑时累加
    knowledge_citations: list[dict] = field(default_factory=list)    # 本轮知识库来源快照
    tool_policy: ToolPolicy = field(default_factory=ToolPolicy)  # 本轮工具开关快照


def get_llm_client() -> LLMClient:
    return _llm_client


def llm_enabled() -> bool:
    return _llm_client.config.is_configured


def add_usage(a: LLMUsage, b: LLMUsage) -> LLMUsage:
    """累加多轮模型调用的 token 用量。"""
    return LLMUsage(
        input_tokens=a.input_tokens + b.input_tokens,
        output_tokens=a.output_tokens + b.output_tokens,
        total_tokens=a.total_tokens + b.total_tokens,
    )


def event(name: ChatStreamEventName, data) -> ChatStreamEvent:
    return ChatStreamEvent(event=name, data=data)


def started_event(run_id: str, session_id: str, agent_id: str) -> ChatStreamEvent:
    return event(
        ChatStreamEventName.RUN_STARTED,
        RunStartedData(run_id=run_id, session_id=session_id, agent_id=agent_id),
    )


def completed_event(
    run_id: str, session_id: str, content: str, citations: list[dict] | None = None
) -> ChatStreamEvent:
    from app.schemas.chat import ChatCitation

    return event(
        ChatStreamEventName.RUN_COMPLETED,
        RunCompletedData(
            run_id=run_id,
            session_id=session_id,
            content=content,
            citations=[ChatCitation(**item) for item in (citations or [])],
        ),
    )


def error_event(run_id: str, prefix: str, exc: Exception) -> ChatStreamEvent:
    reason = str(exc) if isinstance(exc, TimeoutError) else type(exc).__name__
    return event(
        ChatStreamEventName.RUN_ERROR,
        RunErrorData(run_id=run_id, message=f"{prefix}: {reason}"),
    )


def _tool_message(call: LLMToolCall, content: str) -> LLMMessage:
    return LLMMessage(
        role=MessageRole.TOOL, content=content, tool_call_id=call.id, name=call.name
    )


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


def _restore_search_cache(context: RunContext) -> None:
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


def _message_records(
    messages: list[LLMMessage], usage: LLMUsage | None = None
) -> list[ChatMessageRecord]:
    """把运行期消息转换为 chat_messages 记录，保留工具调用关联信息。"""
    records = []
    for message in messages:
        if message.role == MessageRole.TOOL:
            tool_data = [{"id": message.tool_call_id, "name": message.name}]
        else:
            tool_data = [asdict(call) for call in message.tool_calls]
        record: ChatMessageRecord = {
            "role": message.role.value,
            "content": message.content,
            "tool_calls": tool_data,
            "citations": [],
        }
        if usage is not None and message.role == MessageRole.ASSISTANT:
            record["tokens_in"] = usage.input_tokens
            record["tokens_out"] = usage.output_tokens
        records.append(record)
    return records


def _configured_model() -> str:
    """安全读取模型名，兼容单元测试中的简化假客户端。"""
    return getattr(getattr(_llm_client, "config", None), "model", "")


def _duration_ms(context: RunContext) -> int:
    """累计首次运行和答题续跑的实际执行耗时，不含等待用户作答时间。"""
    return context.prior_duration_ms + round(
        (time.monotonic() - context.started_at) * 1000
    )


async def persist_new_messages(
    context: RunContext,
    messages: list[LLMMessage],
    usage: LLMUsage | None = None,
) -> None:
    """保存本轮新增的助手/工具消息；审计失败不影响模型回答。"""
    if not messages:
        return
    try:
        await get_store().add_chat_messages(
            context.session_id, _message_records(messages, usage)
        )
    except Exception:
        logger.info("聊天消息落库失败 run=%s", context.run_id, exc_info=True)


async def persist_run(context: RunContext, *, record_usage: bool = True) -> None:
    """保存运行轨迹；真实模型运行完成或失败时补记一次用量。"""
    try:
        store = get_store()
        model = context.model or _configured_model()
        await store.touch_chat_session(context.session_id)
        await store.save_agent_trace(
            run_id=context.run_id,
            user_id=context.user_id,
            session_id=context.session_id,
            question=context.question,
            answer=context.final_text,
            status=context.status.value,
            steps=context.steps,
            tools=context.tools,
            steps_count=context.turns,
            tokens_in=context.usage.input_tokens,
            tokens_out=context.usage.output_tokens,
            duration_ms=_duration_ms(context),
            knowledge_citations=context.knowledge_citations,
        )
        if record_usage and context.status in (
            ChatRunStatus.COMPLETED,
            ChatRunStatus.ERROR,
        ):
            await store.save_usage(
                run_id=context.run_id,
                user_id=context.user_id,
                question=context.question,
                model=model,
                tokens_in=context.usage.input_tokens,
                tokens_out=context.usage.output_tokens,
                steps=context.turns,
            )
    except Exception:
        logger.info("运行轨迹或用量落库失败 run=%s", context.run_id, exc_info=True)


def _usage_model(response: LLMResponse, usage: LLMUsage) -> ModelTokenUsage:
    return ModelTokenUsage(
        id=response.model or _configured_model(),
        provider=getattr(_llm_client, "provider", "unknown"),
        input_tokens=usage.input_tokens,
        output_tokens=usage.output_tokens,
        total_tokens=usage.total_tokens,
    )


async def _save_question(
    context: RunContext,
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
    context: RunContext,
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
            return event(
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
    context: RunContext, call: LLMToolCall
) -> tuple[str, str, int, bool]:
    """返回工具结果、错误原因、耗时和是否命中搜索缓存。"""
    query = str(call.arguments.get("query", "")).strip()
    started_at = time.monotonic()

    if call.name == "web_search":
        _restore_search_cache(context)

    key = _search_key(call.arguments) if call.name == "web_search" else ""
    cached_result = context.search_cache.get(key) if key else None
    cached = cached_result is not None

    if context.tool_policy.allows_name(call.name):
        result = (
            cached_result
            if cached
            else await execute_tool(call.name, call.arguments)
        )
    else:
        # 模型可能依据历史消息或臆测调用已停用工具，执行前必须再次拦截。
        result = context.tool_policy.rejection(call.name)
        cached = False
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
            result,
        )

    if key and not error and not cached:
        context.search_cache[key] = result
    return result, error, duration_ms, cached


@dataclass
class _ModelTurn:
    """一次模型调用完成后的聚合结果。"""

    text: str = ""
    tool_calls: list[LLMToolCall] = field(default_factory=list)
    usage: LLMUsage = field(default_factory=LLMUsage)
    model: str = ""


def _prepare_llm_request(context: RunContext, allow_tools: bool) -> LLMRequest:
    """步骤 1：清理上轮标记，并构造本轮模型请求。"""
    context.pending_question = None
    context.last_had_tool_call = False
    return LLMRequest(
        messages=context.messages,
        tools=context.tool_policy.enabled_specs() if allow_tools else [],
    )


async def _stream_llm_response(
    request: LLMRequest, turn: _ModelTurn
) -> AsyncIterator[ChatStreamEvent]:
    """步骤 2a：消费流式分片，推送文本增量并聚合工具调用与用量。

    职责：把 _llm_client.stream_events 产出的每个分片 chunk 归拢到 turn：
    - 文本增量：立即转成 RUN_CONTENT 事件推给前端（打字机效果），同时本地暂存；
    - 工具调用：供应商按 index 分片下发，client 层已聚合完整，这里直接覆盖保存；
    - 用量/模型名：通常只在流末尾出现一次，覆盖保存即可。
    流正常结束后把暂存文本拼接回 turn.text，供步骤 3 记录和最终回答使用。
    """
    # 读取流式调用的总超时时间（秒）；假客户端无 config 属性时兜底 120 秒。
    config = getattr(_llm_client, "config", None)
    timeout = getattr(config, "stream_total_timeout", 120.0)
    # parts 暂存本次流式响应的全部文本增量，流结束后拼接成完整回答。
    parts: list[str] = []

    try:
        # 整个流必须在 timeout 秒内完成，防止模型卡住导致请求永久挂起。
        async with asyncio.timeout(timeout):
            # 逐块消费模型输出；chunk 是一次流式分片（文本/工具/用量三类信息）。
            async for chunk in _llm_client.stream_events(request):
                if chunk.text:
                    # 文本增量：一边暂存供运行结束汇总，一边推给前端实时显示。
                    parts.append(chunk.text)
                    yield event(
                        ChatStreamEventName.RUN_CONTENT,
                        RunContentData(delta=chunk.text),
                    )
                if chunk.tool_calls:
                    # 工具调用在流末尾由 client 层聚合为完整列表后一次性给出；
                    # 直接覆盖保存，等本轮响应结束后统一执行。
                    turn.tool_calls = chunk.tool_calls

                # 用量和模型名只在流末尾的 usage chunk 中出现，用 getattr 是为了
                # 兼容没有这两个字段的简化假客户端；出现即覆盖，保留最后一次。
                chunk_usage = getattr(chunk, "usage", None)
                if chunk_usage is not None:
                    turn.usage = chunk_usage
                turn.model = getattr(chunk, "model", "") or turn.model
    except TimeoutError as exc:
        # 补充具体超时秒数再抛出，交给上层统一转换成 RUN_ERROR 事件。
        raise TimeoutError(f"模型流式调用超过 {timeout:g} 秒未完成") from exc

    # 流正常结束：把暂存的全部文本增量拼接成完整回答写入 turn。
    turn.text = "".join(parts)


async def _invoke_llm_response(request: LLMRequest) -> _ModelTurn:
    """步骤 2b：非流式调用，一次性取得完整模型响应。"""
    response = await _llm_client.invoke(request)
    return _ModelTurn(
        text=response.text,
        tool_calls=response.tool_calls,
        usage=response.usage,
        model=response.model or "",
    )


def _record_model_turn(context: RunContext, turn: _ModelTurn) -> None:
    """步骤 3：累计 token、更新轮次，并记录本轮模型决策。"""
    context.usage = add_usage(context.usage, turn.usage)
    context.model = turn.model or context.model or _configured_model()
    context.turns += 1
    context.tool_turns += 1
    context.final_text = turn.text
    context.last_had_tool_call = bool(turn.tool_calls)
    if turn.tool_calls:
        logger.info(
            "模型决定调用工具 run=%s turn=%s tools=%s",
            context.run_id,
            context.turns,
            json.dumps(
                [
                    {
                        "id": call.id,
                        "name": call.name,
                        "arguments": call.arguments,
                    }
                    for call in turn.tool_calls
                ],
                ensure_ascii=False,
            ),
        )
    context.steps.append(
        {
            "turn": context.turns,
            "text": turn.text[:2000],
            "tool_calls": [
                {"id": call.id, "name": call.name, "arguments": call.arguments}
                for call in turn.tool_calls
            ],
            "tokens_in": turn.usage.input_tokens,
            "tokens_out": turn.usage.output_tokens,
        }
    )


def _append_assistant_message(
    context: RunContext, turn: _ModelTurn
) -> tuple[list[LLMMessage], int]:
    """把含工具调用的助手消息加入历史，并返回新增消息的起始位置。"""
    previous_count = len(context.messages)
    messages = [
        *context.messages,
        LLMMessage(
            role=MessageRole.ASSISTANT,
            content=turn.text,
            tool_calls=turn.tool_calls,
        ),
    ]
    return messages, previous_count


def _tool_started_event(call: LLMToolCall) -> ChatStreamEvent:
    """构造工具开始事件。"""
    return event(
        ChatStreamEventName.TOOL_CALL_STARTED,
        ToolCallStartedData(
            tool_call_id=call.id,
            tool_name=call.name,
            tool_args=json.dumps(call.arguments, ensure_ascii=False),
        ),
    )


def _tool_completed_event(
    call: LLMToolCall,
    result: str,
    error: str,
    duration_ms: int,
    cached: bool,
) -> ChatStreamEvent:
    """构造工具完成事件，结果和错误信息限制长度。"""
    return event(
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


def _record_tool_trace(
    context: RunContext,
    call: LLMToolCall,
    result: str,
    error: str,
    duration_ms: int,
    cached: bool,
) -> None:
    """把一次工具执行写入运行轨迹。"""
    context.tools.append(
        {
            "tool_call_id": call.id,
            "name": call.name,
            "arguments": call.arguments,
            "result": result[:4000],
            "error": error[:1000],
            "duration_ms": duration_ms,
            "cached": cached,
        }
    )


async def _execute_tool_calls(
    context: RunContext,
    messages: list[LLMMessage],
    tool_calls: list[LLMToolCall],
) -> AsyncIterator[ChatStreamEvent]:
    """依次执行普通工具，推送事件，并把工具结果追加到消息历史。"""
    for call in tool_calls:
        yield _tool_started_event(call)

        result, error, duration_ms, cached = await _run_tool(context, call)
        _record_tool_trace(context, call, result, error, duration_ms, cached)
        yield _tool_completed_event(call, result, error, duration_ms, cached)

        messages.append(_tool_message(call, result))


async def _finish_text_answer(context: RunContext, turn: _ModelTurn) -> None:
    """保存最终助手回答，并把本轮知识来源附着到该消息。"""
    message = LLMMessage(role=MessageRole.ASSISTANT, content=turn.text)
    records = _message_records([message], turn.usage)
    records[0]["citations"] = context.knowledge_citations
    try:
        await get_store().add_chat_messages(context.session_id, records)
    except Exception:
        logger.info("最终回答来源落库失败 run=%s", context.run_id, exc_info=True)


async def _handle_question_branch(
    context: RunContext,
    turn: _ModelTurn,
    ask_call: LLMToolCall,
    messages: list[LLMMessage],
    previous_count: int,
) -> AsyncIterator[ChatStreamEvent]:
    """分支 4b：处理 ask_user，合法提问时暂停并推送问题事件。"""
    ask_event = await _handle_ask_user(
        context, ask_call, turn.tool_calls, messages
    )
    if ask_event is not None:
        await persist_new_messages(context, messages[-1:])
        yield ask_event
    else:
        await persist_new_messages(
            context, messages[previous_count:], turn.usage
        )


async def _handle_normal_tools(
    context: RunContext,
    turn: _ModelTurn,
    messages: list[LLMMessage],
    previous_count: int,
) -> AsyncIterator[ChatStreamEvent]:
    """分支 4c：执行普通工具，更新消息历史并保存本轮增量。"""
    async for tool_event in _execute_tool_calls(
        context, messages, turn.tool_calls
    ):
        yield tool_event

    context.messages = messages
    await persist_new_messages(
        context, messages[previous_count:], turn.usage
    )


async def _run_llm_turn(
    context: RunContext, *, allow_tools: bool = True
) -> AsyncIterator[ChatStreamEvent]:
    """执行一轮模型调用：准备请求 → 获取响应 → 回写状态 → 处理回答/工具。

    allow_tools=False 时不再提供工具，只让模型根据已有信息生成最终回答。
    """
    # 1. 准备本轮请求。
    request = _prepare_llm_request(context, allow_tools)

    # 2. 调用模型；流式模式顺便把文本增量推给前端。
    turn = _ModelTurn()
    if context.stream_output:
        async for stream_event in _stream_llm_response(request, turn):
            yield stream_event
    else:
        turn = await _invoke_llm_response(request)

    # 3. 回写 token、轮次、最终文本和模型决策。
    _record_model_turn(context, turn)

    # 4a. 没有工具调用：这是最终回答，保存后结束本轮。
    if not turn.tool_calls:
        await _finish_text_answer(context, turn)
        return

    messages, previous_count = _append_assistant_message(context, turn)

    # 4b. ask_user：保存暂停点，等待用户作答。
    ask_call = next(
        (
            call
            for call in turn.tool_calls
            if call.name == "ask_user"
            and context.tool_policy.allows_name(call.name)
        ),
        None,
    )
    if ask_call is not None:
        async for question_event in _handle_question_branch(
            context, turn, ask_call, messages, previous_count
        ):
            yield question_event
        return

    # 4c. 普通工具：执行并保存结果，下一轮模型才能继续读取。
    async for tool_event in _handle_normal_tools(
        context, turn, messages, previous_count
    ):
        yield tool_event


async def _stream_until_pause(context: RunContext) -> AsyncIterator[ChatStreamEvent]:
    """运行工具循环，直到回答完成、等待用户输入或达到轮数上限。"""
    while context.tool_turns < question_service.MAX_TOOL_TURNS:
        async for stream_event in _run_llm_turn(context):
            yield stream_event

        if context.pending_question is not None:
            break
        if not context.last_had_tool_call:
            break
    else:
        context.messages.append(
            LLMMessage(
                role=MessageRole.USER,
                content="工具调用轮数已达上限,请基于已有信息直接给出最终回答,不要再调用工具。",
            )
        )
        async for stream_event in _run_llm_turn(context, allow_tools=False):
            yield stream_event

    if context.pending_question is not None:
        context.status = ChatRunStatus.WAITING_INPUT
    else:
        context.status = ChatRunStatus.COMPLETED
        if context.persisted:
            await get_store().update_question_run(context.run_id, status="completed")
    await persist_run(context)


async def stream_with_errors(
    context: RunContext, *, error_prefix: str
) -> AsyncIterator[ChatStreamEvent]:
    """执行剩余流程，统一处理流式错误与完成事件。"""
    try:
        async for stream_event in _stream_until_pause(context):
            yield stream_event
        if context.pending_question is None:
            yield completed_event(
                context.run_id,
                context.session_id,
                context.final_text,
                context.knowledge_citations,
            )
    except Exception as exc:
        logger.info("Agent 运行失败 run=%s", context.run_id, exc_info=True)
        context.status = ChatRunStatus.ERROR
        context.error_message = str(exc)[:2000] or type(exc).__name__
        context.steps.append({"error": context.error_message})
        if context.persisted:
            await get_store().update_question_run(context.run_id, status="error")
        await persist_run(context)
        yield error_event(context.run_id, error_prefix, exc)


async def run_to_output(
    context: RunContext, *, with_usage: bool = False
) -> ChatRunOutput:
    """消费模型/工具循环并汇总为非流式响应。"""
    parts: list[str] = []
    try:
        async for stream_event in _stream_until_pause(context):
            if stream_event.event == ChatStreamEventName.RUN_CONTENT:
                parts.append(stream_event.data.delta)
    except Exception as exc:
        context.status = ChatRunStatus.ERROR
        context.error_message = str(exc)[:2000] or type(exc).__name__
        context.steps.append({"error": context.error_message})
        if context.persisted:
            await get_store().update_question_run(context.run_id, status="error")
        await persist_run(context)
        raise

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
        citations=[
            ChatCitation(**item) for item in context.knowledge_citations
        ],
        metrics=ChatMetrics(details=ChatMetricsDetails(model=models)),
    )
