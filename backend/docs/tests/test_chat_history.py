"""历史会话与消息接口测试：隔离 SQLite，不访问真实数据库。"""

import asyncio
from collections.abc import Iterator

import pytest
from fastapi.testclient import TestClient

from app.main import app
from app.services import user as user_service
from app.store.chat_store import ChatStore


@pytest.fixture
def history_client(monkeypatch, tmp_path) -> Iterator[TestClient]:
    """使用临时数据库替换全局 Store，并在测试结束后释放连接。"""
    store = ChatStore(f"sqlite+aiosqlite:///{tmp_path / 'history.db'}")
    asyncio.run(store.init_db())
    monkeypatch.setattr(user_service, "_store", store)

    async def seed() -> None:
        first = await store.ensure_chat_session("sess_a", "user_1", "第一个会话")
        second = await store.ensure_chat_session("sess_b", "user_1", "第二个会话")
        await store.ensure_chat_session("sess_other", "user_2", "他人会话")

        # 显式设置更新时间，避免同速执行时排序依赖随机 ID。
        from sqlalchemy import update

        from app.store.session import ChatSession

        async with store._session() as session:
            await session.execute(
                update(ChatSession)
                .where(ChatSession.id == "sess_a")
                .values(updated_at=first.created_at)
            )
            await session.execute(
                update(ChatSession)
                .where(ChatSession.id == "sess_b")
                .values(updated_at=second.created_at)
            )
            await session.commit()

        await store.add_chat_message("sess_a", "user", "你好")
        await store.add_chat_message(
            "sess_a", "assistant", "调用工具", tool_calls=[{"id": "call_1"}]
        )
        await store.add_chat_message(
            "sess_a", "tool", "搜索结果", tool_calls=[{"id": "call_1"}]
        )
        await store.add_chat_message("sess_a", "system", "系统提示")
        await store.add_chat_message("sess_a", "assistant", "你好，有什么可以帮你？")
        await store.add_chat_message("sess_b", "user", "另一个问题")

    asyncio.run(seed())
    with TestClient(app) as client:
        yield client
    asyncio.run(store.close())


def test_list_sessions_only_returns_requested_user(history_client: TestClient) -> None:
    response = history_client.get("/api/v1/chat/sessions", params={"user_id": "user_1"})

    assert response.status_code == 200
    items = response.json()["items"]
    assert [item["id"] for item in items] == ["sess_b", "sess_a"]
    assert all(item["title"] for item in items)
    assert all("created_at" in item and "updated_at" in item for item in items)

    empty = history_client.get("/api/v1/chat/sessions")
    assert empty.status_code == 200
    assert empty.json() == {"items": []}


def test_messages_are_ordered_and_filter_tool_internals(
    history_client: TestClient,
) -> None:
    response = history_client.get(
        "/api/v1/chat/sessions/sess_a/messages",
        params={"user_id": "user_1"},
    )

    assert response.status_code == 200
    payload = response.json()
    assert payload["session_id"] == "sess_a"
    assert [(item["role"], item["content"]) for item in payload["items"]] == [
        ("user", "你好"),
        ("assistant", "你好，有什么可以帮你？"),
    ]


def test_cannot_read_other_users_session(history_client: TestClient) -> None:
    response = history_client.get(
        "/api/v1/chat/sessions/sess_a/messages",
        params={"user_id": "user_2"},
    )
    missing = history_client.get(
        "/api/v1/chat/sessions/not_exists/messages",
        params={"user_id": "user_1"},
    )
    anonymous = history_client.get(
        "/api/v1/chat/sessions/sess_a/messages"
    )

    assert response.status_code == 404
    assert missing.status_code == 404
    assert anonymous.status_code == 404
