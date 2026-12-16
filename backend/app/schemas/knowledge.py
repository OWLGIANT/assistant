"""知识库管理与检索测试的 API 契约。"""

from datetime import datetime

from pydantic import BaseModel, ConfigDict, Field

from app.store.knowledge import KnowledgeDocumentStatus


class KnowledgeDocumentItem(BaseModel):
    """文档列表中的一份资料及其索引状态。"""

    model_config = ConfigDict(from_attributes=True)

    id: int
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
    top_k: int = Field(default=5, ge=1, le=20)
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
    rrf_score: float = 0.0
    rerank_score: float | None = None
    match_type: str = "vector"


class KnowledgeRetrievalTestOutput(BaseModel):
    """检索测试结果；status 为 empty/no_match/hits 等状态。"""

    status: str
    query_embedding_model: str
    min_similarity: float
    chunks: list[KnowledgeRetrievedChunkItem]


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
