"""增量摘要：只压缩窗口外旧消息，成功后才推进 summary_until。"""

import asyncio
import json

import pytest

from app.services import conversation_preparation as preparation
from app.store.chat_store import ChatStore
from app.store.conversation import ConversationStateConflict


class FakeAnalysisLLM:
    """记录分析请求，可模拟失败；不需要真实模型。"""

    def __init__(self, *, fail: bool = False) -> None:
        self.fail = fail
        self.requests = []

    async def invoke(self, request):
        self.requests.append(request)
        if self.fail:
            raise RuntimeError("analysis failed")
        payload = {
            "normalized_message": "当前问题",
            "summary": "旧对话摘要",
            "tags": [],
            "short_term_memory": "当前待办",
            "long_term_memory": [],
        }
        from app.llm import LLMResponse

        return LLMResponse(text=json.dumps(payload, ensure_ascii=False))


def _rows(store, count: int):
    async def scenario():
        await store.ensure_chat_session("s1", "u1", "测试")
        for index in range(count):
            role = "user" if index % 2 == 0 else "assistant"
            await store.add_chat_message("s1", role, f"消息-{index}")
        return await store.list_chat_messages("s1", limit=0)

    return asyncio.run(scenario())


def test_summary_only_archives_messages_outside_recent_window(
    monkeypatch, tmp_path
) -> None:
    store = ChatStore(f"sqlite+aiosqlite:///{tmp_path / 'summary.db'}")
    asyncio.run(store.init_db())
    llm = FakeAnalysisLLM()
    rows = _rows(store, 43)  # 43 条历史 + 本轮后，近期窗口保留 40 条

    async def scenario():
        current = await store.add_chat_message("s1", "user", "本轮问题")
        kwargs = {
            "store": store,
            "session_id": "s1",
            "message_id": current.id,
            "original_message": "本轮问题",
            "history_rows": rows,
            "is_first_message": False,
            "llm": llm,
        }
        normalized = await preparation.prepare_user_message(**kwargs)
        state_after_first = await store.get_conversation_state("s1")
        await preparation.prepare_user_message(**kwargs)
        state_after_second = await store.get_conversation_state("s1")
        return normalized, state_after_first, state_after_second

    try:
        normalized, state, second_state = asyncio.run(scenario())
    finally:
        asyncio.run(store.close())

    assert normalized == "当前问题"
    prompt = llm.requests[0].messages[1].content
    recent = prompt.split("<previous_conversation>", 1)[1].split(
        "</previous_conversation>", 1
    )[0]
    archived = prompt.split("<archived_conversation>", 1)[1].split(
        "</archived_conversation>", 1
    )[0]
    recent_lines = {line.strip() for line in recent.splitlines()}
    archived_lines = {line.strip() for line in archived.splitlines()}
    assert "用户：消息-0" in archived_lines
    assert "用户：消息-2" in archived_lines
    assert "用户：消息-2" not in recent_lines  # 最近 40 条从下标 3 开始
    assert "助手：消息-3" in recent_lines
    assert state.summary == "旧对话摘要"
    assert state.summary_until == rows[2].id
    assert second_state.summary_until == state.summary_until
    assert len(llm.requests) == 2
    assert "summary：" not in llm.requests[1].messages[0].content


def test_summary_not_requested_without_archived_messages(tmp_path) -> None:
    store = ChatStore(f"sqlite+aiosqlite:///{tmp_path / 'no-archive.db'}")
    asyncio.run(store.init_db())
    llm = FakeAnalysisLLM()
    rows = _rows(store, 3)

    async def scenario():
        current = await store.add_chat_message("s1", "user", "本轮问题")
        await preparation.prepare_user_message(
            store=store,
            session_id="s1",
            message_id=current.id,
            original_message="本轮问题",
            history_rows=rows,
            is_first_message=False,
            llm=llm,
        )
        return await store.get_conversation_state("s1")

    try:
        state = asyncio.run(scenario())
    finally:
        asyncio.run(store.close())

    system = llm.requests[0].messages[0].content
    assert "summary：" not in system
    assert state.summary == ""
    assert state.summary_until == 0


def test_summary_failure_does_not_advance_boundary(monkeypatch, tmp_path) -> None:
    store = ChatStore(f"sqlite+aiosqlite:///{tmp_path / 'summary-fail.db'}")
    asyncio.run(store.init_db())
    rows = _rows(store, 43)

    async def fail_analysis(*args, **kwargs):
        raise RuntimeError("boom")

    monkeypatch.setattr(preparation, "analyze_conversation", fail_analysis)

    async def scenario():
        current = await store.add_chat_message("s1", "user", "本轮问题")
        result = await preparation.prepare_user_message(
            store=store,
            session_id="s1",
            message_id=current.id,
            original_message="本轮问题",
            history_rows=rows,
            is_first_message=False,
            llm=FakeAnalysisLLM(),
        )
        return result, await store.get_conversation_state("s1")

    try:
        normalized, state = asyncio.run(scenario())
    finally:
        asyncio.run(store.close())

    assert normalized == "本轮问题"
    assert state.summary == ""
    assert state.summary_until == 0


def test_stale_summary_boundary_cannot_overwrite_newer_state(tmp_path) -> None:
    store = ChatStore(f"sqlite+aiosqlite:///{tmp_path / 'summary-conflict.db'}")
    asyncio.run(store.init_db())

    async def scenario():
        await store.ensure_chat_session("s1", "u1", "测试")
        await store.save_conversation_state(
            "s1", summary="新摘要", summary_until=42
        )
        with pytest.raises(ConversationStateConflict):
            await store.save_conversation_state(
                "s1",
                summary="过期摘要",
                summary_until=10,
                expected_summary_until=1,
            )
        return await store.get_conversation_state("s1")

    try:
        state = asyncio.run(scenario())
    finally:
        asyncio.run(store.close())

    assert state.summary == "新摘要"
    assert state.summary_until == 42
