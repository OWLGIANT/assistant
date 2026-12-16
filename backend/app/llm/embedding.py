"""OpenAI 兼容 Embedding 客户端，仅供长期记忆等向量化场景使用。"""

import httpx

from app.core.config import get_settings
from app.core.logging import get_logger

logger = get_logger(__name__)


class EmbeddingClient:
    """独立配置的文本向量化客户端；未配置模型时视为不可用。"""

    def __init__(
        self,
        *,
        base_url: str,
        api_key: str,
        model: str,
        dimensions: int,
        timeout: float = 20.0,
    ) -> None:
        self.base_url = base_url.rstrip("/")
        self.api_key = api_key
        self.model = model
        self.dimensions = dimensions
        self.timeout = timeout

    @property
    def is_configured(self) -> bool:
        """是否具备调用 /embeddings 的最小配置。"""
        return bool(self.base_url and self.model)

    async def embed(self, text: str) -> list[float]:
        """生成单条文本向量，保持 OpenAI 单字符串请求格式。"""
        vectors = await self._embed_request(text, expected_count=1)
        return vectors[0]

    async def embed_batch(self, texts: list[str]) -> list[list[float]]:
        """一次请求生成多条向量，按 API 返回的 index 恢复原始顺序。"""
        if not texts or any(not text.strip() for text in texts):
            raise ValueError("Embedding 文本不能为空")
        return await self._embed_request(texts, expected_count=len(texts))

    async def _embed_request(
        self, input_data: str | list[str], *, expected_count: int
    ) -> list[list[float]]:
        """发送 Embedding 请求并校验数量、序号和维度。"""
        if not self.is_configured:
            raise ValueError("Embedding 未配置")

        async with httpx.AsyncClient(timeout=self.timeout) as client:
            response = await client.post(
                f"{self.base_url}/embeddings",
                headers={"Authorization": f"Bearer {self.api_key}"},
                json={"model": self.model, "input": input_data},
            )
            response.raise_for_status()
            data = response.json()

        items = data.get("data") or []
        if len(items) != expected_count:
            raise ValueError("Embedding 返回结果数量异常")
        ordered: list[list[float] | None] = [None] * expected_count
        for position, item in enumerate(items):
            index = item.get("index", position)
            if not isinstance(index, int) or not 0 <= index < expected_count:
                raise ValueError("Embedding 返回 index 异常")
            vector = item.get("embedding") or []
            if len(vector) != self.dimensions:
                raise ValueError(
                    "Embedding 维度不匹配: "
                    f"expected={self.dimensions}, actual={len(vector)}"
                )
            ordered[index] = [float(value) for value in vector]
        if any(vector is None for vector in ordered):
            raise ValueError("Embedding 返回结果不完整")
        return [vector for vector in ordered if vector is not None]


def get_embedding_client() -> EmbeddingClient:
    """从全局配置构造客户端；密钥留空时回退到聊天模型密钥。"""
    settings = get_settings()
    return EmbeddingClient(
        base_url=settings.embedding_base_url,
        api_key=settings.embedding_api_key or settings.llm_api_key,
        model=settings.embedding_model,
        dimensions=settings.embedding_dimensions,
        timeout=settings.embedding_timeout,
    )
