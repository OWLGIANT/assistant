"""知识库切分、幂等入库、版本替换、向量检索与聊天提示词接入。"""

import asyncio

from app.core.config import get_settings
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
    assert hit.chunks[0].source == "【默认知识库】《售后手册》 > 退货规则"
    assert "售后手册" in to_system_context(hit)
    assert miss.status == RetrievalStatus.NO_MATCH
    assert "未在知识库找到可靠依据" in to_system_context(miss)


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


def test_graph_recalls_one_hop_related_chunk_and_rrf_deduplicates(tmp_path) -> None:
    from app.rag.graph import GraphRelation
    from app.store.knowledge import NewKnowledgeChunk

    store = ChatStore(f"sqlite+aiosqlite:///{tmp_path / 'graph.db'}")
    asyncio.run(store.init_db())

    async def scenario():
        await store.replace_knowledge_document(
            path="graph.md",
            title="售后规则",
            content_hash="hash",
            embedding_model="test-model",
            chunks=[
                NewKnowledgeChunk(
                    chunk_index=0,
                    content="七天无理由退货需要保持商品完好。",
                    section="退货",
                    embedding=[1.0, 0.0],
                ),
                NewKnowledgeChunk(
                    chunk_index=1,
                    content="退货运费由责任方承担。",
                    section="运费",
                    embedding=[0.0, 1.0],
                ),
            ],
            graph_relations=[
                GraphRelation("退货", "商品完好", "要求", 0),
                GraphRelation("退货", "运费", "产生", 1),
            ],
        )
        return await store.hybrid_search_knowledge_chunks(
            [1.0, 0.0],
            query_text="退货",
            embedding_model="test-model",
            min_similarity=0.0,
            keyword_min_coverage=0.0,
        )

    try:
        rows = asyncio.run(scenario())
    finally:
        asyncio.run(store.close())

    by_index = {row.chunk_index: row for row in rows}
    assert set(by_index) == {0, 1}
    assert "graph" in by_index[1].recall_channels
    assert len({row.chunk_id for row in rows}) == len(rows)
    assert rows.channel_counts.graph >= 2
    assert rows.fused_count == 2


def test_retrieve_reranks_fused_candidates_and_limits_configured_top_n(
    tmp_path, monkeypatch
) -> None:
    from app.rag import RetrievalStatus
    from app.store.knowledge import NewKnowledgeChunk

    store = ChatStore(f"sqlite+aiosqlite:///{tmp_path / 'rerank.db'}")
    asyncio.run(store.init_db())
    client = FakeEmbedding()
    document_count = 12

    async def scenario():
        chunks = [
            NewKnowledgeChunk(
                chunk_index=index,
                content=f"退货规则片段 {index}",
                section="退货",
                embedding=[1.0, 0.0],
            )
            for index in range(document_count)
        ]
        await store.replace_knowledge_document(
            path="rerank.md",
            title="售后规则",
            content_hash="hash",
            embedding_model=client.model,
            chunks=chunks,
        )
        return await retrieve_knowledge(
            "退货", store=store, embedding_client=client
        )

    settings = get_settings()
    configured_top_n = 4
    monkeypatch.setattr(settings, "knowledge_top_k", configured_top_n)
    monkeypatch.setattr(settings, "knowledge_rerank_enabled", True)
    monkeypatch.setattr(settings, "rerank_model", "fake-reranker")
    monkeypatch.setattr(settings, "knowledge_graph_enabled", False)
    monkeypatch.setattr(settings, "knowledge_rerank_candidate_k", 12)
    calls = []

    class FakeReranker:
        async def rerank(self, query, documents, *, top_n):
            calls.append((query, len(documents), top_n))
            return [(index, 1.0 - index * 0.01) for index in range(top_n)]

    monkeypatch.setattr(
        "app.llm.rerank.get_rerank_client", lambda **kwargs: FakeReranker()
    )

    try:
        result = asyncio.run(scenario())
    finally:
        asyncio.run(store.close())

    assert result.status == RetrievalStatus.HITS
    assert len(result.chunks) == configured_top_n
    assert result.pipeline.rerank_applied is True
    assert result.pipeline.rerank_candidates == 12
    assert calls and calls[0][1] == 12 and calls[0][2] == configured_top_n
    assert all(chunk.rerank_score is not None for chunk in result.chunks)


def test_domain_prompt_and_document_scope_are_combined() -> None:
    from app.rag.domains import KnowledgeDomain

    game = RetrievedChunk(
        content="该角色在 2.5 版本获得加强。",
        source="《角色攻略》",
        domain_type=KnowledgeDomain.GAME_GUIDE.value,
        game_version="2.5.0",
        game_platform="PC",
    )
    medical = RetrievedChunk(
        content="该症状需要结合专业检查判断。",
        source="《健康资料》",
        domain_type=KnowledgeDomain.MEDICAL_HEALTH.value,
        medical_source="正规医学资料",
        medical_reviewer="张医生",
        medical_reviewed_at="2026-12-01",
    )
    context = to_system_context(
        KnowledgeRetrieval(RetrievalStatus.HITS, [game, medical])
    )
    assert "【游戏攻略】" in context
    assert "【医疗健康】" in context
    assert "游戏版本=2.5.0" in context
    assert "平台=PC" in context
    assert "审核方=张医生" in context
    assert "不得根据单一症状确诊" in context

    miss = KnowledgeRetrieval(
        RetrievalStatus.NO_MATCH,
        bound_domains=(KnowledgeDomain.MEDICAL_HEALTH.value,),
    )
    miss_context = to_system_context(miss)
    assert "未找到可靠医学资料" in miss_context
    assert "不得给出诊断" in miss_context

    mixed = KnowledgeRetrieval(
        RetrievalStatus.HITS,
        [game],
        bound_domains=(
            KnowledgeDomain.GAME_GUIDE.value,
            KnowledgeDomain.MEDICAL_HEALTH.value,
        ),
    )
    mixed_context = to_system_context(mixed)
    assert "【游戏攻略】" in mixed_context
    assert "【其他已绑定领域本轮未命中】" in mixed_context
    assert "未找到可靠医学资料" in mixed_context

    error_context = to_system_context(
        KnowledgeRetrieval(
            RetrievalStatus.ERROR,
            bound_domains=(KnowledgeDomain.MEDICAL_HEALTH.value,),
        )
    )
    assert "不能据此断言资料库中没有相关内容" in error_context
    assert "【医疗健康】" in error_context


def test_saved_user_rag_settings_apply_immediately_and_are_isolated(tmp_path) -> None:
    from app.store.knowledge import NewKnowledgeChunk

    store = ChatStore(f"sqlite+aiosqlite:///{tmp_path / 'settings.db'}")
    asyncio.run(store.init_db())
    client = FakeEmbedding()

    async def scenario():
        await store.replace_knowledge_document(
            path="settings.md",
            title="配置测试",
            content_hash="hash",
            embedding_model=client.model,
            chunks=[
                NewKnowledgeChunk(
                    chunk_index=index,
                    content=f"退货规则片段 {index}",
                    section="退货",
                    embedding=[1.0, 0.0],
                )
                for index in range(6)
            ],
        )
        initial = await store.get_retrieval_settings("local")
        await store.save_ingest_defaults(
            {
                "top_k": 2,
                "rerank_enabled": False,
                "graph_enabled": False,
                "knowledge_enabled": False,
            },
            "local",
        )
        disabled = await retrieve_knowledge(
            "退货", user_id="local", store=store, embedding_client=client
        )
        await store.save_ingest_defaults(
            {"knowledge_enabled": True}, "local"
        )
        enabled = await retrieve_knowledge(
            "退货", user_id="local", store=store, embedding_client=client
        )
        other = await store.get_retrieval_settings("user-b")
        return initial, disabled, enabled, other

    try:
        initial, disabled, enabled, other = asyncio.run(scenario())
    finally:
        asyncio.run(store.close())

    assert initial.top_k == get_settings().knowledge_top_k
    assert disabled.status == RetrievalStatus.DISABLED
    assert enabled.status == RetrievalStatus.HITS
    assert len(enabled.chunks) == 2
    assert enabled.pipeline.rerank_applied is False
    assert other.top_k == get_settings().knowledge_top_k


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
