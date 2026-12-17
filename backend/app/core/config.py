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
    # 默认值仅兜底；实际连接串从 .env 的 DATABASE_URL 读取
    database_url: str = "sqlite+aiosqlite:///./assistant.db"

    # 大模型(支持 openai_compatible/openai、anthropic、gemini;不配置时聊天走本地回显)
    # 协议：openai_compatible/openai、anthropic、gemini
    llm_provider: str = "openai_compatible"
    llm_model: str = ""                      # 模型名(如 gpt-4o-mini / deepseek-chat)
    llm_api_key: str = ""                    # 密钥
    llm_base_url: str = ""                   # 端点(如 https://api.openai.com/v1)
    llm_temperature: float = 0.2            # 采样温度
    llm_timeout: float = 60.0                # 单次 HTTP 请求超时(秒)
    llm_stream_total_timeout: float = 120.0  # 单次模型流式调用总超时(秒,含等待完整结束)
    llm_max_retries: int = 1                 # 预留:重试次数

    # 用户级长期记忆 Embedding（独立于聊天模型；未配置时跳过向量写入与召回）
    embedding_base_url: str = ""              # OpenAI 兼容端点，如 https://api.openai.com/v1
    embedding_api_key: str = ""               # 密钥；留空时复用 LLM_API_KEY
    embedding_model: str = ""                 # 如 text-embedding-3-small
    embedding_dimensions: int = 1536          # 必须与所选模型及 vector 列维度一致
    embedding_timeout: float = 20.0           # 单次 Embedding 请求超时（秒）
    memory_top_k: int = 5                     # 每轮注入的相关长期记忆条数
    memory_recall_min_similarity: float = 0.58  # 召回最低余弦相似度，低于则不注入
    memory_dedupe_similarity: float = 0.92    # 新增去重阈值；相似内容不自动覆盖旧记忆

    # 共享客服知识库 RAG（所有用户检索同一份 active 资料）
    knowledge_enabled: bool = True            # 总开关；关闭时完全跳过知识库
    knowledge_top_k: int = 5                  # rerank 后默认 TopN，可按需调整
    knowledge_candidate_k: int = 30           # 向量候选数，参与 RRF 融合
    knowledge_hybrid_enabled: bool = True     # 向量 + BM25/关键词混合检索
    knowledge_keyword_candidate_k: int = 30   # 关键词候选数
    knowledge_keyword_min_coverage: float = 0.25  # 查询词至少覆盖比例，抑制单字噪声
    knowledge_graph_enabled: bool = True      # 实体关系/共现图召回通道
    knowledge_graph_candidate_k: int = 30     # 图谱一度关系扩展后的候选数
    knowledge_graph_min_coverage: float = 0.25  # 查询实体至少覆盖比例
    knowledge_graph_llm_enabled: bool = True  # 主 LLM 抽取关系；失败降级共现图
    knowledge_graph_batch_chars: int = 12000  # 单次图谱抽取最多发送字符数
    knowledge_rrf_k: int = 60                 # RRF 名次平滑常数
    knowledge_rerank_enabled: bool = True     # RRF 后执行 Cross-Encoder 精排
    knowledge_rerank_candidate_k: int = 30    # 融合后进入 rerank 的候选数
    rerank_base_url: str = ""                 # 留空复用 EMBEDDING_BASE_URL
    rerank_api_key: str = ""                  # 留空复用 EMBEDDING_API_KEY/LLM_API_KEY
    rerank_model: str = "BAAI/bge-reranker-v2-m3"  # Cross-Encoder 精排模型
    rerank_timeout: float = 20.0
    knowledge_min_similarity: float = 0.60    # 资料片段最低余弦相似度，需用真实问题校准
    knowledge_chunk_size: int = 700           # 单个片段目标字符数
    knowledge_chunk_overlap: int = 100        # 相邻片段重叠字符数
    knowledge_min_chunk_chars: int = 80       # 寻找段落边界时允许的最小片段长度
    knowledge_max_upload_mb: int = 20         # 单个上传文件大小上限（MB）
    knowledge_legacy_owner_user_id: str = ""  # 旧共享资料迁移所有者；留空取最早注册用户

    cors_origins: str = "http://localhost:5173,http://127.0.0.1:5173"

    # 博查搜索 MCP(国内直连；密钥通过环境变量注入，禁止写入代码)
    bocha_api_key: str = ""                           # 博查开放平台 API Key
    bocha_mcp_url: str = "https://mcp.bocha.cn/mcp"  # 官方 Streamable HTTP 端点
    bocha_mcp_timeout: float = 20.0                   # 单次 MCP 搜索总超时(秒)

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
