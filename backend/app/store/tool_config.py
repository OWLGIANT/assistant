"""用户工具偏好表与读写方法。

每项配置是一行：(user_id, scope, target) → enabled。
scope 为 category/service/tool，target 对应来源、服务 ID 或工具名。
只保存用户选择，不保存密钥、工具 Schema 或运行状态。
"""

from datetime import datetime
from typing import TypedDict

from sqlalchemy import Boolean, DateTime, String, delete, select
from sqlalchemy.dialects.postgresql import insert as pg_insert
from sqlalchemy.dialects.sqlite import insert as sqlite_insert
from sqlalchemy.orm import Mapped, mapped_column

from .base import Base, utcnow


class ToolConfigChangeRecord(TypedDict):
    """一次独立开关写入的结构化参数。"""

    scope:   str   # category / service / tool
    target:  str   # 来源、服务 ID 或工具名
    enabled: bool  # 用户保存的开关


class UserToolConfig(Base):
    """用户在某个来源、服务或工具上的独立开关。"""

    __tablename__ = "user_tool_configs"

    user_id:    Mapped[str]      = mapped_column(String(64), primary_key=True)
    scope:      Mapped[str]      = mapped_column(String(16), primary_key=True)
    target:     Mapped[str]      = mapped_column(String(100), primary_key=True)
    enabled:    Mapped[bool]     = mapped_column(Boolean, default=True)
    updated_at: Mapped[datetime] = mapped_column(
        DateTime(timezone=True), default=utcnow, onupdate=utcnow
    )


class ToolConfigStoreMixin:
    """工具偏好持久化；目标合法性与默认值由 services 层负责。"""

    async def list_tool_configs(self, user_id: str) -> list[UserToolConfig]:
        """返回用户全部覆盖项；未保存的目标使用代码中的默认值。"""
        async with self._session() as session:
            stmt = select(UserToolConfig).where(
                UserToolConfig.user_id == user_id
            )
            return list((await session.scalars(stmt)).all())

    async def upsert_tool_configs(
        self, user_id: str, changes: list[ToolConfigChangeRecord]
    ) -> list[UserToolConfig]:
        """在同一事务内写入多项独立开关，冲突时只更新对应行。"""
        if not changes:
            return await self.list_tool_configs(user_id)

        now = utcnow()
        async with self._session() as session:
            dialect = session.get_bind().dialect.name
            insert_fn = pg_insert if dialect == "postgresql" else sqlite_insert
            for change in changes:
                stmt = insert_fn(UserToolConfig).values(
                    user_id=user_id,
                    scope=change["scope"],
                    target=change["target"],
                    enabled=change["enabled"],
                    updated_at=now,
                )
                stmt = stmt.on_conflict_do_update(
                    index_elements=["user_id", "scope", "target"],
                    set_={"enabled": change["enabled"], "updated_at": now},
                )
                await session.execute(stmt)
            await session.commit()

        return await self.list_tool_configs(user_id)

    async def delete_tool_configs(self, user_id: str) -> None:
        """恢复默认时删除用户全部覆盖项；不存在也不报错。"""
        async with self._session() as session:
            await session.execute(
                delete(UserToolConfig).where(UserToolConfig.user_id == user_id)
            )
            await session.commit()
