"""共享知识库：文档版本、清洗正文、文本片段、来源和 pgvector 语义检索。"""

import math
from dataclasses import dataclass
from datetime import datetime
from enum import StrEnum

from pgvector.sqlalchemy import Vector
from sqlalchemy import (
    JSON,
    BigInteger,
    Boolean,
    DateTime,
    ForeignKey,
    Index,
    LargeBinary,
    String,
    Text,
    UniqueConstraint,
    delete,
    or_,
    select,
)
from sqlalchemy.orm import Mapped, mapped_column

from app.core.config import get_settings
from app.core.logging import get_logger

from .base import Base, BigIntPK, utcnow
from .knowledge_base import KnowledgeBase, KnowledgeBaseVisibility

_EMBEDDING_DIMENSIONS = get_settings().embedding_dimensions
logger = get_logger(__name__)


class RecallChannel(StrEnum):
    """参与 RRF 融合的召回通道。"""

    VECTOR = "vector"
    KEYWORD = "keyword"
    GRAPH = "graph"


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
    knowledge_base_id: int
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
    game_version: str = ""
    game_platform: str = ""
    published_at: str | None = None
    medical_source: str = ""
    medical_reviewer: str = ""
    medical_reviewed_at: str | None = None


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
    knowledge_base_id: int = 0
    knowledge_base_name: str = ""
    domain_type: str = "general"
    game_version: str = ""
    game_platform: str = ""
    published_at: str | None = None
    medical_source: str = ""
    medical_reviewer: str = ""
    medical_reviewed_at: str | None = None
    rrf_score: float = 0.0
    rerank_score: float | None = None
    match_type: str = "vector"
    graph_score: float = 0.0
    recall_channels: tuple[RecallChannel, ...] = ()


@dataclass(frozen=True)
class RecallChannelStats:
    """各召回通道在过滤后、融合前返回的候选数量。"""

    vector: int = 0
    keyword: int = 0
    graph: int = 0


class HybridSearchResult(list[KnowledgeChunkRecord]):
    """兼容列表用法的融合结果，并携带融合去重前后的可观测计数。"""

    def __init__(
        self,
        rows: list[KnowledgeChunkRecord],
        *,
        channel_counts: RecallChannelStats,
        fused_count: int,
    ) -> None:
        super().__init__(rows)
        self.channel_counts = channel_counts
        self.fused_count = fused_count


@dataclass(frozen=True)
class KnowledgeRAGSettings:
    """用户级检索策略；字段名与环境配置和 API 契约一一对应。"""

    knowledge_enabled: bool
    top_k: int
    candidate_k: int
    hybrid_enabled: bool
    keyword_candidate_k: int
    keyword_min_coverage: float
    graph_enabled: bool
    graph_candidate_k: int
    graph_min_coverage: float
    graph_llm_enabled: bool
    graph_batch_chars: int
    rrf_k: int
    rerank_enabled: bool
    rerank_candidate_k: int
    rerank_base_url: str
    rerank_model: str
    rerank_timeout: float
    min_similarity: float
    max_upload_mb: int


def environment_rag_settings() -> dict:
    """把 KNOWLEDGE_*/RERANK_* 环境变量映射为统一的页面配置字段。"""
    settings = get_settings()
    return {
        "knowledge_enabled": settings.knowledge_enabled,
        "top_k": settings.knowledge_top_k,
        "candidate_k": settings.knowledge_candidate_k,
        "hybrid_enabled": settings.knowledge_hybrid_enabled,
        "keyword_candidate_k": settings.knowledge_keyword_candidate_k,
        "keyword_min_coverage": settings.knowledge_keyword_min_coverage,
        "graph_enabled": settings.knowledge_graph_enabled,
        "graph_candidate_k": settings.knowledge_graph_candidate_k,
        "graph_min_coverage": settings.knowledge_graph_min_coverage,
        "graph_llm_enabled": settings.knowledge_graph_llm_enabled,
        "graph_batch_chars": settings.knowledge_graph_batch_chars,
        "rrf_k": settings.knowledge_rrf_k,
        "rerank_enabled": settings.knowledge_rerank_enabled,
        "rerank_candidate_k": settings.knowledge_rerank_candidate_k,
        "rerank_base_url": settings.rerank_base_url,
        "rerank_model": settings.rerank_model,
        "rerank_timeout": settings.rerank_timeout,
        "min_similarity": settings.knowledge_min_similarity,
        "max_upload_mb": settings.knowledge_max_upload_mb,
    }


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
    __table_args__ = (
        UniqueConstraint(
            "knowledge_base_id", "path", name="uq_knowledge_document_path"
        ),
    )

    id: Mapped[int] = mapped_column(BigIntPK, primary_key=True, autoincrement=True)
    knowledge_base_id: Mapped[int] = mapped_column(
        BigInteger,
        ForeignKey("knowledge_bases.id", ondelete="CASCADE"),
        index=True,
        default=1,
    )  # 所属知识库；权限和检索范围均以此为准
    # 上传文件名或 CLI 扫描目录内的相对路径；同一知识库内唯一
    path: Mapped[str] = mapped_column(String(512), index=True)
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
    game_version: Mapped[str] = mapped_column(
        String(128), default="", server_default=""
    )
    game_platform: Mapped[str] = mapped_column(
        String(128), default="", server_default=""
    )
    published_at: Mapped[str | None] = mapped_column(String(10), nullable=True)
    medical_source: Mapped[str] = mapped_column(
        String(512), default="", server_default=""
    )
    medical_reviewer: Mapped[str] = mapped_column(
        String(256), default="", server_default=""
    )
    medical_reviewed_at: Mapped[str | None] = mapped_column(
        String(10), nullable=True
    )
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


class KnowledgeUserIngestDefaults(Base):
    """用户级入库与检索策略；未保存的字段由环境配置兜底。"""

    __tablename__ = "knowledge_user_ingest_defaults"

    user_id: Mapped[str] = mapped_column(String(64), primary_key=True)
    chunk_size: Mapped[int] = mapped_column(default=700)
    chunk_overlap: Mapped[int] = mapped_column(default=100)
    min_chunk_chars: Mapped[int] = mapped_column(default=80)
    heading_level: Mapped[int] = mapped_column(default=6)
    faq_mode: Mapped[bool] = mapped_column(default=False)
    contextual_enrichment: Mapped[bool] = mapped_column(default=False)
    knowledge_enabled: Mapped[bool | None] = mapped_column(Boolean, nullable=True)
    top_k: Mapped[int | None] = mapped_column(nullable=True)
    candidate_k: Mapped[int | None] = mapped_column(nullable=True)
    hybrid_enabled: Mapped[bool | None] = mapped_column(Boolean, nullable=True)
    keyword_candidate_k: Mapped[int | None] = mapped_column(nullable=True)
    keyword_min_coverage: Mapped[float | None] = mapped_column(nullable=True)
    graph_enabled: Mapped[bool | None] = mapped_column(Boolean, nullable=True)
    graph_candidate_k: Mapped[int | None] = mapped_column(nullable=True)
    graph_min_coverage: Mapped[float | None] = mapped_column(nullable=True)
    graph_llm_enabled: Mapped[bool | None] = mapped_column(Boolean, nullable=True)
    graph_batch_chars: Mapped[int | None] = mapped_column(nullable=True)
    rrf_k: Mapped[int | None] = mapped_column(nullable=True)
    rerank_enabled: Mapped[bool | None] = mapped_column(Boolean, nullable=True)
    rerank_candidate_k: Mapped[int | None] = mapped_column(nullable=True)
    rerank_base_url: Mapped[str | None] = mapped_column(String(512), nullable=True)
    rerank_model: Mapped[str | None] = mapped_column(String(128), nullable=True)
    rerank_timeout: Mapped[float | None] = mapped_column(nullable=True)
    min_similarity: Mapped[float | None] = mapped_column(nullable=True)
    max_upload_mb: Mapped[int | None] = mapped_column(nullable=True)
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


class KnowledgeGraphEdge(Base):
    """片段内的实体关系或共现边；查询时沿实体一度扩展到关联片段。"""

    __tablename__ = "knowledge_graph_edges"
    __table_args__ = (
        Index("ix_knowledge_graph_source", "knowledge_base_id", "source_entity"),
        Index("ix_knowledge_graph_target", "knowledge_base_id", "target_entity"),
    )

    id: Mapped[int] = mapped_column(BigIntPK, primary_key=True, autoincrement=True)
    knowledge_base_id: Mapped[int] = mapped_column(
        BigInteger,
        ForeignKey("knowledge_bases.id", ondelete="CASCADE"),
        index=True,
    )  # 与片段使用同一知识库可见范围
    document_id: Mapped[int] = mapped_column(
        BigInteger,
        ForeignKey("knowledge_documents.id", ondelete="CASCADE"),
        index=True,
    )  # 文档重建时整份替换
    chunk_id: Mapped[int] = mapped_column(
        BigInteger,
        ForeignKey("knowledge_chunks.id", ondelete="CASCADE"),
        index=True,
    )  # 命中实体后返回的原始片段
    chunk_index: Mapped[int] = mapped_column()  # 文档内片段顺序
    source_entity: Mapped[str] = mapped_column(String(128))  # 归一化后的起点实体
    target_entity: Mapped[str] = mapped_column(String(128))  # 归一化后的终点实体
    relation: Mapped[str] = mapped_column(String(64), default="相关")  # 关系或“共现”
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
        knowledge_base_id=row.knowledge_base_id,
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
        game_version=row.game_version or "",
        game_platform=row.game_platform or "",
        published_at=row.published_at,
        medical_source=row.medical_source or "",
        medical_reviewer=row.medical_reviewer or "",
        medical_reviewed_at=row.medical_reviewed_at,
    )


class KnowledgeStoreMixin:
    """文档与片段 SQL；管理操作限定知识库，检索额外限定可见性和绑定 ID。"""

    @staticmethod
    def _visible_clause(user_id: str):
        """当前用户拥有或知识库公开；空用户只能访问公开资料。"""
        return or_(
            KnowledgeBase.owner_id == user_id,
            KnowledgeBase.visibility == KnowledgeBaseVisibility.PUBLIC.value,
        )

    async def get_knowledge_document(
        self, path: str, knowledge_base_id: int | None = None
    ) -> KnowledgeDocumentState | None:
        """按知识库内稳定路径读取文档版本。"""
        conditions = [KnowledgeDocument.path == path]
        if knowledge_base_id is not None:
            conditions.append(
                KnowledgeDocument.knowledge_base_id == knowledge_base_id
            )
        async with self._session() as session:
            row = await session.scalar(
                select(KnowledgeDocument).where(*conditions)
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

    async def list_knowledge_documents(
        self,
        *,
        knowledge_base_id: int | None = None,
        user_id: str | None = None,
        owned_only: bool = False,
    ) -> list[KnowledgeDocumentSummary]:
        """列出指定库资料；传 user_id 时强制可见性，owned_only 用于管理列表。"""
        source_present = KnowledgeDocument.source_content.is_not(None).label(
            "has_source"
        )
        columns = [
            column
            for column in KnowledgeDocument.__table__.columns
            if column.name != "source_content"
        ]
        conditions = []
        if knowledge_base_id is not None:
            conditions.append(
                KnowledgeDocument.knowledge_base_id == knowledge_base_id
            )
        if user_id is not None:
            if owned_only:
                conditions.append(KnowledgeBase.owner_id == user_id)
            else:
                conditions.append(self._visible_clause(user_id))
        stmt = select(*columns, source_present)
        if user_id is not None:
            stmt = stmt.join(
                KnowledgeBase,
                KnowledgeBase.id == KnowledgeDocument.knowledge_base_id,
            )
        if conditions:
            stmt = stmt.where(*conditions)
        stmt = stmt.order_by(
            KnowledgeDocument.updated_at.desc(), KnowledgeDocument.id.desc()
        )
        async with self._session() as session:
            rows = (await session.execute(stmt)).mappings().all()
        summaries = []
        settings = get_settings()
        for row in rows:
            status = KnowledgeDocumentStatus(row["status"])
            summaries.append(
                KnowledgeDocumentSummary(
                    id=row["id"],
                    knowledge_base_id=row["knowledge_base_id"],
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
                    game_version=row["game_version"] or "",
                    game_platform=row["game_platform"] or "",
                    published_at=row["published_at"],
                    medical_source=row["medical_source"] or "",
                    medical_reviewer=row["medical_reviewer"] or "",
                    medical_reviewed_at=row["medical_reviewed_at"],
                )
            )
        return summaries

    async def get_knowledge_document_summary(
        self,
        document_id: int,
        *,
        user_id: str | None = None,
        owned_only: bool = False,
    ) -> KnowledgeDocumentSummary | None:
        """按 ID 查询文档；传 user_id 时校验可见性或所有者。"""
        async with self._session() as session:
            stmt = select(KnowledgeDocument).where(KnowledgeDocument.id == document_id)
            if user_id is not None:
                stmt = stmt.join(
                    KnowledgeBase,
                    KnowledgeBase.id == KnowledgeDocument.knowledge_base_id,
                )
                stmt = stmt.where(
                    KnowledgeBase.owner_id == user_id
                    if owned_only
                    else self._visible_clause(user_id)
                )
            row = await session.scalar(stmt)
        return _document_summary(row) if row is not None else None

    async def get_knowledge_document_detail(
        self,
        document_id: int,
        *,
        user_id: str | None = None,
        owned_only: bool = False,
    ) -> KnowledgeDocumentDetail | None:
        """按 ID 查询原文和清洗正文；管理编辑必须传 owned_only。"""
        async with self._session() as session:
            stmt = select(KnowledgeDocument).where(KnowledgeDocument.id == document_id)
            if user_id is not None:
                stmt = stmt.join(
                    KnowledgeBase,
                    KnowledgeBase.id == KnowledgeDocument.knowledge_base_id,
                )
                stmt = stmt.where(
                    KnowledgeBase.owner_id == user_id
                    if owned_only
                    else self._visible_clause(user_id)
                )
            row = await session.scalar(stmt)
        if row is None:
            return None
        summary = _document_summary(row)
        return KnowledgeDocumentDetail(
            **summary.__dict__,
            raw_text=row.raw_text or "",
            cleaned_text=row.cleaned_text or "",
        )

    async def get_ingest_defaults(self, user_id: str = "local"):
        """读取用户默认值；首次读取继承旧全局配置或环境默认值。"""
        settings = get_settings()
        async with self._session() as session:
            row = await session.get(KnowledgeUserIngestDefaults, user_id)
            if row is None:
                legacy = await session.get(KnowledgeIngestDefaults, 1)
                row = KnowledgeUserIngestDefaults(
                    user_id=user_id,
                    chunk_size=(
                        legacy.chunk_size if legacy else settings.knowledge_chunk_size
                    ),
                    chunk_overlap=(
                        legacy.chunk_overlap
                        if legacy else settings.knowledge_chunk_overlap
                    ),
                    min_chunk_chars=(
                        legacy.min_chunk_chars
                        if legacy else settings.knowledge_min_chunk_chars
                    ),
                    heading_level=legacy.heading_level if legacy else 6,
                    faq_mode=legacy.faq_mode if legacy else False,
                    contextual_enrichment=(
                        legacy.contextual_enrichment if legacy else False
                    ),
                )
                session.add(row)
                await session.commit()
                await session.refresh(row)
            return row

    async def get_retrieval_settings(
        self, user_id: str = "local"
    ) -> KnowledgeRAGSettings:
        """返回环境默认值与用户已保存检索配置的合并结果。"""
        values = environment_rag_settings()
        row = await self.get_ingest_defaults(user_id)
        for key in values:
            saved = getattr(row, key, None)
            if saved is not None:
                values[key] = saved
        return KnowledgeRAGSettings(**values)

    async def save_ingest_defaults(self, values: dict, user_id: str = "local"):
        """更新当前用户后续新文档的默认参数，不影响其他用户。"""
        await self.get_ingest_defaults(user_id)
        async with self._session() as session:
            row = await session.get(KnowledgeUserIngestDefaults, user_id)
            for key, value in values.items():
                setattr(row, key, value)
            row.updated_at = utcnow()
            await session.commit()
            await session.refresh(row)
            return row

    async def upsert_knowledge_document(
        self,
        *,
        knowledge_base_id: int | None = None,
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
        if knowledge_base_id is None:
            knowledge_base_id = await self.ensure_default_knowledge_base("local")
        async with self._session() as session:
            conditions = [KnowledgeDocument.path == path]
            if knowledge_base_id is not None:
                conditions.append(
                    KnowledgeDocument.knowledge_base_id == knowledge_base_id
                )
            row = await session.scalar(
                select(KnowledgeDocument).where(*conditions)
            )
            if row is None:
                row = KnowledgeDocument(
                    knowledge_base_id=knowledge_base_id,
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

    async def update_knowledge_document_metadata(
        self, document_id: int, values: dict[str, str | None]
    ) -> bool:
        """仅更新版本/审核等来源元数据，不排队、不改变 revision 和向量。"""
        allowed = {
            "game_version",
            "game_platform",
            "published_at",
            "medical_source",
            "medical_reviewer",
            "medical_reviewed_at",
        }
        async with self._session() as session:
            row = await session.get(KnowledgeDocument, document_id)
            if row is None:
                return False
            for key, value in values.items():
                if key not in allowed:
                    continue
                if key.endswith("_at"):
                    setattr(row, key, value or None)
                else:
                    setattr(row, key, value or "")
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
        knowledge_base_id: int | None = None,
        path: str,
        title: str,
        content_hash: str,
        embedding_model: str,
        chunks: list[NewKnowledgeChunk],
        graph_relations: list | None = None,
    ) -> tuple[int, int]:
        """同事务替换文档全部片段、图谱边并标记就绪；失败时旧版本保持不变。"""
        from app.rag.keywords import tokenize_keyword_text

        if knowledge_base_id is None:
            knowledge_base_id = await self.ensure_default_knowledge_base("local")
        async with self._session() as session:
            conditions = [KnowledgeDocument.path == path]
            if knowledge_base_id is not None:
                conditions.append(
                    KnowledgeDocument.knowledge_base_id == knowledge_base_id
                )
            row = await session.scalar(
                select(KnowledgeDocument).where(*conditions)
            )
            if row is None:
                row = KnowledgeDocument(
                    knowledge_base_id=knowledge_base_id,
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
                    delete(KnowledgeGraphEdge).where(
                        KnowledgeGraphEdge.document_id == row.id
                    )
                )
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
            chunk_ids: dict[int, int] = {}
            for chunk in chunks:
                stored = KnowledgeChunk(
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
                session.add(stored)
                await session.flush()
                chunk_ids[chunk.chunk_index] = stored.id
            for relation in graph_relations or []:
                chunk_id = chunk_ids.get(relation.chunk_index)
                if chunk_id is None:
                    continue
                session.add(
                    KnowledgeGraphEdge(
                        knowledge_base_id=row.knowledge_base_id,
                        document_id=row.id,
                        chunk_id=chunk_id,
                        chunk_index=relation.chunk_index,
                        source_entity=relation.source[:128],
                        target_entity=relation.target[:128],
                        relation=relation.relation[:64],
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
                delete(KnowledgeGraphEdge).where(
                    KnowledgeGraphEdge.document_id == row.id
                )
            )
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
                delete(KnowledgeGraphEdge).where(
                    KnowledgeGraphEdge.document_id == row.id
                )
            )
            await session.execute(
                delete(KnowledgeChunk).where(
                    KnowledgeChunk.document_id == row.id
                )
            )
            await session.delete(row)
            await session.commit()
            return True

    async def replace_knowledge_graph_relations(
        self, document_id: int, relations: list
    ) -> int:
        """仅替换一份文档的图谱边，供历史片段回填；不改变向量和修订号。"""
        async with self._session() as session:
            document = await session.get(KnowledgeDocument, document_id)
            if document is None:
                return 0
            chunks = (
                await session.scalars(
                    select(KnowledgeChunk).where(
                        KnowledgeChunk.document_id == document_id
                    )
                )
            ).all()
            chunk_ids = {chunk.chunk_index: chunk.id for chunk in chunks}
            await session.execute(
                delete(KnowledgeGraphEdge).where(
                    KnowledgeGraphEdge.document_id == document_id
                )
            )
            saved = 0
            for relation in relations:
                chunk_id = chunk_ids.get(relation.chunk_index)
                if chunk_id is None:
                    continue
                session.add(
                    KnowledgeGraphEdge(
                        knowledge_base_id=document.knowledge_base_id,
                        document_id=document_id,
                        chunk_id=chunk_id,
                        chunk_index=relation.chunk_index,
                        source_entity=relation.source[:128],
                        target_entity=relation.target[:128],
                        relation=relation.relation[:64],
                    )
                )
                saved += 1
            await session.commit()
            return saved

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

    async def _resolve_search_scope(
        self, user_id: str, knowledge_base_ids: list[int] | None
    ) -> list[int]:
        """None 兼容离线/底层调用为全部可见库；[] 保持显式空范围。"""
        if knowledge_base_ids is not None:
            return knowledge_base_ids
        bases = await self.list_visible_knowledge_bases(user_id or "local")
        return [item.id for item in bases]

    @staticmethod
    def _retrieval_conditions(
        *,
        embedding_model: str,
        user_id: str,
        knowledge_base_ids: list[int],
    ) -> list:
        """所有召回通道共用的强制条件：用户可见、库启用、在绑定范围内。"""
        return [
            KnowledgeChunk.embedding_model == embedding_model,
            KnowledgeDocument.status == KnowledgeDocumentStatus.READY.value,
            KnowledgeBase.enabled.is_(True),
            KnowledgeDocument.knowledge_base_id.in_(knowledge_base_ids),
            or_(
                KnowledgeBase.owner_id == (user_id or "local"),
                KnowledgeBase.visibility == KnowledgeBaseVisibility.PUBLIC.value,
            ),
        ]

    async def has_knowledge_chunks(
        self,
        embedding_model: str,
        *,
        user_id: str = "",
        knowledge_base_ids: list[int] | None = None,
    ) -> bool:
        """判断指定检索范围是否有就绪片段；空绑定直接视为空库。"""
        knowledge_base_ids = await self._resolve_search_scope(
            user_id, knowledge_base_ids
        )
        if not knowledge_base_ids:
            return False
        async with self._session() as session:
            chunk_id = await session.scalar(
                select(KnowledgeChunk.id)
                .join(
                    KnowledgeDocument,
                    KnowledgeDocument.id == KnowledgeChunk.document_id,
                )
                .join(
                    KnowledgeBase,
                    KnowledgeBase.id == KnowledgeDocument.knowledge_base_id,
                )
                .where(
                    *self._retrieval_conditions(
                        embedding_model=embedding_model,
                        user_id=user_id,
                        knowledge_base_ids=knowledge_base_ids,
                    )
                )
                .limit(1)
            )
        return chunk_id is not None

    async def search_knowledge_chunks(
        self,
        query_embedding: list[float],
        *,
        embedding_model: str,
        user_id: str = "",
        knowledge_base_ids: list[int] | None = None,
        top_k: int = 5,
        candidate_k: int = 20,
        min_similarity: float = 0.60,
    ) -> list[KnowledgeChunkRecord]:
        """只检索指定可见、启用、绑定库的片段，按余弦相似度返回 top_k。"""
        knowledge_base_ids = await self._resolve_search_scope(
            user_id, knowledge_base_ids
        )
        if top_k <= 0 or candidate_k <= 0 or not knowledge_base_ids:
            return []
        max_distance = 1.0 - min_similarity
        limit = max(top_k, candidate_k)

        if self._engine.dialect.name == "postgresql":
            distance = KnowledgeChunk.embedding.cast(Vector()).cosine_distance(
                query_embedding
            )
            stmt = (
                select(
                    KnowledgeChunk,
                    KnowledgeDocument,
                    KnowledgeBase.name,
                    distance.label("distance"),
                )
                .join(
                    KnowledgeDocument,
                    KnowledgeDocument.id == KnowledgeChunk.document_id,
                )
                .join(
                    KnowledgeBase,
                    KnowledgeBase.id == KnowledgeDocument.knowledge_base_id,
                )
                .where(
                    *self._retrieval_conditions(
                        embedding_model=embedding_model,
                        user_id=user_id,
                        knowledge_base_ids=knowledge_base_ids,
                    ),
                    distance <= max_distance,
                )
                .order_by(distance.asc(), KnowledgeChunk.id.asc())
                .limit(limit)
            )
            async with self._session() as session:
                rows = (await session.execute(stmt)).all()
            ranked = [
                (chunk, document, kb_name, 1.0 - float(row_distance))
                for chunk, document, kb_name, row_distance in rows
            ]
        else:
            stmt = (
                select(KnowledgeChunk, KnowledgeDocument, KnowledgeBase.name)
                .join(
                    KnowledgeDocument,
                    KnowledgeDocument.id == KnowledgeChunk.document_id,
                )
                .join(
                    KnowledgeBase,
                    KnowledgeBase.id == KnowledgeDocument.knowledge_base_id,
                )
                .where(
                    *self._retrieval_conditions(
                        embedding_model=embedding_model,
                        user_id=user_id,
                        knowledge_base_ids=knowledge_base_ids,
                    )
                )
            )
            async with self._session() as session:
                rows = (await session.execute(stmt)).all()
            ranked = sorted(
                (
                    (
                        chunk,
                        document,
                        kb_name,
                        1.0
                        - _cosine_distance(chunk.embedding or [], query_embedding),
                    )
                    for chunk, document, kb_name in rows
                ),
                key=lambda item: (-item[3], item[0].id),
            )
            ranked = [
                item for item in ranked if item[3] >= min_similarity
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
                knowledge_base_id=document.knowledge_base_id,
                knowledge_base_name=kb_name,
                game_version=document.game_version or "",
                game_platform=document.game_platform or "",
                published_at=document.published_at,
                medical_source=document.medical_source or "",
                medical_reviewer=document.medical_reviewer or "",
                medical_reviewed_at=document.medical_reviewed_at,
            )
            for chunk, document, kb_name, similarity in ranked[:top_k]
        ]

    async def search_keyword_chunks(
        self,
        query_text: str,
        *,
        embedding_model: str,
        query_embedding: list[float],
        user_id: str = "",
        knowledge_base_ids: list[int] | None = None,
        candidate_k: int = 20,
        min_coverage: float = 0.35,
    ) -> list[KnowledgeChunkRecord]:
        """BM25/关键词召回；与向量通道使用完全相同的知识库范围。"""
        from sqlalchemy import func

        knowledge_base_ids = await self._resolve_search_scope(
            user_id, knowledge_base_ids
        )
        if not knowledge_base_ids:
            return []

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
                    KnowledgeBase.name,
                    distance.label("distance"),
                    rank.label("rank"),
                )
                .select_from(KnowledgeChunk)
                .join(
                    KnowledgeDocument,
                    KnowledgeDocument.id == KnowledgeChunk.document_id,
                )
                .join(
                    KnowledgeBase,
                    KnowledgeBase.id == KnowledgeDocument.knowledge_base_id,
                )
                .where(
                    *self._retrieval_conditions(
                        embedding_model=embedding_model,
                        user_id=user_id,
                        knowledge_base_ids=knowledge_base_ids,
                    ),
                    document_vector.op("@@")(query_vector),
                )
                .order_by(rank.desc(), distance.asc(), KnowledgeChunk.id.asc())
                .limit(max(candidate_k * 4, 40))
            )
            async with self._session() as session:
                rows = (await session.execute(stmt)).all()
            candidates = [
                (chunk, document, kb_name, 1.0 - float(row_distance))
                for chunk, document, kb_name, row_distance, _rank in rows
            ]
        else:
            stmt = (
                select(KnowledgeChunk, KnowledgeDocument, KnowledgeBase.name)
                .select_from(KnowledgeChunk)
                .join(
                    KnowledgeDocument,
                    KnowledgeDocument.id == KnowledgeChunk.document_id,
                )
                .join(
                    KnowledgeBase,
                    KnowledgeBase.id == KnowledgeDocument.knowledge_base_id,
                )
                .where(
                    *self._retrieval_conditions(
                        embedding_model=embedding_model,
                        user_id=user_id,
                        knowledge_base_ids=knowledge_base_ids,
                    )
                )
            )
            async with self._session() as session:
                rows = (await session.execute(stmt)).all()
            scores = bm25_scores(
                query_tokens, [chunk.search_tokens for chunk, _doc, _kb in rows]
            )
            candidates = [
                (
                    chunk,
                    document,
                    kb_name,
                    1.0 - _cosine_distance(chunk.embedding or [], query_embedding),
                    score,
                )
                for (chunk, document, kb_name), score in zip(rows, scores, strict=True)
                if score > 0
            ]
            candidates.sort(key=lambda item: (-item[4], -item[3], item[0].id))
            candidates = [
                (chunk, document, kb_name, similarity)
                for chunk, document, kb_name, similarity, _score in candidates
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
                knowledge_base_id=document.knowledge_base_id,
                knowledge_base_name=kb_name,
                match_type="keyword",
                game_version=document.game_version or "",
                game_platform=document.game_platform or "",
                published_at=document.published_at,
                medical_source=document.medical_source or "",
                medical_reviewer=document.medical_reviewer or "",
                medical_reviewed_at=document.medical_reviewed_at,
            )
            for chunk, document, kb_name, similarity in candidates
            if query_coverage(query_tokens, chunk.search_tokens) >= min_coverage
        ][:candidate_k]

    async def search_graph_chunks(
        self,
        query_text: str,
        *,
        embedding_model: str,
        query_embedding: list[float],
        user_id: str = "",
        knowledge_base_ids: list[int] | None = None,
        candidate_k: int = 30,
        min_coverage: float = 0.25,
    ) -> list[KnowledgeChunkRecord]:
        """查询实体链接到图谱节点，沿一度关系返回关联原始片段。"""
        from app.rag.graph import normalize_entity
        from app.rag.keywords import tokenize_keyword_text

        knowledge_base_ids = await self._resolve_search_scope(
            user_id, knowledge_base_ids
        )
        query_tokens = list(dict.fromkeys(tokenize_keyword_text(query_text)))
        if not query_tokens or candidate_k <= 0 or not knowledge_base_ids:
            return []

        normalized_tokens = [
            normalized
            for token in query_tokens[:40]
            if (normalized := normalize_entity(token))
        ]
        entity_conditions = []
        for token in normalized_tokens:
            pattern = f"%{token}%"
            entity_conditions.extend(
                [
                    KnowledgeGraphEdge.source_entity.like(pattern),
                    KnowledgeGraphEdge.target_entity.like(pattern),
                ]
            )
        exact_entity = normalize_entity(query_text)
        if exact_entity:
            entity_conditions.extend(
                [
                    KnowledgeGraphEdge.source_entity == exact_entity,
                    KnowledgeGraphEdge.target_entity == exact_entity,
                ]
            )

        # 第一步只解析查询命中的实体；第二步用实体集合取全部相邻边，
        # 不能把 WHERE 条件继续限制为“边的另一端也包含查询词”。
        async with self._session() as session:
            entity_rows = (
                await session.execute(
                    select(
                        KnowledgeGraphEdge.source_entity,
                        KnowledgeGraphEdge.target_entity,
                    )
                    .join(
                        KnowledgeChunk,
                        KnowledgeChunk.id == KnowledgeGraphEdge.chunk_id,
                    )
                    .join(
                        KnowledgeDocument,
                        KnowledgeDocument.id == KnowledgeGraphEdge.document_id,
                    )
                    .join(
                        KnowledgeBase,
                        KnowledgeBase.id == KnowledgeGraphEdge.knowledge_base_id,
                    )
                    .where(
                        *self._retrieval_conditions(
                            embedding_model=embedding_model,
                            user_id=user_id,
                            knowledge_base_ids=knowledge_base_ids,
                        ),
                        or_(*entity_conditions),
                    )
                    .limit(200)
                )
            ).all()
        linked_entities = set()
        for source, target in entity_rows:
            for entity in (source, target):
                matched = sum(
                    token in entity for token in normalized_tokens
                )
                coverage = (
                    matched / len(normalized_tokens)
                    if normalized_tokens
                    else 0.0
                )
                if coverage >= min_coverage or (
                    exact_entity and exact_entity == entity
                ):
                    linked_entities.add(entity)
        if not linked_entities:
            return []

        distance = KnowledgeChunk.embedding.cast(Vector()).cosine_distance(
            query_embedding
        )
        base_conditions = [
            *self._retrieval_conditions(
                embedding_model=embedding_model,
                user_id=user_id,
                knowledge_base_ids=knowledge_base_ids,
            ),
            or_(
                KnowledgeGraphEdge.source_entity.in_(sorted(linked_entities)),
                KnowledgeGraphEdge.target_entity.in_(sorted(linked_entities)),
            ),
        ]
        if self._engine.dialect.name == "postgresql":
            stmt = (
                select(
                    KnowledgeGraphEdge,
                    KnowledgeChunk,
                    KnowledgeDocument,
                    KnowledgeBase.name,
                    distance.label("distance"),
                )
                .select_from(KnowledgeGraphEdge)
                .join(
                    KnowledgeChunk,
                    KnowledgeChunk.id == KnowledgeGraphEdge.chunk_id,
                )
                .join(
                    KnowledgeDocument,
                    KnowledgeDocument.id == KnowledgeGraphEdge.document_id,
                )
                .join(
                    KnowledgeBase,
                    KnowledgeBase.id == KnowledgeGraphEdge.knowledge_base_id,
                )
                .where(*base_conditions)
                .order_by(KnowledgeGraphEdge.id.asc())
                .limit(max(candidate_k * 8, 120))
            )
            async with self._session() as session:
                rows = (await session.execute(stmt)).all()
            edge_rows = [
                (edge, chunk, document, kb_name, 1.0 - float(row_distance))
                for edge, chunk, document, kb_name, row_distance in rows
            ]
        else:
            stmt = (
                select(
                    KnowledgeGraphEdge,
                    KnowledgeChunk,
                    KnowledgeDocument,
                    KnowledgeBase.name,
                )
                .select_from(KnowledgeGraphEdge)
                .join(
                    KnowledgeChunk,
                    KnowledgeChunk.id == KnowledgeGraphEdge.chunk_id,
                )
                .join(
                    KnowledgeDocument,
                    KnowledgeDocument.id == KnowledgeGraphEdge.document_id,
                )
                .join(
                    KnowledgeBase,
                    KnowledgeBase.id == KnowledgeGraphEdge.knowledge_base_id,
                )
                .where(*base_conditions)
            )
            async with self._session() as session:
                rows = (await session.execute(stmt)).all()
            edge_rows = [
                (
                    edge,
                    chunk,
                    document,
                    kb_name,
                    1.0 - _cosine_distance(chunk.embedding or [], query_embedding),
                )
                for edge, chunk, document, kb_name in rows
            ]

        grouped: dict[int, dict] = {}
        for edge, chunk, document, kb_name, similarity in edge_rows:
            # 相邻边的另一端可以不含原查询词；它通过已链接实体获得召回资格。
            entities = (edge.source_entity, edge.target_entity)
            coverage = sum(
                entity in linked_entities for entity in entities
            ) / len(entities)
            item = grouped.setdefault(
                chunk.id,
                {
                    "chunk": chunk,
                    "document": document,
                    "kb_name": kb_name,
                    "similarity": similarity,
                    "coverage": 1.0,
                    "edges": 0,
                },
            )
            item["coverage"] = max(item["coverage"], coverage)
            item["edges"] += 1

        ranked = sorted(
            grouped.values(),
            key=lambda item: (
                -item["coverage"],
                -item["edges"],
                -item["similarity"],
                item["chunk"].id,
            ),
        )
        return [
            KnowledgeChunkRecord(
                content=item["chunk"].content,
                document_path=item["document"].path,
                title=item["document"].title,
                section=item["chunk"].section,
                chunk_index=item["chunk"].chunk_index,
                similarity=item["similarity"],
                chunk_id=item["chunk"].id,
                document_id=item["document"].id,
                knowledge_base_id=item["document"].knowledge_base_id,
                knowledge_base_name=item["kb_name"],
                match_type="graph",
                graph_score=item["coverage"],
                game_version=item["document"].game_version or "",
                game_platform=item["document"].game_platform or "",
                published_at=item["document"].published_at,
                medical_source=item["document"].medical_source or "",
                medical_reviewer=item["document"].medical_reviewer or "",
                medical_reviewed_at=item["document"].medical_reviewed_at,
            )
            for item in ranked[:candidate_k]
        ]

    async def hybrid_search_knowledge_chunks(
        self,
        query_embedding: list[float],
        *,
        query_text: str,
        embedding_model: str,
        user_id: str = "",
        knowledge_base_ids: list[int] | None = None,
        top_k: int | None = None,
        candidate_k: int = 30,
        min_similarity: float = 0.60,
        hybrid_enabled: bool = True,
        keyword_candidate_k: int = 30,
        keyword_min_coverage: float = 0.25,
        graph_enabled: bool = True,
        graph_candidate_k: int = 30,
        graph_min_coverage: float = 0.25,
        rrf_k: int = 60,
    ) -> HybridSearchResult:
        """融合向量、关键词和图谱名次；RRF 分不是概率，score 仍是余弦相似度。"""
        from app.rag.keywords import reciprocal_rank_fusion

        if top_k is None:
            top_k = get_settings().knowledge_top_k
        vector_rows = await self.search_knowledge_chunks(
            query_embedding,
            embedding_model=embedding_model,
            user_id=user_id,
            knowledge_base_ids=knowledge_base_ids,
            top_k=candidate_k,
            candidate_k=candidate_k,
            min_similarity=min_similarity,
        )
        keyword_rows = []
        if hybrid_enabled:
            try:
                keyword_rows = await self.search_keyword_chunks(
                    query_text,
                    embedding_model=embedding_model,
                    query_embedding=query_embedding,
                    user_id=user_id,
                    knowledge_base_ids=knowledge_base_ids,
                    candidate_k=keyword_candidate_k,
                    min_coverage=keyword_min_coverage,
                )
            except Exception:
                logger.info("关键词召回失败，继续其他通道", exc_info=True)
        graph_rows = []
        if graph_enabled:
            try:
                graph_rows = await self.search_graph_chunks(
                    query_text,
                    embedding_model=embedding_model,
                    query_embedding=query_embedding,
                    user_id=user_id,
                    knowledge_base_ids=knowledge_base_ids,
                    candidate_k=graph_candidate_k,
                    min_coverage=graph_min_coverage,
                )
            except Exception:
                logger.info("图谱召回失败，继续其他通道", exc_info=True)
        channel_rows = {
            RecallChannel.VECTOR: vector_rows,
            RecallChannel.KEYWORD: keyword_rows,
            RecallChannel.GRAPH: graph_rows,
        }
        rankings = [
            [row.chunk_id for row in rows]
            for rows in channel_rows.values()
            if rows
        ]
        fused = reciprocal_rank_fusion(rankings, k=rrf_k)
        merged: dict[int, KnowledgeChunkRecord] = {}
        matched_channels: dict[int, set[RecallChannel]] = {}
        for channel, rows in channel_rows.items():
            for row in rows:
                matched_channels.setdefault(row.chunk_id, set()).add(channel)
                if row.chunk_id not in merged:
                    merged[row.chunk_id] = row
        ordered = sorted(
            merged.values(),
            key=lambda row: (
                -fused.get(row.chunk_id, 0.0),
                -row.similarity,
                row.chunk_id,
            ),
        )[:top_k]
        result = HybridSearchResult(
            [
                KnowledgeChunkRecord(
                    **{
                        **row.__dict__,
                        "rrf_score": fused.get(row.chunk_id, 0.0),
                        "recall_channels": tuple(
                            channel
                            for channel in RecallChannel
                            if channel in matched_channels[row.chunk_id]
                        ),
                        "match_type": (
                            "hybrid"
                            if RecallChannel.VECTOR in matched_channels[row.chunk_id]
                            and RecallChannel.KEYWORD in matched_channels[row.chunk_id]
                            else "vector"
                            if RecallChannel.VECTOR in matched_channels[row.chunk_id]
                            else "keyword"
                            if RecallChannel.KEYWORD in matched_channels[row.chunk_id]
                            else "graph"
                        ),
                    }
                )
                for row in ordered
            ],
            channel_counts=RecallChannelStats(
                vector=len(vector_rows),
                keyword=len(keyword_rows),
                graph=len(graph_rows),
            ),
            fused_count=len(merged),
        )
        return result
