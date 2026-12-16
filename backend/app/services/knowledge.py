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


async def get_ingest_defaults():
    """读取上传前默认参数。"""
    return await get_store().get_ingest_defaults()


async def save_ingest_defaults(req):
    """保存后续新文档默认参数。"""
    validate_chunking_parameters(req)
    return await get_store().save_ingest_defaults(_parameter_values(req))


async def upload_documents(files: list[UploadFile], params=None) -> UploadResult:
    """逐个读取、解析并备份原始文件；单文件失败不影响同批其他文件。"""
    settings = get_settings()
    max_bytes = settings.knowledge_max_upload_mb * 1024 * 1024
    store = get_store()
    defaults = await store.get_ingest_defaults()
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
                    f"文件超过 {settings.knowledge_max_upload_mb}MB 上限"
                )
            parsed = await asyncio.to_thread(parse_document, filename, content)
            document_id = await store.upsert_knowledge_document(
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


async def list_documents() -> tuple[list[KnowledgeDocumentSummary], int, int]:
    """返回文档列表及就绪、失败数量。"""
    items = await get_store().list_knowledge_documents()
    ready = sum(
        item.status == KnowledgeDocumentStatus.READY for item in items
    )
    failed = sum(
        item.status == KnowledgeDocumentStatus.FAILED for item in items
    )
    return items, ready, failed


async def get_document_detail(document_id: int):
    """返回文档原文、校对稿和当前片段。"""
    document = _document_or_404(
        await get_store().get_knowledge_document_detail(document_id)
    )
    chunks = await get_store().list_knowledge_chunks(document_id)
    return document, chunks


async def update_document(
    document_id: int, req: KnowledgeDocumentUpdateRequest
) -> KnowledgeDocumentSummary:
    """保存人工校对内容并排队重建。"""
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


async def preview_document_ingest(document_id: int | None, req):
    """使用请求中的临时参数试跑；document_id 为空时直接预览传入文本。"""
    text = req.text or ""
    if document_id is not None:
        document = _document_or_404(
            await get_store().get_knowledge_document_detail(document_id)
        )
        text = req.text if req.text is not None else document.cleaned_text
    if not text.strip():
        raise HTTPException(
            status_code=status.HTTP_422_UNPROCESSABLE_CONTENT,
            detail="预览正文不能为空",
        )
    return preview_chunks(text, req)


async def reload_document_from_source(document_id: int) -> KnowledgeDocumentSummary:
    """读取数据库中的原始文件，重新解析并覆盖清洗稿后重建。"""
    store = get_store()
    document = _document_or_404(
        await store.get_knowledge_document_summary(document_id)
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


async def retry_document(document_id: int) -> KnowledgeDocumentSummary:
    """将失败或卡住的文档重新排队。"""
    store = get_store()
    _document_or_404(
        await store.get_knowledge_document_summary(document_id)
    )
    await store.set_knowledge_document_status(
        document_id, KnowledgeDocumentStatus.QUEUED
    )
    document = _document_or_404(
        await store.get_knowledge_document_summary(document_id)
    )
    await _audit("retry", document=document, detail="手动重新索引")
    return document


async def delete_document(document_id: int) -> None:
    """取消索引任务并删除文档及片段。"""
    existing = await get_store().get_knowledge_document_summary(document_id)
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


async def list_audit_logs(limit: int = 50):
    """返回最近管理动作。"""
    return await get_store().list_knowledge_audit_logs(limit)


async def test_retrieval(req: KnowledgeRetrievalTestRequest):
    """按请求中的临时阈值执行检索，便于上线前校准。"""
    settings = get_settings()
    threshold = (
        settings.knowledge_min_similarity
        if req.min_similarity is None
        else req.min_similarity
    )
    result = await retrieve_knowledge(
        req.query,
        top_k=req.top_k,
        min_similarity=threshold,
        store=get_store(),
    )
    return result, threshold, get_embedding_client().model
