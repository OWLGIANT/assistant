"""LLM 包对外入口:业务代码只 import 这里。

用法:
    from app.llm import LLMClient, LLMMessage, LLMRequest, LLMToolSpec
"""

from .client import LLMClient
from .config import LLMConfig
from .types import (
    FinishReason,
    LLMMessage,
    LLMRequest,
    LLMResponse,
    LLMToolCall,
    LLMToolSpec,
    LLMUsage,
    MessageRole,
)

__all__ = [
    "FinishReason",
    "LLMClient",
    "LLMConfig",
    "LLMMessage",
    "LLMRequest",
    "LLMResponse",
    "LLMToolCall",
    "LLMToolSpec",
    "LLMUsage",
    "MessageRole",
]
