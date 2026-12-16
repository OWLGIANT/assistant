"""会话语义状态：标签、工作记忆、长期记忆与消息格式化结果。

摘要仍保存在 chat_sessions.summary；本文件只存新增字段，避免对已有
PostgreSQL 表执行加列迁移。所有写入均为按 session_id/message_id 的 upsert。
"""

from dataclasses import dataclass, field
from datetime import datetime

from sqlalchemy import (
    JSON,
    DateTime,
    ForeignKey,
    String,
    Text,
    select,
    update,
)
from sqlalchemy.orm import Mapped, mapped_column

from .base import Base, BigIntPK, utcnow
from .session import ChatMessage, ChatSession


class ConversationStateConflict(RuntimeError):
    """摘要边界已被其他并发请求推进，本次结果不得覆盖新状态。"""


@dataclass(frozen=True)
class StoredConversationState:
    """从存储层读取的完整会话状态，供 services 转换为分析契约。"""

    summary: str = ""
    summary_until: int = 0
    tags: list[str] = field(default_factory=list)
    short_term_memory: str = ""


class SessionMemory(Base):
    """一个会话一行的语义记忆；标签和长期记忆均为完整更新后的列表。"""

    __tablename__ = "session_memory"

    session_id: Mapped[str] = mapped_column(String(36), primary_key=True)  # 会话 ID
    tags: Mapped[list] = mapped_column(JSON, default=list)  # 当前主题标签
    short_term_memory: Mapped[str] = mapped_column(Text, default="")  # 工作记忆
    long_term_memory: Mapped[list] = mapped_column(JSON, default=list)  # 长期条目
    updated_at: Mapped[datetime] = mapped_column(
        DateTime(timezone=True), default=utcnow, onupdate=utcnow
    )  # 最近更新时间


class MessageAnalysis(Base):
    """一条用户消息的语义分析结果；原始正文仍只保存在 chat_messages。"""

    __tablename__ = "message_analyses"

    message_id: Mapped[int] = mapped_column(
        BigIntPK, ForeignKey("chat_messages.id", ondelete="CASCADE"), primary_key=True
    )  # chat_messages.id
    normalized_content: Mapped[str] = mapped_column(Text, default="")  # 格式化文本
    created_at: Mapped[datetime] = mapped_column(
        DateTime(timezone=True), default=utcnow
    )  # 生成时间


class ConversationStoreMixin:
    """会话状态与消息分析结果读写；不包含提示词和模型判断。"""

    async def get_conversation_state(
        self, session_id: str
    ) -> StoredConversationState:
        """一次读取摘要和扩展记忆；新会话尚无扩展记录时返回空状态。"""
        async with self._session() as session:
            chat_session = await session.get(ChatSession, session_id)
            memory = await session.get(SessionMemory, session_id)
            return StoredConversationState(
                summary=chat_session.summary if chat_session is not None else "",
                summary_until=(
                    chat_session.summary_until if chat_session is not None else 0
                ),
                tags=list(memory.tags or []) if memory is not None else [],
                short_term_memory=(
                    memory.short_term_memory if memory is not None else ""
                ),
            )

    async def save_conversation_state(
        self,
        session_id: str,
        *,
        summary: str | None = None,
        summary_until: int | None = None,
        expected_summary_until: int | None = None,
        tags: list[str] | None = None,
        short_term_memory: str | None = None,
        long_term_memory: list[str] | None = None,
    ) -> None:
        """只更新非 None 字段；空字符串和空列表是合法的清空结果。"""
        async with self._session() as session:
            if summary is not None or summary_until is not None:
                summary_values: dict[str, object] = {}
                if summary is not None:
                    summary_values["summary"] = summary
                if summary_until is not None:
                    summary_values["summary_until"] = summary_until
                summary_stmt = update(ChatSession).where(
                    ChatSession.id == session_id
                )
                if expected_summary_until is not None:
                    # 并发请求只有基于同一旧边界才能推进摘要，避免后写覆盖。
                    summary_stmt = summary_stmt.where(
                        ChatSession.summary_until == expected_summary_until
                    )
                result = await session.execute(
                    summary_stmt.values(**summary_values)
                )
                if (
                    expected_summary_until is not None
                    and summary_until is not None
                    and result.rowcount != 1
                ):
                    await session.rollback()
                    raise ConversationStateConflict(
                        f"摘要边界已变化 session={session_id}"
                    )

            memory = await session.get(SessionMemory, session_id)
            if memory is None:
                memory = SessionMemory(session_id=session_id)
                session.add(memory)
            if tags is not None:
                memory.tags = tags
            if short_term_memory is not None:
                memory.short_term_memory = short_term_memory
            if long_term_memory is not None:
                memory.long_term_memory = long_term_memory
            memory.updated_at = utcnow()
            await session.commit()

    async def get_message_normalizations(self, session_id: str) -> dict[int, str]:
        """返回会话内用户消息 ID → 格式化文本，供模型恢复高质量历史。"""
        stmt = (
            select(MessageAnalysis.message_id, MessageAnalysis.normalized_content)
            .join(ChatMessage, ChatMessage.id == MessageAnalysis.message_id)
            .where(ChatMessage.session_id == session_id)
        )
        async with self._session() as session:
            rows = await session.execute(stmt)
            return {
                message_id: content
                for message_id, content in rows.all()
                if content
            }

    async def save_message_normalization(
        self, message_id: int, normalized_content: str
    ) -> None:
        """保存或更新一条用户消息的格式化文本。"""
        async with self._session() as session:
            row = await session.get(MessageAnalysis, message_id)
            if row is None:
                row = MessageAnalysis(
                    message_id=message_id,
                    normalized_content=normalized_content,
                )
                session.add(row)
            else:
                row.normalized_content = normalized_content
            await session.commit()
