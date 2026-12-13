"""问答轨迹表(agent_traces):仅 ORM 模型定义。

迁移自 quant/assistant/storage/trace.py(2026-12-12,经确认仅迁类):
- 去掉全部 Store / SQL 方法
- 时间列统一 DateTime(timezone=True)
- 记录每次 Agent 运行的步骤/工具/耗时,用于排障、评测与可观测性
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


class AgentTrace(Base):
    """问答轨迹:一次 Agent 运行一行(含完整步骤与工具调用序列)。"""

    __tablename__ = "agent_traces"

    id:          Mapped[int]      = mapped_column(BigIntPK, primary_key=True, autoincrement=True)  # 自增主键
    user_id:     Mapped[str]      = mapped_column(String(64), index=True)                 # 用户ID
    session_id:  Mapped[str]      = mapped_column(String(36), index=True)                  # 会话ID
    question:    Mapped[str]      = mapped_column(Text, default="")                       # 用户问题
    answer:      Mapped[str]      = mapped_column(Text, default="")                       # 最终答案
    steps:       Mapped[list]     = mapped_column(JSON, default=list)                      # 步骤明细
    tools:       Mapped[list]     = mapped_column(JSON, default=list)                     # 工具调用序列
    status:      Mapped[str]      = mapped_column(String(16), default="ok")               # 运行状态:ok / error 等
    steps_count: Mapped[int]      = mapped_column(Integer, default=0)                     # 步数
    tokens_in:   Mapped[int]      = mapped_column(Integer, default=0)                     # 输入 token 数
    tokens_out:  Mapped[int]      = mapped_column(Integer, default=0)                     # 输出 token 数
    cost_usd:    Mapped[float]    = mapped_column(Float, default=0.0)                     # 成本(美元)
    duration_ms: Mapped[int]      = mapped_column(Integer, default=0)                     # 总耗时(毫秒)
    created_at:  Mapped[datetime] = mapped_column(DateTime(timezone=True), default=utcnow)  # 创建时间(UTC)

    def __repr__(self) -> str:
        return f"<AgentTrace id={self.id} session_id={self.session_id!r} status={self.status!r}>"
