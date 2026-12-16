"""共享知识库管理 HTTP 接口；业务编排统一收敛在 services.knowledge。"""

from typing import Annotated

from fastapi import APIRouter, BackgroundTasks, File, Form, UploadFile, status

from app.schemas.common import MessageResponse
from app.schemas.knowledge import (
    KnowledgeActionOutput,
    KnowledgeAuditItem,
    KnowledgeAuditListOutput,
    KnowledgeChunkingParameters,
    KnowledgeChunkItem,
    KnowledgeDocumentDetailOutput,
    KnowledgeDocumentItem,
    KnowledgeDocumentListOutput,
    KnowledgeDocumentUpdateRequest,
    KnowledgeIngestDefaultsOutput,
    KnowledgeIngestPreviewOutput,
    KnowledgeIngestPreviewRequest,
    KnowledgePreviewChunkItem,
    KnowledgeRetrievalTestOutput,
    KnowledgeRetrievalTestRequest,
    KnowledgeRetrievedChunkItem,
    KnowledgeUploadOutput,
)
from app.services import knowledge as knowledge_service

router = APIRouter()
upload_files = File(..., description="Markdown/TXT/PDF/Word 文件")


def _document_item(document) -> KnowledgeDocumentItem:
    """把 store 文档结构转换为 API 响应。"""
    return KnowledgeDocumentItem.model_validate(document)


@router.get("/ingest-defaults", response_model=KnowledgeIngestDefaultsOutput)
async def get_ingest_defaults() -> KnowledgeIngestDefaultsOutput:
    """获取上传前默认入库参数。"""
    return await knowledge_service.get_ingest_defaults()


@router.put("/ingest-defaults", response_model=KnowledgeIngestDefaultsOutput)
async def save_ingest_defaults(
    req: KnowledgeIngestDefaultsOutput,
) -> KnowledgeIngestDefaultsOutput:
    """保存新文档默认参数，不重建已有文档。"""
    return await knowledge_service.save_ingest_defaults(req)


@router.get("/documents", response_model=KnowledgeDocumentListOutput)
async def list_documents() -> KnowledgeDocumentListOutput:
    """列出全部共享资料及索引状态。"""
    items, ready, failed = await knowledge_service.list_documents()
    return KnowledgeDocumentListOutput(
        items=[_document_item(item) for item in items],
        total=len(items),
        ready=ready,
        failed=failed,
    )


@router.post(
    "/documents/upload",
    response_model=KnowledgeUploadOutput,
    status_code=status.HTTP_202_ACCEPTED,
)
async def upload_documents(
    background_tasks: BackgroundTasks,
    files: list[UploadFile] = upload_files,
    chunk_size: Annotated[int | None, Form(ge=100, le=8000)] = None,
    chunk_overlap: Annotated[int | None, Form(ge=0, le=2000)] = None,
    min_chunk_chars: Annotated[int | None, Form(ge=0, le=2000)] = None,
    heading_level: Annotated[int | None, Form(ge=1, le=6)] = None,
    faq_mode: Annotated[bool | None, Form()] = None,
    contextual_enrichment: Annotated[bool | None, Form()] = None,
) -> KnowledgeUploadOutput:
    """批量上传并备份原件；表单参数覆盖本批文档的默认切分策略。"""
    overrides = {
        key: value
        for key, value in {
            "chunk_size": chunk_size,
            "chunk_overlap": chunk_overlap,
            "min_chunk_chars": min_chunk_chars,
            "heading_level": heading_level,
            "faq_mode": faq_mode,
            "contextual_enrichment": contextual_enrichment,
        }.items()
        if value is not None
    }
    params = None
    if overrides:
        defaults = await knowledge_service.get_ingest_defaults()
        params = KnowledgeChunkingParameters(
            **{
                key: getattr(defaults, key)
                for key in KnowledgeChunkingParameters.model_fields
            }
            | overrides
        )
    result = await knowledge_service.upload_documents(files, params)
    knowledge_service.schedule_upload_indexes(result, background_tasks)
    return KnowledgeUploadOutput(
        items=[_document_item(item) for item in result.documents],
        rejected=[
            {"filename": item.filename, "error": item.error}
            for item in result.rejected
        ],
        accepted=result.accepted,
    )


@router.get(
    "/documents/{document_id}", response_model=KnowledgeDocumentDetailOutput
)
async def get_document(document_id: int) -> KnowledgeDocumentDetailOutput:
    """查询原文、可编辑清洗稿和已索引片段。"""
    document, chunks = await knowledge_service.get_document_detail(document_id)
    return KnowledgeDocumentDetailOutput(
        **_document_item(document).model_dump(),
        raw_text=document.raw_text,
        cleaned_text=document.cleaned_text,
        chunks=[
            KnowledgeChunkItem(
                chunk_index=chunk.chunk_index,
                section=chunk.section,
                content=chunk.content,
            )
            for chunk in chunks
        ],
    )


@router.put(
    "/documents/{document_id}", response_model=KnowledgeDocumentItem
)
async def update_document(
    document_id: int,
    req: KnowledgeDocumentUpdateRequest,
    background_tasks: BackgroundTasks,
) -> KnowledgeDocumentItem:
    """保存人工校对后的标题和正文，并重新建立索引。"""
    document = await knowledge_service.update_document(document_id, req)
    background_tasks.add_task(knowledge_service.schedule_index, document_id)
    return _document_item(document)


@router.post(
    "/ingest-preview", response_model=KnowledgeIngestPreviewOutput
)
async def preview_ingest(req: KnowledgeIngestPreviewRequest):
    """对粘贴文本试跑切分，不写库、不消耗 Embedding。"""
    result = await knowledge_service.preview_document_ingest(None, req)
    chunks = [KnowledgePreviewChunkItem(**c) for c in result["chunks"]]
    return KnowledgeIngestPreviewOutput(**{**result, "chunks": chunks})


@router.post(
    "/documents/{document_id}/ingest-preview",
    response_model=KnowledgeIngestPreviewOutput,
)
async def preview_document_ingest(
    document_id: int, req: KnowledgeIngestPreviewRequest
):
    """使用文档当前清洗稿和临时参数预览切分。"""
    result = await knowledge_service.preview_document_ingest(document_id, req)
    chunks = [KnowledgePreviewChunkItem(**c) for c in result["chunks"]]
    return KnowledgeIngestPreviewOutput(**{**result, "chunks": chunks})


@router.post(
    "/documents/{document_id}/reload-source",
    response_model=KnowledgeActionOutput,
)
async def reload_document_source(
    document_id: int, background_tasks: BackgroundTasks
) -> KnowledgeActionOutput:
    """从数据库原始文件重新解析，覆盖清洗稿并按当前参数重建。"""
    document = await knowledge_service.reload_document_from_source(document_id)
    background_tasks.add_task(knowledge_service.schedule_index, document_id)
    return KnowledgeActionOutput(
        message="已从源文件重新解析并加入索引队列",
        document=_document_item(document),
    )


@router.post(
    "/documents/{document_id}/retry", response_model=KnowledgeActionOutput
)
async def retry_document(
    document_id: int, background_tasks: BackgroundTasks
) -> KnowledgeActionOutput:
    """重新切分并向量化失败或卡住的文档。"""
    document = await knowledge_service.retry_document(document_id)
    background_tasks.add_task(knowledge_service.schedule_index, document_id)
    return KnowledgeActionOutput(
        message="已加入索引队列", document=_document_item(document)
    )


@router.delete(
    "/documents/{document_id}", response_model=MessageResponse
)
async def delete_document(document_id: int) -> MessageResponse:
    """删除文档及其全部向量片段。"""
    await knowledge_service.delete_document(document_id)
    return MessageResponse(message="文档及索引已删除")


@router.get("/audit-logs", response_model=KnowledgeAuditListOutput)
async def list_audit_logs(limit: int = 50) -> KnowledgeAuditListOutput:
    """查看最近上传、校对、重试和删除记录。"""
    logs = await knowledge_service.list_audit_logs(limit)
    return KnowledgeAuditListOutput(
        items=[
            KnowledgeAuditItem(
                action=row.action,
                document_id=row.document_id,
                document_path=row.document_path,
                actor=row.actor,
                detail=row.detail or "",
                created_at=row.created_at,
            )
            for row in logs
        ]
    )


@router.post("/retrieve-test", response_model=KnowledgeRetrievalTestOutput)
async def test_retrieval(
    req: KnowledgeRetrievalTestRequest,
) -> KnowledgeRetrievalTestOutput:
    """用真实问题测试召回分数、来源和阈值。"""
    result, threshold, model = await knowledge_service.test_retrieval(req)
    return KnowledgeRetrievalTestOutput(
        status=result.status.value,
        query_embedding_model=model,
        min_similarity=threshold,
        chunks=[
            KnowledgeRetrievedChunkItem(
                content=chunk.content,
                score=chunk.score,
                source=chunk.source,
                document_path=chunk.document_path,
                section=chunk.section,
                chunk_index=chunk.chunk_index,
                document_id=chunk.document_id,
                document_title=chunk.document_title,
                rrf_score=chunk.rrf_score,
                rerank_score=chunk.rerank_score,
                match_type=chunk.match_type,
            )
            for chunk in result.chunks
        ],
    )
