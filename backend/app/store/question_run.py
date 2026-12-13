"""结构化提问运行表:保存暂停点、模型消息与待答问题。

一个 run 最多对应一个尚未完成的问题。messages_json 保存恢复 Agent 所需的
完整 LLM 消息(含 assistant.tool_calls);answer_json 保存用户已提交答案。
本表只存运行态,不是完整聊天历史;后续接入会话消息表后可由消息历史重建。
"""

from datetime import datetime  # 标准库:时间字段类型

from sqlalchemy import (  # SQLAlchemy:列类型与 SQL
    DateTime,
    Integer,
    String,
    Text,
    select,
    update,
)
from sqlalchemy.orm import Mapped, mapped_column  # SQLAlchemy ORM:2.0 列声明

from .base import Base, utcnow  # 内部:模型基类与 UTC 时间


class QuestionRun(Base):
    """一次等待用户输入的 Agent 运行记录。"""

    __tablename__ = "question_runs"

    run_id:         Mapped[str]      = mapped_column(String(64), primary_key=True)             # 运行记录 ID
    session_id:     Mapped[str]      = mapped_column(String(64), index=True)                   # 所属会话 ID
    question_id:    Mapped[str]      = mapped_column(String(64), unique=True)                  # 待答问题 ID(唯一)
    tool_call_id:   Mapped[str]      = mapped_column(String(128))                              # 触发提问的工具调用 ID
    status:         Mapped[str]      = mapped_column(String(24), index=True)                   # 运行状态(pending / answered 等)
    question_json:  Mapped[str]      = mapped_column(Text)                                     # 待答问题结构(JSON)
    messages_json:  Mapped[str]      = mapped_column(Text)                                     # 恢复 Agent 所需的完整 LLM 消息(JSON)
    answer_json:    Mapped[str]      = mapped_column(Text, default="")                         # 用户提交的答案(JSON)
    turns:          Mapped[int]      = mapped_column(Integer, default=0)                       # 已执行的 Agent 轮数
    question_count: Mapped[int]      = mapped_column(Integer, default=0)                       # 已提出的问题数量
    expires_at:     Mapped[datetime] = mapped_column(DateTime(timezone=True), index=True)      # 问题过期时间(UTC)
    created_at:     Mapped[datetime] = mapped_column(DateTime(timezone=True), default=utcnow)  # 创建时间(UTC)
    updated_at:     Mapped[datetime] = mapped_column(                                          # 更新时间(UTC,自动刷新)
        DateTime(timezone=True), default=utcnow, onupdate=utcnow
    )


class QuestionRunStoreMixin:
    """question_runs 表读写;只做持久化,不做答案规则判断。"""

    async def create_question_run(
        self,
        *,
        run_id: str,
        session_id: str,
        question_id: str,
        tool_call_id: str,
        question_json: str,
        messages_json: str,
        turns: int,
        question_count: int,
        expires_at: datetime,
    ) -> QuestionRun:
        """保存等待作答的暂停点;同一 run 再次提问时更新为最新问题。"""
        async with self._session() as session:
            row = await session.get(QuestionRun, run_id)
            if row is None:
                row = QuestionRun(run_id=run_id, session_id=session_id)
                session.add(row)

            row.question_id = question_id
            row.tool_call_id = tool_call_id
            row.status = "pending"
            row.question_json = question_json
            row.messages_json = messages_json
            row.answer_json = ""
            row.turns = turns
            row.question_count = question_count
            row.expires_at = expires_at
            row.updated_at = utcnow()
            await session.commit()
            await session.refresh(row)
            return row

    async def get_question_run(self, question_id: str) -> QuestionRun | None:
        """按问题 ID 查询运行记录。"""
        stmt = select(QuestionRun).where(QuestionRun.question_id == question_id)
        async with self._session() as session:
            return await session.scalar(stmt)

    async def claim_question_run(
        self,
        question_id: str,
        *,
        answer_json: str,
        expected_status: str = "pending",
        new_status: str = "answered",
    ) -> bool:
        """原子抢占问题:只有 expected_status 才能更新,防止重复提交与并发续跑。"""
        stmt = (
            update(QuestionRun)
            .where(
                QuestionRun.question_id == question_id,
                QuestionRun.status == expected_status,
            )
            .values(status=new_status, answer_json=answer_json, updated_at=utcnow())
        )
        async with self._session() as session:
            result = await session.execute(stmt)
            await session.commit()
            return result.rowcount == 1

    async def update_question_run(
        self,
        run_id: str,
        *,
        status: str,
        messages_json: str | None = None,
        turns: int | None = None,
    ) -> None:
        """续跑后更新状态与最新消息;最终完成/失败时调用。"""
        values: dict[str, object] = {"status": status, "updated_at": utcnow()}
        if messages_json is not None:
            values["messages_json"] = messages_json
        if turns is not None:
            values["turns"] = turns
        async with self._session() as session:
            await session.execute(
                update(QuestionRun)
                .where(QuestionRun.run_id == run_id)
                .values(**values)
            )
            await session.commit()
