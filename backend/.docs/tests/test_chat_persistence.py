"""聊天持久化专项验证：隔离 SQLite + 假模型，不访问真实模型和数据库。"""

import asyncio
from collections.abc import AsyncIterator

import pytest

from app.llm import LLMResponse, LLMUsage
from app.schemas.chat import ChatRunRequest
from app.services import chat as chat_service
from app.services import question_run as question_run_service
from app.services import user as user_service
from app.store.chat_store import ChatStore
from app.store.session import ChatMessage
from app.store.trace import AgentTrace
from app.store.usage import UsageRow
from sqlalchemy import func, select


class FakeLLM:
    """记录每轮请求，并按用户问题返回固定答案。"""

    def __init__(self) -> None:
        self.requests = []

    async def invoke(self, request) -> LLMResponse:
        self.requests.append(request)
        question = request.messages[-1].content
        return LLMResponse(
            text=f"回答:{question}",
            usage=LLMUsage(input_tokens=10, output_tokens=5, total_tokens=15),
            model="fake-model",
        )

    async def stream_events(self, request) -> AsyncIterator:
        response = await self.invoke(request)
        yield type(
            "Chunk",
            (),
            {"text": response.text, "tool_calls": [], "usage": response.usage, "model": response.model},
        )()


@pytest.fixture
def persistence(monkeypatch, tmp_path):
    """替换全局 Store 和模型，返回可直接查询的隔离数据库。"""
    store = ChatStore(f"sqlite+aiosqlite:///{tmp_path / 'persistence.db'}")
    asyncio.run(store.init_db())
    llm = FakeLLM()
    monkeypatch.setattr(user_service, "_store", store)
    monkeypatch.setattr(chat_service.runner, "_llm_client", llm)
    monkeypatch.setattr(chat_service.runner, "llm_enabled", lambda: True)

    async def skip_analysis(**kwargs):
        """本文件只验证聊天持久化，会话分析由专用集成测试覆盖。"""
        return kwargs["original_message"]

    monkeypatch.setattr(
        chat_service.conversation_preparation,
        "prepare_user_message",
        skip_analysis,
    )
    yield store, llm
    asyncio.run(store.close())


def test_two_turn_history_messages_trace_and_usage(persistence) -> None:
    """第二轮必须携带第一轮历史，消息/轨迹/用量均真实落库。"""
    store, llm = persistence

    async def scenario():
        first = await chat_service.chat_once(
            ChatRunRequest(message="我叫小明", user_id="user_1")
        )
        second = await chat_service.chat_once(
            ChatRunRequest(
                message="我叫什么",
                session_id=first.session_id,
                user_id="user_1",
            )
        )

        messages = await store.list_chat_messages(first.session_id)
        async with store._session() as session:
            traces = list((await session.scalars(select(AgentTrace))).all())
            usages = list((await session.scalars(select(UsageRow))).all())
        return first, second, messages, traces, usages

    first, second, messages, traces, usages = asyncio.run(scenario())

    assert first.status == second.status == "completed"
    assert len(llm.requests) == 2
    second_roles = [message.role for message in llm.requests[1].messages]
    assert second_roles.count("user") == 2
    assert any(message.content == "回答:我叫小明" for message in llm.requests[1].messages)

    assert [(message.role, message.content) for message in messages] == [
        ("user", "我叫小明"),
        ("assistant", "回答:我叫小明"),
        ("user", "我叫什么"),
        ("assistant", "回答:我叫什么"),
    ]
    assert len(traces) == len(usages) == 2
    assert {trace.run_id for trace in traces} == {first.run_id, second.run_id}
    assert all(trace.user_id == "user_1" for trace in traces)
    assert all(trace.status == "completed" for trace in traces)
    assert all(usage.tokens_in == 10 and usage.tokens_out == 5 for usage in usages)


class AskThenAnswerLLM:
    """首次请求要求提问，收到 ask_user 答案后输出最终回答。"""

    def __init__(self) -> None:
        from app.llm import LLMToolCall

        self.ask_response = LLMResponse(
            text="",
            tool_calls=[
                LLMToolCall(
                    id="call_ask_persist",
                    name="ask_user",
                    arguments={
                        "title": "确认范围?",
                        "selection_mode": "single",
                        "options": [{"value": "core", "label": "核心"}],
                    },
                )
            ],
            usage=LLMUsage(input_tokens=3, output_tokens=2, total_tokens=5),
        )

    async def invoke(self, request) -> LLMResponse:
        answered = any(
            message.role == "tool" and message.name == "ask_user"
            for message in request.messages
        )
        if not answered:
            return self.ask_response
        return LLMResponse(
            text="已按选择继续",
            usage=LLMUsage(input_tokens=4, output_tokens=3, total_tokens=7),
            model="fake-model",
        )


def test_question_resume_keeps_one_trace_and_usage(persistence, monkeypatch) -> None:
    """提问暂停只记轨迹；续跑后同一 run 仍只有一条轨迹和一条用量。"""
    store, _ = persistence
    from app.services import runner

    llm = AskThenAnswerLLM()
    monkeypatch.setattr(runner, "_llm_client", llm)

    async def scenario():
        waiting = await chat_service.chat_once(
            ChatRunRequest(message="开始", user_id="user_2")
        )
        assert waiting.status == "waiting_input"
        question_id = waiting.question.question_id

        from app.schemas.question import QuestionAnswer

        answer = QuestionAnswer(selected_values=["core"])
        context = await question_run_service.prepare_answer(question_id, answer)
        context.stream_output = False
        result = await runner.run_to_output(context, with_usage=True)

        async with store._session() as session:
            trace_count = await session.scalar(
                select(func.count()).select_from(AgentTrace).where(AgentTrace.run_id == waiting.run_id)
            )
            usage_count = await session.scalar(
                select(func.count()).select_from(UsageRow).where(UsageRow.run_id == waiting.run_id)
            )
            message_count = await session.scalar(
                select(func.count()).select_from(ChatMessage).where(ChatMessage.session_id == waiting.session_id)
            )
            trace = await session.scalar(select(AgentTrace).where(AgentTrace.run_id == waiting.run_id))

        return result, trace_count, usage_count, message_count, trace

    result, trace_count, usage_count, message_count, trace = asyncio.run(scenario())

    assert result.status == "completed"
    assert result.content == "已按选择继续"
    assert trace_count == usage_count == 1
    assert message_count == 4
    assert trace.status == "completed"
    assert trace.user_id == "user_2"
    assert trace.tokens_in == 7
