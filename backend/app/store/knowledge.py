"""共享知识库：文档版本、清洗正文、文本片段、来源和 pgvector 语义检索。"""

import math
from dataclasses import dataclass
from datetime import datetime
from enum import StrEnum

from pgvector.sqlalchemy import Vector
from sqlalchemy import (
    JSON,
    BigInteger,
    DateTime,
    ForeignKey,
    LargeBinary,
    String,
    Text,
    delete,
    select,
)
from sqlalchemy.orm import Mapped, mapped_column

from app.core.config import get_settings

from .base import Base, BigIntPK, utcnow

_EMBEDDING_DIMENSIONS = get_settings().embedding_dimensions


class KnowledgeDocumentStatus(StrEnum):
    """文档处理状态；只有 READY 文档的片段参与检索。"""

    QUEUED = "queued"          # 已保存，等待后台向量化
    PROCESSING = "processing"  # 正在切分或调用 Embedding
    READY = "ready"            # 索引可用
    FAILED = "failed"          # 解析、向量化或写入失败，可修改后重试


@dataclass(frozen=True)
class KnowledgeDocumentState:
    """CLI 入库前用于判断内容或 Embedding 模型是否变化。"""

    id: int
    content_hash: str
    embedding_model: str
    revision: int
    status: KnowledgeDocumentStatus


@dataclass(frozen=True)
class KnowledgeDocumentSummary:
    """文档列表项，不加载较长的原文和清洗正文。"""

    id: int
    path: str
    title: str
    source_format: str
    status: KnowledgeDocumentStatus
    content_hash: str
    embedding_model: str
    revision: int
    chunk_count: int
    error_message: str
    created_at: datetime
    updated_at: datetime
    indexed_at: datetime | None
    chunk_size: int = 700
    chunk_overlap: int = 100
    min_chunk_chars: int = 80
    heading_level: int = 6
    faq_mode: bool = False
    contextual_enrichment: bool = False
    has_source: bool = False


@dataclass(frozen=True)
class KnowledgeDocumentDetail(KnowledgeDocumentSummary):
    """文档详情，包含解析原文和可人工校对的清洗正文。"""

    raw_text: str = ""
    cleaned_text: str = ""


@dataclass(frozen=True)
class KnowledgeChunkRecord:
    """带文档来源和本次相似度的知识片段。"""

    content: str
    document_path: str
    title: str
    section: str
    chunk_index: int
    similarity: float
    chunk_id: int = 0
    document_id: int = 0
    rrf_score: float = 0.0
    rerank_score: float | None = None
    match_type: str = "vector"


@dataclass(frozen=True)
class KnowledgeChunkPreview:
    """文档管理页展示的已索引片段。"""

    chunk_index: int
    section: str
    content: str


@dataclass(frozen=True)
class NewKnowledgeChunk:
    """待写入的一个切分片段及其向量。"""

    chunk_index: int
    content: str
    section: str
    embedding: list[float]
    search_tokens: str = ""


class KnowledgeDocument(Base):
    """一份资料文件；path 是幂等入库的稳定业务键。"""

    __tablename__ = "knowledge_documents"

    id: Mapped[int] = mapped_column(BigIntPK, primary_key=True, autoincrement=True)
    # 上传文件名或 CLI 扫描目录内的相对路径
    path: Mapped[str] = mapped_column(String(512), unique=True, index=True)
    title: Mapped[str] = mapped_column(String(512), default="")  # 文档标题
    source_format: Mapped[str] = mapped_column(String(16), default="md")
    status: Mapped[str] = mapped_column(
        String(20), default=KnowledgeDocumentStatus.QUEUED.value, index=True
    )
    content_hash: Mapped[str] = mapped_column(String(64))  # 原始文件 SHA-256
    # 原始上传文件字节；旧文档可能为空，只能按清洗稿重建
    source_content: Mapped[bytes | None] = mapped_column(LargeBinary, nullable=True)
    # 当前片段向量模型
    embedding_model: Mapped[str] = mapped_column(String(128), default="")
    revision: Mapped[int] = mapped_column(default=0)  # 每次成功重建递增
    chunk_count: Mapped[int] = mapped_column(default=0)  # 当前有效片段数
    raw_text: Mapped[str] = mapped_column(Text, default="")  # 解析后的原始文本
    cleaned_text: Mapped[str] = mapped_column(Text, default="")  # 可校对正文
    error_message: Mapped[str] = mapped_column(Text, default="")  # 最近失败原因
    indexed_at: Mapped[datetime | None] = mapped_column(
        DateTime(timezone=True), nullable=True
    )
    # 文档级切分参数；0/空表示沿用全局默认值
    chunk_size: Mapped[int] = mapped_column(default=0)
    chunk_overlap: Mapped[int] = mapped_column(default=-1)
    min_chunk_chars: Mapped[int] = mapped_column(default=-1)
    heading_level: Mapped[int] = mapped_column(default=6)
    faq_mode: Mapped[bool] = mapped_column(default=False)
    contextual_enrichment: Mapped[bool] = mapped_column(default=False)
    created_at: Mapped[datetime] = mapped_column(
        DateTime(timezone=True), default=utcnow
    )
    updated_at: Mapped[datetime] = mapped_column(
        DateTime(timezone=True),
        default=utcnow,
        onupdate=utcnow,
    )


class KnowledgeIngestDefaults(Base):
    """新上传文档的全局默认切分参数；单篇文档可独立覆盖。"""

    __tablename__ = "knowledge_ingest_defaults"

    id: Mapped[int] = mapped_column(primary_key=True, default=1)
    chunk_size: Mapped[int] = mapped_column(default=700)
    chunk_overlap: Mapped[int] = mapped_column(default=100)
    min_chunk_chars: Mapped[int] = mapped_column(default=80)
    heading_level: Mapped[int] = mapped_column(default=6)
    faq_mode: Mapped[bool] = mapped_column(default=False)
    contextual_enrichment: Mapped[bool] = mapped_column(default=False)
    updated_at: Mapped[datetime] = mapped_column(
        DateTime(timezone=True), default=utcnow, onupdate=utcnow
    )


class KnowledgeChunk(Base):
    """文档的一个可检索片段；重新入库时整份替换。"""

    __tablename__ = "knowledge_chunks"

    id: Mapped[int] = mapped_column(BigIntPK, primary_key=True, autoincrement=True)
    document_id: Mapped[int] = mapped_column(
        BigInteger,
        ForeignKey("knowledge_documents.id", ondelete="CASCADE"),
        index=True,
    )
    chunk_index: Mapped[int] = mapped_column()  # 文档内顺序，从 0 开始
    content: Mapped[str] = mapped_column(Text)  # 用于交给大模型的片段正文
    section: Mapped[str] = mapped_column(String(512), default="")  # 标题层级路径
    # 防止不同 Embedding 模型的向量混用
    embedding_model: Mapped[str] = mapped_column(String(128), index=True)
    # 标题、章节和正文的预分词结果；PG 使用 simple 配置的 GIN 索引
    search_tokens: Mapped[str] = mapped_column(Text, default="")
    embedding: Mapped[list | None] = mapped_column(
        Vector(_EMBEDDING_DIMENSIONS).with_variant(JSON, "sqlite"),
        nullable=False,
    )
    created_at: Mapped[datetime] = mapped_column(
        DateTime(timezone=True), default=utcnow
    )


def _cosine_distance(left: list[float], right: list[float]) -> float:
    """SQLite 测试使用的余弦距离；生产 PostgreSQL 由 <=> 计算。"""
    if len(left) != len(right):
        return 2.0
    dot = sum(a * b for a, b in zip(left, right, strict=True))
    left_norm = math.sqrt(sum(value * value for value in left))
    right_norm = math.sqrt(sum(value * value for value in right))
    if left_norm == 0 or right_norm == 0:
        return 2.0
    return 1.0 - dot / (left_norm * right_norm)


def _document_summary(row: KnowledgeDocument) -> KnowledgeDocumentSummary:
    """把 ORM 文档转换为不暴露正文的列表结构。"""
    settings = get_settings()
    return KnowledgeDocumentSummary(
        id=row.id,
        path=row.path,
        title=row.title,
        source_format=row.source_format,
        status=KnowledgeDocumentStatus(row.status),
        content_hash=row.content_hash,
        embedding_model=row.embedding_model,
        revision=row.revision,
        chunk_count=row.chunk_count,
        error_message=row.error_message or "",
        created_at=row.created_at,
        updated_at=row.updated_at,
        indexed_at=row.indexed_at,
        chunk_size=row.chunk_size or settings.knowledge_chunk_size,
        chunk_overlap=(
            settings.knowledge_chunk_overlap
            if row.chunk_overlap < 0
            else row.chunk_overlap
        ),
        min_chunk_chars=(
            settings.knowledge_min_chunk_chars
            if row.min_chunk_chars < 0
            else row.min_chunk_chars
        ),
        heading_level=row.heading_level or 6,
        faq_mode=row.faq_mode,
        contextual_enrichment=row.contextual_enrichment,
        has_source=getattr(row, "has_source", bool(row.source_content)),
    )


class KnowledgeStoreMixin:
    """知识库 SQL；资料为所有用户共享，不使用 user_id 过滤。"""

    async def get_knowledge_document(
        self, path: str
    ) -> KnowledgeDocumentState | None:
        """按稳定路径读取文档版本。"""
        async with self._session() as session:
            row = await session.scalar(
                select(KnowledgeDocument).where(KnowledgeDocument.path == path)
            )
        if row is None:
            return None
        return KnowledgeDocumentState(
            id=row.id,
            content_hash=row.content_hash,
            embedding_model=row.embedding_model,
            revision=row.revision,
            status=KnowledgeDocumentStatus(row.status),
        )

    async def list_knowledge_documents(self) -> list[KnowledgeDocumentSummary]:
        """按最近更新时间倒序列出资料，不加载原始文件 BLOB。"""
        source_present = KnowledgeDocument.source_content.is_not(None).label(
            "has_source"
        )
        columns = [
            column
            for column in KnowledgeDocument.__table__.columns
            if column.name != "source_content"
        ]
        async with self._session() as session:
            rows = (
                await session.execute(
                    select(*columns, source_present).order_by(
                        KnowledgeDocument.updated_at.desc(),
                        KnowledgeDocument.id.desc(),
                    )
                )
            ).mappings().all()
        summaries = []
        settings = get_settings()
        for row in rows:
            status = KnowledgeDocumentStatus(row["status"])
            summaries.append(
                KnowledgeDocumentSummary(
                    id=row["id"],
                    path=row["path"],
                    title=row["title"],
                    source_format=row["source_format"],
                    status=status,
                    content_hash=row["content_hash"],
                    embedding_model=row["embedding_model"],
                    revision=row["revision"],
                    chunk_count=row["chunk_count"],
                    error_message=row["error_message"] or "",
                    created_at=row["created_at"],
                    updated_at=row["updated_at"],
                    indexed_at=row["indexed_at"],
                    chunk_size=row["chunk_size"] or settings.knowledge_chunk_size,
                    chunk_overlap=(
                        settings.knowledge_chunk_overlap
                        if row["chunk_overlap"] < 0
                        else row["chunk_overlap"]
                    ),
                    min_chunk_chars=(
                        settings.knowledge_min_chunk_chars
                        if row["min_chunk_chars"] < 0
                        else row["min_chunk_chars"]
                    ),
                    heading_level=row["heading_level"] or 6,
                    faq_mode=row["faq_mode"],
                    contextual_enrichment=row["contextual_enrichment"],
                    has_source=bool(row["has_source"]),
                )
            )
        return summaries

    async def get_knowledge_document_summary(
        self, document_id: int
    ) -> KnowledgeDocumentSummary | None:
        """按 ID 查询文档状态。"""
        async with self._session() as session:
            row = await session.get(KnowledgeDocument, document_id)
        return _document_summary(row) if row is not None else None

    async def get_knowledge_document_detail(
        self, document_id: int
    ) -> KnowledgeDocumentDetail | None:
        """按 ID 查询原文和清洗正文。"""
        async with self._session() as session:
            row = await session.get(KnowledgeDocument, document_id)
        if row is None:
            return None
        summary = _document_summary(row)
        return KnowledgeDocumentDetail(
            **summary.__dict__,
            raw_text=row.raw_text or "",
            cleaned_text=row.cleaned_text or "",
        )

    async def get_ingest_defaults(self) -> KnowledgeIngestDefaults:
        """读取全局上传默认值；首次读取按环境配置创建单行。"""
        settings = get_settings()
        async with self._session() as session:
            row = await session.get(KnowledgeIngestDefaults, 1)
            if row is None:
                row = KnowledgeIngestDefaults(
                    id=1,
                    chunk_size=settings.knowledge_chunk_size,
                    chunk_overlap=settings.knowledge_chunk_overlap,
                    min_chunk_chars=settings.knowledge_min_chunk_chars,
                    heading_level=6,
                )
                session.add(row)
                await session.commit()
                await session.refresh(row)
            return row

    async def save_ingest_defaults(self, values: dict) -> KnowledgeIngestDefaults:
        """更新后续新文档的默认参数，不批量修改已有文档。"""
        row = await self.get_ingest_defaults()
        async with self._session() as session:
            row = await session.get(KnowledgeIngestDefaults, 1)
            for key, value in values.items():
                setattr(row, key, value)
            row.updated_at = utcnow()
            await session.commit()
            await session.refresh(row)
            return row

    async def upsert_knowledge_document(
        self,
        *,
        path: str,
        title: str,
        source_format: str,
        content_hash: str,
        raw_text: str,
        cleaned_text: str,
        embedding_model: str,
        source_content: bytes | None = None,
        parameters: dict | None = None,
    ) -> int:
        """保存待索引的新文档或新原稿；旧片段在成功重建前暂时保留但不召回。"""
        async with self._session() as session:
            row = await session.scalar(
                select(KnowledgeDocument).where(KnowledgeDocument.path == path)
            )
            if row is None:
                row = KnowledgeDocument(
                    path=path,
                    title=title,
                    source_format=source_format,
                    status=KnowledgeDocumentStatus.QUEUED.value,
                    content_hash=content_hash,
                    embedding_model=embedding_model,
                    revision=0,
                    chunk_count=0,
                    raw_text=raw_text,
                    cleaned_text=cleaned_text,
                    source_content=source_content,
                    **(parameters or {}),
                )
                session.add(row)
            else:
                row.title = title
                row.source_format = source_format
                row.status = KnowledgeDocumentStatus.QUEUED.value
                row.content_hash = content_hash
                row.embedding_model = embedding_model
                row.raw_text = raw_text
                row.cleaned_text = cleaned_text
                if source_content is not None:
                    row.source_content = source_content
                for key, value in (parameters or {}).items():
                    setattr(row, key, value)
                row.error_message = ""
                row.updated_at = utcnow()
            await session.commit()
            return row.id

    async def get_knowledge_source_content(self, document_id: int) -> bytes | None:
        """仅在从源文件重载时读取原始字节。"""
        async with self._session() as session:
            return await session.scalar(
                select(KnowledgeDocument.source_content).where(
                    KnowledgeDocument.id == document_id
                )
            )

    async def attach_knowledge_source(self, document_id: int, content: bytes) -> None:
        """为旧文档补存原始文件，不改变正文、状态和索引。"""
        async with self._session() as session:
            row = await session.get(KnowledgeDocument, document_id)
            if row is not None:
                row.source_content = content
                await session.commit()

    async def replace_knowledge_parsed_text(
        self, document_id: int, *, title: str, raw_text: str, cleaned_text: str
    ) -> None:
        """从原始文件重新解析后覆盖原稿和清洗稿，等待索引。"""
        async with self._session() as session:
            row = await session.get(KnowledgeDocument, document_id)
            if row is None:
                return
            row.title = title
            row.raw_text = raw_text
            row.cleaned_text = cleaned_text
            row.status = KnowledgeDocumentStatus.QUEUED.value
            row.error_message = ""
            row.updated_at = utcnow()
            await session.commit()

    async def set_knowledge_document_status(
        self,
        document_id: int,
        status: KnowledgeDocumentStatus,
        *,
        error_message: str = "",
    ) -> None:
        """更新排队、处理中或失败状态。"""
        async with self._session() as session:
            row = await session.get(KnowledgeDocument, document_id)
            if row is None:
                return
            row.status = status.value
            row.error_message = error_message[:4000]
            row.updated_at = utcnow()
            await session.commit()

    async def update_knowledge_document_content(
        self,
        document_id: int,
        *,
        title: str,
        cleaned_text: str,
        chunk_size: int | None = None,
        chunk_overlap: int | None = None,
        min_chunk_chars: int | None = None,
        heading_level: int | None = None,
        faq_mode: bool | None = None,
        contextual_enrichment: bool | None = None,
    ) -> bool:
        """保存校对稿和文档级切分参数并重新排队，不修改解析原文。"""
        async with self._session() as session:
            row = await session.get(KnowledgeDocument, document_id)
            if row is None:
                return False
            row.title = title
            row.cleaned_text = cleaned_text
            if chunk_size is not None:
                row.chunk_size = chunk_size
            if chunk_overlap is not None:
                row.chunk_overlap = chunk_overlap
            if min_chunk_chars is not None:
                row.min_chunk_chars = min_chunk_chars
            if heading_level is not None:
                row.heading_level = heading_level
            if faq_mode is not None:
                row.faq_mode = faq_mode
            if contextual_enrichment is not None:
                row.contextual_enrichment = contextual_enrichment
            row.status = KnowledgeDocumentStatus.QUEUED.value
            row.error_message = ""
            row.updated_at = utcnow()
            await session.commit()
            return True

    async def list_knowledge_chunks(
        self, document_id: int
    ) -> list[KnowledgeChunkPreview]:
        """按文档内顺序返回已索引片段。"""
        async with self._session() as session:
            rows = (
                await session.scalars(
                    select(KnowledgeChunk)
                    .where(KnowledgeChunk.document_id == document_id)
                    .order_by(KnowledgeChunk.chunk_index.asc())
                )
            ).all()
        return [
            KnowledgeChunkPreview(
                chunk_index=row.chunk_index,
                section=row.section or "",
                content=row.content,
            )
            for row in rows
        ]

    async def replace_knowledge_document(
        self,
        *,
        path: str,
        title: str,
        content_hash: str,
        embedding_model: str,
        chunks: list[NewKnowledgeChunk],
    ) -> tuple[int, int]:
        """同事务替换文档全部片段并标记就绪；失败时旧版本保持不变。"""
        from app.rag.keywords import tokenize_keyword_text

        async with self._session() as session:
            row = await session.scalar(
                select(KnowledgeDocument).where(KnowledgeDocument.path == path)
            )
            if row is None:
                row = KnowledgeDocument(
                    path=path,
                    title=title,
                    source_format="md",
                    status=KnowledgeDocumentStatus.READY.value,
                    content_hash=content_hash,
                    embedding_model=embedding_model,
                    revision=1,
                    chunk_count=len(chunks),
                )
                session.add(row)
                await session.flush()
            else:
                await session.execute(
                    delete(KnowledgeChunk).where(
                        KnowledgeChunk.document_id == row.id
                    )
                )
                row.title = title
                row.content_hash = content_hash
                row.embedding_model = embedding_model
                row.revision += 1
                row.chunk_count = len(chunks)
                row.status = KnowledgeDocumentStatus.READY.value
                row.error_message = ""
                row.indexed_at = utcnow()
                row.updated_at = utcnow()
            for chunk in chunks:
                session.add(
                    KnowledgeChunk(
                        document_id=row.id,
                        chunk_index=chunk.chunk_index,
                        content=chunk.content,
                        section=chunk.section,
                        embedding_model=embedding_model,
                        search_tokens=chunk.search_tokens
                        or " ".join(
                            tokenize_keyword_text(
                                f"{title} {chunk.section} {chunk.content}"
                            )
                        ),
                        embedding=chunk.embedding,
                    )
                )
            await session.commit()
            return row.id, row.revision

    async def delete_knowledge_document(self, path: str) -> bool:
        """按路径删除文档及片段，供 CLI 资料下架使用。"""
        async with self._session() as session:
            row = await session.scalar(
                select(KnowledgeDocument).where(KnowledgeDocument.path == path)
            )
            if row is None:
                return False
            await session.execute(
                delete(KnowledgeChunk).where(
                    KnowledgeChunk.document_id == row.id
                )
            )
            await session.delete(row)
            await session.commit()
            return True

    async def delete_knowledge_document_by_id(self, document_id: int) -> bool:
        """按 ID 删除文档及全部片段。"""
        async with self._session() as session:
            row = await session.get(KnowledgeDocument, document_id)
            if row is None:
                return False
            await session.execute(
                delete(KnowledgeChunk).where(
                    KnowledgeChunk.document_id == row.id
                )
            )
            await session.delete(row)
            await session.commit()
            return True

    async def backfill_knowledge_search_tokens(self) -> int:
        """为升级前的旧片段补预分词，不重新生成向量。"""
        from app.rag.keywords import tokenize_keyword_text

        async with self._session() as session:
            rows = (
                await session.execute(
                    select(KnowledgeChunk, KnowledgeDocument.title)
                    .join(KnowledgeDocument)
                    .where(KnowledgeChunk.search_tokens == "")
                    .limit(5000)
                )
            ).all()
            for chunk, title in rows:
                chunk.search_tokens = " ".join(
                    tokenize_keyword_text(
                        f"{title} {chunk.section} {chunk.content}"
                    )
                )
            if rows:
                await session.commit()
        return len(rows)

    async def recover_stale_knowledge_documents(self) -> int:
        """进程重启后把遗留的 processing 标记为 failed，允许页面一键重试。"""
        async with self._session() as session:
            result = await session.execute(
                select(KnowledgeDocument).where(
                    KnowledgeDocument.status
                    == KnowledgeDocumentStatus.PROCESSING.value
                )
            )
            rows = result.scalars().all()
            for row in rows:
                row.status = KnowledgeDocumentStatus.FAILED.value
                row.error_message = "服务重启中断了索引任务，请点击重新索引"
                row.updated_at = utcnow()
            if rows:
                await session.commit()
        return len(rows)

    async def has_knowledge_chunks(self, embedding_model: str) -> bool:
        """判断当前模型是否有就绪资料，用于区分空库和低相关未命中。"""
        async with self._session() as session:
            chunk_id = await session.scalar(
                select(KnowledgeChunk.id)
                .join(
                    KnowledgeDocument,
                    KnowledgeDocument.id == KnowledgeChunk.document_id,
                )
                .where(
                    KnowledgeChunk.embedding_model == embedding_model,
                    KnowledgeDocument.status
                    == KnowledgeDocumentStatus.READY.value,
                )
                .limit(1)
            )
        return chunk_id is not None

    async def search_knowledge_chunks(
        self,
        query_embedding: list[float],
        *,
        embedding_model: str,
        top_k: int = 5,
        candidate_k: int = 20,
        min_similarity: float = 0.60,
    ) -> list[KnowledgeChunkRecord]:
        """只检索当前模型且就绪文档的片段，按余弦相似度返回 top_k。"""
        if top_k <= 0 or candidate_k <= 0:
            return []
        max_distance = 1.0 - min_similarity
        limit = max(top_k, candidate_k)

        if self._engine.dialect.name == "postgresql":
            distance = KnowledgeChunk.embedding.cast(Vector()).cosine_distance(
                query_embedding
            )
            stmt = (
                select(KnowledgeChunk, KnowledgeDocument, distance.label("distance"))
                .join(
                    KnowledgeDocument,
                    KnowledgeDocument.id == KnowledgeChunk.document_id,
                )
                .where(
                    KnowledgeChunk.embedding_model == embedding_model,
                    KnowledgeDocument.status
                    == KnowledgeDocumentStatus.READY.value,
                    distance <= max_distance,
                )
                .order_by(distance.asc(), KnowledgeChunk.id.asc())
                .limit(limit)
            )
            async with self._session() as session:
                rows = (await session.execute(stmt)).all()
            ranked = [
                (chunk, document, 1.0 - float(row_distance))
                for chunk, document, row_distance in rows
            ]
        else:
            stmt = (
                select(KnowledgeChunk, KnowledgeDocument)
                .join(
                    KnowledgeDocument,
                    KnowledgeDocument.id == KnowledgeChunk.document_id,
                )
                .where(
                    KnowledgeChunk.embedding_model == embedding_model,
                    KnowledgeDocument.status
                    == KnowledgeDocumentStatus.READY.value,
                )
            )
            async with self._session() as session:
                rows = (await session.execute(stmt)).all()
            ranked = sorted(
                (
                    (
                        chunk,
                        document,
                        1.0
                        - _cosine_distance(chunk.embedding or [], query_embedding),
                    )
                    for chunk, document in rows
                ),
                key=lambda item: (-item[2], item[0].id),
            )
            ranked = [
                item for item in ranked if item[2] >= min_similarity
            ][:limit]

        return [
            KnowledgeChunkRecord(
                content=chunk.content,
                document_path=document.path,
                title=document.title,
                section=chunk.section,
                chunk_index=chunk.chunk_index,
                similarity=similarity,
                chunk_id=chunk.id,
                document_id=document.id,
            )
            for chunk, document, similarity in ranked[:top_k]
        ]

    async def search_keyword_chunks(
        self,
        query_text: str,
        *,
        embedding_model: str,
        query_embedding: list[float],
        candidate_k: int = 20,
        min_coverage: float = 0.35,
    ) -> list[KnowledgeChunkRecord]:
        """BM25/关键词召回；覆盖率不足的片段不返回，相似度仅供前端展示。"""
        from sqlalchemy import func

        from app.rag.keywords import (
            bm25_scores,
            query_coverage,
            tokenize_keyword_text,
        )

        query_tokens = list(dict.fromkeys(tokenize_keyword_text(query_text)))
        if not query_tokens or candidate_k <= 0:
            return []
        distance = KnowledgeChunk.embedding.cast(Vector()).cosine_distance(
            query_embedding
        )
        if self._engine.dialect.name == "postgresql":
            ts_query = " | ".join(
                "'" + token.replace("'", "''") + "'" for token in query_tokens
            )
            document_vector = func.to_tsvector("simple", KnowledgeChunk.search_tokens)
            query_vector = func.to_tsquery("simple", ts_query)
            rank = func.ts_rank_cd(document_vector, query_vector)
            stmt = (
                select(
                    KnowledgeChunk,
                    KnowledgeDocument,
                    distance.label("distance"),
                    rank.label("rank"),
                )
                .join(KnowledgeDocument)
                .where(
                    KnowledgeChunk.embedding_model == embedding_model,
                    KnowledgeDocument.status
                    == KnowledgeDocumentStatus.READY.value,
                    document_vector.op("@@")(query_vector),
                )
                .order_by(rank.desc(), distance.asc(), KnowledgeChunk.id.asc())
                .limit(max(candidate_k * 4, 40))
            )
            async with self._session() as session:
                rows = (await session.execute(stmt)).all()
            candidates = [
                (chunk, document, 1.0 - float(row_distance))
                for chunk, document, row_distance, _rank in rows
            ]
        else:
            stmt = (
                select(KnowledgeChunk, KnowledgeDocument)
                .join(KnowledgeDocument)
                .where(
                    KnowledgeChunk.embedding_model == embedding_model,
                    KnowledgeDocument.status
                    == KnowledgeDocumentStatus.READY.value,
                )
            )
            async with self._session() as session:
                rows = (await session.execute(stmt)).all()
            scores = bm25_scores(
                query_tokens, [chunk.search_tokens for chunk, _doc in rows]
            )
            candidates = [
                (
                    chunk,
                    document,
                    1.0 - _cosine_distance(chunk.embedding or [], query_embedding),
                    score,
                )
                for (chunk, document), score in zip(rows, scores, strict=True)
                if score > 0
            ]
            candidates.sort(key=lambda item: (-item[3], -item[2], item[0].id))
            candidates = [
                (chunk, document, similarity)
                for chunk, document, similarity, _score in candidates
            ]

        return [
            KnowledgeChunkRecord(
                content=chunk.content,
                document_path=document.path,
                title=document.title,
                section=chunk.section,
                chunk_index=chunk.chunk_index,
                similarity=similarity,
                chunk_id=chunk.id,
                document_id=document.id,
                match_type="keyword",
            )
            for chunk, document, similarity in candidates
            if query_coverage(query_tokens, chunk.search_tokens) >= min_coverage
        ][:candidate_k]

    async def hybrid_search_knowledge_chunks(
        self,
        query_embedding: list[float],
        *,
        query_text: str,
        embedding_model: str,
        top_k: int = 5,
        candidate_k: int = 20,
        min_similarity: float = 0.60,
        hybrid_enabled: bool = True,
        keyword_candidate_k: int = 20,
        keyword_min_coverage: float = 0.35,
        rrf_k: int = 60,
    ) -> list[KnowledgeChunkRecord]:
        """融合向量和关键词名次；rrf_score 不是概率，score 仍是余弦相似度。"""
        from app.rag.keywords import reciprocal_rank_fusion

        vector_rows = await self.search_knowledge_chunks(
            query_embedding,
            embedding_model=embedding_model,
            top_k=max(top_k, candidate_k),
            candidate_k=candidate_k,
            min_similarity=min_similarity,
        )
        keyword_rows = (
            await self.search_keyword_chunks(
                query_text,
                embedding_model=embedding_model,
                query_embedding=query_embedding,
                candidate_k=keyword_candidate_k,
                min_coverage=keyword_min_coverage,
            )
            if hybrid_enabled
            else []
        )
        vector_ids = [row.chunk_id for row in vector_rows]
        keyword_ids = [row.chunk_id for row in keyword_rows]
        fused = reciprocal_rank_fusion([vector_ids, keyword_ids], k=rrf_k)
        merged = {row.chunk_id: row for row in vector_rows}
        merged.update({row.chunk_id: row for row in keyword_rows})
        import re

        from app.rag.keywords import tokenize_keyword_text

        exact_tokens = {
            token
            for token in tokenize_keyword_text(query_text)
            if re.search(r"[a-z0-9]", token)
        }
        ordered = []
        for row in merged.values():
            row_tokens = set(
                tokenize_keyword_text(f"{row.title} {row.section} {row.content}")
            )
            exact_match = bool(exact_tokens & row_tokens)
            if (
                row.chunk_id in vector_ids
                or row.similarity >= min_similarity
                or exact_match
            ):
                ordered.append(row)
        ordered.sort(
            key=lambda row: (
                -fused.get(row.chunk_id, 0.0),
                -row.similarity,
                row.chunk_id,
            ),
        )
        ordered = ordered[:top_k]
        return [
            KnowledgeChunkRecord(
                **{
                    **row.__dict__,
                    "rrf_score": fused.get(row.chunk_id, 0.0),
                    "match_type": (
                        "hybrid"
                        if row.chunk_id in vector_ids
                        and row.chunk_id in keyword_ids
                        else "vector"
                        if row.chunk_id in vector_ids
                        else "keyword"
                    ),
                }
            )
            for row in ordered
        ]
