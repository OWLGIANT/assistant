"""聊天前置整理：格式化本轮用户消息，并更新标题与会话语义状态。

本模块是主对话的旁路步骤：分析或落库失败时返回用户原话，不阻断回答。
只处理新对话入口；结构化问题的答案续跑不应重复做会话分析。
"""

from app.core.config import get_settings
from app.core.logging import get_logger
from app.llm import LLMClient
from app.llm.embedding import EmbeddingClient, get_embedding_client
from app.schemas.conversation import (
    ConversationState,
    ManagedMemory,
    MemoryAction,
    MemorySourceKind,
)
from app.services.conversation_analyzer import analyze_conversation
from app.store.chat_store import ChatStore
from app.store.conversation import ConversationStateConflict
from app.store.session import ChatMessage

logger = get_logger(__name__)

_RECENT_HISTORY_MESSAGES = 40
_ARCHIVE_BATCH_SIZE = 100
_MAX_MESSAGE_CHARS = 2000


def _history_text(
    rows: list[ChatMessage], normalizations: dict[int, str]
) -> str:
    """把指定范围内的可见消息序列化为分析材料，避免传入工具协议。"""
    lines: list[str] = []
    visible = [
        row
        for row in rows
        if row.role in ("user", "assistant")
        and row.content
        and not row.tool_calls
    ]
    for row in visible:
        content = (
            normalizations.get(row.id, row.content)
            if row.role == "user"
            else row.content
        )
        content = content[:_MAX_MESSAGE_CHARS]
        speaker = "用户" if row.role == "user" else "助手"
        lines.append(f"{speaker}：{content}")
    return "\n".join(lines)


def _user_message_index(
    rows: list[ChatMessage],
    *,
    current_message_id: int,
    original_message: str,
) -> dict[str, int | None]:
    """原话映射到消息 ID；同一文本出现多次时标记为 None，拒绝猜测来源。"""
    message_ids: dict[str, list[int]] = {}
    seen_row_ids: set[int] = set()
    for row in rows:
        if row.id in seen_row_ids:
            continue
        seen_row_ids.add(row.id)
        if row.role == "user" and row.content.strip():
            message_ids.setdefault(row.content.strip(), []).append(row.id)
    message_ids.setdefault(original_message.strip(), []).append(current_message_id)
    return {
        text: ids[0] if len(ids) == 1 else None
        for text, ids in message_ids.items()
    }


def _resolve_source_message_id(
    source_text: str, user_messages: dict[str, int | None]
) -> int | None:
    """把原话片段解析到唯一用户消息；短片段或多处匹配时拒绝。"""
    if source_text in user_messages:
        return user_messages[source_text]
    if len(source_text) < 8:
        return None
    matched_ids = {
        message_id
        for content, message_id in user_messages.items()
        if message_id is not None and source_text in content
    }
    return next(iter(matched_ids)) if len(matched_ids) == 1 else None


def _analysis_state(stored, memories) -> ConversationState:
    """会话状态与用户记忆分开读取，再合并为分析输入契约。"""
    return ConversationState(
        summary=stored.summary,
        tags=stored.tags,
        short_term_memory=stored.short_term_memory,
        long_term_memory=[
            ManagedMemory(
                id=item.id,
                content=item.content,
                memory_type=item.memory_type,
                status=item.status,
                source_kind=item.source_kind,
            )
            for item in memories
        ],
    )


async def _apply_memory_operations(
    *,
    operations,
    store: ChatStore,
    user_id: str,
    session_id: str,
    message_id: int,
    embedding_client: EmbeddingClient,
    user_messages: dict[str, int | None],
) -> None:
    """执行记忆变更；正文和来源都必须能对应唯一一条用户原话。"""
    for operation in operations:
        source_text = (operation.source_text or "").strip()
        source_message_id = _resolve_source_message_id(source_text, user_messages)
        verified = source_message_id is not None and (
            operation.action == MemoryAction.FORGET
            or operation.content == source_text
        )
        if not verified:
            logger.info(
                "记忆操作缺少一致的用户原话证据，跳过 action=%s memory_id=%s",
                operation.action,
                operation.memory_id,
            )
            continue

        if operation.action == MemoryAction.FORGET:
            assert operation.memory_id is not None
            forgotten = await store.forget_user_memory(
                operation.memory_id, user_id=user_id
            )
            if not forgotten:
                logger.info(
                    "长期记忆失效未命中（可能跨用户或已删除） memory_id=%s user_id=%s",
                    operation.memory_id,
                    user_id,
                )
            continue

        # Embedding 不可用时不写入无向量的新内容，也不让旧向量指向新正文。
        if not embedding_client.is_configured:
            logger.info(
                "Embedding 未配置，跳过长期记忆写入 action=%s", operation.action
            )
            continue
        try:
            vector = await embedding_client.embed(operation.content or "")
        except Exception:
            logger.info(
                "长期记忆向量化失败，跳过写入 action=%s",
                operation.action,
                exc_info=True,
            )
            continue

        memory_type = operation.memory_type
        settings = get_settings()
        if operation.action == MemoryAction.ADD:
            duplicate = await store.find_similar_user_memory(
                user_id,
                vector,
                min_similarity=settings.memory_dedupe_similarity,
            )
            if duplicate is not None:
                logger.info(
                    "近似长期记忆已存在，跳过新增 existing_id=%s similarity=%.3f",
                    duplicate.id,
                    duplicate.similarity,
                )
                continue
            await store.add_user_memory(
                user_id=user_id,
                content=operation.content or "",
                memory_type=memory_type,
                source_kind=MemorySourceKind.USER_ASSERTED,
                source_session_id=session_id,
                source_message_id=source_message_id,
                embedding=vector,
            )
        elif operation.action == MemoryAction.UPDATE:
            assert operation.memory_id is not None
            updated = await store.update_user_memory(
                operation.memory_id,
                user_id=user_id,
                content=operation.content or "",
                memory_type=memory_type,
                embedding=vector,
                source_session_id=session_id,
                source_message_id=source_message_id,
            )
            if not updated:
                logger.info(
                    "长期记忆更新未命中（可能跨用户） memory_id=%s user_id=%s",
                    operation.memory_id,
                    user_id,
                )
        elif operation.action == MemoryAction.REPLACE:
            assert operation.memory_id is not None
            replaced = await store.replace_user_memory(
                operation.memory_id,
                user_id=user_id,
                content=operation.content or "",
                memory_type=memory_type,
                embedding=vector,
                source_session_id=session_id,
                source_message_id=source_message_id,
            )
            if replaced is None:
                logger.info(
                    "长期记忆取代未命中（可能跨用户或已失效） memory_id=%s",
                    operation.memory_id,
                )


async def prepare_user_message(
    *,
    store: ChatStore,
    session_id: str,
    message_id: int,
    original_message: str,
    history_rows: list[ChatMessage],
    is_first_message: bool,
    llm: LLMClient,
    user_id: str = "",
    embedding_client: EmbeddingClient | None = None,
) -> str:
    """返回供主模型使用的消息文本；任何旁路异常都降级为原始消息。"""
    try:
        normalizations = await store.get_message_normalizations(session_id)
        stored_state = await store.get_conversation_state(session_id)
        try:
            memories = (
                await store.list_user_memories_for_analysis(user_id)
                if user_id
                else []
            )
        except Exception:
            # 用户记忆快照只影响长期记忆更新，不能拖垮摘要和当前任务分析。
            memories = []
            logger.info("读取用户记忆快照失败 user_id=%s", user_id, exc_info=True)

        # 只有挤出近期原文窗口的消息才进入摘要，近期对话不再重复总结。
        recent_rows = history_rows[-_RECENT_HISTORY_MESSAGES:]
        archive_before_id = (
            recent_rows[0].id
            if len(history_rows) > _RECENT_HISTORY_MESSAGES
            else None
        )
        archived_rows: list[ChatMessage] = []
        if archive_before_id is not None:
            archived_rows = await store.list_archived_chat_messages(
                session_id,
                after_message_id=stored_state.summary_until,
                before_message_id=archive_before_id,
                limit=_ARCHIVE_BATCH_SIZE,
            )

        result = await analyze_conversation(
            original_message,
            conversation=_history_text(recent_rows, normalizations),
            archived_conversation=_history_text(archived_rows, normalizations),
            state=_analysis_state(stored_state, memories),
            is_first_message=is_first_message,
            generate_summary=bool(archived_rows),
            llm=llm,
        )

        normalized = result.normalized_message or original_message
        if result.normalized_message is not None:
            await store.save_message_normalization(message_id, normalized)

        # 只写回本次实际请求且成功返回的字段；None 表示保持旧值。
        state_values = {
            field: getattr(result, field)
            for field in (
                "summary",
                "tags",
                "short_term_memory",
            )
            if getattr(result, field) is not None
        }
        expected_summary_until = None
        if result.summary is not None and archived_rows:
            # 边界只推进到本批最后一条可见消息；失败时不会执行到这里。
            state_values["summary_until"] = archived_rows[-1].id
            expected_summary_until = stored_state.summary_until
        if state_values:
            try:
                await store.save_conversation_state(
                    session_id,
                    **state_values,
                    expected_summary_until=expected_summary_until,
                )
            except ConversationStateConflict:
                # 旧摘要不能覆盖并发提交；当前任务状态仍单独保存。
                logger.info("摘要边界冲突，跳过过期摘要 session=%s", session_id)
                current_state_values = {
                    key: state_values[key]
                    for key in ("tags", "short_term_memory")
                    if key in state_values
                }
                if current_state_values:
                    await store.save_conversation_state(
                        session_id, **current_state_values
                    )

        if result.long_term_memory is not None and user_id:
            try:
                await _apply_memory_operations(
                    operations=result.long_term_memory,
                    store=store,
                    user_id=user_id,
                    session_id=session_id,
                    message_id=message_id,
                    embedding_client=embedding_client or get_embedding_client(),
                    user_messages=_user_message_index(
                        [*history_rows, *archived_rows],
                        current_message_id=message_id,
                        original_message=original_message,
                    ),
                )
            except Exception:
                # 摘要和格式化已保存；记忆库异常不应把本轮消息降级为原话。
                logger.info(
                    "用户长期记忆写入失败 session=%s", session_id, exc_info=True
                )

        if is_first_message and result.title:
            # 兼容旧流程用首句前 24 字生成的标题；其他自定义标题不覆盖。
            fallback_title = original_message[:24]
            await store.update_generated_title(
                session_id,
                result.title,
                {"新对话", "新会话", fallback_title},
            )

        logger.info(
            "聊天前置会话分析完成 session=%s message_id=%s first=%s "
            "recent_rows=%s archived_rows=%s summary_until=%s",
            session_id,
            message_id,
            is_first_message,
            len(recent_rows),
            len(archived_rows),
            state_values.get("summary_until", stored_state.summary_until),
        )
        return normalized
    except Exception:
        logger.info(
            "聊天前置会话分析失败，使用原始消息 session=%s message_id=%s",
            session_id,
            message_id,
            exc_info=True,
        )
        return original_message
