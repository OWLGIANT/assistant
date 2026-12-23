"""用户级记忆存储：归属、状态过滤、向量排序和跨用户隔离。"""

import asyncio

from sqlalchemy import select

from app.store.chat_store import ChatStore
from app.store.user_memory import (
    MemorySourceKind,
    MemoryStatus,
    MemoryType,
    UserMemory,
)


def test_search_filters_user_and_status_and_ranks_vectors(tmp_path) -> None:
    store = ChatStore(f"sqlite+aiosqlite:///{tmp_path / 'user-memory.db'}")
    asyncio.run(store.init_db())

    async def scenario():
        common = {
            "memory_type": MemoryType.PREFERENCE,
            "source_kind": MemorySourceKind.USER_ASSERTED,
            "source_session_id": "s1",
            "source_message_id": None,
        }
        near = await store.add_user_memory(
            user_id="u1", content="最近记忆", embedding=[1.0, 0.0], **common
        )
        await store.add_user_memory(
            user_id="u1", content="较远记忆", embedding=[0.0, 1.0], **common
        )
        await store.add_user_memory(
            user_id="u2", content="其他用户", embedding=[1.0, 0.0], **common
        )
        tentative = await store.add_user_memory(
            user_id="u1",
            content="助手猜测",
            memory_type=MemoryType.FACT,
            source_kind=MemorySourceKind.ASSISTANT_DERIVED,
            source_session_id="s1",
            source_message_id=None,
            embedding=[1.0, 0.0],
        )
        await store.forget_user_memory(tentative.id, user_id="u1")
        superseded = await store.add_user_memory(
            user_id="u1", content="已取代记忆", embedding=[1.0, 0.0], **common
        )
        async with store._session() as session:
            from sqlalchemy import update

            from app.store.user_memory import UserMemory

            await session.execute(
                update(UserMemory)
                .where(UserMemory.id == superseded.id)
                .values(status=MemoryStatus.SUPERSEDED.value)
            )
            await session.commit()
        await store.update_user_memory(
            near.id, user_id="u1", content="修正后的最近记忆",
            memory_type=MemoryType.RULE, embedding=[1.0, 0.0],
        )
        return await store.search_user_memories(
            "u1", [1.0, 0.0], top_k=1
        ), tentative

    try:
        rows, tentative = asyncio.run(scenario())
    finally:
        asyncio.run(store.close())

    assert [row.content for row in rows] == ["修正后的最近记忆"]
    assert rows[0].memory_type == MemoryType.RULE.value
    assert tentative.status == MemoryStatus.TENTATIVE.value


def test_cross_user_update_and_forget_have_no_effect(tmp_path) -> None:
    store = ChatStore(f"sqlite+aiosqlite:///{tmp_path / 'ownership.db'}")
    asyncio.run(store.init_db())

    async def scenario():
        row = await store.add_user_memory(
            user_id="u1",
            content="u1 的规则",
            memory_type=MemoryType.RULE,
            source_kind=MemorySourceKind.USER_ASSERTED,
            source_session_id="s1",
            source_message_id=None,
        )
        updated = await store.update_user_memory(
            row.id,
            user_id="u2",
            content="越权修改",
            memory_type=MemoryType.FACT,
        )
        forgotten = await store.forget_user_memory(row.id, user_id="u2")
        visible = await store.list_user_memories_for_analysis("u1")
        return updated, forgotten, visible

    try:
        updated, forgotten, visible = asyncio.run(scenario())
    finally:
        asyncio.run(store.close())

    assert updated is False
    assert forgotten is False
    assert len(visible) == 1
    assert visible[0].content == "u1 的规则"
    assert visible[0].status == MemoryStatus.ACTIVE.value


def test_tentative_memory_is_not_recalled(tmp_path) -> None:
    store = ChatStore(f"sqlite+aiosqlite:///{tmp_path / 'tentative.db'}")
    asyncio.run(store.init_db())

    async def scenario():
        await store.add_user_memory(
            user_id="u1",
            content="助手推导",
            memory_type=MemoryType.FACT,
            source_kind=MemorySourceKind.ASSISTANT_DERIVED,
            source_session_id="s1",
            source_message_id=None,
            embedding=[1.0],
        )
        return await store.search_user_memories("u1", [1.0])

    try:
        rows = asyncio.run(scenario())
    finally:
        asyncio.run(store.close())

    assert rows == []


def test_similarity_threshold_filters_weak_matches(tmp_path) -> None:
    store = ChatStore(f"sqlite+aiosqlite:///{tmp_path / 'threshold.db'}")
    asyncio.run(store.init_db())

    async def scenario():
        await store.add_user_memory(
            user_id="u1",
            content="相关记忆",
            memory_type=MemoryType.FACT,
            source_kind=MemorySourceKind.USER_ASSERTED,
            source_session_id="s1",
            source_message_id=None,
            embedding=[1.0, 0.0],
        )
        return await store.search_user_memories(
            "u1", [1.0, 0.0], min_similarity=0.58
        ), await store.search_user_memories(
            "u1", [0.0, 1.0], min_similarity=0.58
        )

    try:
        strong, weak = asyncio.run(scenario())
    finally:
        asyncio.run(store.close())

    assert len(strong) == 1
    assert strong[0].similarity == 1.0
    assert weak == []


def test_replace_supersedes_old_and_blocks_cross_user(tmp_path) -> None:
    store = ChatStore(f"sqlite+aiosqlite:///{tmp_path / 'replace.db'}")
    asyncio.run(store.init_db())

    async def scenario():
        old = await store.add_user_memory(
            user_id="u1",
            content="旧规则",
            memory_type=MemoryType.RULE,
            source_kind=MemorySourceKind.USER_ASSERTED,
            source_session_id="s1",
            source_message_id=None,
            embedding=[1.0, 0.0],
        )
        blocked = await store.replace_user_memory(
            old.id,
            user_id="u2",
            content="越权取代",
            memory_type=MemoryType.RULE,
            embedding=[1.0, 0.0],
            source_session_id="s2",
            source_message_id=2,
        )
        replaced = await store.replace_user_memory(
            old.id,
            user_id="u1",
            content="新规则",
            memory_type=MemoryType.RULE,
            embedding=[1.0, 0.0],
            source_session_id="s1",
            source_message_id=1,
        )
        visible = await store.list_user_memories_for_analysis("u1")
        recalled = await store.search_user_memories("u1", [1.0, 0.0])
        async with store._session() as session:
            old_status = await session.scalar(
                select(UserMemory.status).where(UserMemory.id == old.id)
            )
        return blocked, replaced, visible, recalled, old_status

    try:
        blocked, replaced, visible, recalled, old_status = asyncio.run(scenario())
    finally:
        asyncio.run(store.close())

    assert blocked is None
    assert replaced is not None
    assert [(row.content, row.status) for row in visible] == [
        ("新规则", MemoryStatus.ACTIVE.value),
    ]
    assert old_status == MemoryStatus.SUPERSEDED.value
    assert [row.content for row in recalled] == ["新规则"]
