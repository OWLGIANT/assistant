"""知识库检索评测：JSONL 问题集 → Recall@K、MRR、应未命中误报率。

样本格式（每行一个 JSON 对象）：
{"query": "七天能退货吗", "expected": ["policy.md", "退货规则"]}
{"query": "杭州明天天气", "expected": []}
expected 任一字符串命中返回片段的路径、标题、章节或正文即视为相关。
"""

import argparse
import asyncio
import json
from dataclasses import dataclass
from pathlib import Path

from app.core.config import get_settings
from app.llm.embedding import get_embedding_client
from app.rag import retrieve_knowledge
from app.store.chat_store import ChatStore


@dataclass(frozen=True)
class EvaluationSample:
    """一条检索评测样本。"""

    query: str
    expected: tuple[str, ...]


@dataclass(frozen=True)
class EvaluationReport:
    """汇总指标与逐条失败明细。"""

    total: int
    graded: int
    recall_at_k: float
    mrr: float
    expected_empty: int
    false_hits: int
    failures: list[str]


def load_samples(path: Path) -> list[EvaluationSample]:
    """读取并校验 JSONL；空行跳过，格式错误直接指出行号。"""
    samples = []
    lines = path.read_text(encoding="utf-8").splitlines()
    for line_number, line in enumerate(lines, 1):
        if not line.strip():
            continue
        try:
            raw = json.loads(line)
            query = str(raw["query"]).strip()
            expected_raw = raw.get("expected", [])
            expected = (
                [str(expected_raw)]
                if isinstance(expected_raw, str)
                else [str(item) for item in expected_raw]
            )
            if not query:
                raise ValueError("query 不能为空")
        except (KeyError, TypeError, ValueError, json.JSONDecodeError) as exc:
            raise ValueError(f"评测集第 {line_number} 行格式错误: {exc}") from exc
        samples.append(
            EvaluationSample(query, tuple(item for item in expected if item))
        )
    if not samples:
        raise ValueError("评测集没有有效样本")
    return samples


def is_relevant(chunk, expected: tuple[str, ...]) -> bool:
    """预期词可匹配路径、标题、章节或正文，不要求完全相等。"""
    haystack = "\n".join(
        (
            chunk.document_path,
            chunk.document_title,
            chunk.source,
            chunk.section,
            chunk.content,
        )
    ).casefold()
    return any(item.casefold() in haystack for item in expected)


def evaluate_rankings(
    samples: list[EvaluationSample], retrieved_chunks: list[list], *, top_k: int
) -> EvaluationReport:
    """纯指标计算，便于离线单元测试。"""
    graded = 0
    hits_at_k = 0
    reciprocal_ranks: list[float] = []
    expected_empty = 0
    false_hits = 0
    failures: list[str] = []

    for sample, chunks in zip(samples, retrieved_chunks, strict=True):
        if not sample.expected:
            expected_empty += 1
            if chunks:
                false_hits += 1
                failures.append(f"[不应命中] {sample.query} -> {len(chunks)} 条")
            continue
        graded += 1
        first_rank = next(
            (
                position
                for position, chunk in enumerate(chunks[:top_k], start=1)
                if is_relevant(chunk, sample.expected)
            ),
            None,
        )
        if first_rank is not None:
            hits_at_k += 1
            reciprocal_ranks.append(1.0 / first_rank)
        else:
            reciprocal_ranks.append(0.0)
            failures.append(f"[未召回] {sample.query} expected={list(sample.expected)}")

    return EvaluationReport(
        total=len(samples),
        graded=graded,
        recall_at_k=hits_at_k / graded if graded else 0.0,
        mrr=sum(reciprocal_ranks) / graded if graded else 0.0,
        expected_empty=expected_empty,
        false_hits=false_hits,
        failures=failures,
    )


async def run_evaluation(
    path: Path,
    *,
    top_k: int | None = None,
    user_id: str = "local",
    knowledge_base_ids: list[int] | None = None,
) -> EvaluationReport:
    """连接当前配置的数据库和 Embedding，执行真实检索评测。"""
    samples = load_samples(path)
    settings = get_settings()
    store = ChatStore(settings.database_url)
    client = get_embedding_client()
    try:
        await store.init_db()
        if top_k is None:
            top_k = (await store.get_retrieval_settings(user_id)).top_k
        if knowledge_base_ids is None:
            bases = await store.list_visible_knowledge_bases(user_id)
            knowledge_base_ids = [item.id for item in bases]
        rankings = []
        for sample in samples:
            result = await retrieve_knowledge(
                sample.query,
                user_id=user_id,
                knowledge_base_ids=knowledge_base_ids,
                top_k=top_k,
                store=store,
                embedding_client=client,
            )
            rankings.append(result.chunks)
    finally:
        await store.close()
    return evaluate_rankings(samples, rankings, top_k=top_k)


def main() -> int:
    """CLI：python -m app.rag.evaluate /path/to/questions.jsonl [--top-k N]。"""
    parser = argparse.ArgumentParser(description="评测知识库召回质量")
    parser.add_argument("path", help="JSONL 评测集路径")
    parser.add_argument(
        "--top-k", type=int, default=None, help="默认读取 KNOWLEDGE_TOP_K"
    )
    parser.add_argument("--user-id", default="local")
    parser.add_argument("--kb-id", type=int, action="append", dest="kb_ids")
    args = parser.parse_args()
    report = asyncio.run(
        run_evaluation(
            Path(args.path),
            top_k=args.top_k,
            user_id=args.user_id,
            knowledge_base_ids=args.kb_ids,
        )
    )
    print(
        f"total={report.total} graded={report.graded} "
        f"recall@{args.top_k}={report.recall_at_k:.3f} "
        f"MRR={report.mrr:.3f}"
    )
    if report.expected_empty:
        false_hit_rate = report.false_hits / report.expected_empty
        print(
            f"expected_empty={report.expected_empty} "
            f"false_hits={report.false_hits} false_hit_rate={false_hit_rate:.3f}"
        )
    for failure in report.failures:
        print(failure)
    return 1 if report.failures else 0


if __name__ == "__main__":
    raise SystemExit(main())
