"""新对话业务入口：组装上下文、本地回显，并调用 Agent 运行器。"""

import asyncio
import uuid
from collections.abc import AsyncIterator

from fastapi import HTTPException, status

from app.core.logging import get_logger
from app.llm import LLMMessage, MessageRole
from app.memory import build_context
from app.rag import retrieve, to_system_context
from app.schemas.chat import (
    ChatMessageItem,
    ChatMessageListOutput,
    ChatRunOutput,
    ChatRunRequest,
    ChatRunStatus,
    ChatSessionItem,
    ChatSessionListOutput,
    ChatStreamEvent,
    ChatStreamEventName,
    RunContentData,
)
from app.services import runner
from app.services.user import get_store

logger = get_logger(__name__)

_ECHO_CHAR_DELAY = 1


def _new_ids(session_id: str = "") -> tuple[str, str]:
    run_id = f"run_{uuid.uuid4().hex[:16]}"
    return run_id, session_id or f"sess_{uuid.uuid4().hex[:12]}"


async def _initial_messages(message: str, session_id: str) -> list[LLMMessage]:
    """组装记忆、知识库、系统提示词和本轮用户消息。"""
    memory = await build_context(session_id, message, store=get_store())
    chunks = await retrieve(message)
    system = "\n\n".join(
        part for part in (memory.system_prompt, to_system_context(chunks)) if part
    )

    messages = list(memory.history)
    if system:
        messages.insert(0, LLMMessage(role=MessageRole.SYSTEM, content=system))
    messages.append(LLMMessage(role=MessageRole.USER, content=message))
    return messages

######################################################################################################################################################

async def _prepare_run(req: ChatRunRequest, run_id: str, session_id: str) -> None:
    """创建会话并先保存用户问题；失败时由调用方记录错误轨迹。"""
    store = get_store()
    await store.ensure_chat_session(session_id, req.user_id, req.message[:24] or "新会话")
    await store.add_chat_message(session_id, "user", req.message)


def _run_context(
    req: ChatRunRequest,
    run_id: str,
    session_id: str,
    messages: list[LLMMessage],
    *,
    stream_output: bool,
) -> runner.RunContext:
    """构造带归属与审计信息的运行上下文。"""
    return runner.RunContext(
        run_id=run_id,
        session_id=session_id,
        messages=messages,
        user_id=req.user_id,
        question=req.message,
        stream_output=stream_output,
    )


async def list_sessions(user_id: str) -> ChatSessionListOutput:
    """列出用户的历史会话；user_id 为空时返回空列表。"""
    if not user_id:
        return ChatSessionListOutput(items=[])
    rows = await get_store().list_chat_sessions(user_id)
    return ChatSessionListOutput(
        items=[ChatSessionItem.model_validate(row) for row in rows]
    )


async def list_session_messages(session_id: str, user_id: str) -> ChatMessageListOutput:
    """校验会话归属后返回可见消息，避免跨用户读取历史。"""
    if not user_id:
        raise HTTPException(
            status_code=status.HTTP_404_NOT_FOUND, detail="会话不存在"
        )
    store = get_store()
    session = await store.get_chat_session(session_id, user_id=user_id)
    if session is None:
        raise HTTPException(
            status_code=status.HTTP_404_NOT_FOUND, detail="会话不存在"
        )
    rows = await store.list_visible_chat_messages(session_id)
    return ChatMessageListOutput(
        session_id=session_id,
        items=[ChatMessageItem.model_validate(row) for row in rows],
    )


async def stream_chat(req: ChatRunRequest) -> AsyncIterator[ChatStreamEvent]:
    """新对话流式入口。"""
    run_id, session_id = _new_ids(req.session_id)
    agent_id = "llm" if runner.llm_enabled() else "echo"
    yield runner.started_event(run_id, session_id, agent_id)

    if not runner.llm_enabled():
        context = _run_context(req, run_id, session_id, [], stream_output=True)
        try:
            await _prepare_run(req, run_id, session_id)
            for char in req.message:
                await asyncio.sleep(_ECHO_CHAR_DELAY)
                yield runner.event(
                    ChatStreamEventName.RUN_CONTENT, RunContentData(delta=char)
                )
            await get_store().add_chat_message(session_id, "assistant", req.message)
            context.status = ChatRunStatus.COMPLETED
            context.final_text = req.message
            await runner.persist_run(context, record_usage=False)
        except Exception as exc:
            context.status = ChatRunStatus.ERROR
            context.error_message = str(exc)[:2000] or type(exc).__name__
            await runner.persist_run(context, record_usage=False)
            yield runner.error_event(run_id, "消息保存失败", exc)
            return
        yield runner.completed_event(run_id, session_id, req.message)
        return

    context = _run_context(req, run_id, session_id, [], stream_output=True)
    try:
        await _prepare_run(req, run_id, session_id)
        messages = await _initial_messages(req.message, session_id)
        context.messages = messages
    except Exception as exc:
        logger.info("初始化聊天失败 run_id=%s", run_id, exc_info=True)
        context.status = ChatRunStatus.ERROR
        context.error_message = str(exc)[:2000] or type(exc).__name__
        context.steps.append({"error": context.error_message})
        await runner.persist_run(context)
        yield runner.error_event(run_id, "模型调用失败", exc)
        return

    async for stream_event in runner.stream_with_errors(context, error_prefix="模型调用失败"):
        yield stream_event


async def chat_once(req: ChatRunRequest) -> ChatRunOutput:
    """非流式新对话；遇到 ask_user 返回 waiting_input + question。"""
    run_id, session_id = _new_ids(req.session_id)
    if not runner.llm_enabled():
        context = _run_context(req, run_id, session_id, [], stream_output=False)
        await _prepare_run(req, run_id, session_id)
        await get_store().add_chat_message(session_id, "assistant", req.message)
        context.status = ChatRunStatus.COMPLETED
        context.final_text = req.message
        await runner.persist_run(context, record_usage=False)
        return ChatRunOutput(
            run_id=run_id,
            session_id=session_id,
            agent_id="echo",
            content=req.message,
        )

    await _prepare_run(req, run_id, session_id)
    messages = await _initial_messages(req.message, session_id)
    context = _run_context(
        req, run_id, session_id, messages, stream_output=False
    )
    return await runner.run_to_output(context, with_usage=True)
