"""用户级记忆服务：结构化操作、跨用户防护和主模型相关性注入。"""

import asyncio

from app.memory import build_context
from app.schemas.conversation import (
    LongTermMemoryOperation,
    MemoryAction,
    MemoryType,
)
from app.services import conversation_preparation as preparation
from app.store.chat_store import ChatStore
from app.store.user_memory import MemorySourceKind
from app.store.user_memory import MemoryType as StoreMemoryType


class FakeEmbedding:
    """固定二维向量，避免真实 Embedding 请求。"""

    is_configured = True

    async def embed(self, text: str) -> list[float]:
        return [1.0, 0.0]


def test_apply_add_update_forget_and_cross_user_guard(tmp_path) -> None:
    store = ChatStore(f"sqlite+aiosqlite:///{tmp_path / 'operations.db'}")
    asyncio.run(store.init_db())

    async def scenario():
        await store.ensure_chat_session("s1", "u1", "u1")
        await store.ensure_chat_session("s2", "u2", "u2")
        user_message = await store.add_chat_message("s1", "user", "回答尽量简洁")
        other_message = await store.add_chat_message("s2", "user", "别人的规则")
        own = await store.add_user_memory(
            user_id="u1",
            content="旧规则",
            memory_type=StoreMemoryType.RULE,
            source_kind=MemorySourceKind.USER_ASSERTED,
            source_session_id="s1",
            source_message_id=user_message.id,
            embedding=[1.0, 0.0],
        )
        other = await store.add_user_memory(
            user_id="u2",
            content="别人的规则",
            memory_type=StoreMemoryType.RULE,
            source_kind=MemorySourceKind.USER_ASSERTED,
            source_session_id="s2",
            source_message_id=other_message.id,
            embedding=[1.0, 0.0],
        )
        operations = [
            LongTermMemoryOperation(
                action=MemoryAction.ADD,
                content="无证据记忆",
                memory_type=MemoryType.PREFERENCE,
            ),
            LongTermMemoryOperation(
                action=MemoryAction.ADD,
                content="伪造证据记忆",
                memory_type=MemoryType.PREFERENCE,
                source_text="用户从未说过",
            ),
            LongTermMemoryOperation(
                action=MemoryAction.ADD,
                content="偏好所有回答用表格",
                memory_type=MemoryType.PREFERENCE,
                source_text="今天天气不错",
            ),
            LongTermMemoryOperation(
                action=MemoryAction.ADD,
                content="回答尽量简洁",
                memory_type=MemoryType.PREFERENCE,
                source_text="回答尽量简洁",
            ),
            LongTermMemoryOperation(
                action=MemoryAction.UPDATE,
                memory_id=other.id,
                content="越权修改",
                memory_type=MemoryType.RULE,
                source_text="修改规则",
            ),
            LongTermMemoryOperation(
                action=MemoryAction.FORGET,
                memory_id=other.id,
                source_text="删除规则",
            ),
            LongTermMemoryOperation(
                action=MemoryAction.UPDATE,
                memory_id=own.id,
                content="修改规则",
                memory_type=MemoryType.RULE,
                source_text="修改规则",
            ),
        ]
        await preparation._apply_memory_operations(
            operations=operations,
            store=store,
            user_id="u1",
            session_id="s1",
            message_id=user_message.id,
            embedding_client=FakeEmbedding(),
            user_messages={
                "回答尽量简洁": user_message.id,
                "修改规则": 101,
                "删除规则": 102,
                "今天天气不错": 103,
            },
        )
        mine = await store.list_user_memories_for_analysis("u1")
        theirs = await store.list_user_memories_for_analysis("u2")
        return mine, theirs, user_message.id

    try:
        mine, theirs, user_message_id = asyncio.run(scenario())
    finally:
        asyncio.run(store.close())

    # 初始已有“旧规则”与假向量相同，因此“回答尽量简洁”被近似去重跳过；
    # 这里只验证合法 UPDATE 和跨用户防护，新增来源由独立去重测试覆盖。
    assert {row.content for row in mine} == {"修改规则"}
    assert all(row.source_session_id == "s1" for row in mine)
    assert [row.content for row in theirs] == ["别人的规则"]
    assert theirs[0].status == "active"


def test_build_context_injects_only_relevant_current_user_memories(
    monkeypatch, tmp_path
) -> None:
    store = ChatStore(f"sqlite+aiosqlite:///{tmp_path / 'recall.db'}")
    asyncio.run(store.init_db())

    async def scenario():
        common = {
            "memory_type": StoreMemoryType.PREFERENCE,
            "source_kind": MemorySourceKind.USER_ASSERTED,
            "source_session_id": "s1",
            "source_message_id": None,
        }
        await store.add_user_memory(
            user_id="u1", content="当前用户相关偏好",
            embedding=[1.0, 0.0], **common,
        )
        await store.add_user_memory(
            user_id="u1", content="当前用户不相关偏好",
            embedding=[0.0, 1.0], **common,
        )
        await store.add_user_memory(
            user_id="u2", content="其他用户记忆",
            embedding=[1.0, 0.0], **common,
        )
        return await build_context(
            "s1",
            "当前问题",
            user_id="u1",
            current_message_id=999,
            history_rows=[],
            store=store,
        )

    monkeypatch.setattr(
        "app.memory.get_embedding_client", lambda: FakeEmbedding()
    )
    monkeypatch.setattr("app.memory.get_settings", lambda: type(
        "Settings", (), {"memory_top_k": 1, "memory_recall_min_similarity": 0.58}
    )())
    try:
        context = asyncio.run(scenario())
    finally:
        asyncio.run(store.close())

    assert context.system_prompt is not None
    assert "当前用户相关偏好" in context.system_prompt
    assert "当前用户不相关偏好" not in context.system_prompt
    assert "其他用户记忆" not in context.system_prompt


def test_empty_user_skips_memory_recall(monkeypatch, tmp_path) -> None:
    store = ChatStore(f"sqlite+aiosqlite:///{tmp_path / 'anonymous.db'}")
    asyncio.run(store.init_db())

    def fail_embedding():
        raise AssertionError("空 user_id 不应构造 Embedding 客户端")

    monkeypatch.setattr("app.memory.get_embedding_client", fail_embedding)
    try:
        context = asyncio.run(
            build_context(
                "s1",
                "问题",
                user_id="",
                current_message_id=1,
                history_rows=[],
                store=store,
            )
        )
    finally:
        asyncio.run(store.close())

    assert context.system_prompt is None


def test_duplicate_add_is_skipped(tmp_path, monkeypatch) -> None:
    store = ChatStore(f"sqlite+aiosqlite:///{tmp_path / 'dedupe.db'}")
    asyncio.run(store.init_db())

    async def scenario():
        await store.ensure_chat_session("s1", "u1", "测试")
        message = await store.add_chat_message("s1", "user", "回答尽量简洁")
        common = {
            "store": store,
            "user_id": "u1",
            "session_id": "s1",
            "message_id": message.id,
            "embedding_client": FakeEmbedding(),
            "user_messages": {"回答尽量简洁": message.id},
        }
        operation = LongTermMemoryOperation(
            action=MemoryAction.ADD,
            content="回答尽量简洁",
            memory_type=MemoryType.PREFERENCE,
            source_text="回答尽量简洁",
        )
        await preparation._apply_memory_operations(operations=[operation], **common)
        await preparation._apply_memory_operations(operations=[operation], **common)
        return await store.list_user_memories_for_analysis("u1")

    try:
        rows = asyncio.run(scenario())
    finally:
        asyncio.run(store.close())

    assert len(rows) == 1


def test_source_fragment_maps_to_unique_message() -> None:
    messages = {"记住，我希望以后所有回答都尽量简洁直接。": 42}
    source_id = preparation._resolve_source_message_id(
        "以后所有回答都尽量简洁直接", messages
    )
    assert source_id == 42
    assert preparation._resolve_source_message_id("简洁", messages) is None
    assert preparation._resolve_source_message_id("从未说过的话", messages) is None


def test_user_message_index_deduplicates_overlapping_rows() -> None:
    from types import SimpleNamespace

    rows = [
        SimpleNamespace(id=1, role="user", content="记住这句话"),
        SimpleNamespace(id=1, role="user", content="记住这句话"),
        SimpleNamespace(id=2, role="assistant", content="回答"),
    ]
    index = preparation._user_message_index(
        rows, current_message_id=3, original_message="本轮问题"
    )
    assert index == {"记住这句话": 1, "本轮问题": 3}


def test_state_read_failures_fall_back_to_raw_history(monkeypatch, tmp_path) -> None:
    store = ChatStore(f"sqlite+aiosqlite:///{tmp_path / 'read-fallback.db'}")
    asyncio.run(store.init_db())

    async def scenario():
        await store.ensure_chat_session("s1", "u1", "测试")
        message = await store.add_chat_message("s1", "user", "历史原话")
        rows = await store.list_chat_messages("s1")

        async def fail_normalizations(session_id):
            raise RuntimeError("normalization read failed")

        async def fail_state(session_id):
            raise RuntimeError("state read failed")

        monkeypatch.setattr(store, "get_message_normalizations", fail_normalizations)
        monkeypatch.setattr(store, "get_conversation_state", fail_state)
        monkeypatch.setattr(
            "app.memory.get_embedding_client",
            lambda: type("NoEmbedding", (), {"is_configured": False})(),
        )
        context = await build_context(
            "s1",
            "当前问题",
            user_id="u1",
            current_message_id=999,
            history_rows=rows,
            store=store,
        )
        return message, context

    try:
        message, context = asyncio.run(scenario())
    finally:
        asyncio.run(store.close())

    assert len(context.history) == 1
    assert context.history[0].content == "历史原话"
    assert context.system_prompt is None
