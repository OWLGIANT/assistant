"""用户表:模型定义 + 该表 SQL 操作(一表一文件约定,见 store/__init__.py)。

对应 Go 侧 User struct:
	ID(字符串主键) / Email(登录凭证) / Password(加密后) / Lang / 时间戳。
"""

import uuid  # 标准库:生成用户唯一 ID(UUID4 字符串)

from datetime import datetime  # 标准库:时间字段类型标注
from typing import Optional  # 标准库:可空返回类型标注

from sqlalchemy import DateTime, String, delete, select, update  # 外部(SQLAlchemy):列类型与 SQL 构造
from sqlalchemy.orm import Mapped, mapped_column  # 外部(SQLAlchemy ORM):2.0 风格列声明

from .base import Base, utcnow  # 内部:模型基类、UTC 时间默认值


class User(Base):
    """用户表模型:一个实例 = 一行用户记录。"""

    __tablename__ = "user"

    # 字段与 Go 侧 User struct 一一对应,列名/类型/注释按列对齐
    id:         Mapped[str]      = mapped_column(String(36), primary_key=True)                              # ID        用户唯一ID(UUID 字符串)
    email:      Mapped[str]      = mapped_column(String(255), unique=True, index=True)                      # Email     用户邮箱(登录凭证,唯一)
    password:   Mapped[str]      = mapped_column(String(128))                                               # Password  加密后的密码(存哈希,不存明文)
    lang:       Mapped[str]      = mapped_column(String(8), default="zh")                                   # Lang      用户语言偏好(如:zh, en)
    created_at: Mapped[datetime] = mapped_column(DateTime(timezone=True), default=utcnow)                   # CreatedAt 创建时间(UTC,TIMESTAMPTZ)
    updated_at: Mapped[datetime] = mapped_column(DateTime(timezone=True), default=utcnow, onupdate=utcnow)  # UpdatedAt 更新时间(UTC,行更新时自动刷新)

    def __repr__(self) -> str:
        return f"<User id={self.id!r} email={self.email!r}>"


class UserStoreMixin:
    """用户表 SQL 操作(混入 Store 门面,共用同一个会话工厂)。

    约定:方法只做数据库读写,不做业务判断(如密码校验)——业务判断放 services 层。
    """

    async def create_user(
        self,
        email: str,
        password_hash: str,
        lang: str = "zh",
    ) -> User:
        """插入一条用户记录(注册)。

        参数:email 用户邮箱;password_hash 已加密的密码;lang 语言偏好。
        返回:新建的 User 对象(含生成的 id 与时间戳)。
        说明:email 唯一约束冲突时由数据库抛 IntegrityError,由上层处理。
        """
        user = User(
            id=uuid.uuid4().hex,
            email=email,
            password=password_hash,
            lang=lang,
        )
        async with self._session() as session:
            session.add(user)
            await session.commit()
            await session.refresh(user)
        return user

    async def get_user_by_id(self, user_id: str) -> Optional[User]:
        """按主键查用户。参数:user_id 用户唯一 ID。返回:User 或 None(不存在)。"""
        async with self._session() as session:
            return await session.get(User, user_id)

    async def get_user_by_email(self, email: str) -> Optional[User]:
        """按邮箱查用户(登录校验、注册前查重用)。参数:email 用户邮箱。返回:User 或 None。"""
        stmt = select(User).where(User.email == email)
        async with self._session() as session:
            return await session.scalar(stmt)

    async def update_user(
        self,
        user_id: str,
        *,
        password_hash: Optional[str] = None,
        lang: Optional[str] = None,
    ) -> Optional[User]:
        """按主键更新用户字段(只更新传入的项,updated_at 自动刷新)。

        参数:user_id 用户唯一 ID;password_hash 新密码哈希(改密时传);lang 新语言偏好。
        返回:更新后的 User,或 None(用户不存在)。
        """
        values = {}
        if password_hash is not None:
            values["password"] = password_hash
        if lang is not None:
            values["lang"] = lang
        if not values:
            # 没有任何要改的字段,直接查返回
            return await self.get_user_by_id(user_id)

        async with self._session() as session:
            await session.execute(update(User).where(User.id == user_id).values(**values))
            await session.commit()
            return await session.get(User, user_id)

    async def update_user_password(self, user_id: str, password_hash: str) -> bool:
        """改密(登录态下修改密码用)。返回:True 表示确实更新了一行,False 表示用户不存在。"""
        async with self._session() as session:
            result = await session.execute(
                update(User).where(User.id == user_id).values(password=password_hash)
            )
            await session.commit()
            return result.rowcount > 0

    async def delete_user(self, user_id: str) -> bool:
        """按主键删除用户(注销)。返回:True 表示删除了一行,False 表示用户不存在。"""
        async with self._session() as session:
            result = await session.execute(delete(User).where(User.id == user_id))
            await session.commit()
            return result.rowcount > 0

    async def email_exists(self, email: str) -> bool:
        """判断邮箱是否已注册(注册前查重)。返回:True 表示已被占用。"""
        return await self.get_user_by_email(email) is not None
