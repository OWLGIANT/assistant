"""记忆模块:短期对话窗口、历史摘要压缩、长期记忆召回。

当前从 chat_messages 恢复近期的用户问题和最终助手回答;工具调用中间消息
只用于审计,不直接拼回模型上下文。摘要与长期记忆召回留待后续实现。
"""

from dataclasses import dataclass, field

from app.llm import LLMMessage
from app.store.session import ChatMessage


@dataclass
class MemoryContext:
    """本轮对话的记忆上下文(传给 LLMRequest.text)。"""

    history:       list[LLMMessage] = field(default_factory=list)  # 历史消息(不含本轮 user)
    system_prompt: str | None = None                              # 记忆/人格类系统提示词


def _to_llm_history(rows: list[ChatMessage], current_message: str) -> list[LLMMessage]:
    """只恢复无工具调用的用户/最终助手文本，避免不完整的工具协议消息。"""
    history = [
        LLMMessage(role=row.role, content=row.content)
        for row in rows
        if row.role in ("user", "assistant")
        and row.content
        and not row.tool_calls
    ]
    # 最后一条通常是刚保存的本轮用户问题，避免与调用方追加的消息重复。
    if history and history[-1].role == "user" and history[-1].content == current_message:
        history.pop()
    return history[-40:]


async def build_context(
    session_id: str, message: str, *, store=None
) -> MemoryContext:
    """从数据库读取近期对话；store 由业务层注入，避免反向依赖 services。"""
    if store is None:
        from app.services.user import get_store

        store = get_store()
    rows = await store.list_chat_messages(session_id)
    return MemoryContext(history=_to_llm_history(rows, message))
