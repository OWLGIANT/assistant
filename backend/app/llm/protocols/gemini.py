"""Google Gemini generateContent 协议结构体与转换。

端点:POST {base_url}/models/{model}:generateContent?key=API_KEY
流式::streamGenerateContent?alt=sse(SSE data 帧是 GenerateContentResponse)。
与 OpenAI 的差异:
- 对话放在 contents[],每段 {role: user/model, parts: [{text}]};
- system 提示词在 systemInstruction.parts;
- token 用量在 usageMetadata(promptTokenCount/candidatesTokenCount/totalTokenCount)。
"""

from typing import Any, Literal

from pydantic import BaseModel, ConfigDict

from ..types import LLMRequest, LLMResponse, LLMUsage, MessageRole, FinishReason


class ProtocolModel(BaseModel):
    model_config = ConfigDict(extra="allow")


# ---------- 请求 ----------

class Part(ProtocolModel):
    """内容块:当前只用文本。"""

    text: str = ""  # 文本内容


class Content(ProtocolModel):
    """contents[] 元素:一轮对话。"""

    role:    Literal["user", "model"]  # Gemini 用 model 表示 assistant
    parts:   list[Part]                # 内容块列表


class SystemInstruction(ProtocolModel):
    """systemInstruction:系统提示词(结构与 Content 相同但无 role)。"""

    parts: list[Part]


class GenerationConfig(ProtocolModel):
    """generationConfig:生成参数。"""

    temperature:      float | None = None  # 采样温度 0~2
    maxOutputTokens:  int | None = None    # 最大输出 token
    stopSequences:    list[str] | None = None  # 停止序列


class GeminiRequest(ProtocolModel):
    """generateContent 请求体。"""

    contents:          list[Content]             # 对话内容
    systemInstruction: SystemInstruction | None = None  # 系统提示词
    generationConfig:  GenerationConfig | None = None   # 生成参数


# ---------- 响应 ----------

class Candidate(ProtocolModel):
    """candidates[] 元素:一个候选回复。"""

    content:       Content | None = None  # 生成内容(role=model)
    finishReason:  str | None = None       # STOP/MAX_TOKENS/SAFETY/...


class UsageMetadata(ProtocolModel):
    """usageMetadata:token 用量。"""

    promptTokenCount:     int = 0  # 输入 token
    candidatesTokenCount: int = 0  # 输出 token
    totalTokenCount:      int = 0  # 总 token


class GeminiResponse(ProtocolModel):
    """generateContent 响应体(流式 chunk 同构)。"""

    candidates:    list[Candidate] = []      # 候选列表
    usageMetadata: UsageMetadata | None = None  # token 用量


# ---------- 转换 ----------

def build_request(request: LLMRequest, temperature: float) -> GeminiRequest:
    """业务 LLMRequest → Gemini 请求(system 抽出,assistant→model)。"""
    system_parts: list[Part] = []
    contents: list[Content] = []
    for m in request.messages:
        if m.role == MessageRole.SYSTEM:
            system_parts.append(Part(text=m.content))
        elif m.role in (MessageRole.USER, MessageRole.ASSISTANT):
            contents.append(
                Content(
                    role="model" if m.role == MessageRole.ASSISTANT else "user",
                    parts=[Part(text=m.content)],
                )
            )
    stop = request.stop if isinstance(request.stop, list) else None
    return GeminiRequest(
        contents=contents,
        systemInstruction=SystemInstruction(parts=system_parts) if system_parts else None,
        generationConfig=GenerationConfig(
            temperature=request.temperature if request.temperature is not None else temperature,
            maxOutputTokens=request.max_tokens,
            stopSequences=stop,
        ),
    )


def parse_response(data: dict[str, Any]) -> LLMResponse:
    """Gemini 响应 JSON → 业务 LLMResponse。"""
    resp = GeminiResponse.model_validate(data)
    text = ""
    finish = FinishReason.UNKNOWN
    if resp.candidates:
        cand = resp.candidates[0]
        if cand.content:
            text = "".join(p.text for p in cand.content.parts)
        finish = {
            "STOP": FinishReason.STOP,
            "MAX_TOKENS": FinishReason.LENGTH,
            "SAFETY": FinishReason.CONTENT_FILTER,
        }.get(cand.finishReason or "", FinishReason.UNKNOWN)
    usage = resp.usageMetadata or UsageMetadata()
    return LLMResponse(
        text=text,
        usage=LLMUsage(
            input_tokens=usage.promptTokenCount,
            output_tokens=usage.candidatesTokenCount,
            total_tokens=usage.totalTokenCount,
        ),
        finish_reason=finish,
        raw=data,
    )


def parse_stream_data(data_line: str) -> str | None:
    """解析 Gemini SSE data chunk,返回文本增量。"""
    try:
        resp = GeminiResponse.model_validate_json(data_line)
    except ValueError:
        return None
    if not resp.candidates or not resp.candidates[0].content:
        return None
    text = "".join(p.text for p in resp.candidates[0].content.parts)
    return text or None
