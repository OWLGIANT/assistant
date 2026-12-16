"""轻量中文关键词分词与 BM25；中文按二元词组，英文和型号保留整词。"""

import math
import re
from collections import Counter

_LATIN_TOKEN_RE = re.compile(r"[a-z0-9][a-z0-9_]*")
_CJK_RUN_RE = re.compile(r"[\u3400-\u4dbf\u4e00-\u9fff]+")

# 只移除高频疑问/礼貌用语，避免“退货、运费、型号”等业务词被误删。
_QUERY_FILLER_PHRASES = (
    "请问一下",
    "请问",
    "怎么样",
    "为什么",
    "多少",
    "哪里",
    "如何",
    "怎么",
    "什么",
    "可以",
    "需要",
    "一下",
    "我们",
    "你们",
    "这个",
    "那个",
    "是否",
)


def tokenize_keyword_text(text: str) -> list[str]:
    """生成可写入 simple 全文检索的关键词；重复词保留给 BM25 词频。"""
    normalized = (text or "").lower()
    normalized = re.sub(r"(?<=[a-z0-9])[-./:+]+(?=[a-z0-9])", "_", normalized)
    for phrase in _QUERY_FILLER_PHRASES:
        normalized = normalized.replace(phrase, " ")

    tokens = _LATIN_TOKEN_RE.findall(normalized)
    for run in _CJK_RUN_RE.findall(normalized):
        if len(run) == 2:
            tokens.append(run)
        elif len(run) > 2:
            tokens.extend(run[index:index + 2] for index in range(len(run) - 1))
    return tokens


def query_coverage(query_tokens: list[str], document_tokens: str) -> float:
    """查询中的唯一关键词有多少出现在资料里，用于限制关键词救回的噪声。"""
    query_set = set(query_tokens)
    if not query_set:
        return 0.0
    document_set = set(document_tokens.split())
    coverage = len(query_set & document_set) / len(query_set)
    # 型号、订单状态、规则编号等 Latin/数字整词允许独立构成精确匹配，
    # 避免被同句中文二元词组的覆盖率稀释。
    exact_tokens = {
        token for token in query_set if re.search(r"[a-z0-9]", token)
    }
    if exact_tokens and exact_tokens <= document_set:
        return 1.0
    return coverage


def bm25_scores(
    query_tokens: list[str],
    documents_tokens: list[str],
    *,
    k1: float = 1.5,
    b: float = 0.75,
) -> list[float]:
    """对 SQLite 测试/小规模资料计算 BM25；生产 PG 使用 ts_rank。"""
    if not query_tokens or not documents_tokens:
        return [0.0] * len(documents_tokens)

    tokenized = [document.split() for document in documents_tokens]
    lengths = [len(tokens) for tokens in tokenized]
    average_length = sum(lengths) / len(lengths) if lengths else 0.0
    document_frequency: Counter[str] = Counter()
    for tokens in tokenized:
        document_frequency.update(set(tokens))

    query_counts = Counter(query_tokens)
    total = len(documents_tokens)
    scores: list[float] = []
    for tokens, length in zip(tokenized, lengths, strict=True):
        counts = Counter(tokens)
        score = 0.0
        for token, query_frequency in query_counts.items():
            frequency = counts.get(token, 0)
            if not frequency:
                continue
            document_count = document_frequency[token]
            inverse_frequency = math.log(
                1.0 + (total - document_count + 0.5) / (document_count + 0.5)
            )
            denominator = frequency + k1 * (
                1.0 - b + b * length / (average_length or 1.0)
            )
            score += (
                inverse_frequency
                * frequency
                * (k1 + 1.0)
                / denominator
                * query_frequency
            )
        scores.append(score)
    return scores


def reciprocal_rank_fusion(
    rankings: list[list[int]], *, k: int = 60
) -> dict[int, float]:
    """融合不同检索通道的名次；RRF 分不能解释为相似度或概率。"""
    scores: dict[int, float] = {}
    for ranking in rankings:
        for position, key in enumerate(ranking, start=1):
            scores[key] = scores.get(key, 0.0) + 1.0 / (k + position)
    return scores
