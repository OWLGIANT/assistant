"""provider 无关的聊天请求/响应 DTO。

业务代码只构造/读取这些结构,不直接拼 OpenAI 的请求 JSON;
client.py 负责与 OpenAI 兼容协议互转。
"""

from dataclasses import dataclass, field
from enum import StrEnum  # 标准库:字符串枚举——可直接当 str 序列化,又有类型约束
from typing import Any


class MessageRole(StrEnum):
    """消息角色(替代裸字符串,等价 Go 的 const 枚举)。"""

    SYSTEM    = "system"     # 系统提示词
    USER      = "user"       # 用户消息
    ASSISTANT = "assistant"  # 模型回复/工具调用声明
    TOOL      = "tool"       # 工具执行结果(必须带 tool_call_id)


class FinishReason(StrEnum):
    """模型结束原因。"""

    STOP           = "stop"            # 正常结束
    TOOL_CALLS     = "tool_calls"      # 模型要求调用工具
    LENGTH         = "length"          # 达到 max_tokens
    CONTENT_FILTER = "content_filter"  # 内容安全拦截
    ERROR          = "error"           # 运行错误
    UNKNOWN        = "unknown"         # 未知/未返回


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

    role:         MessageRole | str
    content:      str = ""
    tool_call_id: str | None = None
    name:         str | None = None
    tool_calls:   list[LLMToolCall] = field(default_factory=list)

    def __post_init__(self) -> None:
        # 允许传裸字符串(如 role="tool"),统一转枚举;非法值直接报错
        role = MessageRole(self.role)
        object.__setattr__(self, "role", role)
        if role == MessageRole.TOOL and not self.tool_call_id:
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
            conversation.insert(0, LLMMessage(role=MessageRole.SYSTEM, content=system))
        conversation.append(LLMMessage(role=MessageRole.USER, content=prompt))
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
    """流式事件增量:text 为文本片段;tool_calls 在流结束时聚合返回。"""

    text:             str = ""
    tool_calls:       list[LLMToolCall] = field(default_factory=list)
    usage:            LLMUsage | None = None  # 供应商在流末尾返回的累计用量
    model:            str = ""                # 供应商响应中的实际模型名


@dataclass(frozen=True)
class LLMResponse:
    """provider 无关的完整响应。

    text 为最终文本;finish_reason 表示结束原因;usage 为 token 用量;
    raw 保留上游原始 JSON,仅供诊断,业务代码不要依赖。
    """

    text:          str = ""
    tool_calls:    list[LLMToolCall] = field(default_factory=list)
    usage:         LLMUsage = field(default_factory=LLMUsage)
    finish_reason: FinishReason = FinishReason.UNKNOWN
    model:         str | None = None
    raw:           Any = None
