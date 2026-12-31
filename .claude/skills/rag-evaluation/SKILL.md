---
name: rag-evaluation
description: "修改知识库入库、分块、混合召回、多跳检索、重排或评测集时，用于设计对照与排查命中质量。"
---

# 检索评测

1. 先区分单次检索、固定多跳回放与自主工具调用。参考 `backend/docs/plan/07-general-rag.md`，按当前代码确定执行范围。禁止将回放成功率当作自主推理成绩。
2. 固定语料、分块版本、用户范围、模型与配置快照。检查 JSONL 的 query、relevant_chunk_keys、relevant_document_ids、expected_no_answer、hops。每题保留人工依据。没有资料的反例不能同时标正例。
3. 覆盖语义同义词、精确编号、跨文档、缺中间证据、私有库隔离、权限变更、过期版本、重复查询和预算耗尽。重切片后重验标注。
4. 从仓库根目录运行 `bash .claude/skills/rag-evaluation/check.sh`，检查本地回归。真实模型评测另行确认授权和预算。若启用图谱或重排，分列各通道候选数和降级原因。
5. 对照同集基线报告有效样本数、Recall@K、nDCG、拒识、证据覆盖、耗时及成本。未标注或未测指标写明缺失，执行错误单列。
