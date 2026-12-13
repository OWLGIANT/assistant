"""用量台账表:ORM 模型 + 按 run_id 记录模型用量。"""

from datetime import datetime  # 标准库:时间字段类型标注

from sqlalchemy import (  # 外部(SQLAlchemy):列类型
    DateTime,
    Float,
    Integer,
    String,
    Text,
    select,
)
from sqlalchemy.orm import Mapped, mapped_column  # 外部(SQLAlchemy ORM):2.0 风格列声明

from .base import (  # 内部:模型基类、可移植自增主键、UTC 时间默认值
    Base,
    BigIntPK,
    utcnow,
)


class UsageRow(Base):
    """用量台账:每次问答一行,用于预算统计、成本核算与复盘。"""

    __tablename__ = "assistant_usage"

    id:         Mapped[int]      = mapped_column(BigIntPK, primary_key=True, autoincrement=True)  # 自增主键
    run_id:     Mapped[str]      = mapped_column(String(64), unique=True)                         # Agent 运行ID(防重复记账)
    user_id:    Mapped[str]      = mapped_column(String(64), index=True)                          # 用户ID
    question:   Mapped[str]      = mapped_column(Text, default="")                                # 本轮问题原文
    model:      Mapped[str]      = mapped_column(String(64), default="")                          # 模型名
    tokens_in:  Mapped[int]      = mapped_column(Integer, default=0)                              # 输入 token 数
    tokens_out: Mapped[int]      = mapped_column(Integer, default=0)                              # 输出 token 数
    cost_usd:   Mapped[float]    = mapped_column(Float, default=0.0)                              # 成本(美元)
    steps:      Mapped[int]      = mapped_column(Integer, default=0)                              # 执行步数
    agent:      Mapped[str]      = mapped_column(String(32), default="assistant")                 # Agent 标识(通用默认 assistant)
    created_at: Mapped[datetime] = mapped_column(DateTime(timezone=True), default=utcnow)         # 创建时间(UTC)

    def __repr__(self) -> str:
        return f"<UsageRow id={self.id} user_id={self.user_id!r} model={self.model!r}>"


class UsageStoreMixin:
    """模型用量台账读写；同一 run_id 只保留一条记录。"""

    async def save_usage(
        self,
        *,
        run_id: str,
        user_id: str,
        question: str,
        model: str,
        tokens_in: int,
        tokens_out: int,
        steps: int,
        agent: str = "assistant",
    ) -> UsageRow:
        """新增或更新一次运行的 token 用量，不在暂停阶段提前记账。"""
        async with self._session() as session:
            row = await session.scalar(select(UsageRow).where(UsageRow.run_id == run_id))
            if row is None:
                row = UsageRow(run_id=run_id)
                session.add(row)

            row.user_id = user_id
            row.question = question
            row.model = model[:64]
            row.tokens_in = tokens_in
            row.tokens_out = tokens_out
            row.steps = steps
            row.agent = agent
            await session.commit()
            await session.refresh(row)
            return row
