"""Anthropic Messages 协议(/v1/messages)结构体与转换。

与 OpenAI 的主要差异:
- system 提示词是顶层独立字段,不放在 messages 里;
- 必传 max_tokens;
- 鉴权头 x-api-key + anthropic-version,不用 Bearer;
- 流式是具名事件(message_start/content_block_delta/message_delta/message_stop),
  文本增量在 content_block_delta.delta.text。
"""

from typing import Any, Literal

from pydantic import BaseModel, ConfigDict

from ..types import LLMRequest, LLMResponse, LLMUsage, MessageRole, FinishReason

ANTHROPIC_VERSION = "2023-06-01"


class ProtocolModel(BaseModel):
    model_config = ConfigDict(extra="allow")


# ---------- 请求 ----------

class AnthropicMessage(ProtocolModel):
    """messages[] 元素:Anthropic 只接受 user/assistant 两种角色。"""

    role:    Literal["user", "assistant"]  # 消息角色
    content: str                          # 文本内容


class AnthropicMessagesRequest(ProtocolModel):
    """POST /v1/messages 请求体。"""

    model:        str                       # 模型名(如 claude-sonnet-4-5)
    messages:     list[AnthropicMessage]    # 对话消息(不含 system)
    max_tokens:   int                       # 必传:最大生成 token
    system:       str | None = None         # 系统提示词(顶层字段)
    temperature:  float | None = None       # 采样温度 0~1
    stop_sequences: list[str] | None = None # 停止序列
    stream:       bool = False              # 是否流式


# ---------- 非流式响应 ----------

class ContentBlock(ProtocolModel):
    """响应 content[] 元素;文本块 type=text,后续工具块 type=tool_use。"""

    type: str = "text"  # 块类型
    text: str = ""      # 文本内容


class AnthropicUsage(ProtocolModel):
    """响应 usage:输入/输出 token。"""

    input_tokens:  int = 0  # 输入 token
    output_tokens: int = 0  # 输出 token


class AnthropicMessagesResponse(ProtocolModel):
    """非流式响应体。"""

    id:          str = ""                 # 消息 ID
    type:        str = "message"          # 固定 message
    role:        str = "assistant"        # 固定 assistant
    model:       str = ""                 # 实际模型
    content:     list[ContentBlock] = []  # 内容块列表
    stop_reason: str | None = None        # end_turn/max_tokens/stop_sequence/...
    usage:       AnthropicUsage | None = None  # token 用量


# ---------- 流式事件(只列用到的) ----------

class StreamDelta(ProtocolModel):
    """content_block_delta 事件的 delta:文本增量。"""

    type: str | None = None  # text_delta 等
    text: str | None = None  # 文本增量


class StreamEvent(ProtocolModel):
    """SSE data 帧(anthropic 每个事件 data 是一个 JSON,event: 行可忽略)。"""

    type:  str                    # message_start/content_block_delta/message_delta/message_stop
    delta: StreamDelta | None = None  # content_block_delta 时携带增量


# ---------- 转换 ----------

def build_request(request: LLMRequest, model: str, temperature: float, *, stream: bool, default_max_tokens: int = 1024) -> AnthropicMessagesRequest:
    """业务 LLMRequest → Anthropic 请求:system 消息抽到顶层,tool 角色暂不支持。"""
    system_parts: list[str] = []
    messages: list[AnthropicMessage] = []
    for m in request.messages:
        if m.role == MessageRole.SYSTEM:
            system_parts.append(m.content)
        elif m.role in (MessageRole.USER, MessageRole.ASSISTANT):
            messages.append(AnthropicMessage(role=m.role.value, content=m.content))
        # role=tool 需要 content blocks(tool_result),后续接工具调用时再扩展
    return AnthropicMessagesRequest(
        model=request.model or model,
        messages=messages,
        system="\n".join(system_parts) or None,
        max_tokens=request.max_tokens or default_max_tokens,
        temperature=request.temperature if request.temperature is not None else temperature,
        stop_sequences=request.stop if isinstance(request.stop, list) else None,
        stream=stream,
    )


def parse_response(data: dict[str, Any]) -> LLMResponse:
    """Anthropic 响应 JSON → 业务 LLMResponse。"""
    resp = AnthropicMessagesResponse.model_validate(data)
    text = "".join(block.text for block in resp.content if block.type == "text")
    usage = resp.usage or AnthropicUsage()
    stop_map = {"end_turn": FinishReason.STOP, "max_tokens": FinishReason.LENGTH, "stop_sequence": FinishReason.STOP}
    return LLMResponse(
        text=text,
        usage=LLMUsage(
            input_tokens=usage.input_tokens,
            output_tokens=usage.output_tokens,
            total_tokens=usage.input_tokens + usage.output_tokens,
        ),
        finish_reason=stop_map.get(resp.stop_reason or "", FinishReason.UNKNOWN),
        model=resp.model or None,
        raw=data,
    )


def parse_stream_data(data_line: str) -> str | None:
    """解析 Anthropic SSE data;仅 content_block_delta 的 text_delta 返回文本。"""
    try:
        event = StreamEvent.model_validate_json(data_line)
    except ValueError:
        return None
    if event.type != "content_block_delta" or event.delta is None:
        return None
    return event.delta.text or None
