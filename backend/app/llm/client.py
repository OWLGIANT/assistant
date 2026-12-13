"""统一 LLM 门面:按 provider 分派到不同协议实现,业务代码只接触 LLMRequest/LLMResponse。

支持的 provider:
- openai_compatible / openai: OpenAI、DeepSeek、Kimi、通义、vLLM 等(/chat/completions)
- anthropic:                  Claude 原生 Messages API(/v1/messages)
- gemini:                     Google Gemini generateContent

各协议的请求/响应结构体在 protocols/<name>.py;本类只负责 HTTP 收发与分派。
"""

import httpx  # 外部:异步 HTTP 客户端

from app.core.logging import get_logger  # 内部:统一日志(自动带 request_id)

from .config import LLMConfig
from .protocols import anthropic, gemini, openai  # 内部:三套协议实现
from .types import LLMRequest, LLMResponse, LLMStreamEvent, LLMToolCall

logger = get_logger(__name__)

# 支持的 provider 名(归一化后)
SUPPORTED_PROVIDERS = ("openai_compatible", "openai", "anthropic", "gemini")


class LLMClient:
    """一次业务调用的模型客户端;配置冻结,可在同一轮内复用。"""

    def __init__(self, config: LLMConfig):
        if config.normalized_provider not in SUPPORTED_PROVIDERS:
            raise ValueError(
                f"不支持的 LLM_PROVIDER={config.provider!r};"
                f"当前支持: {', '.join(SUPPORTED_PROVIDERS)}"
            )
        self.config = config
        self._http: httpx.AsyncClient | None = None

    @classmethod
    def from_settings(cls, settings, **overrides) -> "LLMClient":
        """从全局 Settings 构建(llm_model/llm_api_key/llm_base_url 等字段)。"""
        return cls(LLMConfig.from_settings(settings, **overrides))

    @property
    def provider(self) -> str:
        return self.config.normalized_provider

    @property
    def http(self) -> httpx.AsyncClient:
        """惰性创建并复用连接池;close() 时统一释放。"""
        if self._http is None or self._http.is_closed:
            self._http = httpx.AsyncClient(timeout=self.config.timeout)
        return self._http

    async def close(self) -> None:
        """关闭底层连接池(应用退出时调用)。"""
        if self._http is not None and not self._http.is_closed:
            await self._http.aclose()

    # ---------- 端点与鉴权(各协议不同) ----------

    @property
    def _endpoint(self) -> str:
        """按协议拼接完整请求 URL。"""
        base = self.config.base_url.rstrip("/")
        if self.provider in ("openai_compatible", "openai"):
            if base.endswith("/chat/completions"):
                return base
            return f"{base}/chat/completions"
        if self.provider == "anthropic":
            if base.endswith("/messages"):
                return base
            return f"{base}/v1/messages" if not base.endswith("/v1") else f"{base}/messages"
        # gemini:模型名在路径里,key 走 query 参数
        return f"{base}/models/{self.config.model}:generateContent"

    def _headers(self) -> dict[str, str]:
        """按协议返回鉴权头。"""
        if self.provider == "anthropic":
            return {
                "x-api-key": self.config.api_key,
                "anthropic-version": anthropic.ANTHROPIC_VERSION,
                "Content-Type": "application/json",
            }
        return {
            "Authorization": f"Bearer {self.config.api_key}",
            "Content-Type": "application/json",
        }

    def _query_params(self) -> dict[str, str] | None:
        """Gemini 用 query 参数传 key;其余协议返回 None。"""
        if self.provider == "gemini":
            return {"key": self.config.api_key}
        return None

    # ---------- 请求构造(委托给协议层) ----------

    def _build_json(self, request: LLMRequest, *, stream: bool) -> dict:
        """业务请求 → 协议请求体(已排除 None 字段)。"""
        if self.provider in ("openai_compatible", "openai"):
            model = openai.build_request(
                request, self.config.model, self.config.temperature, stream=stream
            )
        elif self.provider == "anthropic":
            model = anthropic.build_request(
                request, self.config.model, self.config.temperature, stream=stream
            )
        else:
            model = gemini.build_request(request, self.config.temperature)
        return model.model_dump(exclude_none=True)

    # ---------- 对外调用 ----------

    async def invoke(self, request: LLMRequest) -> LLMResponse:
        """非流式调用:返回统一 LLMResponse;上游非 2xx 抛 HTTPStatusError。"""
        resp = await self.http.post(
            self._endpoint,
            headers=self._headers(),
            params=self._query_params(),
            json=self._build_json(request, stream=False),
        )
        resp.raise_for_status()
        data = resp.json()

        if self.provider in ("openai_compatible", "openai"):
            return openai.parse_response(data)
        if self.provider == "anthropic":
            return anthropic.parse_response(data)
        return gemini.parse_response(data)

    async def complete(self, prompt: str, *, system: str | None = None, **options) -> LLMResponse:
        """单轮文本便捷入口。"""
        return await self.invoke(LLMRequest.text(prompt, system=system, **options))

    async def stream_events(self, request: LLMRequest):
        """流式调用(含工具调用):逐 chunk 产出 LLMStreamEvent。

        - 文本增量放在 event.text,调用方直接转发;
        - 工具调用分片在本方法内按 index 聚合,流结束时通过最后一个事件的
          event.tool_calls 一次性给出完整调用列表(Anthropic/Gemini 暂不支持工具)。
        """
        if self.provider not in ("openai_compatible", "openai"):
            # 其他协议暂无工具调用:退化为纯文本流
            async for delta in self.stream(request):
                yield LLMStreamEvent(text=delta)
            return

        # index → [id, name, arguments 文本缓冲]
        builders: dict[int, list[str]] = {}

        async with self.http.stream(
            "POST",
            self._endpoint,
            headers=self._headers(),
            params=self._query_params(),
            json=self._build_json(request, stream=True),
        ) as resp:
            resp.raise_for_status()
            async for line in resp.aiter_lines():
                if not line.startswith("data: "):
                    continue
                data_line = line[6:].strip()
                text, deltas, usage, model = openai.parse_stream_chunk(data_line)
                if text or usage is not None or model:
                    yield LLMStreamEvent(text=text, usage=usage, model=model)
                for d in deltas:
                    slot = builders.setdefault(d.index, ["", "", ""])
                    if d.id:
                        slot[0] = d.id
                    if d.name:
                        slot[1] += d.name
                    if d.arguments_delta:
                        slot[2] += d.arguments_delta

        # 流结束:聚合参数 JSON 并输出完整工具调用
        import json as _json
        calls: list[LLMToolCall] = []
        for _idx, (call_id, name, args_raw) in sorted(builders.items()):
            try:
                args = _json.loads(args_raw or "{}")
            except _json.JSONDecodeError:
                args = {}
            calls.append(LLMToolCall(id=call_id, name=name, arguments=args))
        if calls:
            yield LLMStreamEvent(tool_calls=calls)

    async def stream(self, request: LLMRequest):
        """流式调用:逐段 yield 文本增量。

        OpenAI/Anthropic/Gemini 的 SSE 都是 `data: <json>` 行,
        差异只在 JSON 结构,由各协议 parse_stream_data 解析。
        """
        async with self.http.stream(
            "POST",
            self._endpoint,
            headers=self._headers(),
            params=self._query_params(),
            json=self._build_json(request, stream=True),
        ) as resp:
            resp.raise_for_status()
            async for line in resp.aiter_lines():
                if not line.startswith("data: "):
                    continue
                data_line = line[6:].strip()
                if self.provider in ("openai_compatible", "openai"):
                    delta = openai.parse_stream_data(data_line)
                elif self.provider == "anthropic":
                    delta = anthropic.parse_stream_data(data_line)
                else:
                    delta = gemini.parse_stream_data(data_line)
                if delta:
                    yield delta
