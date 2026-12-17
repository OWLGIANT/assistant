"""为历史已索引片段回填实体关系/共现图，不重新切分或生成向量。

用法：python -m app.rag.backfill_graph [--document-id ID] [--no-llm]
"""

import argparse
import asyncio
from dataclasses import dataclass

from app.core.config import get_settings
from app.rag.graph import (
    cooccurrence_relations,
    extract_relations_with_llm,
    merge_relations,
)
from app.store.chat_store import ChatStore
from app.store.knowledge import KnowledgeChunkPreview


@dataclass(frozen=True)
class GraphBackfillChunk:
    """图谱抽取所需的最小片段结构。"""

    chunk_index: int
    section: str
    content: str


async def backfill_graph(
    *, document_id: int | None = None, use_llm: bool = True
) -> None:
    """逐份就绪文档重建图谱边；单文档失败不阻断其余文档。"""
    settings = get_settings()
    store = ChatStore(settings.database_url)
    try:
        await store.init_db()
        documents = await store.list_knowledge_documents()
        if document_id is not None:
            documents = [item for item in documents if item.id == document_id]
        for document in documents:
            if document.chunk_count <= 0:
                continue
            try:
                previews: list[KnowledgeChunkPreview] = (
                    await store.list_knowledge_chunks(document.id)
                )
                chunks = [
                    GraphBackfillChunk(item.chunk_index, item.section, item.content)
                    for item in previews
                ]
                fallback = cooccurrence_relations(chunks)
                knowledge_base = await store.get_knowledge_base(
                    document.knowledge_base_id
                )
                domain_type = getattr(knowledge_base, "domain_type", "general")
                llm_relations = []
                if use_llm and settings.knowledge_graph_llm_enabled:
                    from app.services.runner import get_llm_client

                    llm_relations = await extract_relations_with_llm(
                        chunks,
                        llm=get_llm_client(),
                        batch_chars=settings.knowledge_graph_batch_chars,
                        domain_type=domain_type,
                    )
                relations = merge_relations(llm_relations, fallback)
                saved = await store.replace_knowledge_graph_relations(
                    document.id, relations
                )
                print(
                    f"document={document.id} chunks={len(chunks)} "
                    f"llm_relations={len(llm_relations)} edges={saved}"
                )
            except Exception as exc:
                print(f"document={document.id} failed={type(exc).__name__}: {exc}")
    finally:
        await store.close()


def main() -> None:
    """解析 CLI 参数并执行回填。"""
    parser = argparse.ArgumentParser(description="回填知识图谱检索边")
    parser.add_argument("--document-id", type=int)
    parser.add_argument("--no-llm", action="store_true", help="只生成共现边")
    args = parser.parse_args()
    asyncio.run(
        backfill_graph(document_id=args.document_id, use_llm=not args.no_llm)
    )


if __name__ == "__main__":
    main()
