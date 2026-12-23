"""共享知识库管理 HTTP 接口；业务编排统一收敛在 services.knowledge。"""

from typing import Annotated

from fastapi import APIRouter, BackgroundTasks, File, Form, UploadFile, status

from app.schemas.common import MessageResponse
from app.schemas.knowledge import (
    KnowledgeActionOutput,
    KnowledgeAuditItem,
    KnowledgeAuditListOutput,
    KnowledgeBaseCreateRequest,
    KnowledgeBaseItem,
    KnowledgeBaseListOutput,
    KnowledgeBaseUpdateRequest,
    KnowledgeBindingOutput,
    KnowledgeBindingRequest,
    KnowledgeChunkingParameters,
    KnowledgeChunkItem,
    KnowledgeDocumentDetailOutput,
    KnowledgeDocumentItem,
    KnowledgeDocumentListOutput,
    KnowledgeDocumentMetadataUpdateRequest,
    KnowledgeDocumentUpdateRequest,
    KnowledgeIngestDefaultsOutput,
    KnowledgeIngestPreviewOutput,
    KnowledgeIngestPreviewRequest,
    KnowledgePreviewChunkItem,
    KnowledgeRAGSettings,
    KnowledgeRetrievalPipelineOutput,
    KnowledgeRetrievalTestOutput,
    KnowledgeRetrievalTestRequest,
    KnowledgeRetrievedChunkItem,
    KnowledgeRuntimeInfo,
    KnowledgeUploadOutput,
)
from app.services import knowledge as knowledge_service

router = APIRouter()
upload_files = File(..., description="Markdown/TXT/PDF/Word 文件")


def _document_item(document) -> KnowledgeDocumentItem:
    """把 store 文档结构转换为 API 响应。"""
    return KnowledgeDocumentItem.model_validate(document)


@router.get("/bases", response_model=KnowledgeBaseListOutput)
async def list_knowledge_bases(user_id: str = "") -> KnowledgeBaseListOutput:
    """列出当前用户拥有及其他用户公开的知识库。"""
    items = await knowledge_service.list_knowledge_bases(user_id)
    return KnowledgeBaseListOutput(
        items=[KnowledgeBaseItem.model_validate(item) for item in items]
    )


@router.post("/bases", response_model=KnowledgeBaseItem, status_code=201)
async def create_knowledge_base(
    req: KnowledgeBaseCreateRequest, user_id: str = ""
) -> KnowledgeBaseItem:
    """创建归当前用户所有的私有或公开知识库。"""
    item = await knowledge_service.create_knowledge_base(user_id, req)
    return KnowledgeBaseItem.model_validate(item)


@router.patch("/bases/{knowledge_base_id}", response_model=KnowledgeBaseItem)
async def update_knowledge_base(
    knowledge_base_id: int,
    req: KnowledgeBaseUpdateRequest,
    user_id: str = "",
) -> KnowledgeBaseItem:
    """仅所有者可修改名称、公开范围和启停状态。"""
    item = await knowledge_service.update_knowledge_base(
        knowledge_base_id, user_id, req
    )
    return KnowledgeBaseItem.model_validate(item)


@router.delete("/bases/{knowledge_base_id}", response_model=MessageResponse)
async def delete_knowledge_base(
    knowledge_base_id: int, user_id: str = ""
) -> MessageResponse:
    """仅所有者删除整个知识库及其文档、向量和全部绑定。"""
    count = await knowledge_service.delete_knowledge_base(
        knowledge_base_id, user_id
    )
    return MessageResponse(message=f"知识库已删除，同时清理 {count} 份文档")


@router.put(
    "/sessions/{session_id}/knowledge-bases",
    response_model=KnowledgeBindingOutput,
)
async def bind_session_knowledge_bases(
    session_id: str, req: KnowledgeBindingRequest, user_id: str = ""
) -> KnowledgeBindingOutput:
    """整体替换会话的多库绑定；空列表表示不检索知识库。"""
    ids = await knowledge_service.bind_session_knowledge_bases(
        session_id, user_id, req.knowledge_base_ids
    )
    return KnowledgeBindingOutput(knowledge_base_ids=ids)


@router.get(
    "/sessions/{session_id}/knowledge-bases",
    response_model=KnowledgeBindingOutput,
)
async def get_session_knowledge_bases(
    session_id: str, user_id: str = ""
) -> KnowledgeBindingOutput:
    """读取会话显式绑定或 Agent 默认绑定。"""
    ids = await knowledge_service.get_session_knowledge_binding(session_id, user_id)
    return KnowledgeBindingOutput(knowledge_base_ids=ids)


@router.get(
    "/agents/{agent_id}/knowledge-bases",
    response_model=KnowledgeBindingOutput,
)
async def get_agent_knowledge_bases(
    agent_id: str, user_id: str = ""
) -> KnowledgeBindingOutput:
    """读取当前用户的 Agent 默认多库绑定。"""
    actor = knowledge_service.actor_user_id(user_id)
    ids = await knowledge_service.get_store().list_agent_knowledge_base_ids(
        actor, agent_id
    )
    return KnowledgeBindingOutput(knowledge_base_ids=ids)


@router.put(
    "/agents/{agent_id}/knowledge-bases",
    response_model=KnowledgeBindingOutput,
)
async def bind_agent_knowledge_bases(
    agent_id: str, req: KnowledgeBindingRequest, user_id: str = ""
) -> KnowledgeBindingOutput:
    """设置当前用户的 Agent 多库默认绑定。"""
    ids = await knowledge_service.bind_agent_knowledge_bases(
        agent_id, user_id, req.knowledge_base_ids
    )
    return KnowledgeBindingOutput(knowledge_base_ids=ids)


@router.get("/ingest-defaults", response_model=KnowledgeIngestDefaultsOutput)
async def get_ingest_defaults(user_id: str = "") -> KnowledgeIngestDefaultsOutput:
    """获取当前用户上传前默认入库参数。"""
    return await knowledge_service.get_ingest_defaults(user_id)


@router.put("/ingest-defaults", response_model=KnowledgeIngestDefaultsOutput)
async def save_ingest_defaults(
    req: KnowledgeIngestDefaultsOutput, user_id: str = ""
) -> KnowledgeIngestDefaultsOutput:
    """保存当前用户的新文档默认参数，不重建已有文档。"""
    return await knowledge_service.save_ingest_defaults(req, user_id)


@router.get("/rag-settings", response_model=KnowledgeRAGSettings)
async def get_rag_settings(user_id: str = "") -> KnowledgeRAGSettings:
    """读取当前用户的召回、融合、rerank、图谱和上传策略。"""
    return await knowledge_service.get_rag_settings(user_id)


@router.put("/rag-settings", response_model=KnowledgeRAGSettings)
async def save_rag_settings(
    req: KnowledgeRAGSettings, user_id: str = ""
) -> KnowledgeRAGSettings:
    """保存当前用户的 RAG 策略，后续检索立即生效。"""
    return await knowledge_service.save_rag_settings(req, user_id)


@router.get("/runtime-info", response_model=KnowledgeRuntimeInfo)
async def get_runtime_info() -> KnowledgeRuntimeInfo:
    """查看 Embedding 模型与维度，不暴露密钥和连接串。"""
    return await knowledge_service.get_runtime_info()


@router.get("/documents", response_model=KnowledgeDocumentListOutput)
async def list_documents(
    user_id: str = "", knowledge_base_id: int | None = None
) -> KnowledgeDocumentListOutput:
    """列出当前用户可见资料及索引状态，可按知识库过滤。"""
    items, ready, failed = await knowledge_service.list_documents(
        user_id, knowledge_base_id
    )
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
    knowledge_base_id: Annotated[int | None, Form()] = None,
    user_id: str = "",
    chunk_size: Annotated[int | None, Form(ge=100, le=8000)] = None,
    chunk_overlap: Annotated[int | None, Form(ge=0, le=2000)] = None,
    min_chunk_chars: Annotated[int | None, Form(ge=0, le=2000)] = None,
    heading_level: Annotated[int | None, Form(ge=1, le=6)] = None,
    faq_mode: Annotated[bool | None, Form()] = None,
    contextual_enrichment: Annotated[bool | None, Form()] = None,
) -> KnowledgeUploadOutput:
    """批量上传并备份原件；表单参数覆盖本批文档的默认切分策略。"""
    actor = knowledge_service.actor_user_id(user_id)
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
        defaults = await knowledge_service.get_ingest_defaults(actor)
        params = KnowledgeChunkingParameters(
            **{
                key: getattr(defaults, key)
                for key in KnowledgeChunkingParameters.model_fields
            }
            | overrides
        )
    kb_id = await knowledge_service.resolve_managed_knowledge_base_id(
        knowledge_base_id, actor
    )
    result = await knowledge_service.upload_documents(
        files, params, knowledge_base_id=kb_id
    )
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
async def get_document(
    document_id: int, user_id: str = ""
) -> KnowledgeDocumentDetailOutput:
    """查询有权查看的原文、清洗稿和已索引片段。"""
    document, chunks = await knowledge_service.get_document_detail(
        document_id, user_id
    )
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
    user_id: str = "",
) -> KnowledgeDocumentItem:
    """所有者保存人工校对后的标题和正文，并重新建立索引。"""
    document = await knowledge_service.update_document(document_id, req, user_id)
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
    document_id: int, req: KnowledgeIngestPreviewRequest, user_id: str = ""
):
    """使用文档当前清洗稿和临时参数预览切分。"""
    result = await knowledge_service.preview_document_ingest(
        document_id, req, user_id
    )
    chunks = [KnowledgePreviewChunkItem(**c) for c in result["chunks"]]
    return KnowledgeIngestPreviewOutput(**{**result, "chunks": chunks})


@router.post(
    "/documents/{document_id}/reload-source",
    response_model=KnowledgeActionOutput,
)
async def reload_document_source(
    document_id: int, background_tasks: BackgroundTasks, user_id: str = ""
) -> KnowledgeActionOutput:
    """所有者从数据库原始文件重新解析并重建。"""
    document = await knowledge_service.reload_document_from_source(
        document_id, user_id
    )
    background_tasks.add_task(knowledge_service.schedule_index, document_id)
    return KnowledgeActionOutput(
        message="已从源文件重新解析并加入索引队列",
        document=_document_item(document),
    )


@router.patch(
    "/documents/{document_id}/metadata", response_model=KnowledgeDocumentItem
)
async def update_document_metadata(
    document_id: int,
    req: KnowledgeDocumentMetadataUpdateRequest,
    user_id: str = "",
) -> KnowledgeDocumentItem:
    """更新版本/平台/审核来源；不会重新切分或向量化。"""
    return await knowledge_service.update_document_metadata(
        document_id, req, user_id
    )


@router.post(
    "/documents/{document_id}/retry", response_model=KnowledgeActionOutput
)
async def retry_document(
    document_id: int, background_tasks: BackgroundTasks, user_id: str = ""
) -> KnowledgeActionOutput:
    """所有者重新切分并向量化失败或卡住的文档。"""
    document = await knowledge_service.retry_document(document_id, user_id)
    background_tasks.add_task(knowledge_service.schedule_index, document_id)
    return KnowledgeActionOutput(
        message="已加入索引队列", document=_document_item(document)
    )


@router.delete(
    "/documents/{document_id}", response_model=MessageResponse
)
async def delete_document(document_id: int, user_id: str = "") -> MessageResponse:
    """所有者删除文档及其全部向量片段。"""
    await knowledge_service.delete_document(document_id, user_id)
    return MessageResponse(message="文档及索引已删除")


@router.get("/audit-logs", response_model=KnowledgeAuditListOutput)
async def list_audit_logs(
    limit: int = 50, user_id: str = "", knowledge_base_id: int | None = None
) -> KnowledgeAuditListOutput:
    """查看当前用户拥有知识库的最近管理记录。"""
    logs = await knowledge_service.list_audit_logs(
        limit, user_id, knowledge_base_id
    )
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
    req: KnowledgeRetrievalTestRequest, user_id: str = ""
) -> KnowledgeRetrievalTestOutput:
    """在指定或全部可见知识库中测试召回分数、来源和阈值。"""
    result, threshold, top_k, model = await knowledge_service.test_retrieval(
        req, user_id
    )
    return KnowledgeRetrievalTestOutput(
        status=result.status.value,
        query_embedding_model=model,
        min_similarity=threshold,
        top_k=top_k,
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
                knowledge_base_id=chunk.knowledge_base_id,
                knowledge_base_name=chunk.knowledge_base_name,
                domain_type=chunk.domain_type,
                game_version=chunk.game_version,
                game_platform=chunk.game_platform,
                published_at=chunk.published_at,
                medical_source=chunk.medical_source,
                medical_reviewer=chunk.medical_reviewer,
                medical_reviewed_at=chunk.medical_reviewed_at,
                rrf_score=chunk.rrf_score,
                rerank_score=chunk.rerank_score,
                match_type=chunk.match_type,
                graph_score=chunk.graph_score,
                recall_channels=list(chunk.recall_channels),
            )
            for chunk in result.chunks
        ],
        pipeline=KnowledgeRetrievalPipelineOutput(
            **result.pipeline.__dict__
        ),
    )
