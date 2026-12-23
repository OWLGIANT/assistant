"""聊天主流程接入会话分析：隔离 SQLite + 区分用途的假模型。"""

import asyncio
import json
from collections.abc import AsyncIterator, Iterator

import pytest
from fastapi.testclient import TestClient

from app.llm import LLMResponse, LLMUsage
from app.schemas.chat import ChatRunRequest
from app.services import chat as chat_service
from app.services import user as user_service
from app.store.chat_store import ChatStore

ANALYSIS_VALUES = {
    "title": "确认项目上线安排",
    "normalized_message": "请确认项目明天下午上线，并先完成回归验证。",
    "summary": "用户计划明天下午上线，要求先完成回归验证。",
    "tags": ["项目上线", "回归验证"],
    "short_term_memory": "目标：明天下午上线；待办：回归验证。",
    "long_term_memory": [
        {
            "action": "add",
            "content": "先测一下",
            "memory_type": "rule",
            "source_text": "先测一下",
        }
    ],
}


class AnalysisAwareLLM:
    """分析请求返回 JSON，主回答请求记录消息并返回固定文本。"""

    def __init__(self, *, analysis_error: bool = False) -> None:
        self.analysis_requests = []
        self.chat_requests = []
        self.analysis_error = analysis_error

    def _is_analysis(self, request) -> bool:
        return any(
            "会话语义分析器" in message.content
            for message in request.messages
            if message.role == "system"
        )

    async def invoke(self, request) -> LLMResponse:
        if self._is_analysis(request):
            self.analysis_requests.append(request)
            if self.analysis_error:
                raise RuntimeError("analysis unavailable")
            return LLMResponse(
                text=json.dumps(ANALYSIS_VALUES, ensure_ascii=False),
                usage=LLMUsage(input_tokens=1, output_tokens=1, total_tokens=2),
            )
        self.chat_requests.append(request)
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
            {
                "text": response.text,
                "tool_calls": [],
                "usage": response.usage,
                "model": response.model,
            },
        )()


@pytest.fixture
def analysis_client(
    monkeypatch, tmp_path
) -> Iterator[tuple[ChatStore, AnalysisAwareLLM]]:
    store = ChatStore(f"sqlite+aiosqlite:///{tmp_path / 'conversation.db'}")
    asyncio.run(store.init_db())
    llm = AnalysisAwareLLM()
    monkeypatch.setattr(user_service, "_store", store)
    monkeypatch.setattr(chat_service.runner, "_llm_client", llm)
    monkeypatch.setattr(chat_service.runner, "llm_enabled", lambda: True)
    yield store, llm
    asyncio.run(store.close())


def test_two_turns_analyze_once_each_and_preserve_original(analysis_client) -> None:
    store, llm = analysis_client

    async def scenario():
        first = await chat_service.chat_once(
            ChatRunRequest(message="那个，明天下午弄上线，先测一下", user_id="u1")
        )
        second = await chat_service.chat_once(
            ChatRunRequest(
                message="那就后天",
                session_id=first.session_id,
                user_id="u1",
            )
        )
        state = await store.get_conversation_state(first.session_id)
        session = await store.get_chat_session(first.session_id, user_id="u1")
        messages = await store.list_chat_messages(first.session_id)
        normalizations = await store.get_message_normalizations(first.session_id)
        return first, second, state, session, messages, normalizations

    first, second, state, session, messages, normalizations = asyncio.run(scenario())

    assert first.status == second.status == "completed"
    assert len(llm.analysis_requests) == 2
    assert len(llm.chat_requests) == 2

    first_system = llm.analysis_requests[0].messages[0].content
    second_system = llm.analysis_requests[1].messages[0].content
    assert "title：" in first_system
    assert "title：" not in second_system

    # 第一轮使用格式化文本；第二轮历史中的第一轮用户消息也使用格式化文本。
    first_chat_users = [
        m.content for m in llm.chat_requests[0].messages if m.role == "user"
    ]
    second_chat_users = [
        m.content for m in llm.chat_requests[1].messages if m.role == "user"
    ]
    assert first_chat_users == [ANALYSIS_VALUES["normalized_message"]]
    assert second_chat_users[0] == ANALYSIS_VALUES["normalized_message"]
    assert second_chat_users[-1] == ANALYSIS_VALUES["normalized_message"]

    # 数据库仍保存两句原话，格式化结果单独按消息 ID 保存。
    assert [m.content for m in messages if m.role == "user"] == [
        "那个，明天下午弄上线，先测一下",
        "那就后天",
    ]
    assert len(normalizations) == 2
    assert all(
        value == ANALYSIS_VALUES["normalized_message"]
        for value in normalizations.values()
    )

    assert session.title == ANALYSIS_VALUES["title"]
    # 两轮都未超过近期原文窗口，不应为了形式每轮重新生成摘要。
    assert state.summary == ""
    assert state.summary_until == 0
    assert state.tags == ANALYSIS_VALUES["tags"]
    assert state.short_term_memory == ANALYSIS_VALUES["short_term_memory"]
    assert not hasattr(state, "long_term_memory")

    # 未配置 Embedding 时跳过用户记忆写入，也不阻断工作记忆注入。
    second_system_messages = llm.chat_requests[1].messages
    assert sum(m.role == "system" for m in second_system_messages) == 1
    second_system_chat = second_system_messages[0].content
    assert ANALYSIS_VALUES["short_term_memory"] in second_system_chat
    user_memories = asyncio.run(store.list_user_memories_for_analysis("u1"))
    assert user_memories == []


def test_embedding_failure_does_not_block_chat(monkeypatch, tmp_path) -> None:
    store = ChatStore(f"sqlite+aiosqlite:///{tmp_path / 'embedding-fallback.db'}")
    asyncio.run(store.init_db())
    llm = AnalysisAwareLLM()
    monkeypatch.setattr(user_service, "_store", store)
    monkeypatch.setattr(chat_service.runner, "_llm_client", llm)
    monkeypatch.setattr(chat_service.runner, "llm_enabled", lambda: True)

    class BrokenEmbedding:
        is_configured = True

        async def embed(self, text):
            raise RuntimeError("embedding unavailable")

    monkeypatch.setattr(
        "app.services.conversation_preparation.get_embedding_client",
        lambda: BrokenEmbedding(),
    )
    monkeypatch.setattr(
        "app.memory.get_embedding_client", lambda: BrokenEmbedding()
    )

    try:
        result = asyncio.run(
            chat_service.chat_once(
                ChatRunRequest(message="记忆服务故障", user_id="u1")
            )
        )
        assert result.status == "completed"
        assert result.content == "回答:请确认项目明天下午上线，并先完成回归验证。"
        assert len(llm.chat_requests) == 1
    finally:
        asyncio.run(store.close())


def test_analysis_failure_does_not_block_chat(monkeypatch, tmp_path) -> None:
    store = ChatStore(f"sqlite+aiosqlite:///{tmp_path / 'fallback.db'}")
    asyncio.run(store.init_db())
    llm = AnalysisAwareLLM(analysis_error=True)
    monkeypatch.setattr(user_service, "_store", store)
    monkeypatch.setattr(chat_service.runner, "_llm_client", llm)

    try:
        result = asyncio.run(
            chat_service.chat_once(ChatRunRequest(message="原样回答", user_id="u1"))
        )
        assert result.status == "completed"
        assert result.content == "回答:原样回答"
        assert llm.chat_requests[0].messages[-1].content == "原样回答"
        state = asyncio.run(store.get_conversation_state(result.session_id))
        assert state.summary == ""
    finally:
        asyncio.run(store.close())


def test_stream_chat_uses_preparation(analysis_client) -> None:
    store, llm = analysis_client

    async def collect():
        request = ChatRunRequest(message="流式原话", user_id="u1", stream=True)
        return [event async for event in chat_service.stream_chat(request)]

    events = asyncio.run(collect())
    assert events[-1].event.value == "RunCompleted"
    assert len(llm.analysis_requests) == 1
    assert llm.chat_requests[0].messages[-1].content == ANALYSIS_VALUES[
        "normalized_message"
    ]
    assert asyncio.run(store.has_user_messages(events[0].data.session_id))


def test_http_sse_cross_user_continuation_returns_404(analysis_client) -> None:
    store, llm = analysis_client

    async def seed():
        await store.ensure_chat_session("owned-session", "owner", "私有会话")
        await store.add_chat_message("owned-session", "user", "私有历史")

    asyncio.run(seed())
    from app.main import app

    with TestClient(app) as client:
        response = client.post(
            "/api/v1/chat/run",
            json={
                "message": "继续",
                "session_id": "owned-session",
                "user_id": "attacker",
            },
        )

    assert response.status_code == 404
    assert "RunStarted" not in response.text
    assert llm.analysis_requests == []
    rows = asyncio.run(store.list_chat_messages("owned-session", limit=0))
    assert [row.content for row in rows] == ["私有历史"]


def test_http_sse_chat_runs_analysis(analysis_client) -> None:
    store, llm = analysis_client
    from app.main import app

    with TestClient(app) as client:
        response = client.post(
            "/api/v1/chat/run",
            json={"message": "HTTP 原话", "user_id": "u1"},
        )

    assert response.status_code == 200
    assert "event: RunStarted" in response.text
    assert "event: RunCompleted" in response.text
    assert len(llm.analysis_requests) == 1
    assert llm.chat_requests[0].messages[-1].content == ANALYSIS_VALUES[
        "normalized_message"
    ]
