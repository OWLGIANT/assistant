"""新对话业务入口：组装上下文，并调用 Agent 运行器。"""

import uuid
from collections.abc import AsyncIterator
from dataclasses import dataclass, replace

from fastapi import HTTPException, status

from app.core.logging import get_logger
from app.llm import LLMMessage, MessageRole
from app.memory import build_context
from app.rag import retrieve_knowledge, to_system_context
from app.schemas.chat import (
    ChatMessageItem,
    ChatMessageListOutput,
    ChatRunOutput,
    ChatRunRequest,
    ChatRunStatus,
    ChatSessionItem,
    ChatSessionListOutput,
    ChatStreamEvent,
)
from app.services import conversation_preparation, runner
from app.services.tool_config import ToolPolicy, load_policy
from app.services.user import get_store
from app.store.session import ChatMessage

logger = get_logger(__name__)


@dataclass
class PreparedRun:
    """本轮前置分析产物及主模型组装所需的消息标识。"""

    model_message: str
    current_message_id: int
    history_rows: list[ChatMessage]
    knowledge_base_ids: list[int] | None = None
    knowledge_citations: list[dict] | None = None
    tool_policy: ToolPolicy | None = None
    safety_response: str = ""
    safety_reason: str = ""


def _citation_payload(retrieval) -> list[dict]:
    """把本轮实际召回片段转成可持久化的来源快照。"""
    from app.rag import RetrievalStatus

    if retrieval.status != RetrievalStatus.HITS:
        return []
    return [
        {
            "document_id": chunk.document_id,
            "document_title": chunk.document_title,
            "knowledge_base_id": chunk.knowledge_base_id,
            "knowledge_base_name": chunk.knowledge_base_name,
            "source": chunk.source,
            "document_path": chunk.document_path,
            "section": chunk.section,
            "chunk_index": chunk.chunk_index,
            "score": chunk.score,
            "match_type": chunk.match_type,
            "domain_type": chunk.domain_type,
            "game_version": chunk.game_version,
            "game_platform": chunk.game_platform,
            "published_at": chunk.published_at,
            "medical_source": chunk.medical_source,
            "medical_reviewer": chunk.medical_reviewer,
            "medical_reviewed_at": chunk.medical_reviewed_at,
        }
        for chunk in retrieval.chunks
    ]


def _new_ids(session_id: str = "") -> tuple[str, str]:
    run_id = f"run_{uuid.uuid4().hex[:16]}"
    return run_id, session_id or f"sess_{uuid.uuid4().hex[:12]}"


async def _initial_messages(
    session_id: str,
    prepared: PreparedRun,
    *,
    user_id: str,
) -> list[LLMMessage]:
    """组装记忆、知识库、系统提示词和本轮用户消息。"""
    message = prepared.model_message
    memory = await build_context(
        session_id,
        message,
        user_id=user_id,
        current_message_id=prepared.current_message_id,
        history_rows=prepared.history_rows,
        store=get_store(),
    )
    retrieval = await retrieve_knowledge(
        message,
        user_id=user_id,
        knowledge_base_ids=prepared.knowledge_base_ids,
        store=get_store(),
    )
    prepared.knowledge_citations = _citation_payload(retrieval)
    if not retrieval.bound_domains and prepared.knowledge_base_ids:
        domain_map = await get_store().map_knowledge_base_domains(
            prepared.knowledge_base_ids
        )
        retrieval = replace(
            retrieval,
            bound_domains=tuple(
                dict.fromkeys(
                    domain_map.get(kb_id, "general")
                    for kb_id in prepared.knowledge_base_ids
                )
            ),
        )
    system = "\n\n".join(
        part
        for part in (memory.system_prompt, to_system_context(retrieval))
        if part
    )

    messages = list(memory.history)
    if system:
        messages.insert(0, LLMMessage(role=MessageRole.SYSTEM, content=system))
    messages.append(LLMMessage(role=MessageRole.USER, content=message))
    return messages

######################################################################################################################################################

async def _validate_session_access(req: ChatRunRequest, session_id: str) -> None:
    """显式续写必须匹配非空用户身份；新会话沿用当前匿名创建流程。"""
    if not req.session_id:
        return
    if not req.user_id:
        raise HTTPException(
            status_code=status.HTTP_404_NOT_FOUND, detail="会话不存在"
        )
    session = await get_store().get_chat_session(
        session_id, user_id=req.user_id
    )
    if session is None:
        raise HTTPException(
            status_code=status.HTTP_404_NOT_FOUND, detail="会话不存在"
        )


async def preflight_chat_access(req: ChatRunRequest) -> None:
    """供流式路由在建立 SSE 前校验续写会话归属。"""
    await _validate_session_access(req, req.session_id)


async def _prepare_run(
    req: ChatRunRequest, run_id: str, session_id: str
) -> PreparedRun:
    """准备会话和绑定；医疗安全命中时跳过会话分析与主模型调用。"""
    store = get_store()
    from app.services.knowledge import actor_user_id

    req.user_id = actor_user_id(req.user_id)
    await _validate_session_access(req, session_id)
    is_first_message = not await store.has_user_messages(session_id)
    history_rows = await store.list_chat_messages(session_id)
    await store.ensure_chat_session(
        session_id, req.user_id, req.message[:24] or "新会话"
    )
    if req.knowledge_base_ids is not None:
        from app.services.knowledge import validate_binding_ids

        kb_ids = await validate_binding_ids(req.user_id, req.knowledge_base_ids)
        await store.set_session_knowledge_bases(session_id, kb_ids)
    else:
        chat_session = await store.get_chat_session(
            session_id, user_id=req.user_id
        )
        if chat_session is not None and chat_session.knowledge_bases_configured:
            kb_ids = await store.list_session_knowledge_base_ids(session_id)
        else:
            kb_ids = await store.list_agent_knowledge_base_ids(
                req.user_id, req.agent_id
            )
    message_row = await store.add_chat_message(session_id, "user", req.message)
    safety_response = ""
    safety_reason = ""
    if kb_ids and hasattr(store, "map_knowledge_base_domains"):
        from app.rag.domains import KnowledgeDomain
        from app.rag.medical_safety import (
            check_medical_safety,
            get_safety_response,
        )

        domain_map = await store.map_knowledge_base_domains(kb_ids)
        if KnowledgeDomain.MEDICAL_HEALTH.value in domain_map.values():
            decision = check_medical_safety(req.message)
            if decision.blocked:
                safety_response = get_safety_response(decision.action)
                safety_reason = decision.reason
    if safety_response:
        return PreparedRun(
            model_message=req.message,
            current_message_id=message_row.id,
            history_rows=history_rows,
            knowledge_base_ids=kb_ids,
            tool_policy=await load_policy(req.user_id),
            safety_response=safety_response,
            safety_reason=safety_reason,
        )
    model_message = await conversation_preparation.prepare_user_message(
        store=store,
        session_id=session_id,
        message_id=message_row.id,
        original_message=req.message,
        history_rows=history_rows,
        is_first_message=is_first_message,
        llm=runner.get_llm_client(),
        user_id=req.user_id,
    )
    tool_policy = await load_policy(req.user_id)
    return PreparedRun(
        model_message=model_message,
        current_message_id=message_row.id,
        history_rows=history_rows,
        knowledge_base_ids=kb_ids,
        tool_policy=tool_policy,
    )


def _run_context(
    req: ChatRunRequest,
    run_id: str,
    session_id: str,
    messages: list[LLMMessage],
    *,
    stream_output: bool,
    knowledge_citations: list[dict] | None = None,
    tool_policy: ToolPolicy | None = None,
) -> runner.RunContext:
    """构造带归属与审计信息的运行上下文。"""
    return runner.RunContext(
        run_id=run_id,
        session_id=session_id,
        messages=messages,
        user_id=req.user_id,
        question=req.message,
        stream_output=stream_output,
        knowledge_citations=list(knowledge_citations or []),
        tool_policy=tool_policy or ToolPolicy(),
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


async def _finish_safety_response(
    context, prepared: PreparedRun, *, stream_output: bool
) -> None:
    """持久化确定性安全回复；不调用模型、工具或知识库检索。"""
    from app.schemas.chat import ChatRunStatus

    context.final_text = prepared.safety_response
    context.status = ChatRunStatus.COMPLETED
    context.steps.append(
        {
            "type": "medical_safety_block",
            "reason": prepared.safety_reason,
            "model_called": False,
            "retrieval_called": False,
        }
    )
    await get_store().add_chat_message(
        context.session_id, "assistant", prepared.safety_response
    )
    await runner.persist_run(context, record_usage=False)


def _safety_output(context) -> ChatRunOutput:
    """把安全运行上下文转换为非流式契约。"""
    from app.schemas.chat import ChatRunStatus

    return ChatRunOutput(
        run_id=context.run_id,
        session_id=context.session_id,
        agent_id="llm",
        content=context.final_text,
        status=ChatRunStatus.COMPLETED.value,
        citations=[],
    )


async def stream_chat(req: ChatRunRequest) -> AsyncIterator[ChatStreamEvent]:
    """新对话流式入口。"""
    run_id, session_id = _new_ids(req.session_id)
    yield runner.started_event(run_id, session_id, "llm")

    context = _run_context(req, run_id, session_id, [], stream_output=True)
    try:
        prepared = await _prepare_run(req, run_id, session_id)
        if prepared.safety_response:
            context.tool_policy = prepared.tool_policy or ToolPolicy()
            await _finish_safety_response(context, prepared, stream_output=True)
            from app.schemas.chat import ChatStreamEventName, RunContentData

            yield runner.event(
                ChatStreamEventName.RUN_CONTENT,
                RunContentData(delta=prepared.safety_response),
            )
            yield runner.completed_event(
                run_id, session_id, prepared.safety_response, []
            )
            return
        messages = await _initial_messages(session_id, prepared, user_id=req.user_id)
        context.messages = messages
        context.tool_policy = prepared.tool_policy or ToolPolicy()
        context.knowledge_citations = list(prepared.knowledge_citations or [])
    except Exception as exc:
        logger.info("初始化聊天失败 run_id=%s", run_id, exc_info=True)
        context.status = ChatRunStatus.ERROR
        context.error_message = str(exc)[:2000] or type(exc).__name__
        context.steps.append({"error": context.error_message})
        await runner.persist_run(context)
        yield runner.error_event(run_id, "模型调用失败", exc)
        return

    async for stream_event in runner.stream_with_errors(
        context, error_prefix="模型调用失败"
    ):
        yield stream_event


async def chat_once(req: ChatRunRequest) -> ChatRunOutput:
    """非流式新对话；遇到 ask_user 返回 waiting_input + question。"""
    run_id, session_id = _new_ids(req.session_id)
    prepared = await _prepare_run(req, run_id, session_id)
    if prepared.safety_response:
        context = _run_context(
            req,
            run_id,
            session_id,
            [],
            stream_output=False,
            tool_policy=prepared.tool_policy,
        )
        await _finish_safety_response(context, prepared, stream_output=False)
        return _safety_output(context)
    messages = await _initial_messages(session_id, prepared, user_id=req.user_id)
    context = _run_context(
        req,
        run_id,
        session_id,
        messages,
        stream_output=False,
        knowledge_citations=prepared.knowledge_citations,
        tool_policy=prepared.tool_policy,
    )
    return await runner.run_to_output(context, with_usage=True)


async def delete_session(session_id: str, user_id: str) -> bool:
    """删除单个会话；校验归属后返回是否成功。"""
    if not user_id:
        raise HTTPException(
            status_code=status.HTTP_404_NOT_FOUND, detail="会话不存在"
        )
    success = await get_store().delete_chat_session(session_id, user_id)
    if not success:
        raise HTTPException(
            status_code=status.HTTP_404_NOT_FOUND, detail="会话不存在"
        )
    return success


async def delete_sessions_batch(session_ids: list[str], user_id: str) -> int:
    """批量删除会话；只删除属于该用户的,返回实际删除数量。"""
    if not user_id:
        return 0
    if not session_ids:
        return 0
    return await get_store().delete_chat_sessions_batch(session_ids, user_id)
