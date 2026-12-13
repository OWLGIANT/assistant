from functools import lru_cache

from pydantic_settings import BaseSettings, SettingsConfigDict


class Settings(BaseSettings):
    model_config = SettingsConfigDict(
        env_file=".env",
        env_file_encoding="utf-8",
        case_sensitive=False,
        extra="ignore",
    )

    app_name: str = "Assistant API"
    app_env: str = "development"
    debug: bool = False
    api_v1_prefix: str = "/api/v1"
    database_url: str = "sqlite+aiosqlite:///./assistant.db"  # 数据库连接串(默认值仅兜底,实际值从 .env 的 DATABASE_URL 读取)

    # 大模型(支持 openai_compatible/openai、anthropic、gemini;不配置时聊天走本地回显)
    llm_provider: str = "openai_compatible"  # 协议:openai_compatible/openai、anthropic、gemini
    llm_model: str = ""                      # 模型名(如 gpt-4o-mini / deepseek-chat)
    llm_api_key: str = ""                    # 密钥
    llm_base_url: str = ""                   # 端点(如 https://api.openai.com/v1)
    llm_temperature: float = 0.2            # 采样温度
    llm_timeout: float = 60.0                # 单次 HTTP 请求超时(秒)
    llm_stream_total_timeout: float = 120.0  # 单次模型流式调用总超时(秒,含等待完整结束)
    llm_max_retries: int = 1                 # 预留:重试次数

    cors_origins: str = "http://localhost:5173,http://127.0.0.1:5173"

    @property
    def cors_origin_list(self) -> list[str]:
        return [
            origin.strip()
            for origin in self.cors_origins.split(",")
            if origin.strip()
        ]


@lru_cache
def get_settings() -> Settings:
    return Settings()
