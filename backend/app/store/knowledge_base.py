"""用户知识库及会话/Agent 多库绑定；公开仅代表可绑定和检索，不代表可管理。"""

from dataclasses import dataclass
from datetime import datetime
from enum import StrEnum

from sqlalchemy import (
    BigInteger,
    Boolean,
    DateTime,
    ForeignKey,
    String,
    delete,
    select,
)
from sqlalchemy.orm import Mapped, mapped_column

from app.rag.domains import KnowledgeDomain, normalize_domain

from .base import Base, BigIntPK, utcnow


class KnowledgeBaseVisibility(StrEnum):
    """知识库可见范围；所有者始终拥有管理权限。"""

    PRIVATE = "private"  # 仅所有者可查看、绑定和检索
    PUBLIC = "public"    # 所有登录用户可绑定和检索，仅所有者可管理


@dataclass(frozen=True)
class KnowledgeBaseSummary:
    """知识库列表项及当前用户的管理权限。"""

    id: int
    owner_id: str
    name: str
    description: str
    visibility: KnowledgeBaseVisibility
    enabled: bool
    created_at: datetime
    updated_at: datetime
    domain_type: KnowledgeDomain = KnowledgeDomain.GENERAL
    is_owner: bool = False


class KnowledgeBase(Base):
    """一份独立资料边界；文档和片段通过 knowledge_base_id 继承权限。"""

    __tablename__ = "knowledge_bases"

    id: Mapped[int] = mapped_column(BigIntPK, primary_key=True, autoincrement=True)
    owner_id: Mapped[str] = mapped_column(String(64), index=True)  # 所有者用户 ID
    name: Mapped[str] = mapped_column(String(128))  # 产品/业务知识库名称
    description: Mapped[str] = mapped_column(String(512), default="")
    visibility: Mapped[str] = mapped_column(
        String(16), default=KnowledgeBaseVisibility.PRIVATE.value, index=True
    )
    enabled: Mapped[bool] = mapped_column(Boolean, default=True, index=True)
    domain_type: Mapped[str] = mapped_column(
        String(32),
        default=KnowledgeDomain.GENERAL.value,
        server_default=KnowledgeDomain.GENERAL.value,
        index=True,
    )  # 主领域：决定回答约束、来源说明和图谱 Schema
    created_at: Mapped[datetime] = mapped_column(
        DateTime(timezone=True), default=utcnow
    )
    updated_at: Mapped[datetime] = mapped_column(
        DateTime(timezone=True), default=utcnow, onupdate=utcnow
    )


class ChatSessionKnowledgeBase(Base):
    """会话绑定的知识库；一个会话可绑定多个，停用或改为私有时检索自动失效。"""

    __tablename__ = "chat_session_knowledge_bases"

    session_id: Mapped[str] = mapped_column(String(36), primary_key=True)
    knowledge_base_id: Mapped[int] = mapped_column(
        BigInteger,
        ForeignKey("knowledge_bases.id", ondelete="CASCADE"),
        primary_key=True,
    )
    created_at: Mapped[datetime] = mapped_column(
        DateTime(timezone=True), default=utcnow
    )


class AgentKnowledgeBase(Base):
    """用户级 Agent 默认绑定；不同用户对同一 Agent 可有不同知识库。"""

    __tablename__ = "agent_knowledge_bases"

    user_id: Mapped[str] = mapped_column(String(64), primary_key=True)
    agent_id: Mapped[str] = mapped_column(String(64), primary_key=True)
    knowledge_base_id: Mapped[int] = mapped_column(
        BigInteger,
        ForeignKey("knowledge_bases.id", ondelete="CASCADE"),
        primary_key=True,
    )
    created_at: Mapped[datetime] = mapped_column(
        DateTime(timezone=True), default=utcnow
    )


def _summary(row: KnowledgeBase, user_id: str = "") -> KnowledgeBaseSummary:
    """转换为 API 结构，并仅根据所有者 ID 计算管理权限。"""
    return KnowledgeBaseSummary(
        id=row.id,
        owner_id=row.owner_id,
        name=row.name,
        description=row.description or "",
        visibility=KnowledgeBaseVisibility(row.visibility),
        enabled=bool(row.enabled),
        domain_type=normalize_domain(row.domain_type),
        created_at=row.created_at,
        updated_at=row.updated_at,
        is_owner=bool(user_id and row.owner_id == user_id),
    )


class KnowledgeBaseStoreMixin:
    """知识库查询与绑定 SQL；可见性判断同时用于管理列表和聊天检索。"""

    async def create_knowledge_base(
        self,
        *,
        owner_id: str,
        name: str,
        description: str = "",
        visibility: KnowledgeBaseVisibility = KnowledgeBaseVisibility.PRIVATE,
        enabled: bool = True,
        domain_type: KnowledgeDomain = KnowledgeDomain.GENERAL,
    ) -> KnowledgeBaseSummary:
        """创建当前用户拥有的知识库。"""
        async with self._session() as session:
            row = KnowledgeBase(
                owner_id=owner_id,
                name=name,
                description=description,
                visibility=visibility.value,
                enabled=enabled,
                domain_type=normalize_domain(domain_type).value,
            )
            session.add(row)
            await session.commit()
            await session.refresh(row)
            return _summary(row, owner_id)

    async def get_knowledge_base(
        self, knowledge_base_id: int, user_id: str = ""
    ) -> KnowledgeBaseSummary | None:
        """按 ID 查询知识库，并根据当前用户计算 is_owner。"""
        async with self._session() as session:
            row = await session.get(KnowledgeBase, knowledge_base_id)
            return _summary(row, user_id) if row is not None else None

    async def list_visible_knowledge_bases(
        self, user_id: str
    ) -> list[KnowledgeBaseSummary]:
        """列出我拥有的全部库和其他用户公开的库，包括已停用库便于管理。"""
        from sqlalchemy import or_

        stmt = (
            select(KnowledgeBase)
            .where(
                or_(
                    KnowledgeBase.owner_id == user_id,
                    KnowledgeBase.visibility
                    == KnowledgeBaseVisibility.PUBLIC.value,
                )
            )
            .order_by(KnowledgeBase.id.asc())
        )
        async with self._session() as session:
            rows = list((await session.scalars(stmt)).all())
        return [_summary(row, user_id) for row in rows]

    async def map_knowledge_base_domains(
        self, knowledge_base_ids: list[int]
    ) -> dict[int, str]:
        """批量读取知识库领域，供检索结果和回答策略使用。"""
        ids = list(dict.fromkeys(knowledge_base_ids))
        if not ids:
            return {}
        async with self._session() as session:
            rows = (
                await session.execute(
                    select(KnowledgeBase.id, KnowledgeBase.domain_type).where(
                        KnowledgeBase.id.in_(ids)
                    )
                )
            ).all()
        return {
            kb_id: normalize_domain(domain).value for kb_id, domain in rows
        }

    async def update_knowledge_base(
        self,
        knowledge_base_id: int,
        *,
        name: str | None = None,
        description: str | None = None,
        visibility: KnowledgeBaseVisibility | None = None,
        enabled: bool | None = None,
        domain_type: KnowledgeDomain | None = None,
    ) -> KnowledgeBaseSummary | None:
        """按 ID 更新元数据；调用方必须先确认当前用户是所有者。"""
        values: dict[str, object] = {"updated_at": utcnow()}
        if name is not None:
            values["name"] = name
        if description is not None:
            values["description"] = description
        if visibility is not None:
            values["visibility"] = visibility.value
        if enabled is not None:
            values["enabled"] = enabled
        if domain_type is not None:
            values["domain_type"] = normalize_domain(domain_type).value
        async with self._session() as session:
            row = await session.get(KnowledgeBase, knowledge_base_id)
            if row is None:
                return None
            for key, value in values.items():
                setattr(row, key, value)
            await session.commit()
            await session.refresh(row)
            return _summary(row, row.owner_id)

    async def delete_knowledge_base(self, knowledge_base_id: int) -> int:
        """删除整个库及其文档、片段和绑定，返回删除的文档数量。

        不依赖数据库外键级联，依次清理向量、文档、审计、会话绑定、Agent
        绑定，最后删除知识库本身。
        """
        from .knowledge import (
            KnowledgeChunk,
            KnowledgeDocument,
            KnowledgeGraphEdge,
        )
        from .knowledge_audit import KnowledgeAuditLog

        async with self._session() as session:
            row = await session.get(KnowledgeBase, knowledge_base_id)
            if row is None:
                return 0
            document_ids = list(
                (
                    await session.scalars(
                        select(KnowledgeDocument.id).where(
                            KnowledgeDocument.knowledge_base_id == knowledge_base_id
                        )
                    )
                ).all()
            )
            if document_ids:
                await session.execute(
                    delete(KnowledgeGraphEdge).where(
                        KnowledgeGraphEdge.document_id.in_(document_ids)
                    )
                )
                await session.execute(
                    delete(KnowledgeChunk).where(
                        KnowledgeChunk.document_id.in_(document_ids)
                    )
                )
            await session.execute(
                delete(KnowledgeDocument).where(
                    KnowledgeDocument.knowledge_base_id == knowledge_base_id
                )
            )
            await session.execute(
                delete(ChatSessionKnowledgeBase).where(
                    ChatSessionKnowledgeBase.knowledge_base_id == knowledge_base_id
                )
            )
            await session.execute(
                delete(AgentKnowledgeBase).where(
                    AgentKnowledgeBase.knowledge_base_id == knowledge_base_id
                )
            )
            await session.execute(
                delete(KnowledgeAuditLog).where(
                    KnowledgeAuditLog.knowledge_base_id == knowledge_base_id
                )
            )
            await session.delete(row)
            await session.commit()
            return len(document_ids)

    async def ensure_default_knowledge_base(self, owner_id: str) -> int:
        """兼容旧调用方：返回用户的第一个库，没有时创建默认私有库。"""
        async with self._session() as session:
            row = await session.scalar(
                select(KnowledgeBase)
                .where(KnowledgeBase.owner_id == owner_id)
                .order_by(KnowledgeBase.id.asc())
                .limit(1)
            )
            if row is None:
                row = KnowledgeBase(
                    owner_id=owner_id,
                    name="默认知识库",
                    visibility=KnowledgeBaseVisibility.PRIVATE.value,
                    enabled=True,
                )
                session.add(row)
                await session.commit()
                await session.refresh(row)
            return row.id

    async def set_session_knowledge_bases(
        self, session_id: str, knowledge_base_ids: list[int]
    ) -> None:
        """整体替换会话绑定并标记为显式配置；空列表表示不检索知识库。"""
        from .session import ChatSession

        unique_ids = list(dict.fromkeys(knowledge_base_ids))
        async with self._session() as session:
            await session.execute(
                delete(ChatSessionKnowledgeBase).where(
                    ChatSessionKnowledgeBase.session_id == session_id
                )
            )
            session.add_all(
                ChatSessionKnowledgeBase(
                    session_id=session_id, knowledge_base_id=kb_id
                )
                for kb_id in unique_ids
            )
            chat_session = await session.get(ChatSession, session_id)
            if chat_session is not None:
                chat_session.knowledge_bases_configured = True
            await session.commit()

    async def list_session_knowledge_base_ids(self, session_id: str) -> list[int]:
        """按绑定顺序返回会话知识库 ID。"""
        async with self._session() as session:
            rows = await session.scalars(
                select(ChatSessionKnowledgeBase.knowledge_base_id)
                .where(ChatSessionKnowledgeBase.session_id == session_id)
                .order_by(ChatSessionKnowledgeBase.knowledge_base_id.asc())
            )
            return list(rows.all())

    async def set_agent_knowledge_bases(
        self, user_id: str, agent_id: str, knowledge_base_ids: list[int]
    ) -> None:
        """整体替换当前用户的 Agent 默认绑定；检索时仍逐次校验可见性。"""
        unique_ids = list(dict.fromkeys(knowledge_base_ids))
        async with self._session() as session:
            await session.execute(
                delete(AgentKnowledgeBase).where(
                    AgentKnowledgeBase.user_id == user_id,
                    AgentKnowledgeBase.agent_id == agent_id,
                )
            )
            session.add_all(
                AgentKnowledgeBase(
                    user_id=user_id,
                    agent_id=agent_id,
                    knowledge_base_id=kb_id,
                )
                for kb_id in unique_ids
            )
            await session.commit()

    async def list_agent_knowledge_base_ids(
        self, user_id: str, agent_id: str
    ) -> list[int]:
        """返回当前用户的 Agent 默认知识库 ID。"""
        async with self._session() as session:
            rows = await session.scalars(
                select(AgentKnowledgeBase.knowledge_base_id)
                .where(
                    AgentKnowledgeBase.user_id == user_id,
                    AgentKnowledgeBase.agent_id == agent_id,
                )
                .order_by(AgentKnowledgeBase.knowledge_base_id.asc())
            )
            return list(rows.all())

    async def map_knowledge_base_names(
        self, knowledge_base_ids: list[int]
    ) -> dict[int, str]:
        """批量读取来源展示名称，避免逐片段查询。"""
        if not knowledge_base_ids:
            return {}
        async with self._session() as session:
            rows = (
                await session.execute(
                    select(KnowledgeBase.id, KnowledgeBase.name).where(
                        KnowledgeBase.id.in_(list(dict.fromkeys(knowledge_base_ids)))
                    )
                )
            ).all()
        return {row_id: name for row_id, name in rows}
