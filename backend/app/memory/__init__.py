"""记忆模块:短期对话窗口、历史摘要压缩、长期记忆召回。

职责:在调用 LLM/Agent 前,根据 session_id 组装本轮所需的上下文消息。
后续实现:
- 短期:从 store 读取最近 N 轮消息(待 session/message 表就绪);
- 摘要:超过阈值时把旧对话压缩成摘要;
- 长期:从 memory 表/向量库召回相关事实。
"""

from dataclasses import dataclass, field

from app.llm import LLMMessage


@dataclass
class MemoryContext:
    """本轮对话的记忆上下文(传给 LLMRequest.text)。"""

    history:       list[LLMMessage] = field(default_factory=list)  # 历史消息(不含本轮 user)
    system_prompt: str | None = None                              # 记忆/人格类系统提示词


async def build_context(session_id: str, message: str) -> MemoryContext:
    """组装本轮记忆上下文。

    参数:session_id 会话 ID;message 本轮用户消息(供长期记忆相关性召回)。
    返回:MemoryContext;当前为空实现,后续接入 store 与向量召回。
    """
    # TODO: 短期窗口 → 超阈值摘要 → 长期记忆召回
    return MemoryContext()
