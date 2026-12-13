"""RAG 模块:文档切分、向量化、入库与相关性召回。

职责:根据用户问题检索知识库片段,格式化为可注入 system prompt 的上下文。
后续实现:
- ingest:文档解析 → 切片 → embedding → 向量库;
- retrieve:query 向量化 → 相似度/混合检索 → 重排 top_k。
"""

from dataclasses import dataclass


@dataclass(frozen=True)
class RetrievedChunk:
    """一条召回的知识片段。"""

    content: str           # 片段文本
    score:   float = 0.0   # 相关性得分(越大越相关)
    source:  str = ""      # 来源(文档名/页码等,便于溯源)


async def retrieve(query: str, top_k: int = 5) -> list[RetrievedChunk]:
    """检索与 query 相关的知识片段;当前为空实现(未接向量库)。"""
    # TODO: embedding + 向量检索 + 重排
    return []


def to_system_context(chunks: list[RetrievedChunk]) -> str | None:
    """把召回片段拼成 system 上下文;无结果返回 None(不注入空段落)。"""
    if not chunks:
        return None
    blocks = [f"[{i + 1}] {c.content}" for i, c in enumerate(chunks)]
    return "以下是知识库检索结果,回答时优先依据这些内容:\n\n" + "\n\n".join(blocks)
