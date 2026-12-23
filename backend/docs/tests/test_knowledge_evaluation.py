"""检索评测指标与 JSONL 样本加载的离线测试。"""

import json

from app.rag import RetrievedChunk
from app.rag.evaluate import (
    EvaluationSample,
    evaluate_rankings,
    load_samples,
)


def _chunk(path: str, content: str) -> RetrievedChunk:
    return RetrievedChunk(content=content, document_path=path)


def test_recall_mrr_and_false_hit_rate() -> None:
    samples = [
        EvaluationSample("退货", ("policy.md",)),
        EvaluationSample("运费", ("shipping.md",)),
        EvaluationSample("天气", ()),
    ]
    rankings = [
        [_chunk("other.md", "无关"), _chunk("policy.md", "退货")],
        [],
        [_chunk("policy.md", "误命中")],
    ]

    report = evaluate_rankings(samples, rankings, top_k=5)

    assert report.graded == 2
    assert report.recall_at_k == 0.5
    assert report.mrr == 0.25
    assert report.expected_empty == 1
    assert report.false_hits == 1
    assert len(report.failures) == 2


def test_load_jsonl_accepts_string_and_list_expected(tmp_path) -> None:
    path = tmp_path / "questions.jsonl"
    path.write_text(
        "\n".join(
            [
                json.dumps({"query": "退货", "expected": "policy.md"}),
                json.dumps({"query": "天气"}),
            ]
        ),
        encoding="utf-8",
    )

    samples = load_samples(path)

    assert samples[0].expected == ("policy.md",)
    assert samples[1].expected == ()
