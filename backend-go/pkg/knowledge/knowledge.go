// Package knowledge 是知识库（RAG）入库与检索共用的中立根包：
// 词法切分、覆盖率、BM25、RRF 等纯函数集中在此，供 rag、store、services 调用。
// 中文按二元词组，英文和型号保留整词。对齐 Python app/rag/keywords.py 与 graph.normalize_entity。
package knowledge
