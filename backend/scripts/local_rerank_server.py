#!/usr/bin/env python3
"""本地 rerank 服务：实现项目 RerankClient 所需的 POST /rerank 协议。

用法：
    HF_ENDPOINT=https://hf-mirror.com ./venv/bin/python scripts/local_rerank_server.py \
        --port 8899 --model BAAI/bge-reranker-v2-m3

协议（与 backend/pkg/llm/embed-rerank.go 对齐）：
    请求: {"model": "...", "query": "...", "documents": [...], "top_n": N}
    响应: {"results": [{"index": i, "relevance_score": s}, ...]}  按 score 降序
"""
import argparse
import json

from flask import Flask, request, jsonify

parser = argparse.ArgumentParser()
parser.add_argument("--port", type=int, default=8899)
parser.add_argument("--model", default="BAAI/bge-reranker-v2-m3")
args = parser.parse_args()

from sentence_transformers import CrossEncoder  # noqa: E402

model = CrossEncoder(args.model, max_length=512, device="mps")
app = Flask(__name__)


@app.post("/rerank")
def rerank():
    body = request.get_json(force=True)
    query = body.get("query", "")
    documents = body.get("documents", [])
    top_n = body.get("top_n") or len(documents)
    if not documents:
        return jsonify({"results": [], "model": args.model})
    pairs = [[query, doc] for doc in documents]
    scores = model.predict(pairs, show_progress_bar=False)
    ranked = sorted(
        ({"index": i, "relevance_score": float(s)} for i, s in enumerate(scores)),
        key=lambda x: x["relevance_score"],
        reverse=True,
    )[:top_n]
    return jsonify({"results": ranked, "model": args.model})


@app.get("/health")
def health():
    return jsonify({"ok": True, "model": args.model})


if __name__ == "__main__":
    app.run(host="127.0.0.1", port=args.port, threaded=False)
