"""用量台账表(assistant_usage):仅 ORM 模型定义。

迁移自 quant/assistant/storage/usage.py(2026-12-12,经确认仅迁类):
- 去掉全部 Store / SQL 方法
- agent 默认值由量化专用的 analysis 改为通用的 assistant
- 时间列统一 DateTime(timezone=True)
"""

from datetime import datetime  # 标准库:时间字段类型标注

from sqlalchemy import (  # 外部(SQLAlchemy):列类型
    DateTime,
    Float,
    Integer,
    String,
    Text,
)
from sqlalchemy.orm import Mapped, mapped_column  # 外部(SQLAlchemy ORM):2.0 风格列声明

from .base import Base, BigIntPK, utcnow  # 内部:模型基类、可移植自增主键、UTC 时间默认值


class UsageRow(Base):
    """用量台账:每次问答一行,用于预算统计、成本核算与复盘。"""

    __tablename__ = "assistant_usage"

    id:         Mapped[int]      = mapped_column(BigIntPK, primary_key=True, autoincrement=True)  # 自增主键
    user_id:    Mapped[str]      = mapped_column(String(64), index=True)                 # 用户ID
    question:   Mapped[str]      = mapped_column(Text, default="")                       # 本轮问题原文
    model:      Mapped[str]      = mapped_column(String(64), default="")                  # 模型名
    tokens_in:  Mapped[int]      = mapped_column(Integer, default=0)                    # 输入 token 数
    tokens_out: Mapped[int]      = mapped_column(Integer, default=0)                     # 输出 token 数
    cost_usd:   Mapped[float]    = mapped_column(Float, default=0.0)                     # 成本(美元)
    steps:      Mapped[int]      = mapped_column(Integer, default=0)                     # 执行步数
    agent:      Mapped[str]      = mapped_column(String(32), default="assistant")        # Agent 标识(通用默认 assistant)
    created_at: Mapped[datetime] = mapped_column(DateTime(timezone=True), default=utcnow)  # 创建时间(UTC)

    def __repr__(self) -> str:
        return f"<UsageRow id={self.id} user_id={self.user_id!r} model={self.model!r}>"
