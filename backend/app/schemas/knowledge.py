"""知识库管理与检索测试的 API 契约。"""

from datetime import date, datetime

from pydantic import BaseModel, ConfigDict, Field, field_validator

from app.rag.domains import KnowledgeDomain
from app.store.knowledge import KnowledgeDocumentStatus
from app.store.knowledge_base import KnowledgeBaseVisibility


class KnowledgeBaseItem(BaseModel):
    """知识库及其公开范围、启停状态和当前用户管理权限。"""

    model_config = ConfigDict(from_attributes=True)

    id: int
    owner_id: str
    name: str
    description: str
    visibility: KnowledgeBaseVisibility
    enabled: bool
    domain_type: KnowledgeDomain = KnowledgeDomain.GENERAL
    is_owner: bool = False
    created_at: datetime
    updated_at: datetime


class KnowledgeBaseListOutput(BaseModel):
    """当前用户拥有或可使用的知识库。"""

    items: list[KnowledgeBaseItem]


class KnowledgeBaseCreateRequest(BaseModel):
    """创建用户私有或公开知识库。"""

    name: str = Field(min_length=1, max_length=128)
    description: str = Field(default="", max_length=512)
    visibility: KnowledgeBaseVisibility = KnowledgeBaseVisibility.PRIVATE
    enabled: bool = True
    domain_type: KnowledgeDomain = KnowledgeDomain.GENERAL


class KnowledgeBaseUpdateRequest(BaseModel):
    """所有者对知识库元数据和启停状态的局部更新。"""

    name: str | None = Field(default=None, min_length=1, max_length=128)
    description: str | None = Field(default=None, max_length=512)
    visibility: KnowledgeBaseVisibility | None = None
    enabled: bool | None = None
    domain_type: KnowledgeDomain | None = None


class KnowledgeBindingRequest(BaseModel):
    """会话或 Agent 的多知识库绑定；空列表表示显式取消全部绑定。"""

    knowledge_base_ids: list[int] = Field(default_factory=list, max_length=50)


class KnowledgeBindingOutput(BaseModel):
    """当前生效的绑定 ID。"""

    knowledge_base_ids: list[int]


class KnowledgeDocumentItem(BaseModel):
    """文档列表中的一份资料及其索引状态。"""

    model_config = ConfigDict(from_attributes=True)

    id: int
    knowledge_base_id: int = 0
    path: str
    title: str
    source_format: str
    status: KnowledgeDocumentStatus
    revision: int
    chunk_count: int
    embedding_model: str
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


class KnowledgeDocumentMetadataUpdateRequest(BaseModel):
    """仅更新资料适用范围与审核来源，不触发重新向量化。"""

    game_version: str | None = Field(default=None, max_length=128)
    game_platform: str | None = Field(default=None, max_length=128)
    published_at: date | None = None
    medical_source: str | None = Field(default=None, max_length=512)
    medical_reviewer: str | None = Field(default=None, max_length=256)
    medical_reviewed_at: date | None = None

    @field_validator("published_at", "medical_reviewed_at", mode="before")
    @classmethod
    def empty_date_as_none(cls, value):
        """表单中的空字符串表示清除日期，而不是非法日期。"""
        if value is None or (isinstance(value, str) and not value.strip()):
            return None
        return value


class KnowledgeChunkingParameters(BaseModel):
    """文档级切分参数；不同资料可使用不同策略。"""

    chunk_size: int = Field(default=700, ge=100, le=8000)
    chunk_overlap: int = Field(default=100, ge=0, le=2000)
    min_chunk_chars: int = Field(default=80, ge=0, le=2000)
    heading_level: int = Field(default=6, ge=1, le=6)
    faq_mode: bool = False
    contextual_enrichment: bool = False


class KnowledgeIngestDefaultsOutput(KnowledgeChunkingParameters):
    """新上传文档的默认切分参数。"""


class KnowledgeRAGSettings(BaseModel):
    """用户可在知识库页面调整的检索、图谱、精排和上传策略。"""

    knowledge_enabled: bool = True
    top_k: int = Field(default=5, ge=1, le=50)
    candidate_k: int = Field(default=30, ge=1, le=200)
    hybrid_enabled: bool = True
    keyword_candidate_k: int = Field(default=30, ge=1, le=200)
    keyword_min_coverage: float = Field(default=0.25, ge=0.0, le=1.0)
    graph_enabled: bool = True
    graph_candidate_k: int = Field(default=30, ge=1, le=200)
    graph_min_coverage: float = Field(default=0.25, ge=0.0, le=1.0)
    graph_llm_enabled: bool = True
    graph_batch_chars: int = Field(default=12000, ge=500, le=100000)
    rrf_k: int = Field(default=60, ge=1, le=1000)
    rerank_enabled: bool = True
    rerank_candidate_k: int = Field(default=30, ge=1, le=200)
    rerank_base_url: str = Field(default="", max_length=512)
    rerank_model: str = Field(
        default="BAAI/bge-reranker-v2-m3", max_length=128
    )
    rerank_timeout: float = Field(default=20.0, ge=1.0, le=120.0)
    min_similarity: float = Field(default=0.60, ge=0.0, le=1.0)
    max_upload_mb: int = Field(default=20, ge=1, le=200)


class KnowledgeRuntimeInfo(BaseModel):
    """仅供排查的索引基础设施状态；密钥和向量维度不允许页面修改。"""

    embedding_configured: bool
    embedding_model: str
    embedding_dimensions: int


class KnowledgeDocumentListOutput(BaseModel):
    """共享知识库文档列表与汇总数量。"""

    items: list[KnowledgeDocumentItem]
    total: int
    ready: int
    failed: int


class KnowledgeChunkItem(BaseModel):
    """文档的一个已索引片段。"""

    chunk_index: int
    section: str
    content: str


class KnowledgeDocumentDetailOutput(KnowledgeDocumentItem):
    """文档详情，包含原文、清洗稿和片段预览。"""

    raw_text: str
    cleaned_text: str
    chunks: list[KnowledgeChunkItem]


class KnowledgeChunkingParameters(BaseModel):
    """文档级切分参数；不同资料可使用不同策略。"""

    chunk_size: int = Field(default=700, ge=100, le=8000)
    chunk_overlap: int = Field(default=100, ge=0, le=2000)
    min_chunk_chars: int = Field(default=80, ge=0, le=2000)
    heading_level: int = Field(default=6, ge=1, le=6)
    faq_mode: bool = False
    contextual_enrichment: bool = False


class KnowledgeDocumentUpdateRequest(KnowledgeChunkingParameters):
    """人工修正标题、清洗正文和切分参数；保存后重新排队索引。"""

    title: str = Field(min_length=1, max_length=512)
    cleaned_text: str = Field(min_length=1)


class KnowledgeIngestPreviewRequest(KnowledgeChunkingParameters):
    """切分试跑请求；text 为空时使用文档当前清洗稿。"""

    text: str | None = None


class KnowledgePreviewChunkItem(BaseModel):
    """入库试跑产生的一个待索引片段。"""

    index: int
    section: str
    content: str
    char_count: int


class KnowledgeIngestPreviewOutput(BaseModel):
    """不调用 Embedding 的切分结果和质量提示。"""

    chunk_count: int
    average_chars: float
    max_chars: int
    overlap_ratio: float
    warnings: list[str]
    chunks: list[KnowledgePreviewChunkItem]


class KnowledgeRejectedFile(BaseModel):
    """批量上传中未通过解析或校验的文件。"""

    filename: str
    error: str


class KnowledgeUploadOutput(BaseModel):
    """批量上传受理结果；文档随后台任务异步建立索引。"""

    items: list[KnowledgeDocumentItem]
    rejected: list[KnowledgeRejectedFile]
    accepted: int


class KnowledgeRetrievalTestRequest(BaseModel):
    """检索测试参数；仅用于调试，不改变聊天配置。"""

    query: str = Field(min_length=1, max_length=2000)
    knowledge_base_id: int | None = None
    top_k: int | None = Field(default=None, ge=1, le=50)
    min_similarity: float | None = Field(default=None, ge=0.0, le=1.0)


class KnowledgeRetrievedChunkItem(BaseModel):
    """检索测试命中的片段及实际相似度。"""

    content: str
    score: float
    source: str
    document_path: str
    section: str
    chunk_index: int
    document_id: int = 0
    document_title: str = ""
    knowledge_base_id: int = 0
    knowledge_base_name: str = ""
    domain_type: KnowledgeDomain = KnowledgeDomain.GENERAL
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
    recall_channels: list[str] = Field(default_factory=list)


class KnowledgeRetrievalPipelineOutput(BaseModel):
    """本次检索的实际执行链路和各阶段候选数量。"""

    vector_candidates: int = 0
    keyword_candidates: int = 0
    graph_candidates: int = 0
    fused_candidates: int = 0
    rerank_candidates: int = 0
    rerank_enabled: bool = False
    rerank_applied: bool = False
    rerank_model: str = ""
    rerank_error: str = ""


class KnowledgeRetrievalTestOutput(BaseModel):
    """检索测试结果；status 为 empty/no_match/hits 等状态。"""

    status: str
    query_embedding_model: str
    min_similarity: float
    top_k: int
    chunks: list[KnowledgeRetrievedChunkItem]
    pipeline: KnowledgeRetrievalPipelineOutput = Field(
        default_factory=KnowledgeRetrievalPipelineOutput
    )


class KnowledgeAuditItem(BaseModel):
    """文档管理操作记录。"""

    action: str
    document_id: int
    document_path: str
    actor: str
    detail: str
    created_at: datetime


class KnowledgeAuditListOutput(BaseModel):
    """最近管理操作。"""

    items: list[KnowledgeAuditItem]


class KnowledgeActionOutput(BaseModel):
    """删除、重试等操作的结果。"""

    message: str
    document: KnowledgeDocumentItem | None = None
