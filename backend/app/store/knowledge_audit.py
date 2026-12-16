"""知识库管理动作审计；当前不引入用户权限体系，操作者记录请求标注或 local。"""

from datetime import datetime

from sqlalchemy import DateTime, String, Text, select
from sqlalchemy.orm import Mapped, mapped_column

from .base import Base, BigIntPK, utcnow


class KnowledgeAuditLog(Base):
    """一次上传、校对、重建或删除动作；失败原因用于追踪误操作和索引问题。"""

    __tablename__ = "knowledge_audit_logs"

    id: Mapped[int] = mapped_column(BigIntPK, primary_key=True, autoincrement=True)
    action: Mapped[str] = mapped_column(String(32), index=True)
    document_id: Mapped[int] = mapped_column(default=0, index=True)
    document_path: Mapped[str] = mapped_column(String(512), default="")
    actor: Mapped[str] = mapped_column(String(128), default="local")
    detail: Mapped[str] = mapped_column(Text, default="")
    created_at: Mapped[datetime] = mapped_column(
        DateTime(timezone=True), default=utcnow, index=True
    )


class KnowledgeAuditStoreMixin:
    """审计追加与最近记录查询。"""

    async def add_knowledge_audit(
        self,
        *,
        action: str,
        document_id: int = 0,
        document_path: str = "",
        actor: str = "local",
        detail: str = "",
    ) -> None:
        """追加一条管理动作；审计失败不应回滚文档业务本身。"""
        async with self._session() as session:
            session.add(
                KnowledgeAuditLog(
                    action=action,
                    document_id=document_id,
                    document_path=document_path[:512],
                    actor=actor[:128],
                    detail=detail[:4000],
                )
            )
            await session.commit()

    async def list_knowledge_audit_logs(
        self, limit: int = 50
    ) -> list[KnowledgeAuditLog]:
        """按时间倒序返回最近管理记录。"""
        async with self._session() as session:
            return list(
                (
                    await session.scalars(
                        select(KnowledgeAuditLog)
                        .order_by(KnowledgeAuditLog.id.desc())
                        .limit(max(1, min(limit, 200)))
                    )
                ).all()
            )
