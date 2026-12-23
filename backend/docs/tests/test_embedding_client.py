"""Embedding 客户端协议与配置校验，不访问真实外部服务。"""

import asyncio

import httpx
import pytest

from app.llm.embedding import EmbeddingClient


def test_embedding_request_and_dimension_validation(monkeypatch) -> None:
    request_payloads = []

    def handler(request: httpx.Request) -> httpx.Response:
        import json

        request_payloads.append(json.loads(request.content))
        return httpx.Response(200, json={"data": [{"embedding": [0.1, 0.2]}]})

    transport = httpx.MockTransport(handler)
    original_async_client = httpx.AsyncClient

    class ClientFactory:
        def __init__(self, *args, **kwargs):
            self.client = original_async_client(transport=transport, timeout=1)

        async def __aenter__(self):
            return self.client

        async def __aexit__(self, *args):
            await self.client.aclose()

    monkeypatch.setattr(httpx, "AsyncClient", ClientFactory)
    client = EmbeddingClient(
        base_url="https://embedding.test/v1",
        api_key="test",
        model="test-embedding",
        dimensions=2,
    )
    vector = asyncio.run(client.embed("你好"))

    assert vector == [0.1, 0.2]
    assert request_payloads[0] == {
        "model": "test-embedding",
        "input": "你好",
    }


def test_unconfigured_embedding_is_rejected() -> None:
    client = EmbeddingClient(
        base_url="", api_key="", model="", dimensions=2
    )
    assert client.is_configured is False
    with pytest.raises(ValueError, match="未配置"):
        asyncio.run(client.embed("你好"))


def test_wrong_dimension_is_rejected() -> None:
    class FakeResponse:
        def raise_for_status(self):
            return None

        def json(self):
            return {"data": [{"embedding": [0.1]}]}

    class FakeHTTPClient:
        async def __aenter__(self):
            return self

        async def __aexit__(self, *args):
            return None

        async def post(self, *args, **kwargs):
            return FakeResponse()

    monkeypatch = pytest.MonkeyPatch()
    monkeypatch.setattr(httpx, "AsyncClient", lambda **kwargs: FakeHTTPClient())
    try:
        client = EmbeddingClient(
            base_url="https://embedding.test/v1",
            api_key="test",
            model="test-embedding",
            dimensions=2,
        )
        with pytest.raises(ValueError, match="维度不匹配"):
            asyncio.run(client.embed("你好"))
    finally:
        monkeypatch.undo()
