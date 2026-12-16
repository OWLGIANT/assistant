"""Markdown/TXT 清洗与按章节、段落边界切分，不依赖第三方解析库。"""

from dataclasses import dataclass


@dataclass(frozen=True)
class Section:
    """一个章节内的连续正文；标题单独保留用于来源追踪。"""

    title: str
    text: str


@dataclass(frozen=True)
class TextChunk:
    """待向量化的文本片段。"""

    content: str
    section: str


def document_title(text: str, fallback: str) -> str:
    """取第一个 Markdown 一级标题，否则使用文件名。"""
    for line in text.splitlines():
        if line.startswith("# "):
            title = line[2:].strip()
            if title:
                return title[:512]
    return fallback


def split_sections(text: str, max_heading_level: int = 6) -> list[Section]:
    """按 Markdown 标题层级分节，section 保存完整标题路径。"""
    sections: list[Section] = []
    heading = ""
    heading_stack: list[tuple[int, str]] = []
    lines: list[str] = []
    in_code_block = False

    def flush() -> None:
        body = "\n".join(lines).strip()
        if body:
            sections.append(Section(title=heading, text=body))

    for line in text.replace("\r\n", "\n").replace("\r", "\n").split("\n"):
        stripped = line.strip()
        if stripped.startswith("```"):
            in_code_block = not in_code_block
            lines.append(line)
            continue
        if not in_code_block and stripped.startswith("#"):
            level = len(stripped) - len(stripped.lstrip("#"))
            if level <= max_heading_level and stripped[level:level + 1].isspace():
                flush()
                title = stripped[level:].strip()
                heading_stack = [
                    item for item in heading_stack if item[0] < level
                ]
                heading_stack.append((level, title))
                heading = " > ".join(item[1] for item in heading_stack)[:512]
                lines = []
                continue
        lines.append(line)
    flush()
    return sections


def _split_long_text(text: str, size: int, overlap: int) -> list[str]:
    """超长段落按句子/换行边界和字符窗口切分，并保留少量重叠。"""
    pieces: list[str] = []
    start = 0
    length = len(text)
    while start < length:
        end = min(start + size, length)
        if end < length:
            boundary = max(
                text.rfind("\n\n", start + size // 2, end),
                text.rfind("\n", start + size // 2, end),
                text.rfind("。", start + size // 2, end),
                text.rfind("！", start + size // 2, end),
                text.rfind("？", start + size // 2, end),
                text.rfind(". ", start + size // 2, end),
            )
            if boundary >= start + size // 2:
                end = boundary + 1
        piece = text[start:end].strip()
        if piece:
            pieces.append(piece)
        if end >= length:
            break
        start = max(start + 1, end - overlap)
    return pieces


def _is_faq_question(text: str) -> bool:
    """判断段落是否只有一个 FAQ 问题，用于合并被空行隔开的答案。"""
    stripped = text.strip()
    if "\n" in stripped or not stripped:
        return False
    faq_prefixes = ("问：", "问:", "Q：", "Q:", "Q ")
    return stripped.startswith(faq_prefixes) or (
        stripped.endswith("？") and len(stripped) <= 120
    )


def chunk_faq(text: str) -> list[TextChunk]:
    """每个 Markdown 问题标题或“问：”问答对独立成片，保留答案完整上下文。"""
    sections = split_sections(text)
    chunks: list[TextChunk] = []
    for section in sections:
        paragraphs = [p.strip() for p in section.text.split("\n\n") if p.strip()]
        pairs: list[str] = []
        for paragraph in paragraphs:
            if (
                pairs
                and _is_faq_question(pairs[-1])
                and not _is_faq_question(paragraph)
            ):
                pairs[-1] = f"{pairs[-1]}\n{paragraph}"
            elif _is_faq_question(paragraph) and pairs:
                pairs.append(paragraph)
            elif pairs:
                pairs[-1] = f"{pairs[-1]}\n\n{paragraph}"
            else:
                pairs.append(paragraph)
        chunks.extend(TextChunk(pair, section.title) for pair in pairs)
    return chunks


def chunk_document(
    text: str,
    *,
    chunk_size: int = 700,
    overlap: int = 100,
    min_boundary_chars: int = 80,
    heading_level: int = 6,
    faq_mode: bool = False,
) -> list[TextChunk]:
    """先按章节和 FAQ 问答块聚合，再切断超长段落；片段附带标题路径。"""
    if chunk_size <= 0 or overlap < 0 or overlap >= chunk_size:
        raise ValueError("chunk_size 必须大于 0，且 0 <= overlap < chunk_size")
    if min_boundary_chars < 0 or min_boundary_chars > chunk_size:
        raise ValueError("min_boundary_chars 必须介于 0 和 chunk_size 之间")
    if not 1 <= heading_level <= 6:
        raise ValueError("heading_level 必须介于 1 和 6 之间")

    if faq_mode:
        return chunk_faq(text)
    chunks: list[TextChunk] = []
    for section in split_sections(text, max_heading_level=heading_level):
        raw_paragraphs = [
            paragraph.strip()
            for paragraph in section.text.split("\n\n")
            if paragraph.strip()
        ]
        paragraphs: list[str] = []
        for paragraph in raw_paragraphs:
            if (
                paragraphs
                and _is_faq_question(paragraphs[-1])
                and not _is_faq_question(paragraph)
            ):
                paragraphs[-1] = f"{paragraphs[-1]}\n{paragraph}"
            else:
                paragraphs.append(paragraph)
        buffer = ""
        for paragraph in paragraphs:
            if len(paragraph) > chunk_size:
                if buffer:
                    chunks.append(TextChunk(buffer, section.title))
                    buffer = ""
                chunks.extend(
                    TextChunk(piece, section.title)
                    for piece in _split_long_text(paragraph, chunk_size, overlap)
                )
                continue
            candidate = f"{buffer}\n\n{paragraph}" if buffer else paragraph
            if len(candidate) > chunk_size and len(buffer) >= min_boundary_chars:
                chunks.append(TextChunk(buffer, section.title))
                buffer = paragraph
            else:
                buffer = candidate
            if len(buffer) >= chunk_size:
                chunks.append(TextChunk(buffer, section.title))
                buffer = ""
        if buffer:
            chunks.append(TextChunk(buffer, section.title))
    return chunks
