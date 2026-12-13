"""provider 无关的聊天请求/响应 DTO。

业务代码只构造/读取这些结构,不直接拼 OpenAI 的请求 JSON;
client.py 负责与 OpenAI 兼容协议互转。
"""

from dataclasses import dataclass, field
from typing import Any, Literal

MessageRole  = Literal["system", "user", "assistant", "tool"]
FinishReason = Literal["stop", "tool_calls", "length", "content_filter", "error", "unknown"]


@dataclass(frozen=True)
class LLMToolCall:
    """模型声明的一次工具调用;arguments 已解析为 dict。"""

    id:        str
    name:      str
    arguments: dict[str, Any] = field(default_factory=dict)


@dataclass(frozen=True)
class LLMToolSpec:
    """传给模型的工具声明;parameters 使用 JSON Schema。"""

    name:        str
    description: str = ""
    parameters:  dict[str, Any] = field(default_factory=dict)

    def to_openai_tool(self) -> dict[str, Any]:
        """转换为 OpenAI tools[] 元素(Anthropic/Gemini 转换在各自协议层)。"""
        return {
            "type": "function",
            "function": {
                "name": self.name,
                "description": self.description,
                "parameters": self.parameters or {"type": "object", "properties": {}},
            },
        }


@dataclass(frozen=True)
class LLMMessage:
    """一条对话消息。tool 消息必须带 tool_call_id;assistant 可带 tool_calls。"""

    role:         MessageRole
    content:      str = ""
    tool_call_id: str | None = None
    name:         str | None = None
    tool_calls:   list[LLMToolCall] = field(default_factory=list)

    def __post_init__(self) -> None:
        if self.role not in ("system", "user", "assistant", "tool"):
            raise ValueError(f"不支持的消息角色: {self.role}")
        if self.role == "tool" and not self.tool_call_id:
            raise ValueError("tool 消息必须提供 tool_call_id")


@dataclass(frozen=True)
class LLMUsage:
    """token 用量。"""

    input_tokens:  int = 0
    output_tokens: int = 0
    total_tokens:  int = 0


@dataclass(frozen=True)
class LLMRequest:
    """一次聊天请求的完整参数;None 字段不下发,沿用服务端默认值。"""

    messages:    list[LLMMessage]
    model:       str | None = None
    temperature: float | None = None
    max_tokens:  int | None = None
    stop:        list[str] | None = None
    tools:       list[LLMToolSpec] = field(default_factory=list)  # 可调用工具白名单

    def __post_init__(self) -> None:
        if not self.messages:
            raise ValueError("LLMRequest.messages 不能为空")
        if self.temperature is not None and not 0 <= self.temperature <= 2:
            raise ValueError("temperature 必须在 0~2 之间")
        if self.max_tokens is not None and self.max_tokens <= 0:
            raise ValueError("max_tokens 必须为正整数")

    @classmethod
    def text(
        cls,
        prompt: str,
        *,
        system: str | None = None,
        history: list[LLMMessage] | None = None,
        **options: Any,
    ) -> "LLMRequest":
        """快速构造单轮文本请求:system(可选)+ 历史消息 + 本轮 user。"""
        conversation = list(history or [])
        if system:
            conversation.insert(0, LLMMessage(role="system", content=system))
        conversation.append(LLMMessage(role="user", content=prompt))
        return cls(messages=conversation, **options)


@dataclass(frozen=True)
class LLMToolCallDelta:
    """流式 tool_calls 分片:按 index 聚合,id/name 通常只在首个分片出现。"""

    index:           int
    id:              str = ""
    name:            str = ""
    arguments_delta: str = ""


@dataclass(frozen=True)
class LLMStreamEvent:
    """流式事件增量:text 为文本片段;tool_calls 仅在该轮流结束时给出聚合完整列表。"""

    text:             str = ""
    tool_calls:       list[LLMToolCall] = field(default_factory=list)


@dataclass(frozen=True)
class LLMResponse:
    """provider 无关的完整响应。

    text 为最终文本;finish_reason 表示结束原因;usage 为 token 用量;
    raw 保留上游原始 JSON,仅供诊断,业务代码不要依赖。
    """

    text:          str = ""
    tool_calls:    list[LLMToolCall] = field(default_factory=list)
    usage:         LLMUsage = field(default_factory=LLMUsage)
    finish_reason: FinishReason = "unknown"
    model:         str | None = None
    raw:           Any = None
