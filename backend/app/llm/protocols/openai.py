"""OpenAI 兼容协议(/chat/completions)的请求/响应结构体与转换。

适用:OpenAI、DeepSeek、Kimi、通义、vLLM、各类 OpenAI 网关。
字段名与官方 API 一致;extra="allow" 保留网关扩展字段。
"""

import json  # 标准库:工具参数在协议里是 JSON 字符串,需与 dict 互转
from typing import Any, Literal

from pydantic import BaseModel, ConfigDict

from ..types import (
    FinishReason,
    LLMRequest,
    LLMResponse,
    LLMToolCall,
    LLMToolCallDelta,
    LLMUsage,
)


class ProtocolModel(BaseModel):
    """协议模型基类:允许并保留上游/网关的扩展字段。"""

    model_config = ConfigDict(extra="allow")


# ---------- 请求 ----------

class ChatMessage(ProtocolModel):
    """请求 messages[] 元素:一条对话消息。"""

    role:         Literal["system", "user", "assistant", "tool"]  # 消息角色
    content:      str | None = None   # 文本内容(纯工具调用时可为 null)
    name:         str | None = None   # 可选:参与者/工具名
    tool_call_id: str | None = None   # role=tool 时必填
    tool_calls:   list[dict[str, Any]] = []  # assistant 消息声明的工具调用(多轮回传时原样带上)


class ChatCompletionRequest(ProtocolModel):
    """POST /chat/completions 请求体(常用字段;扩展字段可 extra 传入)。"""

    model:             str                            # 模型名
    messages:          list[ChatMessage]              # 对话消息列表
    temperature:       float | None = None            # 采样温度 0~2
    top_p:             float | None = None            # 核采样
    max_tokens:        int | None = None             # 最大生成 token
    stream:            bool = False                  # true → SSE
    stop:              list[str] | str | None = None # 停止词
    presence_penalty:  float | None = None           # 存在惩罚
    frequency_penalty: float | None = None           # 频率惩罚
    user:              str | None = None             # 终端用户标识
    seed:              int | None = None             # 采样种子
    tools:             list[dict[str, Any]] = []      # 可用工具声明(OpenAI function 格式)
    tool_choice:       str | dict[str, Any] | None = None  # auto/none/指定工具
    stream_options:    dict[str, Any] | None = None   # 流式选项(如 include_usage)


# ---------- 非流式响应 ----------

class FunctionCall(ProtocolModel):
    """tool_calls[].function:函数名与参数(JSON 字符串)。"""

    name:      str = ""  # 函数名
    arguments: str = "{}"  # 参数,JSON 字符串


class ToolCall(ProtocolModel):
    """响应消息里的一次工具调用。"""

    id:       str = ""            # 工具调用 ID(回传 tool 消息时用)
    type:     str = "function"    # 固定 function
    function: FunctionCall = FunctionCall()


class ResponseMessage(ProtocolModel):
    """响应 choices[].message。"""

    role:       str = "assistant"        # 固定 assistant
    content:    str | None = None        # 生成文本(纯工具调用时为 null)
    refusal:    str | None = None        # 拒答内容
    tool_calls: list[ToolCall] = []      # 模型声明的工具调用


class Choice(ProtocolModel):
    """响应 choices[] 元素。"""

    index:         int = 0                            # 候选序号
    message:       ResponseMessage = ResponseMessage() # 生成的消息
    finish_reason: str | None = None                  # stop/length/...


class Usage(ProtocolModel):
    """响应 usage:token 用量。"""

    prompt_tokens:     int = 0  # 输入 token
    completion_tokens: int = 0  # 输出 token
    total_tokens:      int = 0  # 总 token


class ChatCompletionResponse(ProtocolModel):
    """非流式响应体。"""

    id:      str = ""                # 补全 ID
    object:  str = "chat.completion"  # 对象类型
    created: int = 0                 # 创建时间(Unix 秒)
    model:   str = ""                # 实际模型
    choices: list[Choice] = []       # 候选列表
    usage:   Usage | None = None     # token 用量


# ---------- 流式 chunk ----------

class DeltaToolFunction(ProtocolModel):
    """流式工具调用分片的 function:name 通常只在首片,arguments 为增量串。"""

    name:      str | None = None
    arguments: str | None = None


class DeltaToolCall(ProtocolModel):
    """流式 delta.tool_calls[] 元素,按 index 归并。"""

    index:    int = 0
    id:       str | None = None
    type:     str | None = None
    function: DeltaToolFunction | None = None


class DeltaMessage(ProtocolModel):
    """流式 choices[].delta:本次增量。"""

    role:       str | None = None            # 通常首 chunk 带 role
    content:    str | None = None            # 文本增量
    refusal:    str | None = None            # 拒答增量
    tool_calls: list[DeltaToolCall] = []     # 工具调用分片


class ChunkChoice(ProtocolModel):
    """流式 chunk 的 choices[] 元素。"""

    index:         int = 0                         # 候选序号
    delta:         DeltaMessage = DeltaMessage()   # 增量内容
    finish_reason: str | None = None               # 结束原因


class ChatCompletionChunk(ProtocolModel):
    """SSE 单个 data 帧;流以 data: [DONE] 结束。"""

    id:      str = ""                        # 补全 ID
    object:  str = "chat.completion.chunk"   # 对象类型
    created: int = 0                         # 创建时间
    model:   str = ""                        # 模型名
    choices: list[ChunkChoice] = []          # 增量候选
    usage:   Usage | None = None             # 用量(需 stream_options 开启)


# ---------- 与业务 DTO 的互转 ----------

def build_request(request: LLMRequest, model: str, temperature: float, *, stream: bool) -> ChatCompletionRequest:
    """业务 LLMRequest → OpenAI 协议请求结构体。"""
    messages: list[ChatMessage] = []
    for m in request.messages:
        # assistant 的工具调用声明要按 OpenAI 形状回传,模型才能把后续 tool 结果对上号
        tool_calls = [
            {
                "id": tc.id,
                "type": "function",
                "function": {"name": tc.name, "arguments": json.dumps(tc.arguments, ensure_ascii=False)},
            }
            for tc in m.tool_calls
        ]
        messages.append(
            ChatMessage(
                role=m.role,
                content=m.content,
                name=m.name,
                tool_call_id=m.tool_call_id,
                tool_calls=tool_calls,
            )
        )
    return ChatCompletionRequest(
        model=request.model or model,
        messages=messages,
        temperature=request.temperature if request.temperature is not None else temperature,
        max_tokens=request.max_tokens,
        stop=request.stop,
        stream=stream,
        tools=[t.to_openai_tool() for t in request.tools],
        stream_options={"include_usage": True} if stream else None,
    )


def parse_response(data: dict[str, Any]) -> LLMResponse:
    """OpenAI 协议响应 JSON → 业务 LLMResponse。"""
    resp = ChatCompletionResponse.model_validate(data)
    choice = resp.choices[0] if resp.choices else None
    usage = resp.usage or Usage()

    tool_calls: list[LLMToolCall] = []
    for tc in (choice.message.tool_calls if choice else []):
        try:
            args = json.loads(tc.function.arguments or "{}")
        except json.JSONDecodeError:
            args = {}
        tool_calls.append(LLMToolCall(id=tc.id, name=tc.function.name, arguments=args))

    return LLMResponse(
        text=(choice.message.content if choice else None) or "",
        tool_calls=tool_calls,
        usage=LLMUsage(
            input_tokens=usage.prompt_tokens,
            output_tokens=usage.completion_tokens,
            total_tokens=usage.total_tokens,
        ),
        finish_reason=FinishReason(choice.finish_reason) if choice and choice.finish_reason in FinishReason._value2member_map_ else FinishReason.UNKNOWN,
        model=resp.model or None,
        raw=data,
    )


def parse_stream_chunk(
    data_line: str,
) -> tuple[str, list[LLMToolCallDelta], LLMUsage | None, str]:
    """解析一行 SSE data → 文本、工具分片、用量、模型名。"""
    empty = ("", [], None, "")
    if data_line == "[DONE]":
        return empty
    try:
        chunk = ChatCompletionChunk.model_validate_json(data_line)
    except ValueError:
        return empty

    usage = (
        LLMUsage(
            input_tokens=chunk.usage.prompt_tokens,
            output_tokens=chunk.usage.completion_tokens,
            total_tokens=chunk.usage.total_tokens,
        )
        if chunk.usage
        else None
    )
    if not chunk.choices:
        return "", [], usage, chunk.model

    delta = chunk.choices[0].delta
    text = delta.content or ""
    tool_deltas = [
        LLMToolCallDelta(
            index=tc.index,
            id=tc.id or "",
            name=(tc.function.name if tc.function and tc.function.name else ""),
            arguments_delta=(tc.function.arguments if tc.function and tc.function.arguments else ""),
        )
        for tc in delta.tool_calls
    ]
    return text, tool_deltas, usage, chunk.model


def parse_stream_data(data_line: str) -> str | None:
    """兼容旧接口:只取文本增量。"""
    text, _, _, _ = parse_stream_chunk(data_line)
    return text or None
