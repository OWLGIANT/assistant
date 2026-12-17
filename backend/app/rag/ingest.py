"""知识库 CLI：扫描资料目录，哈希去重，复用页面上传的解析与索引链路。"""

import argparse
import asyncio
import hashlib
from dataclasses import dataclass
from enum import StrEnum
from pathlib import Path

from app.core.config import get_settings
from app.core.logging import get_logger
from app.llm.embedding import EmbeddingClient, get_embedding_client
from app.store.chat_store import ChatStore

from .indexing import index_document_by_id
from .parsing import SUPPORTED_SUFFIXES, parse_document

logger = get_logger(__name__)


class IngestStatus(StrEnum):
    """单份资料的入库结果。"""

    INGESTED = "ingested"
    SKIPPED = "skipped"
    FAILED = "failed"


@dataclass(frozen=True)
class FileIngestResult:
    """单份资料处理结果。"""

    path: str
    status: IngestStatus
    chunks: int = 0
    error: str = ""


@dataclass(frozen=True)
class IngestSummary:
    """整批资料汇总。"""

    results: list[FileIngestResult]

    @property
    def failed(self) -> int:
        return sum(item.status == IngestStatus.FAILED for item in self.results)


def _source_files(path: Path) -> tuple[Path, list[Path]]:
    """返回（相对路径基准、待处理文件）。"""
    path = path.expanduser().resolve()
    if not path.exists():
        raise FileNotFoundError(f"资料路径不存在: {path}")
    root = path if path.is_dir() else path.parent
    files = (
        [path]
        if path.is_file()
        else sorted(
            file
            for file in path.rglob("*")
            if file.is_file()
            and file.suffix.lower() in SUPPORTED_SUFFIXES
            and not any(part.startswith(".") for part in file.relative_to(root).parts)
        )
    )
    return root, files


async def ingest_path(
    input_path: str,
    *,
    force: bool = False,
    store=None,
    embedding_client: EmbeddingClient | None = None,
    owner_id: str = "local",
    knowledge_base_id: int | None = None,
) -> IngestSummary:
    """入库文件或目录；单文件失败不影响其他文件，调用方据 failed 判断退出码。"""
    root, files = _source_files(Path(input_path))
    if not files:
        supported = "、".join(sorted(SUPPORTED_SUFFIXES))
        raise ValueError(f"未找到 {supported} 资料: {input_path}")

    settings = get_settings()
    client = embedding_client or get_embedding_client()
    if not client.is_configured:
        raise ValueError("请先配置 EMBEDDING_BASE_URL、EMBEDDING_MODEL 和 API Key")

    owns_store = store is None
    store = store or ChatStore(settings.database_url)
    results: list[FileIngestResult] = []
    try:
        await store.init_db()
        if knowledge_base_id is None:
            knowledge_base_id = await store.ensure_default_knowledge_base(owner_id)
        for file in files:
            relative_path = file.relative_to(root).as_posix()
            try:
                content = file.read_bytes()
                content_hash = hashlib.sha256(content).hexdigest()
                previous = await store.get_knowledge_document(
                    relative_path, knowledge_base_id=knowledge_base_id
                )
                if (
                    not force
                    and previous is not None
                    and previous.content_hash == content_hash
                    and previous.embedding_model == client.model
                    and previous.status == "ready"
                ):
                    if await store.get_knowledge_source_content(previous.id) is None:
                        await store.attach_knowledge_source(previous.id, content)
                    results.append(
                        FileIngestResult(relative_path, IngestStatus.SKIPPED)
                    )
                    continue

                parsed = parse_document(file.name, content)
                document_id = await store.upsert_knowledge_document(
                    knowledge_base_id=knowledge_base_id,
                    path=relative_path,
                    title=parsed.title,
                    source_format=parsed.source_format,
                    content_hash=content_hash,
                    raw_text=parsed.raw_text,
                    cleaned_text=parsed.cleaned_text,
                    embedding_model=client.model,
                    source_content=content,
                )
                chunk_count = await index_document_by_id(
                    document_id, store=store, embedding_client=client
                )
                results.append(
                    FileIngestResult(
                        relative_path,
                        IngestStatus.INGESTED,
                        chunk_count,
                    )
                )
            except Exception as exc:
                logger.info(
                    "知识库资料入库失败 path=%s", relative_path, exc_info=True
                )
                results.append(
                    FileIngestResult(
                        relative_path,
                        IngestStatus.FAILED,
                        error=str(exc)[:500] or type(exc).__name__,
                    )
                )
    finally:
        if owns_store:
            await store.close()
    return IngestSummary(results)


def main() -> int:
    """命令行入口：python -m app.rag.ingest /path/to/docs [--force]。"""
    parser = argparse.ArgumentParser(
        description="将 Markdown/TXT/PDF/Word 资料写入知识库"
    )
    parser.add_argument("path", help="资料文件或目录")
    parser.add_argument("--force", action="store_true", help="内容未变化也重新向量化")
    parser.add_argument("--user-id", default="local")
    parser.add_argument("--kb-id", type=int, default=None)
    args = parser.parse_args()
    summary = asyncio.run(
        ingest_path(
            args.path,
            force=args.force,
            owner_id=args.user_id,
            knowledge_base_id=args.kb_id,
        )
    )
    for item in summary.results:
        detail = f" chunks={item.chunks}" if item.chunks else ""
        error = f" error={item.error}" if item.error else ""
        print(f"[{item.status.value}] {item.path}{detail}{error}")
    return 1 if summary.failed else 0


if __name__ == "__main__":
    raise SystemExit(main())
