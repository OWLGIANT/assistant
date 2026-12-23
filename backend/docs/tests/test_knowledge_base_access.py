"""知识库所有权、公开只读、启停、多库绑定和检索隔离回归测试。"""

import asyncio

import pytest
from fastapi.testclient import TestClient

from app.main import app
from app.rag import RetrievalStatus, retrieve_knowledge
from app.services import user as user_service
from app.store.chat_store import ChatStore
from app.store.knowledge import NewKnowledgeChunk
from app.store.knowledge_base import KnowledgeBaseVisibility


class ScopeEmbedding:
    """所有资料使用同一向量，确保测试只验证权限和范围过滤。"""

    model = "scope-test-embedding"
    is_configured = True

    async def embed(self, text: str) -> list[float]:
        return [1.0, 0.0]


@pytest.fixture
def scope_store(tmp_path, monkeypatch):
    store = ChatStore(f"sqlite+aiosqlite:///{tmp_path / 'scope.db'}")
    asyncio.run(store.init_db())
    monkeypatch.setattr(user_service, "_store", store)
    yield store
    asyncio.run(store.close())


async def _add_document(store, kb_id: int, path: str, content: str) -> int:
    document_id, _ = await store.replace_knowledge_document(
        knowledge_base_id=kb_id,
        path=path,
        title=path,
        content_hash=path,
        embedding_model=ScopeEmbedding.model,
        chunks=[
            NewKnowledgeChunk(
                chunk_index=0,
                content=content,
                section="规则",
                embedding=[1.0, 0.0],
            )
        ],
    )
    return document_id


def test_visibility_owner_and_public_management(scope_store) -> None:
    store = scope_store

    async def scenario():
        alice = await store.create_knowledge_base(
            owner_id="alice", name="泡泡茶", visibility=KnowledgeBaseVisibility.PRIVATE
        )
        bob = await store.create_knowledge_base(owner_id="bob", name="其他游戏")
        assert alice.is_owner is True
        assert bob.is_owner is True
        alice_doc, _ = await store.replace_knowledge_document(
            knowledge_base_id=alice.id,
            path="faq.md",
            title="泡泡茶 FAQ",
            content_hash="1",
            embedding_model=ScopeEmbedding.model,
            chunks=[],
        )
        visible_to_bob = await store.list_visible_knowledge_bases("bob")
        assert [item.id for item in visible_to_bob] == [bob.id]

        # 模拟服务层：非所有者不能按 owned_only 读取或修改文档。
        assert await store.get_knowledge_document_summary(
            alice_doc, user_id="bob", owned_only=True
        ) is None
        assert await store.get_knowledge_document_summary(
            alice_doc, user_id="bob"
        ) is None

        await store.update_knowledge_base(
            alice.id, visibility=KnowledgeBaseVisibility.PUBLIC
        )
        public_to_bob = await store.get_knowledge_document_summary(
            alice_doc, user_id="bob"
        )
        assert public_to_bob is not None
        assert await store.get_knowledge_document_summary(
            alice_doc, user_id="bob", owned_only=True
        ) is None
        return alice, bob

    alice, bob = asyncio.run(scenario())
    assert alice.name == "泡泡茶"
    assert bob.name == "其他游戏"


def test_retrieval_requires_enabled_bound_visible_kb(scope_store) -> None:
    store = scope_store
    embedding = ScopeEmbedding()

    async def scenario():
        alice = await store.create_knowledge_base(owner_id="alice", name="泡泡茶")
        bob = await store.create_knowledge_base(owner_id="bob", name="Bob 私有")
        await _add_document(store, alice.id, "faq.md", "泡泡茶充值规则")
        await _add_document(store, bob.id, "secret.md", "Bob 的私有规则")

        denied = await retrieve_knowledge(
            "充值", user_id="bob", knowledge_base_ids=[alice.id, bob.id],
            store=store, embedding_client=embedding, min_similarity=0.0,
        )
        assert denied.status == RetrievalStatus.HITS
        assert {chunk.knowledge_base_id for chunk in denied.chunks} == {bob.id}

        empty_binding = await retrieve_knowledge(
            "充值", user_id="alice", knowledge_base_ids=[],
            store=store, embedding_client=embedding,
        )
        assert empty_binding.status == RetrievalStatus.DISABLED

        await store.update_knowledge_base(alice.id, enabled=False)
        disabled = await retrieve_knowledge(
            "充值", user_id="alice", knowledge_base_ids=[alice.id],
            store=store, embedding_client=embedding, min_similarity=0.0,
        )
        assert disabled.status == RetrievalStatus.EMPTY

        await store.update_knowledge_base(alice.id, enabled=True)
        await store.update_knowledge_base(
            alice.id, visibility=KnowledgeBaseVisibility.PUBLIC
        )
        public_hit = await retrieve_knowledge(
            "充值", user_id="bob", knowledge_base_ids=[alice.id],
            store=store, embedding_client=embedding, min_similarity=0.0,
        )
        assert public_hit.status == RetrievalStatus.HITS
        assert public_hit.chunks[0].knowledge_base_name == "泡泡茶"

    asyncio.run(scenario())


def test_http_management_rejects_non_owner_and_binding_isolation(scope_store) -> None:
    store = scope_store
    with TestClient(app) as client:
        created = client.post(
            "/api/v1/knowledge/bases?user_id=alice",
            json={"name": "泡泡茶", "visibility": "private"},
        )
        assert created.status_code == 201, created.text
        kb_id = created.json()["id"]
        owner_update = client.patch(
            f"/api/v1/knowledge/bases/{kb_id}?user_id=alice",
            json={"visibility": "public"},
        )
        assert owner_update.status_code == 200, owner_update.text
        assert owner_update.json()["is_owner"] is True

        denied_update = client.patch(
            f"/api/v1/knowledge/bases/{kb_id}?user_id=bob",
            json={"enabled": False},
        )
        assert denied_update.status_code == 404

        denied_upload = client.post(
            "/api/v1/knowledge/documents/upload?user_id=bob",
            data={"knowledge_base_id": kb_id},
            files=[("files", ("faq.md", "私有规则".encode(), "text/markdown"))],
        )
        assert denied_upload.status_code == 404

        assert client.get(
            f"/api/v1/knowledge/documents?user_id=bob&knowledge_base_id={kb_id}"
        ).status_code == 200

        private_created = client.post(
            "/api/v1/knowledge/bases?user_id=alice",
            json={"name": "私有库", "visibility": "private"},
        ).json()
        assert client.get(
            f"/api/v1/knowledge/documents?user_id=bob"
            f"&knowledge_base_id={private_created['id']}"
        ).status_code == 404

        session_id = "http-session"
        asyncio.run(store.ensure_chat_session(session_id, "alice", "测试"))
        denied_binding = client.put(
            f"/api/v1/knowledge/sessions/{session_id}/knowledge-bases?user_id=bob",
            json={"knowledge_base_ids": [kb_id]},
        )
        assert denied_binding.status_code == 404
        allowed_binding = client.put(
            f"/api/v1/knowledge/sessions/{session_id}/knowledge-bases?user_id=alice",
            json={"knowledge_base_ids": [kb_id]},
        )
        assert allowed_binding.status_code == 200, allowed_binding.text
        assert allowed_binding.json()["knowledge_base_ids"] == [kb_id]


def test_domain_type_create_update_validation_and_owner_permission(
    scope_store,
) -> None:
    with TestClient(app) as client:
        created = client.post(
            "/api/v1/knowledge/bases?user_id=alice",
            json={"name": "感冒资料", "domain_type": "medical_health"},
        )
        assert created.status_code == 201, created.text
        body = created.json()
        assert body["domain_type"] == "medical_health"
        kb_id = body["id"]

        updated = client.patch(
            f"/api/v1/knowledge/bases/{kb_id}?user_id=alice",
            json={"domain_type": "game_guide"},
        )
        assert updated.status_code == 200
        assert updated.json()["domain_type"] == "game_guide"

        denied = client.patch(
            f"/api/v1/knowledge/bases/{kb_id}?user_id=bob",
            json={"domain_type": "general"},
        )
        assert denied.status_code == 404

        invalid = client.post(
            "/api/v1/knowledge/bases?user_id=alice",
            json={"name": "非法领域", "domain_type": "unknown"},
        )
        assert invalid.status_code == 422

        default = client.post(
            "/api/v1/knowledge/bases?user_id=alice", json={"name": "旧资料"}
        )
        assert default.json()["domain_type"] == "general"


def test_legacy_named_path_unique_index_allows_same_filename_across_kbs(
    tmp_path,
) -> None:
    from sqlalchemy import text

    from app.store.knowledge import NewKnowledgeChunk

    store = ChatStore(f"sqlite+aiosqlite:///{tmp_path / 'legacy-index.db'}")

    async def scenario():
        await store.init_db()
        async with store._engine.begin() as conn:
            await conn.execute(
                text("DROP INDEX IF EXISTS ix_knowledge_documents_path")
            )
            await conn.execute(
                text(
                    "CREATE UNIQUE INDEX ix_knowledge_documents_path "
                    "ON knowledge_documents (path)"
                )
            )
            await conn.run_sync(store._migrate_document_path_unique)
        first = await store.create_knowledge_base(owner_id="alice", name="A")
        second = await store.create_knowledge_base(owner_id="alice", name="B")
        for kb in (first, second):
            await store.replace_knowledge_document(
                knowledge_base_id=kb.id,
                path="same.md",
                title="同名资料",
                content_hash=kb.name,
                embedding_model="test-model",
                chunks=[
                    NewKnowledgeChunk(
                        chunk_index=0,
                        content=f"{kb.name} 的内容",
                        section="规则",
                        embedding=[1.0, 0.0],
                    )
                ],
            )
        rows = await store.list_knowledge_documents()
        return rows

    try:
        rows = asyncio.run(scenario())
    finally:
        asyncio.run(store.close())
    assert len(rows) == 2
    assert {row.knowledge_base_id for row in rows} == {1, 2}


def test_delete_knowledge_base_cleans_documents_chunks_and_bindings(
    scope_store,
) -> None:
    store = scope_store
    with TestClient(app) as client:
        first = client.post(
            "/api/v1/knowledge/bases?user_id=alice", json={"name": "待删除"}
        ).json()
        second = client.post(
            "/api/v1/knowledge/bases?user_id=alice", json={"name": "保留"}
        ).json()

        async def prepare():
            await _add_document(store, first["id"], "faq.md", "待删除资料")
            await _add_document(store, second["id"], "faq.md", "保留资料")
            await store.ensure_chat_session("delete-session", "alice", "测试")
            await store.set_session_knowledge_bases(
                "delete-session", [first["id"], second["id"]]
            )
            await store.set_agent_knowledge_bases(
                "alice", "llm", [first["id"], second["id"]]
            )

        asyncio.run(prepare())

        denied = client.delete(
            f"/api/v1/knowledge/bases/{first['id']}?user_id=bob"
        )
        assert denied.status_code == 404

        deleted = client.delete(
            f"/api/v1/knowledge/bases/{first['id']}?user_id=alice"
        )
        assert deleted.status_code == 200, deleted.text

        async def verify():
            assert await store.get_knowledge_base(first["id"]) is None
            assert await store.get_knowledge_base(second["id"]) is not None
            documents = await store.list_knowledge_documents(
                knowledge_base_id=first["id"]
            )
            assert documents == []
            remaining = await store.list_knowledge_documents(
                knowledge_base_id=second["id"]
            )
            assert len(remaining) == 1
            assert await store.list_session_knowledge_base_ids(
                "delete-session"
            ) == [second["id"]]
            assert await store.list_agent_knowledge_base_ids(
                "alice", "llm"
            ) == [second["id"]]

        asyncio.run(verify())


def test_multiple_kbs_and_same_filename_are_independent(scope_store) -> None:
    store = scope_store
    embedding = ScopeEmbedding()

    async def scenario():
        first = await store.create_knowledge_base(owner_id="alice", name="游戏 A")
        second = await store.create_knowledge_base(owner_id="alice", name="游戏 B")
        await _add_document(store, first.id, "faq.md", "游戏 A 的退款规则")
        await _add_document(store, second.id, "faq.md", "游戏 B 的退款规则")

        both = await retrieve_knowledge(
            "退款", user_id="alice", knowledge_base_ids=[first.id, second.id],
            store=store, embedding_client=embedding, min_similarity=0.0,
        )
        only_first = await retrieve_knowledge(
            "退款", user_id="alice", knowledge_base_ids=[first.id],
            store=store, embedding_client=embedding, min_similarity=0.0,
        )
        return both, only_first

    both, only_first = asyncio.run(scenario())
    assert len(both.chunks) == 2
    assert len({chunk.knowledge_base_id for chunk in both.chunks}) == 2
    assert len(only_first.chunks) == 1
    assert only_first.chunks[0].knowledge_base_name == "游戏 A"


def test_session_binding_is_multiple_and_explicit_empty(scope_store) -> None:
    store = scope_store

    async def scenario():
        first = await store.create_knowledge_base(owner_id="alice", name="A")
        second = await store.create_knowledge_base(owner_id="alice", name="B")
        await store.ensure_chat_session("s1", "alice", "测试")
        await store.set_session_knowledge_bases("s1", [first.id, second.id])
        session = await store.get_chat_session("s1", user_id="alice")
        assert session is not None and session.knowledge_bases_configured is True
        assert await store.list_session_knowledge_base_ids("s1") == [
            first.id, second.id
        ]
        await store.set_session_knowledge_bases("s1", [])
        assert await store.list_session_knowledge_base_ids("s1") == []

        await store.set_agent_knowledge_bases("alice", "llm", [second.id])
        assert await store.list_agent_knowledge_base_ids("alice", "llm") == [second.id]

    asyncio.run(scenario())
