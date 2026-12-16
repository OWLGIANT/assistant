"""用户级长期记忆：结构化状态、来源约束与 pgvector 相关性检索。"""

import math
from dataclasses import dataclass
from datetime import datetime

from pgvector.sqlalchemy import Vector
from sqlalchemy import (
    JSON,
    BigInteger,
    DateTime,
    ForeignKey,
    String,
    Text,
    select,
    update,
)
from sqlalchemy.orm import Mapped, mapped_column

from app.core.config import get_settings
from app.schemas.conversation import MemorySourceKind, MemoryStatus, MemoryType

from .base import Base, BigIntPK, utcnow

_EMBEDDING_DIMENSIONS = get_settings().embedding_dimensions


@dataclass(frozen=True)
class StoredUserMemory:
    """供分析器和提示词使用的用户记忆条目。"""

    id: int
    content: str
    memory_type: str
    status: str
    source_kind: str
    source_session_id: str
    source_message_id: int | None
    similarity: float = 0.0  # 本次查询的余弦相似度；分析快照中默认为 0


class UserMemory(Base):
    """一个用户拥有的长期记忆；向量维度由 Embedding 配置决定。"""

    __tablename__ = "user_memories"

    id: Mapped[int] = mapped_column(
        BigIntPK, primary_key=True, autoincrement=True
    )  # 记忆 ID，仅在当前用户范围内使用
    user_id: Mapped[str] = mapped_column(String(64), index=True)  # 归属用户
    content: Mapped[str] = mapped_column(Text)  # 记忆正文
    memory_type: Mapped[str] = mapped_column(
        String(24), default=MemoryType.FACT.value
    )  # fact/preference/rule/project
    status: Mapped[str] = mapped_column(
        String(24), default=MemoryStatus.ACTIVE.value, index=True
    )  # active/tentative/superseded/retracted
    source_kind: Mapped[str] = mapped_column(
        String(32), default=MemorySourceKind.USER_ASSERTED.value
    )  # 用户明确表达/确认或助手推导
    source_session_id: Mapped[str] = mapped_column(String(36), default="")  # 来源会话
    source_message_id: Mapped[int | None] = mapped_column(
        BigInteger,
        ForeignKey("chat_messages.id", ondelete="SET NULL"),
        nullable=True,
    )  # 来源用户消息；删除消息时置空
    embedding: Mapped[list | None] = mapped_column(
        Vector(_EMBEDDING_DIMENSIONS).with_variant(JSON, "sqlite"),
        nullable=True,
    )  # PostgreSQL 向量；SQLite 测试使用 JSON
    created_at: Mapped[datetime] = mapped_column(
        DateTime(timezone=True), default=utcnow
    )  # 创建时间
    updated_at: Mapped[datetime] = mapped_column(
        DateTime(timezone=True), default=utcnow, onupdate=utcnow
    )  # 最近修正时间


def _cosine_distance(left: list[float], right: list[float]) -> float:
    """SQLite 测试使用的余弦距离；生产 PostgreSQL 由 <=> 计算。"""
    if len(left) != len(right):
        return 2.0
    dot = sum(a * b for a, b in zip(left, right, strict=True))
    left_norm = math.sqrt(sum(value * value for value in left))
    right_norm = math.sqrt(sum(value * value for value in right))
    if left_norm == 0 or right_norm == 0:
        return 2.0
    return 1.0 - dot / (left_norm * right_norm)


class UserMemoryStoreMixin:
    """用户记忆 SQL；所有更新和召回都强制 user_id 条件。"""

    async def list_user_memories_for_analysis(
        self, user_id: str, *, limit: int = 50
    ) -> list[StoredUserMemory]:
        """提供当前用户尚未失效的记忆，作为模型去重和修正依据。"""
        stmt = (
            select(UserMemory)
            .where(
                UserMemory.user_id == user_id,
                UserMemory.status.in_(
                    (MemoryStatus.ACTIVE.value, MemoryStatus.TENTATIVE.value)
                ),
            )
            .order_by(UserMemory.updated_at.desc(), UserMemory.id.desc())
            .limit(limit)
        )
        async with self._session() as session:
            rows = list((await session.scalars(stmt)).all())
        return [
            StoredUserMemory(
                id=row.id,
                content=row.content,
                memory_type=row.memory_type,
                status=row.status,
                source_kind=row.source_kind,
                source_session_id=row.source_session_id,
                source_message_id=row.source_message_id,
            )
            for row in rows
        ]

    async def add_user_memory(
        self,
        *,
        user_id: str,
        content: str,
        memory_type: MemoryType,
        source_kind: MemorySourceKind,
        source_session_id: str,
        source_message_id: int | None,
        embedding: list[float] | None = None,
    ) -> StoredUserMemory:
        """新增记忆；助手推导强制 tentative，用户来源默认 active。"""
        status = (
            MemoryStatus.TENTATIVE
            if source_kind == MemorySourceKind.ASSISTANT_DERIVED
            else MemoryStatus.ACTIVE
        )
        row = UserMemory(
            user_id=user_id,
            content=content,
            memory_type=memory_type.value,
            status=status.value,
            source_kind=source_kind.value,
            source_session_id=source_session_id,
            source_message_id=source_message_id,
            embedding=embedding,
        )
        async with self._session() as session:
            session.add(row)
            await session.commit()
            await session.refresh(row)
        return StoredUserMemory(
            id=row.id,
            content=row.content,
            memory_type=row.memory_type,
            status=row.status,
            source_kind=row.source_kind,
            source_session_id=row.source_session_id,
            source_message_id=row.source_message_id,
        )

    async def update_user_memory(
        self,
        memory_id: int,
        *,
        user_id: str,
        content: str,
        memory_type: MemoryType,
        embedding: list[float] | None = None,
        source_session_id: str | None = None,
        source_message_id: int | None = None,
    ) -> bool:
        """按 ID + user_id 修改正文；跨用户 ID 不产生更新。"""
        values: dict[str, object] = {
            "content": content,
            "memory_type": memory_type.value,
            "updated_at": utcnow(),
        }
        if source_session_id is not None:
            values["source_session_id"] = source_session_id
        if source_message_id is not None:
            values["source_message_id"] = source_message_id
        if embedding is not None:
            values["embedding"] = embedding
        async with self._session() as session:
            result = await session.execute(
                update(UserMemory)
                .where(UserMemory.id == memory_id, UserMemory.user_id == user_id)
                .values(**values)
            )
            await session.commit()
        return result.rowcount == 1

    async def find_similar_user_memory(
        self,
        user_id: str,
        embedding: list[float],
        *,
        min_similarity: float,
    ) -> StoredUserMemory | None:
        """查找 active 近似记忆用于新增去重；只返回达到阈值的第一条。"""
        rows = await self.search_user_memories(
            user_id,
            embedding,
            top_k=1,
            min_similarity=min_similarity,
        )
        return rows[0] if rows else None

    async def replace_user_memory(
        self,
        memory_id: int,
        *,
        user_id: str,
        content: str,
        memory_type: MemoryType,
        embedding: list[float],
        source_session_id: str,
        source_message_id: int,
    ) -> StoredUserMemory | None:
        """同事务将旧记忆标为 superseded 并插入新记忆；旧 ID 必须属于该用户。"""
        async with self._session() as session:
            result = await session.execute(
                update(UserMemory)
                .where(
                    UserMemory.id == memory_id,
                    UserMemory.user_id == user_id,
                    UserMemory.status == MemoryStatus.ACTIVE.value,
                )
                .values(
                    status=MemoryStatus.SUPERSEDED.value,
                    updated_at=utcnow(),
                )
            )
            if result.rowcount != 1:
                await session.rollback()
                return None
            row = UserMemory(
                user_id=user_id,
                content=content,
                memory_type=memory_type.value,
                status=MemoryStatus.ACTIVE.value,
                source_kind=MemorySourceKind.USER_ASSERTED.value,
                source_session_id=source_session_id,
                source_message_id=source_message_id,
                embedding=embedding,
            )
            session.add(row)
            await session.commit()
            await session.refresh(row)
        return StoredUserMemory(
            id=row.id,
            content=row.content,
            memory_type=row.memory_type,
            status=row.status,
            source_kind=row.source_kind,
            source_session_id=row.source_session_id,
            source_message_id=row.source_message_id,
        )

    async def forget_user_memory(self, memory_id: int, *, user_id: str) -> bool:
        """按 ID + user_id 软失效；不物理删除审计记录。"""
        async with self._session() as session:
            result = await session.execute(
                update(UserMemory)
                .where(UserMemory.id == memory_id, UserMemory.user_id == user_id)
                .values(
                    status=MemoryStatus.RETRACTED.value,
                    updated_at=utcnow(),
                )
            )
            await session.commit()
        return result.rowcount == 1

    async def search_user_memories(
        self,
        user_id: str,
        query_embedding: list[float],
        *,
        top_k: int = 5,
        min_similarity: float = 0.0,
    ) -> list[StoredUserMemory]:
        """检索 active 记忆；余弦相似度低于 min_similarity 的结果不返回。"""
        if top_k <= 0:
            return []
        max_distance = 1.0 - min_similarity

        if self._engine.dialect.name == "postgresql":
            from pgvector.sqlalchemy import Vector

            distance = UserMemory.embedding.cast(Vector()).cosine_distance(
                query_embedding
            )
            stmt = (
                select(UserMemory, distance.label("distance"))
                .where(
                    UserMemory.user_id == user_id,
                    UserMemory.status == MemoryStatus.ACTIVE.value,
                    UserMemory.embedding.is_not(None),
                    distance <= max_distance,
                )
                .order_by(distance.asc(), UserMemory.id.desc())
                .limit(top_k)
            )
            async with self._session() as session:
                rows = (await session.execute(stmt)).all()
            return [
                StoredUserMemory(
                    id=memory.id,
                    content=memory.content,
                    memory_type=memory.memory_type,
                    status=memory.status,
                    source_kind=memory.source_kind,
                    source_session_id=memory.source_session_id,
                    source_message_id=memory.source_message_id,
                    similarity=1.0 - float(distance),
                )
                for memory, distance in rows
            ]

        stmt = select(UserMemory).where(
            UserMemory.user_id == user_id,
            UserMemory.status == MemoryStatus.ACTIVE.value,
            UserMemory.embedding.is_not(None),
        )
        async with self._session() as session:
            candidates = list((await session.scalars(stmt)).all())
        ranked = sorted(
            (
                (row, _cosine_distance(row.embedding or [], query_embedding))
                for row in candidates
            ),
            key=lambda item: (item[1], -item[0].id),
        )
        return [
            StoredUserMemory(
                id=row.id,
                content=row.content,
                memory_type=row.memory_type,
                status=row.status,
                source_kind=row.source_kind,
                source_session_id=row.source_session_id,
                source_message_id=row.source_message_id,
                similarity=1.0 - distance,
            )
            for row, distance in ranked
            if distance <= max_distance
        ][:top_k]
