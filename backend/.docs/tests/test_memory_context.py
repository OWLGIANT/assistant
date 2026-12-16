"""记忆上下文：可见历史过滤、单次查询复用和当前消息按 ID 排除。"""

import asyncio

import pytest
from fastapi import HTTPException

from app.schemas.chat import ChatRunRequest
from app.services import chat as chat_service
from app.services import conversation_preparation
from app.services import user as user_service
from app.store.chat_store import ChatStore


def test_prepare_and_build_reuses_visible_history(monkeypatch, tmp_path) -> None:
    store = ChatStore(f"sqlite+aiosqlite:///{tmp_path / 'memory.db'}")
    asyncio.run(store.init_db())
    monkeypatch.setattr(user_service, "_store", store)

    async def scenario():
        await store.ensure_chat_session("s1", "u1", "测试")
        await store.add_chat_message("s1", "user", "原话")
        await store.add_chat_message("s1", "assistant", "之前的回答")
        await store.add_chat_message(
            "s1", "assistant", "", tool_calls=[{"name": "web_search"}]
        )
        await store.add_chat_message("s1", "tool", "工具结果")

        original_list = store.list_chat_messages
        list_calls = []

        async def counted_list(*args, **kwargs):
            list_calls.append((args, kwargs))
            return await original_list(*args, **kwargs)

        monkeypatch.setattr(store, "list_chat_messages", counted_list)

        async def fake_prepare(**kwargs):
            assert [row.content for row in kwargs["history_rows"]] == [
                "原话",
                "之前的回答",
            ]
            return "格式化当前问题"

        monkeypatch.setattr(
            conversation_preparation, "prepare_user_message", fake_prepare
        )
        req = ChatRunRequest(message="原话", session_id="s1", user_id="u1")
        prepared = await chat_service._prepare_run(req, "run1", "s1")
        await store.save_message_normalization(
            prepared.current_message_id, "格式化当前问题"
        )
        messages = await chat_service._initial_messages(
            "s1", prepared, user_id="u1"
        )
        return prepared, messages, list_calls

    try:
        prepared, messages, list_calls = asyncio.run(scenario())
    finally:
        asyncio.run(store.close())

    assert len(list_calls) == 1
    assert prepared.current_message_id not in [row.id for row in prepared.history_rows]
    assert [message.role for message in messages] == ["user", "assistant", "user"]
    assert [message.content for message in messages] == [
        "原话",
        "之前的回答",
        "格式化当前问题",
    ]


def test_cannot_continue_another_users_session(monkeypatch, tmp_path) -> None:
    store = ChatStore(f"sqlite+aiosqlite:///{tmp_path / 'session-owner.db'}")
    asyncio.run(store.init_db())
    monkeypatch.setattr(user_service, "_store", store)

    async def scenario():
        await store.ensure_chat_session("s1", "owner", "owner")
        await store.add_chat_message("s1", "user", "私有历史")
        req = ChatRunRequest(message="继续", session_id="s1", user_id="attacker")
        with pytest.raises(HTTPException) as error:
            await chat_service._prepare_run(req, "run1", "s1")
        rows = await store.list_chat_messages("s1", limit=0)
        return error.value.status_code, rows

    try:
        status_code, rows = asyncio.run(scenario())
    finally:
        asyncio.run(store.close())

    assert status_code == 404
    assert [row.content for row in rows] == ["私有历史"]
