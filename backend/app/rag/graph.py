"""轻量知识图谱：LLM 实体关系抽取、共现兜底与查询实体链接。

图谱节点和边只保存检索索引，不替代原始片段。查询命中实体后沿一度关系
找到关联片段，最终仍与向量、关键词通道一起进入 RRF 和 rerank。
"""

import json
import re
from dataclasses import dataclass

from app.core.logging import get_logger

from .keywords import tokenize_keyword_text

logger = get_logger(__name__)

_ENTITY_CLEAN_RE = re.compile(r"[\s，。；：、！？!?.,;:()（）\[\]【】《》\"'“”‘’]+")


@dataclass(frozen=True)
class GraphRelation:
    """一条可追溯到片段的实体关系；relation 为共现关系时表示兜底边。"""

    source: str
    target: str
    relation: str
    chunk_index: int


def normalize_entity(value: str) -> str:
    """统一实体大小写、空白和标点，避免同一实体生成多个节点。"""
    normalized = (value or "").strip().lower()
    normalized = re.sub(
        r"(?<=[a-z0-9])[-./:+]+(?=[a-z0-9])", "_", normalized
    )
    normalized = _ENTITY_CLEAN_RE.sub("", normalized)
    return normalized[:128]


def cooccurrence_relations(
    chunks: list,
    *,
    max_entities_per_chunk: int = 12,
) -> list[GraphRelation]:
    """从每个片段的高频关键词构造共现边，作为 LLM 抽取失败时的真实图数据。"""
    relations: list[GraphRelation] = []
    for chunk in chunks:
        counts: dict[str, int] = {}
        for token in tokenize_keyword_text(
            f"{chunk.section} {chunk.content}"
        ):
            if len(token) < 2:
                continue
            counts[token] = counts.get(token, 0) + 1
        # 保留首次出现顺序中的业务词，避免仅按词频把段落尾部噪声放在前面。
        entities = list(
            dict.fromkeys(
                token
                for token in tokenize_keyword_text(
                    f"{chunk.section} {chunk.content}"
                )
                if token in counts
            )
        )[:max_entities_per_chunk]
        if len(entities) < 2:
            continue
        anchor = entities[0]
        for target in entities[1:]:
            if anchor != target:
                relations.append(
                    GraphRelation(
                        source=anchor,
                        target=target,
                        relation="共现",
                        chunk_index=chunk.chunk_index,
                    )
                )
    return relations


def _extract_json_array(text: str) -> list[dict]:
    """解析模型返回的关系数组，兼容 Markdown 代码块和前后说明。"""
    cleaned = text.strip()
    start = cleaned.find("[")
    end = cleaned.rfind("]")
    if start < 0 or end <= start:
        return []
    payload = json.loads(cleaned[start : end + 1])
    if not isinstance(payload, list):
        return []
    return [item for item in payload if isinstance(item, dict)]


async def extract_relations_with_llm(
    chunks: list,
    *,
    llm,
    batch_chars: int = 12000,
    domain_type: str = "general",
) -> list[GraphRelation]:
    """让主模型按领域 Schema 抽取三元组；单批失败不影响其他批次。"""
    if llm is None or not getattr(llm, "config", None) or not llm.config.is_configured:
        return []

    from app.llm.types import LLMRequest

    relations: list[GraphRelation] = []
    batch: list = []
    batch_size = 0

    async def flush() -> None:
        nonlocal batch, batch_size
        if not batch:
            return
        indexed_text = "\n\n".join(
            f"[片段 {chunk.chunk_index}]\n{chunk.content}" for chunk in batch
        )
        from app.rag.domains import domain_extraction_schema

        prompt = (
            "从下面的资料中抽取明确的实体关系。"
            f"{domain_extraction_schema(domain_type)}\n"
            "只依据原文，不推测；关系简短明确，每条关系必须能由所在片段支持。"
            "只输出 JSON 数组，格式："
            '[{"source":"实体A","relation":"关系","target":"实体B",'
            '"chunk_index":0}]。不要输出 Markdown。\n\n'
            f"{indexed_text}"
        )
        try:
            response = await llm.invoke(
                LLMRequest.text(prompt, temperature=0.0, max_tokens=6000)
            )
            for item in _extract_json_array(response.text):
                source = normalize_entity(str(item.get("source", "")))
                target = normalize_entity(str(item.get("target", "")))
                relation = normalize_entity(str(item.get("relation", ""))) or "相关"
                raw_index = item.get("chunk_index")
                if raw_index is None and len(batch) == 1:
                    raw_index = batch[0].chunk_index
                try:
                    chunk_index = int(raw_index)
                except (TypeError, ValueError):
                    continue
                valid_indexes = {chunk.chunk_index for chunk in batch}
                if not source or not target or chunk_index not in valid_indexes:
                    continue
                relations.append(
                    GraphRelation(source, target, relation[:64], chunk_index)
                )
        except Exception:
            logger.info("知识图谱 LLM 抽取批次失败，将使用共现边", exc_info=True)
        batch = []
        batch_size = 0

    for chunk in chunks:
        length = len(chunk.content)
        if batch and batch_size + length > batch_chars:
            await flush()
        batch.append(chunk)
        batch_size += length
    await flush()
    return relations


def merge_relations(
    llm_relations: list[GraphRelation],
    fallback_relations: list[GraphRelation],
) -> list[GraphRelation]:
    """合并模型关系和共现边；同片段同两端关系去重，保留明确关系。"""
    merged: dict[tuple[str, str, int], GraphRelation] = {}
    for relation in [*fallback_relations, *llm_relations]:
        source = normalize_entity(relation.source)
        target = normalize_entity(relation.target)
        if not source or not target or source == target:
            continue
        # 无向边统一端点顺序，避免 A→B 和 B→A 重复占候选。
        if source > target:
            source, target = target, source
        key = (source, target, relation.chunk_index)
        current = merged.get(key)
        if current is None or current.relation == "共现":
            merged[key] = GraphRelation(
                source, target, relation.relation, relation.chunk_index
            )
    return list(merged.values())
