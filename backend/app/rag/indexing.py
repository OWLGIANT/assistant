"""知识文档索引：把已保存的清洗正文切分、向量化并原子替换旧片段。"""

from app.core.logging import get_logger
from app.llm.embedding import EmbeddingClient, get_embedding_client
from app.store.knowledge import (
    KnowledgeDocumentStatus,
    NewKnowledgeChunk,
)

from .chunking import chunk_document, document_title
from .keywords import tokenize_keyword_text

logger = get_logger(__name__)


class KnowledgeIndexError(RuntimeError):
    """索引失败；具体原因已写入文档 error_message。"""


async def index_document_by_id(
    document_id: int,
    *,
    store,
    embedding_client: EmbeddingClient | None = None,
) -> int:
    """重建指定文档索引，成功返回片段数；任何失败都持久化为 failed。"""
    document = await store.get_knowledge_document_detail(document_id)
    if document is None:
        raise KnowledgeIndexError(f"知识文档不存在: id={document_id}")

    client = embedding_client or get_embedding_client()
    if not client.is_configured:
        message = "请先配置 EMBEDDING_BASE_URL、EMBEDDING_MODEL 和 API Key"
        await store.set_knowledge_document_status(
            document_id, KnowledgeDocumentStatus.FAILED, error_message=message
        )
        raise KnowledgeIndexError(message)

    await store.set_knowledge_document_status(
        document_id, KnowledgeDocumentStatus.PROCESSING
    )
    try:
        text = document.cleaned_text.strip()
        if not text:
            raise ValueError("清洗正文为空，请编辑后重新索引")
        pieces = chunk_document(
            text,
            chunk_size=document.chunk_size,
            overlap=document.chunk_overlap,
            min_boundary_chars=document.min_chunk_chars,
            heading_level=document.heading_level,
            faq_mode=document.faq_mode,
        )
        if not pieces:
            raise ValueError("切分后没有有效文本")

        vectors: list[list[float]] = []
        batch_size = 32
        for start in range(0, len(pieces), batch_size):
            batch = pieces[start:start + batch_size]
            vectors.extend(
                await client.embed_batch(
                    [
                        f"{piece.section}\n{piece.content}"
                        if piece.section
                        else piece.content
                        for piece in batch
                    ]
                )
            )
        if len(vectors) != len(pieces):
            raise ValueError("Embedding 返回数量与片段数不一致")

        title = document.title or document_title(text, document.path)
        chunks = [
            NewKnowledgeChunk(
                chunk_index=index,
                content=piece.content,
                section=piece.section,
                embedding=vectors[index],
                search_tokens=" ".join(
                    tokenize_keyword_text(
                        f"{title} {piece.section} {piece.content}"
                    )
                ),
            )
            for index, piece in enumerate(pieces)
        ]
        _, revision = await store.replace_knowledge_document(
            path=document.path,
            title=title,
            content_hash=document.content_hash,
            embedding_model=client.model,
            chunks=chunks,
        )
        logger.info(
            "知识库索引完成 id=%s path=%s revision=%s chunks=%s",
            document_id,
            document.path,
            revision,
            len(chunks),
        )
        return len(chunks)
    except Exception as exc:
        message = str(exc)[:4000] or type(exc).__name__
        await store.set_knowledge_document_status(
            document_id,
            KnowledgeDocumentStatus.FAILED,
            error_message=message,
        )
        logger.info(
            "知识库索引失败 id=%s path=%s",
            document_id,
            document.path,
            exc_info=True,
        )
        raise KnowledgeIndexError(message) from exc
