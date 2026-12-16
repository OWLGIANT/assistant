"""知识库切分、幂等入库、版本替换、向量检索与聊天提示词接入。"""

import asyncio

from app.memory import MemoryContext
from app.rag import (
    KnowledgeRetrieval,
    RetrievalStatus,
    RetrievedChunk,
    retrieve_knowledge,
    to_system_context,
)
from app.rag.chunking import chunk_document
from app.rag.ingest import IngestStatus, ingest_path
from app.services import chat as chat_service
from app.store.chat_store import ChatStore


class FakeEmbedding:
    """按文本关键词生成可解释的二维向量，避免测试访问外部 API。"""

    model = "fake-knowledge-embedding"
    is_configured = True

    async def embed(self, text: str) -> list[float]:
        if "退货" in text or "售后" in text:
            return [1.0, 0.0]
        if "部署" in text:
            return [0.0, 1.0]
        if "天气" in text:
            return [-1.0, 0.0]
        return [0.7, 0.7]

    async def embed_batch(self, texts: list[str]) -> list[list[float]]:
        return [await self.embed(text) for text in texts]


def test_chunking_keeps_section_and_splits_long_paragraph() -> None:
    text = "# 售后政策\n\n## 退货规则\n\n" + ("七天无理由退货。" * 100)
    chunks = chunk_document(text, chunk_size=120, overlap=20)

    assert len(chunks) > 1
    assert all(chunk.section == "售后政策 > 退货规则" for chunk in chunks)
    assert all(len(chunk.content) <= 140 for chunk in chunks)
    assert "七天无理由退货" in chunks[0].content


def test_ingest_is_idempotent_and_update_replaces_old_chunks(tmp_path) -> None:
    docs = tmp_path / "docs"
    docs.mkdir()
    file = docs / "policy.md"
    file.write_text("# 售后政策\n\n签收后七天内可以申请无理由退货。", encoding="utf-8")
    store = ChatStore(f"sqlite+aiosqlite:///{tmp_path / 'knowledge.db'}")
    asyncio.run(store.init_db())
    client = FakeEmbedding()

    async def scenario():
        first = await ingest_path(
            str(docs), store=store, embedding_client=client
        )
        second = await ingest_path(
            str(docs), store=store, embedding_client=client
        )
        state = await store.get_knowledge_document("policy.md")
        file.write_text(
            "# 售后政策\n\n退货需保持商品完好，运费由责任方承担。",
            encoding="utf-8",
        )
        third = await ingest_path(
            str(docs), store=store, embedding_client=client
        )
        updated = await store.get_knowledge_document("policy.md")
        rows = await store.search_knowledge_chunks(
            [1.0, 0.0],
            embedding_model=client.model,
            min_similarity=0.0,
        )
        return first, second, state, third, updated, rows

    try:
        first, second, state, third, updated, rows = asyncio.run(scenario())
    finally:
        asyncio.run(store.close())

    assert first.results[0].status == IngestStatus.INGESTED
    assert second.results[0].status == IngestStatus.SKIPPED
    assert third.results[0].status == IngestStatus.INGESTED
    assert state is not None and state.revision == 1
    assert updated is not None and updated.revision == 2
    assert len(rows) == 1
    assert "运费由责任方承担" in rows[0].content
    assert "七天内" not in rows[0].content


def test_retrieval_threshold_sources_and_empty_status(tmp_path) -> None:
    store = ChatStore(f"sqlite+aiosqlite:///{tmp_path / 'retrieve.db'}")
    asyncio.run(store.init_db())
    client = FakeEmbedding()

    async def scenario():
        empty = await retrieve_knowledge(
            "退货规则", store=store, embedding_client=client
        )
        await store.replace_knowledge_document(
            path="policy.md",
            title="售后手册",
            content_hash="hash",
            embedding_model=client.model,
            chunks=[],
        )
        from app.store.knowledge import NewKnowledgeChunk

        await store.replace_knowledge_document(
            path="policy.md",
            title="售后手册",
            content_hash="hash2",
            embedding_model=client.model,
            chunks=[
                NewKnowledgeChunk(
                    chunk_index=0,
                    content="七天内可申请退货。",
                    section="退货规则",
                    embedding=[1.0, 0.0],
                )
            ],
        )
        hit = await retrieve_knowledge(
            "怎么退货", store=store, embedding_client=client
        )
        miss = await retrieve_knowledge(
            "天气怎么样", store=store, embedding_client=client
        )
        return empty, hit, miss

    try:
        empty, hit, miss = asyncio.run(scenario())
    finally:
        asyncio.run(store.close())

    assert empty.status == RetrievalStatus.EMPTY
    assert hit.status == RetrievalStatus.HITS
    assert hit.chunks[0].source == "《售后手册》 > 退货规则"
    assert "售后手册" in to_system_context(hit)
    assert miss.status == RetrievalStatus.NO_MATCH
    assert "未命中" in to_system_context(miss)


def test_keyword_channel_finds_exact_model_when_vector_is_unrelated(tmp_path) -> None:
    from app.rag.keywords import tokenize_keyword_text

    assert "x100_pro" in tokenize_keyword_text("X100-PRO")
    from app.store.knowledge import NewKnowledgeChunk

    store = ChatStore(f"sqlite+aiosqlite:///{tmp_path / 'keyword.db'}")
    asyncio.run(store.init_db())

    async def scenario():
        await store.replace_knowledge_document(
            path="model.md",
            title="X100-PRO 参数",
            content_hash="hash",
            embedding_model="test-model",
            chunks=[
                NewKnowledgeChunk(
                    chunk_index=0,
                    content="X100-PRO 的复位方法是长按电源键十秒。",
                    section="复位",
                    embedding=[0.0, 1.0],
                    search_tokens=" ".join(
                        tokenize_keyword_text(
                            "X100-PRO X100_PRO 复位方法 长按电源键"
                        )
                    ),
                )
            ],
        )
        return await store.hybrid_search_knowledge_chunks(
            [-1.0, 0.0],
            query_text="X100-PRO 怎么复位",
            embedding_model="test-model",
            min_similarity=0.6,
        )

    try:
        rows = asyncio.run(scenario())
    finally:
        asyncio.run(store.close())

    assert len(rows) == 1
    assert rows[0].match_type == "keyword"
    assert rows[0].similarity < 0.6
    assert rows[0].rrf_score > 0


def test_retrieval_error_does_not_raise(tmp_path) -> None:
    store = ChatStore(f"sqlite+aiosqlite:///{tmp_path / 'error.db'}")

    class BrokenEmbedding(FakeEmbedding):
        async def embed(self, text: str):
            raise RuntimeError("embedding unavailable")

    async def scenario():
        return await retrieve_knowledge(
            "退货", store=store, embedding_client=BrokenEmbedding()
        )

    result = asyncio.run(scenario())
    assert result.status == RetrievalStatus.ERROR
    assert result.chunks == []


def test_chat_initial_messages_include_knowledge_sources(monkeypatch) -> None:
    async def fake_memory(*args, **kwargs):
        return MemoryContext()

    retrieval = KnowledgeRetrieval(
        RetrievalStatus.HITS,
        [
            RetrievedChunk(
                content="七天内可退货。",
                source="《售后手册》 > 退货规则",
                document_path="policy.md",
            )
        ],
    )

    async def fake_retrieve(*args, **kwargs):
        return retrieval

    monkeypatch.setattr(chat_service, "build_context", fake_memory)
    monkeypatch.setattr(chat_service, "retrieve_knowledge", fake_retrieve)
    monkeypatch.setattr(chat_service, "get_store", lambda: object())
    prepared = chat_service.PreparedRun(
        "怎么退货", current_message_id=1, history_rows=[]
    )

    messages = asyncio.run(
        chat_service._initial_messages("s1", prepared, user_id="u1")
    )

    assert len(messages) == 2
    assert messages[0].role == "system"
    assert "七天内可退货" in messages[0].content
    assert "《售后手册》 > 退货规则" in messages[0].content
    assert messages[1].content == "怎么退货"
