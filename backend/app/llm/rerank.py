"""OpenAI 兼容 /rerank 客户端；默认关闭，失败时由检索层降级。"""

import httpx

from app.core.config import get_settings


class RerankClient:
    """SiliconFlow bge-reranker 等兼容接口的轻量封装。"""

    def __init__(
        self,
        *,
        base_url: str,
        api_key: str,
        model: str,
        timeout: float = 20.0,
    ) -> None:
        self.base_url = base_url.rstrip("/")
        self.api_key = api_key
        self.model = model
        self.timeout = timeout

    @property
    def is_configured(self) -> bool:
        return bool(self.base_url and self.model)

    async def rerank(
        self, query: str, documents: list[str], *, top_n: int
    ) -> list[tuple[int, float]]:
        """返回（输入下标, 相关性分数），按相关性降序。"""
        if not documents:
            return []
        if not self.is_configured:
            raise ValueError("Rerank 未配置")
        async with httpx.AsyncClient(timeout=self.timeout) as client:
            response = await client.post(
                f"{self.base_url}/rerank",
                headers={"Authorization": f"Bearer {self.api_key}"},
                json={
                    "model": self.model,
                    "query": query,
                    "documents": documents,
                    "top_n": min(top_n, len(documents)),
                    "return_documents": False,
                },
            )
            response.raise_for_status()
            payload = response.json()
        results = payload.get("results") or []
        ranked = []
        for position, item in enumerate(results):
            index = item.get("index", position)
            if not isinstance(index, int) or not 0 <= index < len(documents):
                raise ValueError("Rerank 返回 index 异常")
            score = float(item.get("relevance_score", 0.0))
            ranked.append((index, score))
        return ranked


def get_rerank_client(
    *,
    base_url: str = "",
    model: str = "",
    timeout: float | None = None,
) -> RerankClient:
    """复用 Embedding 端点和密钥；地址、模型、超时可由页面配置覆盖。"""
    settings = get_settings()
    return RerankClient(
        base_url=base_url
        or settings.rerank_base_url
        or settings.embedding_base_url,
        api_key=settings.rerank_api_key
        or settings.embedding_api_key
        or settings.llm_api_key,
        model=model or settings.rerank_model,
        timeout=settings.rerank_timeout if timeout is None else timeout,
    )
