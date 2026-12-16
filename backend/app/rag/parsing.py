"""资料解析与保守清洗：保留业务原文，只处理格式噪声和重复页眉页脚。"""

import re
from dataclasses import dataclass
from io import BytesIO
from pathlib import Path

from app.rag.chunking import document_title

SUPPORTED_SUFFIXES = {".md", ".markdown", ".txt", ".pdf", ".docx"}

_PAGE_NUMBER_PATTERNS = (
    re.compile(r"^第\s*\d+\s*页(?:\s*[/共]\s*\d+\s*页)?$"),
    re.compile(r"^[-—–]\s*\d+\s*[-—–]$"),
    re.compile(r"^\d+\s*/\s*\d+$"),
)


@dataclass(frozen=True)
class ParsedDocument:
    """从原始文件提取的文本及建议标题。"""

    title: str
    source_format: str
    raw_text: str
    cleaned_text: str


def _decode_text(content: bytes) -> str:
    """优先 UTF-8，兼容常见中文 GB18030 文本。"""
    for encoding in ("utf-8-sig", "gb18030"):
        try:
            return content.decode(encoding)
        except UnicodeDecodeError:
            continue
    raise ValueError("文本编码无法识别，请另存为 UTF-8 后上传")


def normalize_text(text: str) -> str:
    """统一换行和不可见字符，去除行尾空白及连续空行。"""
    text = text.replace("\r\n", "\n").replace("\r", "\n")
    text = text.replace("\ufeff", "").replace("\u200b", "")
    text = "".join(
        char
        for char in text
        if char in "\n\t" or ord(char) >= 32
    )
    lines = [line.rstrip() for line in text.split("\n")]
    normalized: list[str] = []
    blank_count = 0
    for line in lines:
        if not line.strip():
            blank_count += 1
            if blank_count <= 2:
                normalized.append("")
        else:
            blank_count = 0
            normalized.append(line)
    return "\n".join(normalized).strip()


def _is_page_number(line: str) -> bool:
    """识别独立页码，避免误删正文中的普通数字列表。"""
    compact = re.sub(r"\s+", " ", line.strip())
    return any(pattern.match(compact) for pattern in _PAGE_NUMBER_PATTERNS)


def _is_structural_line(line: str) -> bool:
    """判断标题、列表、表格、引用或代码边界，避免重排破坏结构。"""
    stripped = line.lstrip()
    return (
        not stripped
        or stripped.startswith(("#", "|", ">", "```", "~~~"))
        or bool(re.match(r"^(?:[-*+]|\d+[.)])\s+", stripped))
    )


def _reflow_wrapped_lines(text: str) -> str:
    """合并 PDF 正文的硬换行；短行、句末行和结构化行保持不变。"""
    lines = text.splitlines()
    output: list[str] = []
    sentence_endings = "。！？!?；;：:"
    for line in lines:
        if output:
            left = output[-1].rstrip()
            right = line.lstrip()
            can_join = (
                len(left) >= 24
                and not _is_structural_line(left)
                and not _is_structural_line(right)
                and not left.endswith(tuple(sentence_endings))
                and not right.startswith(("问：", "问:", "Q：", "Q:"))
            )
            if can_join:
                separator = "" if ord(left[-1]) > 127 or ord(right[0]) > 127 else " "
                output[-1] = f"{left}{separator}{right}"
                continue
        output.append(line)
    return "\n".join(output)


def clean_pages(pages: list[str], *, remove_repeated_headers: bool) -> str:
    """逐页清理页码和重复页眉；PDF 额外合并正文硬换行。"""
    normalized_pages = [normalize_text(page) for page in pages]
    repeated_lines: set[str] = set()
    if remove_repeated_headers and len(normalized_pages) >= 3:
        counts: dict[str, int] = {}
        for page in normalized_pages:
            candidates = {
                line.strip()
                for line in page.splitlines()
                if 0 < len(line.strip()) <= 120
            }
            for line in candidates:
                counts[line] = counts.get(line, 0) + 1
        threshold = max(3, int(len(normalized_pages) * 0.6))
        repeated_lines = {
            line
            for line, count in counts.items()
            if count >= threshold and not line.startswith(("#", "|", "```"))
        }

    cleaned_pages: list[str] = []
    for page in normalized_pages:
        lines = [
            line
            for line in page.splitlines()
            if line.strip() not in repeated_lines and not _is_page_number(line)
        ]
        cleaned = normalize_text("\n".join(lines))
        if remove_repeated_headers:
            cleaned = _reflow_wrapped_lines(cleaned)
        if cleaned:
            cleaned_pages.append(cleaned)
    return "\n\n".join(cleaned_pages).strip()


def _parse_pdf(content: bytes) -> tuple[str, list[str]]:
    """提取 PDF 文本层；扫描件没有文本时明确要求 OCR。"""
    from pypdf import PdfReader

    reader = PdfReader(BytesIO(content))
    if reader.is_encrypted:
        raise ValueError("加密 PDF 暂不支持，请先解除密码")
    pages = [(page.extract_text() or "").strip() for page in reader.pages]
    if not any(pages):
        raise ValueError("PDF 没有可提取文本，可能是扫描件，请先进行 OCR")
    return "\n\n".join(pages), pages


def _parse_docx(content: bytes) -> str:
    """按文档顺序读取 Word 段落和表格，表格转换为 Markdown 行。"""
    from docx import Document
    from docx.table import Table

    document = Document(BytesIO(content))
    blocks: list[str] = []
    for item in document.iter_inner_content():
        if isinstance(item, Table):
            for row in item.rows:
                cells = [
                    " ".join(cell.text.split())
                    for cell in row.cells
                ]
                if any(cells):
                    blocks.append("| " + " | ".join(cells) + " |")
        else:
            text = item.text.strip()
            if not text:
                continue
            style_name = getattr(item.style, "name", "") or ""
            heading_match = re.match(
                r"(?:Heading|标题)\s*(\d+)$", style_name, re.IGNORECASE
            )
            if heading_match:
                level = min(6, max(1, int(heading_match.group(1))))
                text = f"{'#' * level} {text}"
            blocks.append(text)
    text = "\n\n".join(blocks)
    if not text:
        raise ValueError("Word 文档没有可提取正文")
    return text


def parse_document(filename: str, content: bytes) -> ParsedDocument:
    """按扩展名解析资料，返回原文和保守清洗后的正文。"""
    suffix = Path(filename).suffix.lower()
    if suffix not in SUPPORTED_SUFFIXES:
        supported = "、".join(sorted(SUPPORTED_SUFFIXES))
        raise ValueError(f"不支持的文件类型，仅支持 {supported}")
    if not content:
        raise ValueError("文件内容为空")

    source_format = suffix.lstrip(".")
    if suffix == ".pdf":
        raw_text, pages = _parse_pdf(content)
        cleaned_text = clean_pages(pages, remove_repeated_headers=True)
    elif suffix == ".docx":
        raw_text = _parse_docx(content)
        cleaned_text = clean_pages([raw_text], remove_repeated_headers=False)
    else:
        raw_text = _decode_text(content)
        cleaned_text = clean_pages([raw_text], remove_repeated_headers=False)

    raw_text = normalize_text(raw_text)
    if not cleaned_text:
        raise ValueError("清洗后没有有效正文，请检查文件内容")
    fallback = Path(filename).stem
    return ParsedDocument(
        title=document_title(raw_text, fallback),
        source_format=source_format,
        raw_text=raw_text,
        cleaned_text=cleaned_text,
    )
