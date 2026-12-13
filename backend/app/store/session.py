"""会话表(chat_sessions)+ 消息表(chat_messages):仅 ORM 模型定义。

迁移自 quant/assistant/storage/session.py(2026-12-12,经确认仅迁类):
- 去掉全部 Store / SQL 方法
- 时间列统一 DateTime(timezone=True),避免 asyncpg 感知/非感知时间冲突
- 两表生命周期绑定:消息以 session_id 为键读写(暂未加外键/级联,与源表一致)
"""

from datetime import datetime  # 标准库:时间字段类型标注

from sqlalchemy import (  # 外部(SQLAlchemy):列类型
    JSON,
    DateTime,
    Float,
    Integer,
    String,
    Text,
)
from sqlalchemy.orm import Mapped, mapped_column  # 外部(SQLAlchemy ORM):2.0 风格列声明

from .base import Base, BigIntPK, utcnow  # 内部:模型基类、可移植自增主键、UTC 时间默认值


class ChatSession(Base):
    """会话表:一次多轮对话对应一行。"""

    __tablename__ = "chat_sessions"

    # 字段按列对齐,便于对照 Go/源项目结构
    id:            Mapped[str]      = mapped_column(String(36), primary_key=True)        # 会话唯一ID(UUID 字符串)
    user_id:       Mapped[str]      = mapped_column(String(64), index=True)             # 归属用户ID
    title:         Mapped[str]      = mapped_column(String(64), default="新对话")        # 会话标题(一般取首句截断)
    summary:       Mapped[str]      = mapped_column(Text, default="")                   # 滚动摘要:窗口外旧消息的压缩
    summary_until: Mapped[int]      = mapped_column(Integer, default=0)                  # 已摘要到的消息 id 边界
    created_at:    Mapped[datetime] = mapped_column(DateTime(timezone=True), default=utcnow)            # 创建时间(UTC)
    updated_at:    Mapped[datetime] = mapped_column(DateTime(timezone=True), default=utcnow, onupdate=utcnow)  # 更新时间(UTC,自动刷新)

    def __repr__(self) -> str:
        return f"<ChatSession id={self.id!r} user_id={self.user_id!r}>"


class ChatMessage(Base):
    """消息表:会话里的每条消息(user 提问 / assistant 回答 / 工具调用记录)对应一行。"""

    __tablename__ = "chat_messages"

    id:         Mapped[int]      = mapped_column(BigIntPK, primary_key=True, autoincrement=True)  # 自增主键(兼作消息时序)
    session_id: Mapped[str]      = mapped_column(String(36), index=True)                 # 所属会话ID
    role:       Mapped[str]      = mapped_column(String(16))                            # 角色:user | assistant | tool 等
    content:    Mapped[str]      = mapped_column(Text, default="")                      # 消息文本内容
    tool_calls: Mapped[list]     = mapped_column(JSON, default=list)                     # 工具调用明细 [{tool, args摘要}]
    tokens_in:  Mapped[int]      = mapped_column(Integer, default=0)                    # 输入 token 数
    tokens_out: Mapped[int]      = mapped_column(Integer, default=0)                     # 输出 token 数
    cost_usd:   Mapped[float]    = mapped_column(Float, default=0.0)                    # 折算成本(美元)
    created_at: Mapped[datetime] = mapped_column(DateTime(timezone=True), default=utcnow)  # 创建时间(UTC)

    def __repr__(self) -> str:
        return f"<ChatMessage id={self.id} session_id={self.session_id!r} role={self.role!r}>"
