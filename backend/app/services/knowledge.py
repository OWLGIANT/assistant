"""知识库管理编排：上传解析、后台索引、人工校对、删除和检索测试"""

import asyncio
import contextlib
import hashlib
from dataclasses import dataclass

from fastapi import BackgroundTasks, HTTPException, UploadFile, status

from app.core.config import get_settings
from app.core.logging import get_logger
from app.llm.embedding import get_embedding_client
from app.rag import retrieve_knowledge
from app.rag.indexing import index_document_by_id
from app.rag.parsing import parse_document
from app.schemas.knowledge import (
    KnowledgeDocumentUpdateRequest,
    KnowledgeRetrievalTestRequest,
)
from app.services.user import get_store
from app.store.knowledge import (
    KnowledgeDocumentStatus,
    KnowledgeDocumentSummary,
)
from app.store.knowledge_base import KnowledgeBaseVisibility

logger = get_logger(__name__)

# 单进程部署内跟踪索引任务，删除文档时可取消；重启后非 ready 可手动重试。
_index_tasks: dict[int, asyncio.Task] = {}


@dataclass(frozen=True)
class UploadRejection:
    """未通过上传解析的文件及原因。"""

    filename: str
    error: str


@dataclass(frozen=True)
class UploadResult:
    """批量上传的受理结果。"""

    documents: list[KnowledgeDocumentSummary]
    rejected: list[UploadRejection]

    @property
    def accepted(self) -> int:
        return len(self.documents)


async def _audit(action: str, *, document=None, detail: str = "") -> None:
    """审计失败只记录日志，不影响上传或索引主流程。"""
    try:
        await get_store().add_knowledge_audit(
            action=action,
            knowledge_base_id=getattr(document, "knowledge_base_id", 0),
            document_id=getattr(document, "id", 0),
            document_path=getattr(document, "path", ""),
            detail=detail,
        )
    except Exception:
        logger.info("知识库审计写入失败 action=%s", action, exc_info=True)


def _document_or_404(document: KnowledgeDocumentSummary | None):
    """统一文档不存在错误。"""
    if document is None:
        raise HTTPException(
            status_code=status.HTTP_404_NOT_FOUND, detail="知识文档不存在"
        )
    return document


def _safe_filename(filename: str) -> str:
    """只保留文件名，避免客户端路径覆盖其他目录或文档键。"""
    from pathlib import PurePath

    name = PurePath(filename or "untitled").name
    return name[:512] or "untitled"


async def schedule_index(document_id: int) -> None:
    """在响应后的后台任务中索引，并保留任务引用供删除时取消。"""
    previous = _index_tasks.pop(document_id, None)
    if previous is not None and not previous.done():
        previous.cancel()
        with contextlib.suppress(asyncio.CancelledError):
            await previous

    async def run() -> None:
        try:
            await index_document_by_id(document_id, store=get_store())
        except asyncio.CancelledError:
            logger.info("知识库后台索引已取消 id=%s", document_id)
            raise
        except Exception:
            # 具体原因已由索引器写入文档，后台任务不能产生未处理异常。
            pass
        finally:
            current = asyncio.current_task()
            if _index_tasks.get(document_id) is current:
                _index_tasks.pop(document_id, None)

    task = asyncio.create_task(run(), name=f"knowledge-index-{document_id}")
    _index_tasks[document_id] = task
    # FastAPI 会等待 BackgroundTasks；这里只等待任务结束，异常已在 run 内收敛。
    with contextlib.suppress(asyncio.CancelledError):
        await task


async def get_rag_settings(user_id: str = ""):
    """读取当前用户的完整 RAG 策略，未保存字段沿用环境默认值。"""
    actor = actor_user_id(user_id)
    return await get_store().get_retrieval_settings(actor)


async def save_rag_settings(req, user_id: str = ""):
    """保存当前用户的 RAG 策略；下一次检索立即读取新值。"""
    actor = actor_user_id(user_id)
    values = req.model_dump()
    rerank_base_url = values["rerank_base_url"].strip()
    if rerank_base_url:
        from urllib.parse import urlparse

        parsed = urlparse(rerank_base_url)
        if parsed.scheme not in {"http", "https"} or not parsed.netloc:
            raise HTTPException(
                status_code=status.HTTP_422_UNPROCESSABLE_CONTENT,
                detail="Rerank 地址必须是有效的 http(s) URL",
            )
    values["rerank_base_url"] = rerank_base_url.rstrip("/")
    values["rerank_model"] = values["rerank_model"].strip()
    if values["rerank_enabled"] and not values["rerank_model"]:
        raise HTTPException(
            status_code=status.HTTP_422_UNPROCESSABLE_CONTENT,
            detail="启用 rerank 时必须填写模型名",
        )
    await get_store().save_ingest_defaults(values, actor)
    return await get_store().get_retrieval_settings(actor)


async def get_runtime_info():
    """返回 Embedding 配置状态，帮助区分检索问题和索引模型问题。"""
    settings = get_settings()
    client = get_embedding_client()
    return {
        "embedding_configured": client.is_configured,
        "embedding_model": client.model,
        "embedding_dimensions": settings.embedding_dimensions,
    }


def _parameter_values(params) -> dict:
    """提取可持久化的文档级参数。"""
    return {
        "chunk_size": params.chunk_size,
        "chunk_overlap": params.chunk_overlap,
        "min_chunk_chars": params.min_chunk_chars,
        "heading_level": params.heading_level,
        "faq_mode": params.faq_mode,
        "contextual_enrichment": params.contextual_enrichment,
    }


def validate_chunking_parameters(params) -> None:
    """统一校验预览、上传和保存时的参数关系。"""
    if params.chunk_overlap >= params.chunk_size:
        raise HTTPException(
            status_code=status.HTTP_422_UNPROCESSABLE_CONTENT,
            detail="片段重叠必须小于切分大小",
        )
    if params.min_chunk_chars > params.chunk_size:
        raise HTTPException(
            status_code=status.HTTP_422_UNPROCESSABLE_CONTENT,
            detail="最小段落边界不能大于切分大小",
        )


async def get_ingest_defaults(user_id: str = ""):
    """读取当前用户的上传默认参数。"""
    return await get_store().get_ingest_defaults(actor_user_id(user_id))


async def save_ingest_defaults(req, user_id: str = ""):
    """保存当前用户后续新文档默认参数。"""
    validate_chunking_parameters(req)
    actor = actor_user_id(user_id)
    return await get_store().save_ingest_defaults(
        _parameter_values(req), actor
    )


def actor_user_id(user_id: str = "") -> str:
    """开发环境兼容旧的本地单用户；生产环境缺少用户标识时拒绝管理操作。"""
    normalized = user_id.strip()
    if normalized:
        return normalized
    if get_settings().app_env != "production":
        return "local"
    raise HTTPException(
        status_code=status.HTTP_401_UNAUTHORIZED,
        detail="缺少用户身份",
    )


async def list_knowledge_bases(user_id: str):
    """列出我拥有和其他用户公开的知识库。"""
    return await get_store().list_visible_knowledge_bases(actor_user_id(user_id))


async def create_knowledge_base(user_id: str, req):
    """创建当前用户拥有的知识库，名称在本人范围内不可重复。"""
    owner_id = actor_user_id(user_id)
    name = req.name.strip()
    if not name:
        raise HTTPException(status_code=422, detail="知识库名称不能为空")
    existing = await get_store().list_visible_knowledge_bases(owner_id)
    if any(item.is_owner and item.name == name for item in existing):
        raise HTTPException(status_code=409, detail="已有同名知识库")
    return await get_store().create_knowledge_base(
        owner_id=owner_id,
        name=name,
        description=req.description.strip(),
        visibility=req.visibility,
        enabled=req.enabled,
        domain_type=req.domain_type,
    )


async def get_viewable_knowledge_base(knowledge_base_id: int, user_id: str):
    """返回可查看的库；不存在和无权访问统一 404，避免探测他人库。"""
    actor = actor_user_id(user_id)
    base = await get_store().get_knowledge_base(knowledge_base_id, actor)
    if base is None or not (
        base.owner_id == actor
        or base.visibility == KnowledgeBaseVisibility.PUBLIC
    ):
        raise HTTPException(status_code=404, detail="知识库不存在")
    return base


async def get_owned_knowledge_base(knowledge_base_id: int, user_id: str):
    """仅所有者可修改库、上传文档或管理资料。"""
    base = await get_viewable_knowledge_base(knowledge_base_id, user_id)
    if not base.is_owner:
        raise HTTPException(status_code=404, detail="知识库不存在")
    return base


async def update_knowledge_base(knowledge_base_id: int, user_id: str, req):
    """局部更新名称、说明、公开范围或启停状态。"""
    await get_owned_knowledge_base(knowledge_base_id, user_id)
    values = req.model_dump(exclude_unset=True)
    if "name" in values:
        values["name"] = values["name"].strip()
        if not values["name"]:
            raise HTTPException(status_code=422, detail="知识库名称不能为空")
    updated = await get_store().update_knowledge_base(knowledge_base_id, **values)
    if updated is None:
        raise HTTPException(status_code=404, detail="知识库不存在")
    return updated


async def delete_knowledge_base(knowledge_base_id: int, user_id: str) -> int:
    """所有者删除整个知识库；先取消该库所有文档的后台索引任务。"""
    base = await get_owned_knowledge_base(knowledge_base_id, user_id)
    store = get_store()
    documents = await store.list_knowledge_documents(
        knowledge_base_id=knowledge_base_id
    )
    for document in documents:
        task = _index_tasks.pop(document.id, None)
        if task is not None and not task.done():
            task.cancel()
            with contextlib.suppress(asyncio.CancelledError):
                await task
    deleted = await store.delete_knowledge_base(knowledge_base_id)
    if not deleted:
        raise HTTPException(status_code=404, detail="知识库不存在")
    logger.info(
        "知识库已删除 id=%s owner=%s name=%s documents=%s",
        knowledge_base_id,
        base.owner_id,
        base.name,
        len(documents),
    )
    return len(documents)


async def resolve_managed_knowledge_base_id(
    knowledge_base_id: int | None, user_id: str
) -> int:
    """上传等操作未指定库时使用当前用户第一个库，没有则创建默认私有库。"""
    actor = actor_user_id(user_id)
    if knowledge_base_id is not None:
        return (await get_owned_knowledge_base(knowledge_base_id, actor)).id
    bases = await get_store().list_visible_knowledge_bases(actor)
    owned = next((item for item in bases if item.is_owner), None)
    if owned is not None:
        return owned.id
    return await get_store().ensure_default_knowledge_base(actor)


async def validate_binding_ids(
    user_id: str, knowledge_base_ids: list[int]
) -> list[int]:
    """绑定只能选择自己的私有/公开库或他人的公开库；停用库允许配置。"""
    actor = actor_user_id(user_id)
    ids = list(dict.fromkeys(knowledge_base_ids))
    visible = await get_store().list_visible_knowledge_bases(actor)
    allowed = {item.id for item in visible}
    if any(kb_id not in allowed for kb_id in ids):
        raise HTTPException(status_code=404, detail="包含不可用的知识库")
    return ids


async def bind_session_knowledge_bases(
    session_id: str, user_id: str, knowledge_base_ids: list[int]
) -> list[int]:
    """校验会话归属后整体替换多库绑定，包括显式空绑定。"""
    actor = actor_user_id(user_id)
    session = await get_store().get_chat_session(session_id, user_id=actor)
    if session is None:
        raise HTTPException(status_code=404, detail="会话不存在")
    ids = await validate_binding_ids(actor, knowledge_base_ids)
    await get_store().set_session_knowledge_bases(session_id, ids)
    return ids


async def get_session_knowledge_binding(session_id: str, user_id: str) -> list[int]:
    """读取会话绑定；未显式配置时返回 Agent 默认值。"""
    actor = actor_user_id(user_id)
    session = await get_store().get_chat_session(session_id, user_id=actor)
    if session is None:
        raise HTTPException(status_code=404, detail="会话不存在")
    if session.knowledge_bases_configured:
        return await get_store().list_session_knowledge_base_ids(session_id)
    return await get_store().list_agent_knowledge_base_ids(actor, "llm")


async def bind_agent_knowledge_bases(
    agent_id: str, user_id: str, knowledge_base_ids: list[int]
) -> list[int]:
    """保存当前用户的 Agent 多库默认绑定。"""
    actor = actor_user_id(user_id)
    ids = await validate_binding_ids(actor, knowledge_base_ids)
    await get_store().set_agent_knowledge_bases(actor, agent_id, ids)
    return ids


async def upload_documents(
    files: list[UploadFile], params=None, *, knowledge_base_id: int
) -> UploadResult:
    """逐个读取、解析并备份原始文件；单文件失败不影响同批其他文件。"""
    store = get_store()
    owner_id = getattr(
        await store.get_knowledge_base(knowledge_base_id), "owner_id", "local"
    )
    rag_settings = await store.get_retrieval_settings(owner_id)
    max_bytes = rag_settings.max_upload_mb * 1024 * 1024
    defaults = await store.get_ingest_defaults(owner_id)
    parameter_source = params or defaults
    validate_chunking_parameters(parameter_source)
    parameters = _parameter_values(parameter_source)
    documents: list[KnowledgeDocumentSummary] = []
    rejected: list[UploadRejection] = []

    for upload in files:
        filename = _safe_filename(upload.filename or "")
        try:
            content = await upload.read(max_bytes + 1)
            if len(content) > max_bytes:
                raise ValueError(
                    f"文件超过 {rag_settings.max_upload_mb}MB 上限"
                )
            parsed = await asyncio.to_thread(parse_document, filename, content)
            document_id = await store.upsert_knowledge_document(
                knowledge_base_id=knowledge_base_id,
                path=filename,
                title=parsed.title,
                source_format=parsed.source_format,
                content_hash=hashlib.sha256(content).hexdigest(),
                raw_text=parsed.raw_text,
                cleaned_text=parsed.cleaned_text,
                embedding_model=get_embedding_client().model,
                source_content=content,
                parameters=parameters,
            )
            document = await store.get_knowledge_document_summary(document_id)
            document = _document_or_404(document)
            documents.append(document)
            await _audit("upload", document=document, detail="文件已解析并加入索引队列")
        except Exception as exc:
            logger.info("知识库上传解析失败 filename=%s", filename, exc_info=True)
            rejected.append(
                UploadRejection(
                    filename=filename,
                    error=str(exc)[:500] or type(exc).__name__,
                )
            )
        finally:
            await upload.close()
    return UploadResult(documents=documents, rejected=rejected)


def schedule_upload_indexes(
    result: UploadResult, background_tasks: BackgroundTasks
) -> None:
    """用 FastAPI 后台任务在响应后触发索引；测试中可同步执行。"""
    for document in result.documents:
        background_tasks.add_task(schedule_index, document.id)


async def list_documents(
    user_id: str, knowledge_base_id: int | None = None
) -> tuple[list[KnowledgeDocumentSummary], int, int]:
    """返回当前用户可见文档；指定库时校验查看权限。"""
    actor = actor_user_id(user_id)
    if knowledge_base_id is not None:
        await get_viewable_knowledge_base(knowledge_base_id, actor)
    items = await get_store().list_knowledge_documents(
        knowledge_base_id=knowledge_base_id,
        user_id=actor,
    )
    ready = sum(
        item.status == KnowledgeDocumentStatus.READY for item in items
    )
    failed = sum(
        item.status == KnowledgeDocumentStatus.FAILED for item in items
    )
    return items, ready, failed


async def get_document_detail(document_id: int, user_id: str = ""):
    """返回有权查看的文档原文、校对稿和当前片段。"""
    actor = actor_user_id(user_id)
    document = _document_or_404(
        await get_store().get_knowledge_document_detail(
            document_id, user_id=actor
        )
    )
    chunks = await get_store().list_knowledge_chunks(document_id)
    return document, chunks


async def update_document(
    document_id: int, req: KnowledgeDocumentUpdateRequest, user_id: str = ""
) -> KnowledgeDocumentSummary:
    """仅所有者可保存人工校对内容并排队重建。"""
    actor = actor_user_id(user_id)
    _document_or_404(
        await get_store().get_knowledge_document_summary(
            document_id, user_id=actor, owned_only=True
        )
    )
    store = get_store()
    cleaned_text = req.cleaned_text.strip()
    if not cleaned_text:
        raise HTTPException(
            status_code=status.HTTP_422_UNPROCESSABLE_CONTENT,
            detail="清洗正文不能为空白",
        )
    if req.chunk_overlap >= req.chunk_size:
        raise HTTPException(
            status_code=status.HTTP_422_UNPROCESSABLE_CONTENT,
            detail="片段重叠必须小于切分大小",
        )
    if req.min_chunk_chars > req.chunk_size:
        raise HTTPException(
            status_code=status.HTTP_422_UNPROCESSABLE_CONTENT,
            detail="最小段落边界不能大于切分大小",
        )
    updated = await store.update_knowledge_document_content(
        document_id,
        title=req.title.strip(),
        cleaned_text=cleaned_text,
        chunk_size=req.chunk_size,
        chunk_overlap=req.chunk_overlap,
        min_chunk_chars=req.min_chunk_chars,
        heading_level=req.heading_level,
        faq_mode=req.faq_mode,
        contextual_enrichment=req.contextual_enrichment,
    )
    if not updated:
        raise HTTPException(
            status_code=status.HTTP_404_NOT_FOUND, detail="知识文档不存在"
        )
    document = _document_or_404(
        await store.get_knowledge_document_summary(document_id)
    )
    await _audit("update", document=document, detail="保存人工校对稿并重新索引")
    return document


async def update_document_metadata(document_id: int, req, user_id: str = ""):
    """仅所有者可更新版本、平台和医疗审核来源，不触发重新索引。"""
    actor = actor_user_id(user_id)
    store = get_store()
    _document_or_404(
        await store.get_knowledge_document_summary(
            document_id, user_id=actor, owned_only=True
        )
    )
    values = {
        key: value.isoformat() if hasattr(value, "isoformat") else value
        for key, value in req.model_dump(exclude_unset=True).items()
    }
    if not await store.update_knowledge_document_metadata(document_id, values):
        raise HTTPException(status_code=404, detail="知识文档不存在")
    document = await store.get_knowledge_document_summary(document_id)
    return _document_or_404(document)


def preview_chunks(text: str, params) -> dict:
    """只执行切分与统计，不写库、不调用 Embedding。"""
    from app.rag.chunking import chunk_document

    if params.chunk_overlap >= params.chunk_size:
        raise HTTPException(
            status_code=status.HTTP_422_UNPROCESSABLE_CONTENT,
            detail="片段重叠必须小于切分大小",
        )
    if params.min_chunk_chars > params.chunk_size:
        raise HTTPException(
            status_code=status.HTTP_422_UNPROCESSABLE_CONTENT,
            detail="最小段落边界不能大于切分大小",
        )
    pieces = chunk_document(
        text,
        chunk_size=params.chunk_size,
        overlap=params.chunk_overlap,
        min_boundary_chars=params.min_chunk_chars,
        heading_level=params.heading_level,
        faq_mode=params.faq_mode,
    )
    lengths = [len(piece.content) for piece in pieces]
    average = sum(lengths) / len(lengths) if lengths else 0.0
    warnings: list[str] = []
    if not pieces:
        warnings.append("没有切出有效片段，请检查正文是否为空或标题层级是否过浅。")
    if any(length > params.chunk_size * 1.25 for length in lengths):
        warnings.append(
            "存在明显超过目标大小的片段，可能是 FAQ 问答块或超长段落未被再次切断。"
        )
    short_count = sum(
        length < max(40, params.min_chunk_chars // 2) for length in lengths
    )
    if short_count:
        warnings.append(
            f"{short_count} 个片段过短，语义可能不完整；"
            "可提高聚合能力或检查标题/空行。"
        )
    if params.chunk_overlap / params.chunk_size > 0.25:
        warnings.append(
            "重叠超过 25% 会增加片段数量和重复内容，通常先从 10%～20% 评测。"
        )
    if (
        params.faq_mode
        and len(pieces) <= 1
        and "？" not in text
        and "问：" not in text
    ):
        warnings.append(
            "FAQ 模式未识别到明显问题，建议改回通用模式或使用“问：/答：”格式。"
        )
    return {
        "chunk_count": len(pieces),
        "average_chars": round(average, 1),
        "max_chars": max(lengths, default=0),
        "overlap_ratio": round(params.chunk_overlap / params.chunk_size, 3),
        "warnings": warnings,
        "chunks": [
            {
                "index": index,
                "section": piece.section,
                "content": piece.content,
                "char_count": len(piece.content),
            }
            for index, piece in enumerate(pieces)
        ],
    }


async def preview_document_ingest(
    document_id: int | None, req, user_id: str = ""
):
    """使用请求中的临时参数试跑；读取已有文档时校验查看权限。"""
    text = req.text or ""
    if document_id is not None:
        document = _document_or_404(
            await get_store().get_knowledge_document_detail(
                document_id, user_id=actor_user_id(user_id)
            )
        )
        text = req.text if req.text is not None else document.cleaned_text
    if not text.strip():
        raise HTTPException(
            status_code=status.HTTP_422_UNPROCESSABLE_CONTENT,
            detail="预览正文不能为空",
        )
    return preview_chunks(text, req)


async def reload_document_from_source(
    document_id: int, user_id: str = ""
) -> KnowledgeDocumentSummary:
    """仅所有者可从原始文件重新解析并覆盖清洗稿。"""
    store = get_store()
    actor = actor_user_id(user_id)
    document = _document_or_404(
        await store.get_knowledge_document_summary(
            document_id, user_id=actor, owned_only=True
        )
    )
    content = await store.get_knowledge_source_content(document_id)
    if content is None:
        raise HTTPException(
            status_code=status.HTTP_409_CONFLICT,
            detail="该旧文档没有原始文件备份，只能使用当前清洗稿重新索引",
        )
    parsed = await asyncio.to_thread(parse_document, document.path, content)
    await store.replace_knowledge_parsed_text(
        document_id,
        title=parsed.title,
        raw_text=parsed.raw_text,
        cleaned_text=parsed.cleaned_text,
    )
    updated = _document_or_404(
        await store.get_knowledge_document_summary(document_id)
    )
    await _audit(
        "reload_source",
        document=updated,
        detail="从数据库原始文件重新解析，清洗稿已恢复为原件解析结果",
    )
    return updated


async def retry_document(
    document_id: int, user_id: str = ""
) -> KnowledgeDocumentSummary:
    """仅所有者可将失败或卡住的文档重新排队。"""
    store = get_store()
    actor = actor_user_id(user_id)
    _document_or_404(
        await store.get_knowledge_document_summary(
            document_id, user_id=actor, owned_only=True
        )
    )
    await store.set_knowledge_document_status(
        document_id, KnowledgeDocumentStatus.QUEUED
    )
    document = _document_or_404(
        await store.get_knowledge_document_summary(document_id)
    )
    await _audit("retry", document=document, detail="手动重新索引")
    return document


async def delete_document(document_id: int, user_id: str = "") -> None:
    """仅所有者可取消索引任务并删除文档及片段。"""
    actor = actor_user_id(user_id)
    existing = await get_store().get_knowledge_document_summary(
        document_id, user_id=actor, owned_only=True
    )
    _document_or_404(existing)
    task = _index_tasks.pop(document_id, None)
    if task is not None and not task.done():
        task.cancel()
        with contextlib.suppress(asyncio.CancelledError):
            await task
    if not await get_store().delete_knowledge_document_by_id(document_id):
        raise HTTPException(
            status_code=status.HTTP_404_NOT_FOUND, detail="知识文档不存在"
        )
    await _audit("delete", document=existing, detail="文档及全部片段已删除")


async def list_audit_logs(
    limit: int = 50, user_id: str = "", knowledge_base_id: int | None = None
):
    """返回当前用户拥有库的管理记录；公开库不向使用者暴露所有者审计。"""
    actor = actor_user_id(user_id)
    if knowledge_base_id is not None:
        await get_owned_knowledge_base(knowledge_base_id, actor)
        ids = [knowledge_base_id]
    else:
        bases = await get_store().list_visible_knowledge_bases(actor)
        ids = [item.id for item in bases if item.is_owner]
    return await get_store().list_knowledge_audit_logs(
        limit, knowledge_base_ids=ids
    )


async def test_retrieval(
    req: KnowledgeRetrievalTestRequest, user_id: str = ""
):
    """在指定库或当前用户全部可见库中测试真实召回。"""
    actor = actor_user_id(user_id)
    if req.knowledge_base_id is not None:
        await get_viewable_knowledge_base(req.knowledge_base_id, actor)
        kb_ids = [req.knowledge_base_id]
    else:
        kb_ids = [
            item.id
            for item in await get_store().list_visible_knowledge_bases(actor)
        ]
    store = get_store()
    if hasattr(store, "get_retrieval_settings"):
        rag_settings = await store.get_retrieval_settings(actor)
    else:
        from app.store.knowledge import KnowledgeRAGSettings, environment_rag_settings

        rag_settings = KnowledgeRAGSettings(**environment_rag_settings())
    threshold = (
        rag_settings.min_similarity
        if req.min_similarity is None
        else req.min_similarity
    )
    top_k = rag_settings.top_k if req.top_k is None else req.top_k
    result = await retrieve_knowledge(
        req.query,
        user_id=actor,
        knowledge_base_ids=kb_ids,
        top_k=top_k,
        min_similarity=threshold,
        store=store,
    )
    return result, threshold, top_k, get_embedding_client().model
