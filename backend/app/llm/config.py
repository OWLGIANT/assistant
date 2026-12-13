"""LLM 配置:从全局 Settings 适配,不让 llm 包反向依赖 api 层。

provider 当前只支持 openai_compatible(OpenAI/DeepSeek/Kimi/通义等兼容端点),
以后加原生 Anthropic/Gemini 时在 client 内按 provider 分派即可。
"""

from dataclasses import dataclass, fields, replace
from typing import Any


@dataclass(frozen=True)
class LLMConfig:
    """一次模型客户端构建所需的全部参数(冻结,可安全复用)。"""

    model: str                                  # 模型名(如 gpt-4o / deepseek-chat)
    api_key: str = ""                           # 鉴权密钥(为空时由上游返回鉴权错误)
    base_url: str = ""                          # 兼容端点根地址(如 https://api.openai.com/v1)
    provider: str = "openai_compatible"         # 协议类型
    temperature: float = 0.2                    # 采样温度
    timeout: float = 60.0                       # 单次 HTTP 请求超时(秒)
    stream_total_timeout: float = 120.0         # 单次流式调用总超时(秒)
    max_retries: int = 1                        # 失败重试次数(预留)

    @classmethod
    def from_settings(cls, settings: Any, **overrides: Any) -> "LLMConfig":
        """从 Settings 读取 llm_* 字段;overrides 只覆盖本次调用需要的项。"""
        if isinstance(settings, cls):
            config = settings
        else:
            config = cls(
                model=getattr(settings, "llm_model", ""),
                api_key=getattr(settings, "llm_api_key", ""),
                base_url=getattr(settings, "llm_base_url", ""),
                provider=getattr(settings, "llm_provider", "openai_compatible"),
                temperature=getattr(settings, "llm_temperature", 0.2),
                timeout=getattr(settings, "llm_timeout", 60.0),
                stream_total_timeout=getattr(
                    settings, "llm_stream_total_timeout", 120.0
                ),
                max_retries=getattr(settings, "llm_max_retries", 1),
            )
        if overrides:
            known = {f.name for f in fields(cls)}
            unknown = set(overrides) - known
            if unknown:
                raise ValueError(f"未知 LLMConfig 字段: {sorted(unknown)}")
            config = replace(config, **overrides)
        return config

    @property
    def normalized_provider(self) -> str:
        """统一 provider 写法:大小写、连字符与下划线不影响路由。"""
        return (self.provider or "").strip().lower().replace("-", "_")

    @property
    def is_configured(self) -> bool:
        """是否具备发起真实请求的最小配置(base_url + model)。"""
        return bool(self.base_url and self.model)
