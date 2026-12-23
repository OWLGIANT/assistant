"""会话表与消息表:ORM 模型 + 会话/消息读写方法。"""

from datetime import datetime  # 标准库:时间字段类型标注
from typing import TypedDict  # 标准库:批量消息写入的结构化参数

from sqlalchemy import (  # 外部(SQLAlchemy):列类型
    JSON,
    Boolean,
    DateTime,
    Float,
    Integer,
    String,
    Text,
    select,
    update,
)
from sqlalchemy.orm import Mapped, mapped_column  # 外部(SQLAlchemy ORM):2.0 风格列声明

from .base import (  # 内部:模型基类、可移植自增主键、UTC 时间默认值
    Base,
    BigIntPK,
    utcnow,
)


class ChatSession(Base):
    """会话表:一次多轮对话对应一行。"""

    __tablename__ = "chat_sessions"

    # 字段按列对齐,便于对照 Go/源项目结构
    id:            Mapped[str]      = mapped_column(String(36), primary_key=True)                              # 会话唯一ID(UUID 字符串)
    user_id:       Mapped[str]      = mapped_column(String(64), index=True)                                    # 归属用户ID
    title:         Mapped[str]      = mapped_column(String(64), default="新对话")                               # 会话标题(一般取首句截断)
    summary:       Mapped[str]      = mapped_column(Text, default="")                                          # 滚动摘要:窗口外旧消息的压缩
    summary_until: Mapped[int]      = mapped_column(Integer, default=0)                                        # 已摘要到的消息 id 边界
    knowledge_bases_configured: Mapped[bool] = mapped_column(Boolean, default=False)  # 是否显式设置过会话知识库，避免空绑定回退 Agent
    created_at:    Mapped[datetime] = mapped_column(DateTime(timezone=True), default=utcnow)                   # 创建时间(UTC)
    updated_at:    Mapped[datetime] = mapped_column(DateTime(timezone=True), default=utcnow, onupdate=utcnow)  # 更新时间(UTC,自动刷新)

    def __repr__(self) -> str:
        return f"<ChatSession id={self.id!r} user_id={self.user_id!r}>"


class ChatMessage(Base):
    """消息表:会话里的每条消息(user 提问 / assistant 回答 / 工具调用记录)对应一行。"""

    __tablename__ = "chat_messages"

    id:         Mapped[int]      = mapped_column(BigIntPK, primary_key=True, autoincrement=True)  # 自增主键(兼作消息时序)
    session_id: Mapped[str]      = mapped_column(String(36), index=True)                          # 所属会话ID
    role:       Mapped[str]      = mapped_column(String(16))                                      # 角色:user | assistant | tool 等
    content:    Mapped[str]      = mapped_column(Text, default="")                                # 消息文本内容
    tool_calls: Mapped[list]     = mapped_column(JSON, default=list)                              # 工具调用明细 [{tool, args摘要}]
    tokens_in:  Mapped[int]      = mapped_column(Integer, default=0)                              # 输入 token 数
    tokens_out: Mapped[int]      = mapped_column(Integer, default=0)                              # 输出 token 数
    cost_usd:   Mapped[float]    = mapped_column(Float, default=0.0)                              # 折算成本(美元)
    citations:  Mapped[list]     = mapped_column(JSON, default=list)                              # 知识库来源快照
    created_at: Mapped[datetime] = mapped_column(DateTime(timezone=True), default=utcnow)         # 创建时间(UTC)

    def __repr__(self) -> str:
        return f"<ChatMessage id={self.id} session_id={self.session_id!r} role={self.role!r}>"


class ChatMessageRecord(TypedDict, total=False):
    """批量写入一条聊天消息所需的字段。"""

    role: str
    content: str
    tool_calls: list[dict]
    tokens_in: int
    tokens_out: int
    citations: list[dict]


class SessionStoreMixin:
    """会话与聊天消息表读写；只做持久化，不负责提示词组装。"""

    async def ensure_chat_session(
        self, session_id: str, user_id: str = "", title: str = "新会话"
    ) -> ChatSession:
        """按 session_id 幂等创建会话，已存在时不覆盖原标题和用户归属。"""
        async with self._session() as session:
            row = await session.get(ChatSession, session_id)
            if row is None:
                row = ChatSession(id=session_id, user_id=user_id, title=title[:64])
                session.add(row)
                await session.commit()
                await session.refresh(row)
            return row

    async def touch_chat_session(self, session_id: str, title: str | None = None) -> None:
        """刷新会话更新时间；首次对话可用首条问题补充标题。"""
        values: dict[str, object] = {"updated_at": utcnow()}
        if title is not None:
            values["title"] = title[:64]
        async with self._session() as session:
            await session.execute(
                update(ChatSession).where(ChatSession.id == session_id).values(**values)
            )
            await session.commit()

    async def update_generated_title(
        self, session_id: str, title: str, replace_titles: set[str]
    ) -> None:
        """只替换默认标题或本轮首句降级标题，避免覆盖用户自定义名称。"""
        if not title or not replace_titles:
            return
        async with self._session() as session:
            await session.execute(
                update(ChatSession)
                .where(
                    ChatSession.id == session_id,
                    ChatSession.title.in_(replace_titles),
                )
                .values(title=title[:64], updated_at=utcnow())
            )
            await session.commit()

    async def add_chat_message(
        self,
        session_id: str,
        role: str,
        content: str = "",
        *,
        tool_calls: list | None = None,
        tokens_in: int = 0,
        tokens_out: int = 0,
        citations: list | None = None,
    ) -> ChatMessage:
        """追加一条消息并返回带自增 ID 的记录，ID 可用于后续增量更新。"""
        row = ChatMessage(
            session_id=session_id,
            role=role,
            content=content,
            tool_calls=tool_calls or [],
            tokens_in=tokens_in,
            tokens_out=tokens_out,
            citations=citations or [],
        )
        async with self._session() as session:
            session.add(row)
            await session.commit()
            await session.refresh(row)
            return row

    async def add_chat_messages(
        self, session_id: str, messages: list[ChatMessageRecord]
    ) -> None:
        """在同一事务中追加一轮产生的多条消息，避免只保存半轮工具上下文。"""
        if not messages:
            return
        async with self._session() as session:
            for item in messages:
                session.add(
                    ChatMessage(
                        session_id=session_id,
                        role=item["role"],
                        content=item.get("content", ""),
                        tool_calls=item.get("tool_calls", []),
                        tokens_in=item.get("tokens_in", 0),
                        tokens_out=item.get("tokens_out", 0),
                        citations=item.get("citations", []),
                    )
                )
            await session.commit()

    async def update_chat_message(
        self,
        message_id: int,
        *,
        content: str | None = None,
        tool_calls: list | None = None,
        tokens_in: int | None = None,
        tokens_out: int | None = None,
    ) -> None:
        """按消息 ID 局部更新助手回答、工具调用或 token 用量。"""
        values: dict[str, object] = {}
        if content is not None:
            values["content"] = content
        if tool_calls is not None:
            values["tool_calls"] = tool_calls
        if tokens_in is not None:
            values["tokens_in"] = tokens_in
        if tokens_out is not None:
            values["tokens_out"] = tokens_out
        if not values:
            return
        async with self._session() as session:
            await session.execute(
                update(ChatMessage).where(ChatMessage.id == message_id).values(**values)
            )
            await session.commit()

    async def list_chat_sessions(
        self, user_id: str, *, limit: int = 50
    ) -> list[ChatSession]:
        """按最近更新时间返回用户的会话列表。"""
        stmt = (
            select(ChatSession)
            .where(ChatSession.user_id == user_id)
            .order_by(ChatSession.updated_at.desc(), ChatSession.id.desc())
            .limit(limit)
        )
        async with self._session() as session:
            return list((await session.scalars(stmt)).all())

    async def get_chat_session_by_id(
        self, session_id: str
    ) -> ChatSession | None:
        """仅按 ID 查询会话；内部恢复流程用于取得真实归属，不做用户授权。"""
        async with self._session() as session:
            return await session.get(ChatSession, session_id)

    async def get_chat_session(
        self, session_id: str, *, user_id: str
    ) -> ChatSession | None:
        """按会话 ID 和归属用户查询，避免仅凭 ID 读取他人会话。"""
        stmt = select(ChatSession).where(
            ChatSession.id == session_id,
            ChatSession.user_id == user_id,
        )
        async with self._session() as session:
            return await session.scalar(stmt)

    async def has_user_messages(self, session_id: str) -> bool:
        """判断会话是否已有用户消息，作为“仅首轮生成标题”的确定性依据。"""
        stmt = (
            select(ChatMessage.id)
            .where(ChatMessage.session_id == session_id, ChatMessage.role == "user")
            .limit(1)
        )
        async with self._session() as session:
            return await session.scalar(stmt) is not None

    async def list_visible_chat_messages(
        self, session_id: str, *, limit: int = 200
    ) -> list[ChatMessage]:
        """返回用于历史展示的用户消息和有正文的最终助手回答。

        工具结果、纯工具调用指令以及 system 消息不进入聊天记录；
        带提问卡片的助手消息通常没有正文，由 question_runs 恢复，不在此重建。
        """
        stmt = (
            select(ChatMessage)
            .where(
                ChatMessage.session_id == session_id,
                ChatMessage.role.in_(("user", "assistant")),
                ChatMessage.content != "",
            )
            .order_by(ChatMessage.id.desc())
        )
        async with self._session() as session:
            rows = list((await session.scalars(stmt)).all())

        # JSON 字段在不同数据库中可能是 JSON/JSONB，放在 Python 中过滤
        # 可避免特定数据库的 JSON 比较操作符和类型转换差异。
        visible = [row for row in rows if not row.tool_calls][:limit]
        return list(reversed(visible))

    async def list_chat_messages(
        self,
        session_id: str,
        *,
        limit: int = 50,
        before_message_id: int | None = None,
    ) -> list[ChatMessage]:
        """返回模型可用的可见历史，按时间正序排列。

        工具结果、纯工具调用指令和空正文不进入模型历史；JSON 字段在
        Python 中过滤，以兼容 SQLite 与 PostgreSQL。before_message_id
        用于只读取本轮用户消息之前的历史，避免按文本误删重复消息。
        """
        stmt = (
            select(ChatMessage)
            .where(
                ChatMessage.session_id == session_id,
                ChatMessage.role.in_(("user", "assistant")),
                ChatMessage.content != "",
            )
            .order_by(ChatMessage.id.desc())
        )
        if before_message_id is not None:
            stmt = stmt.where(ChatMessage.id < before_message_id)
        async with self._session() as session:
            rows = list((await session.scalars(stmt)).all())
        visible = [row for row in rows if not row.tool_calls]
        if limit > 0:
            visible = visible[:limit]
        return list(reversed(visible))

    async def list_archived_chat_messages(
        self,
        session_id: str,
        *,
        after_message_id: int,
        before_message_id: int,
        limit: int = 100,
    ) -> list[ChatMessage]:
        """按时间正序读取边界之后、近期窗口之前的一批可见旧消息。"""
        stmt = (
            select(ChatMessage)
            .where(
                ChatMessage.session_id == session_id,
                ChatMessage.role.in_(("user", "assistant")),
                ChatMessage.content != "",
                ChatMessage.id > after_message_id,
                ChatMessage.id < before_message_id,
            )
            .order_by(ChatMessage.id.asc())
        )
        async with self._session() as session:
            rows = list((await session.scalars(stmt)).all())
        visible = [row for row in rows if not row.tool_calls]
        return visible[:limit]

    async def delete_chat_session(
        self, session_id: str, user_id: str
    ) -> bool:
        """删除指定会话及其所有消息;校验用户归属,返回是否删除成功。"""
        from sqlalchemy import delete
        async with self._session() as session:
            # 先校验归属
            stmt = select(ChatSession).where(
                ChatSession.id == session_id,
                ChatSession.user_id == user_id,
            )
            chat_session = await session.scalar(stmt)
            if chat_session is None:
                return False

            # 删除关联消息
            await session.execute(
                delete(ChatMessage).where(ChatMessage.session_id == session_id)
            )
            # 删除会话
            await session.delete(chat_session)
            await session.commit()
            return True

    async def delete_chat_sessions_batch(
        self, session_ids: list[str], user_id: str
    ) -> int:
        """批量删除会话及其消息;只删除属于该用户的会话,返回实际删除数量。"""
        from sqlalchemy import delete
        if not session_ids:
            return 0

        async with self._session() as session:
            # 查询属于该用户的会话
            stmt = select(ChatSession.id).where(
                ChatSession.id.in_(session_ids),
                ChatSession.user_id == user_id,
            )
            valid_ids = list(await session.scalars(stmt))
            if not valid_ids:
                return 0

            # 删除关联消息
            await session.execute(
                delete(ChatMessage).where(ChatMessage.session_id.in_(valid_ids))
            )
            # 删除会话
            result = await session.execute(
                delete(ChatSession).where(ChatSession.id.in_(valid_ids))
            )
            await session.commit()
            return result.rowcount or 0
