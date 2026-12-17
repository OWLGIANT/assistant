"""知识库管理 API 全链路：上传、后台索引、校对、检索、删除和格式清洗。"""

import asyncio

import pytest
from fastapi.testclient import TestClient

from app.main import app
from app.rag import indexing as rag_indexing
from app.services import knowledge as knowledge_service
from app.services import user as user_service
from app.store.chat_store import ChatStore


class AdminFakeEmbedding:
    """按业务关键词生成二维向量，避免真实 Embedding 请求。"""

    model = "admin-fake-embedding"
    is_configured = True

    async def embed(self, text: str) -> list[float]:
        if "退货" in text or "售后" in text:
            return [1.0, 0.0]
        return [0.0, 1.0]

    async def embed_batch(self, texts: list[str]) -> list[list[float]]:
        return [await self.embed(text) for text in texts]


@pytest.fixture
def admin_client(monkeypatch, tmp_path):
    """隔离数据库与 Embedding；TestClient 会同步执行后台索引。"""
    store = ChatStore(f"sqlite+aiosqlite:///{tmp_path / 'admin.db'}")
    asyncio.run(store.init_db())
    monkeypatch.setattr(user_service, "_store", store)
    embedding = AdminFakeEmbedding()
    monkeypatch.setattr(
        knowledge_service, "get_embedding_client", lambda: embedding
    )
    monkeypatch.setattr(
        rag_indexing, "get_embedding_client", lambda: embedding
    )
    from app.rag import retrieve_knowledge

    original_retrieve = retrieve_knowledge

    async def fake_retrieve(query, **kwargs):
        kwargs["embedding_client"] = embedding
        return await original_retrieve(query, **kwargs)

    monkeypatch.setattr(knowledge_service, "retrieve_knowledge", fake_retrieve)
    with TestClient(app) as client:
        yield client, store
    asyncio.run(store.close())


def test_upload_index_edit_retrieve_and_delete(admin_client) -> None:
    client, _ = admin_client
    content = "# 售后政策\n\n## 退货规则\n\n签收后七天内可以申请无理由退货。"

    response = client.post(
        "/api/v1/knowledge/documents/upload",
        files=[("files", ("policy.md", content.encode(), "text/markdown"))],
    )
    assert response.status_code == 202, response.text
    uploaded = response.json()
    assert uploaded["accepted"] == 1
    document = uploaded["items"][0]
    document_id = document["id"]

    detail = client.get(f"/api/v1/knowledge/documents/{document_id}")
    assert detail.status_code == 200
    detail_data = detail.json()
    assert detail_data["status"] == "ready"
    assert detail_data["chunk_count"] == 1
    assert detail_data["raw_text"] == content
    assert detail_data["chunks"][0]["section"] == "售后政策 > 退货规则"

    search = client.post(
        "/api/v1/knowledge/retrieve-test",
        json={"query": "怎么申请退货", "top_k": 5, "min_similarity": 0.6},
    )
    assert search.status_code == 200, search.text
    result = search.json()
    assert result["status"] == "hits"
    assert result["chunks"][0]["score"] == pytest.approx(1.0)
    assert "七天内" in result["chunks"][0]["content"]
    assert result["chunks"][0]["document_id"] == document_id
    assert result["chunks"][0]["match_type"] in {
        "vector", "keyword", "hybrid", "graph"
    }
    assert "pipeline" in result
    assert {
        "vector_candidates",
        "keyword_candidates",
        "graph_candidates",
        "fused_candidates",
        "rerank_applied",
    } <= set(result["pipeline"])

    updated = client.put(
        f"/api/v1/knowledge/documents/{document_id}",
        json={
            "title": "售后政策（已校对）",
            "cleaned_text": "# 运费规则\n\n退货运费由责任方承担。",
        },
    )
    assert updated.status_code == 200, updated.text
    updated_detail = client.get(f"/api/v1/knowledge/documents/{document_id}").json()
    assert updated_detail["status"] == "ready"
    assert updated_detail["revision"] == 2

    old_search = client.post(
        "/api/v1/knowledge/retrieve-test",
        json={"query": "退货规则", "top_k": 5, "min_similarity": 0.6},
    )
    assert old_search.json()["chunks"][0]["content"] == "退货运费由责任方承担。"
    assert old_search.json()["chunks"][0]["section"] == "运费规则"

    audit = client.get("/api/v1/knowledge/audit-logs").json()["items"]
    assert {item["action"] for item in audit} >= {"upload", "update"}

    deleted = client.delete(f"/api/v1/knowledge/documents/{document_id}")
    assert deleted.status_code == 200
    audit_after_delete = client.get("/api/v1/knowledge/audit-logs").json()["items"]
    assert audit_after_delete[0]["action"] == "delete"
    assert client.get(f"/api/v1/knowledge/documents/{document_id}").status_code == 404
    empty = client.post(
        "/api/v1/knowledge/retrieve-test",
        json={"query": "退货", "top_k": 5},
    )
    assert empty.json()["status"] == "empty"


def test_retrieval_top_k_defaults_to_settings_and_request_can_override(
    monkeypatch,
) -> None:
    from types import SimpleNamespace

    from app.core.config import get_settings
    from app.rag import KnowledgeRetrieval, RetrievalStatus

    settings = get_settings()
    monkeypatch.setattr(settings, "knowledge_top_k", 7)
    captured = []

    class FakeStore:
        async def list_visible_knowledge_bases(self, user_id):
            return []

    async def fake_retrieve(query, **kwargs):
        captured.append(kwargs["top_k"])
        return KnowledgeRetrieval(RetrievalStatus.DISABLED)

    monkeypatch.setattr(knowledge_service, "get_store", lambda: FakeStore())
    monkeypatch.setattr(knowledge_service, "retrieve_knowledge", fake_retrieve)
    monkeypatch.setattr(
        knowledge_service,
        "get_embedding_client",
        lambda: SimpleNamespace(model="fake"),
    )

    async def run(top_k):
        req = SimpleNamespace(
            query="退货",
            knowledge_base_id=None,
            top_k=top_k,
            min_similarity=None,
        )
        return await knowledge_service.test_retrieval(req, "local")

    default_result = asyncio.run(run(None))
    override_result = asyncio.run(run(3))

    assert default_result[2] == 7
    assert override_result[2] == 3
    assert captured == [7, 3]


def test_document_metadata_updates_without_reindex_and_appears_in_search(
    admin_client,
) -> None:
    client, _ = admin_client
    content = "# 版本说明\n\nX100-PRO 当前版本的复位方法是长按电源键十秒。"
    uploaded = client.post(
        "/api/v1/knowledge/documents/upload",
        files=[("files", ("game.md", content.encode(), "text/markdown"))],
    ).json()
    document_id = uploaded["items"][0]["id"]
    before = client.get(f"/api/v1/knowledge/documents/{document_id}").json()

    response = client.patch(
        f"/api/v1/knowledge/documents/{document_id}/metadata",
        json={
            "game_version": "2.5.0",
            "game_platform": "PC",
            "published_at": "2026-12-01",
        },
    )
    assert response.status_code == 200, response.text
    after = response.json()
    assert after["game_version"] == "2.5.0"
    assert after["game_platform"] == "PC"
    assert after["published_at"] == "2026-12-01"
    assert after["revision"] == before["revision"]
    assert after["status"] == "ready"
    assert after["chunk_count"] == before["chunk_count"]

    invalid = client.patch(
        f"/api/v1/knowledge/documents/{document_id}/metadata",
        json={"published_at": "2026-13-99"},
    )
    assert invalid.status_code == 422

    cleared = client.patch(
        f"/api/v1/knowledge/documents/{document_id}/metadata",
        json={"game_version": "", "published_at": ""},
    )
    search = client.post(
        "/api/v1/knowledge/retrieve-test",
        json={"query": "X100-PRO 复位", "top_k": 5, "min_similarity": 0.0},
    )
    assert search.status_code == 200
    hit = next(
        item for item in search.json()["chunks"]
        if item["document_id"] == document_id
    )
    assert hit["domain_type"] == "general"
    assert "game_version" in hit
    assert "medical_reviewer" in hit

    restored = client.patch(
        f"/api/v1/knowledge/documents/{document_id}/metadata",
        json={"game_version": "2.5.0", "game_platform": "PC"},
    )
    assert restored.status_code == 200
    search_with_meta = client.post(
        "/api/v1/knowledge/retrieve-test",
        json={"query": "X100-PRO 复位", "top_k": 5, "min_similarity": 0.0},
    ).json()
    hit_with_meta = next(
        item for item in search_with_meta["chunks"]
        if item["document_id"] == document_id
    )
    assert hit_with_meta["game_version"] == "2.5.0"
    assert hit_with_meta["game_platform"] == "PC"

    cleared = client.patch(
        f"/api/v1/knowledge/documents/{document_id}/metadata",
        json={"game_version": "", "published_at": ""},
    )
    assert cleared.status_code == 200
    assert cleared.json()["game_version"] == ""
    assert cleared.json()["published_at"] is None


def test_upload_rejects_bad_file_without_blocking_valid_file(admin_client) -> None:
    client, _ = admin_client
    response = client.post(
        "/api/v1/knowledge/documents/upload",
        files=[
            ("files", ("bad.exe", b"binary", "application/octet-stream")),
            ("files", ("good.txt", "产品支持七天退货。".encode(), "text/plain")),
        ],
    )

    assert response.status_code == 202
    data = response.json()
    assert data["accepted"] == 1
    assert len(data["rejected"]) == 1
    assert data["rejected"][0]["filename"] == "bad.exe"
    document = client.get(
        f"/api/v1/knowledge/documents/{data['items'][0]['id']}"
    ).json()
    assert document["status"] == "ready"


def test_upload_defaults_source_backup_and_reload(admin_client) -> None:
    client, store = admin_client
    defaults = client.put(
        "/api/v1/knowledge/ingest-defaults",
        json={
            "chunk_size": 500,
            "chunk_overlap": 50,
            "min_chunk_chars": 80,
            "heading_level": 3,
            "faq_mode": True,
            "contextual_enrichment": False,
        },
    )
    assert defaults.status_code == 200, defaults.text

    source = "# 原始标题\n\n问：退货吗？\n\n可以退货。"
    uploaded = client.post(
        "/api/v1/knowledge/documents/upload",
        files=[("files", ("reload.md", source.encode(), "text/markdown"))],
        data={"chunk_size": 400},
    )
    assert uploaded.status_code == 202, uploaded.text
    document = uploaded.json()["items"][0]
    document_id = document["id"]
    assert document["chunk_size"] == 400
    assert document["chunk_overlap"] == 50
    assert document["faq_mode"] is True
    assert document["has_source"] is True

    async def source_bytes():
        return await store.get_knowledge_source_content(document_id)

    assert asyncio.run(source_bytes()) == source.encode()

    client.put(
        f"/api/v1/knowledge/documents/{document_id}",
        json={
            "title": "人工修改",
            "cleaned_text": "这是人工校对后的内容，不应被普通重新索引覆盖。",
            "chunk_size": 400,
            "chunk_overlap": 50,
            "min_chunk_chars": 80,
            "heading_level": 3,
            "faq_mode": True,
        },
    )
    edited = client.get(f"/api/v1/knowledge/documents/{document_id}").json()
    assert "人工校对" in edited["cleaned_text"]

    reloaded = client.post(
        f"/api/v1/knowledge/documents/{document_id}/reload-source"
    )
    assert reloaded.status_code == 200, reloaded.text
    restored = client.get(f"/api/v1/knowledge/documents/{document_id}").json()
    assert "原始标题" in restored["cleaned_text"]
    assert "人工校对" not in restored["cleaned_text"]
    assert restored["status"] == "ready"


def test_ingest_preview_uses_document_text_without_embedding(admin_client) -> None:
    client, _ = admin_client
    uploaded = client.post(
        "/api/v1/knowledge/documents/upload",
        files=[
            (
                "files",
                (
                    "faq.md",
                    "问：多久能退货？\n\n七天内。".encode(),
                    "text/markdown",
                ),
            )
        ],
    ).json()
    document_id = uploaded["items"][0]["id"]

    preview = client.post(
        f"/api/v1/knowledge/documents/{document_id}/ingest-preview",
        json={
            "chunk_size": 700,
            "chunk_overlap": 100,
            "min_chunk_chars": 80,
            "heading_level": 6,
            "faq_mode": True,
            "text": "问：多久能退货？\n\n七天内。\n\n问：运费谁承担？\n\n责任方承担。",
        },
    )

    assert preview.status_code == 200, preview.text
    data = preview.json()
    assert data["chunk_count"] == 2
    assert "多久能退货" in data["chunks"][0]["content"]
    assert "运费谁承担" in data["chunks"][1]["content"]

    invalid = client.post(
        f"/api/v1/knowledge/documents/{document_id}/ingest-preview",
        json={
            "chunk_size": 200,
            "chunk_overlap": 200,
            "min_chunk_chars": 80,
            "heading_level": 6,
        },
    )
    assert invalid.status_code == 422


def test_existing_document_table_is_upgraded_in_place(tmp_path) -> None:
    from sqlalchemy import text

    store = ChatStore(f"sqlite+aiosqlite:///{tmp_path / 'legacy.db'}")

    async def scenario():
        async with store._engine.begin() as conn:
            await conn.execute(
                text(
                    """
                    CREATE TABLE knowledge_documents (
                        id INTEGER PRIMARY KEY,
                        path VARCHAR(512) UNIQUE NOT NULL,
                        title VARCHAR(512),
                        content_hash VARCHAR(64),
                        embedding_model VARCHAR(128),
                        revision INTEGER,
                        chunk_count INTEGER,
                        created_at DATETIME,
                        updated_at DATETIME
                    )
                    """
                )
            )
            await conn.execute(
                text(
                    """
                    INSERT INTO knowledge_documents
                        (id, path, title, content_hash, embedding_model,
                         revision, chunk_count, created_at, updated_at)
                    VALUES
                        (1, 'old.md', '旧资料', 'hash', 'old-model',
                         1, 3, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
                    """
                )
            )
        from app.store.base import Base
        from app.store.knowledge import KnowledgeChunk
        from app.store.user import User

        async with store._engine.begin() as conn:
            await conn.run_sync(
                lambda sync_conn: Base.metadata.create_all(
                    sync_conn, tables=[User.__table__, KnowledgeChunk.__table__]
                )
            )
            await conn.execute(
                text(
                    "INSERT INTO knowledge_chunks "
                    "(id, document_id, chunk_index, content, section, "
                    "embedding_model, search_tokens, embedding, created_at) "
                    "VALUES (1, 1, 0, '旧向量片段', '旧章节', "
                    "'old-model', '', '[1.0, 0.0]', CURRENT_TIMESTAMP)"
                )
            )
        await store.init_db()
        summaries = await store.list_knowledge_documents()
        detail = await store.get_knowledge_document_detail(1)
        chunks = await store.list_knowledge_chunks(1)
        return summaries, detail, chunks

    try:
        documents, detail, chunks = asyncio.run(scenario())
    finally:
        asyncio.run(store.close())

    assert len(documents) == 1
    assert documents[0].status.value == "ready"
    assert documents[0].revision == 1
    assert documents[0].chunk_count == 3
    assert detail is not None and detail.cleaned_text == ""
    assert len(chunks) == 1 and chunks[0].content == "旧向量片段"


def test_docx_table_and_gbk_text_are_parsed() -> None:
    from docx import Document

    from app.rag.parsing import parse_document

    document = Document()
    document.add_heading("售后规则", level=1)
    table = document.add_table(rows=1, cols=2)
    table.rows[0].cells[0].text = "退货时限"
    table.rows[0].cells[1].text = "七天"
    from io import BytesIO

    buffer = BytesIO()
    document.save(buffer)
    parsed_docx = parse_document("rules.docx", buffer.getvalue())
    assert "| 退货时限 | 七天 |" in parsed_docx.cleaned_text

    parsed_txt = parse_document(
        "gbk.txt", "签收后可申请退货。".encode("gb18030")
    )
    assert "申请退货" in parsed_txt.cleaned_text
