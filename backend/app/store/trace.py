"""问答轨迹表:ORM 模型 + 按 run_id 幂等保存运行轨迹。"""

from datetime import datetime  # 标准库:时间字段类型标注

from sqlalchemy import (  # 外部(SQLAlchemy):列类型
    JSON,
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


class AgentTrace(Base):
    """问答轨迹:一次 Agent 运行一行(含完整步骤与工具调用序列)。"""

    __tablename__ = "agent_traces"

    id:          Mapped[int]      = mapped_column(BigIntPK, primary_key=True, autoincrement=True)  # 自增主键
    run_id:      Mapped[str]      = mapped_column(String(64), unique=True)                         # Agent 运行ID(幂等更新)
    user_id:     Mapped[str]      = mapped_column(String(64), index=True)                          # 用户ID
    session_id:  Mapped[str]      = mapped_column(String(36), index=True)                          # 会话ID
    question:    Mapped[str]      = mapped_column(Text, default="")                                # 用户问题
    answer:      Mapped[str]      = mapped_column(Text, default="")                                # 最终答案
    steps:       Mapped[list]     = mapped_column(JSON, default=list)                              # 步骤明细
    tools:       Mapped[list]     = mapped_column(JSON, default=list)                              # 工具调用序列
    status:      Mapped[str]      = mapped_column(String(16), default="ok")                        # 运行状态:ok / error 等
    steps_count: Mapped[int]      = mapped_column(Integer, default=0)                              # 步数
    tokens_in:   Mapped[int]      = mapped_column(Integer, default=0)                              # 输入 token 数
    tokens_out:  Mapped[int]      = mapped_column(Integer, default=0)                              # 输出 token 数
    cost_usd:    Mapped[float]    = mapped_column(Float, default=0.0)                              # 成本(美元)
    duration_ms: Mapped[int]      = mapped_column(Integer, default=0)                              # 总耗时(毫秒)
    knowledge_citations: Mapped[list] = mapped_column(JSON, default=list)                         # 本轮知识来源，供答题续跑
    created_at:  Mapped[datetime] = mapped_column(DateTime(timezone=True), default=utcnow)         # 创建时间(UTC)

    def __repr__(self) -> str:
        return f"<AgentTrace id={self.id} session_id={self.session_id!r} status={self.status!r}>"


class TraceStoreMixin:
    """Agent 轨迹表读写；同一 run_id 始终更新同一行。"""

    async def list_agent_traces(
        self,
        user_id: str,
        session_id: str | None = None,
        limit: int = 50,
    ) -> list[AgentTrace]:
        """按用户列出运行轨迹（可按会话过滤），按创建时间倒序。"""
        stmt = select(AgentTrace).where(AgentTrace.user_id == user_id)
        if session_id:
            stmt = stmt.where(AgentTrace.session_id == session_id)
        stmt = stmt.order_by(AgentTrace.created_at.desc()).limit(limit)
        async with self._session() as session:
            return list((await session.scalars(stmt)).all())

    async def get_agent_trace(self, run_id: str) -> AgentTrace | None:
        """按运行 ID 查询轨迹，答题续跑时恢复累计指标。"""
        async with self._session() as session:
            return await session.scalar(select(AgentTrace).where(AgentTrace.run_id == run_id))

    async def save_agent_trace(
        self,
        *,
        run_id: str,
        user_id: str,
        session_id: str,
        question: str,
        answer: str,
        status: str,
        steps: list,
        tools: list,
        steps_count: int,
        tokens_in: int,
        tokens_out: int,
        duration_ms: int,
        knowledge_citations: list | None = None,
    ) -> AgentTrace:
        """新增或更新一次运行轨迹，供暂停、续跑和失败时反复落库。"""
        async with self._session() as session:
            row = await session.scalar(select(AgentTrace).where(AgentTrace.run_id == run_id))
            if row is None:
                row = AgentTrace(run_id=run_id)
                session.add(row)

            row.user_id = user_id
            row.session_id = session_id
            row.question = question
            row.answer = answer
            row.status = status
            row.steps = steps
            row.tools = tools
            row.steps_count = steps_count
            row.tokens_in = tokens_in
            row.tokens_out = tokens_out
            row.duration_ms = duration_ms
            row.knowledge_citations = knowledge_citations or []
            await session.commit()
            await session.refresh(row)
            return row
