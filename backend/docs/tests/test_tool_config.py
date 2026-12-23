"""工具三级开关：API、持久化、用户隔离和运行时拦截测试。"""

import asyncio
from types import SimpleNamespace

import pytest
from fastapi.testclient import TestClient

from app.schemas.tool import ToolConfigUpdateRequest
from app.services import tool_config
from app.services import user as user_service
from app.services.tool_config import ToolPolicy
from app.store.chat_store import ChatStore


@pytest.fixture
def tool_client(tmp_path, monkeypatch):
    """使用独立 SQLite，避免读写开发或线上数据库。"""
    from app.main import app

    store = ChatStore(f"sqlite+aiosqlite:///{tmp_path / 'tool-config.db'}")
    monkeypatch.setattr(user_service, "_store", store)
    monkeypatch.setattr(
        tool_config,
        "get_settings",
        lambda: SimpleNamespace(bocha_api_key="test-key"),
    )
    with TestClient(app) as client:
        yield client, store


def change(scope: str, target: str, enabled: bool) -> dict:
    return {"scope": scope, "target": target, "enabled": enabled}


def tool_by_name(payload: dict, name: str) -> dict:
    return next(item for item in payload["tools"] if item["name"] == name)


def test_default_catalog_contains_schemas_and_sources(tool_client) -> None:
    client, _ = tool_client
    response = client.get("/api/v1/tools", params={"user_id": "user_a"})

    assert response.status_code == 200
    data = response.json()
    assert {item["source"] for item in data["categories"]} == {"local", "mcp"}
    assert {item["id"] for item in data["services"]} == {
        "interaction",
        "bocha_search",
        "sandbox",
    }
    web_search = tool_by_name(data, "web_search")
    assert web_search["source"] == "mcp"
    assert web_search["effective_enabled"] is True
    assert web_search["input_schema"]["required"] == ["query"]
    assert "api_key" not in response.text


def test_service_and_category_switches_preserve_tool_choice(tool_client) -> None:
    client, _ = tool_client

    response = client.patch(
        "/api/v1/tools/config",
        json={
            "user_id": "user_a",
            "changes": [change("service", "bocha_search", False)],
        },
    )
    assert response.status_code == 200
    web_search = tool_by_name(response.json(), "web_search")
    assert web_search["enabled"] is True
    assert web_search["service_enabled"] is False
    assert web_search["effective_enabled"] is False

    response = client.patch(
        "/api/v1/tools/config",
        json={
            "user_id": "user_a",
            "changes": [
                change("tool", "web_search", False),
                change("service", "bocha_search", True),
            ],
        },
    )
    web_search = tool_by_name(response.json(), "web_search")
    assert web_search["enabled"] is False
    assert web_search["service_enabled"] is True
    assert web_search["effective_enabled"] is False

    response = client.patch(
        "/api/v1/tools/config",
        json={
            "user_id": "user_a",
            "changes": [change("category", "local", False)],
        },
    )
    ask_user = tool_by_name(response.json(), "ask_user")
    assert ask_user["enabled"] is True
    assert ask_user["category_enabled"] is False
    assert ask_user["effective_enabled"] is False


def test_configs_are_isolated_and_reset_restores_defaults(tool_client) -> None:
    client, store = tool_client
    payload = {
        "user_id": "user_a",
        "changes": [change("tool", "ask_user", False)],
    }
    assert client.patch("/api/v1/tools/config", json=payload).status_code == 200

    other = client.get("/api/v1/tools", params={"user_id": "user_b"}).json()
    assert tool_by_name(other, "ask_user")["effective_enabled"] is True

    restored = client.delete(
        "/api/v1/tools/config", params={"user_id": "user_a"}
    ).json()
    assert tool_by_name(restored, "ask_user")["effective_enabled"] is True
    rows = asyncio.run(store.list_tool_configs("user_a"))
    assert rows == []


def test_anonymous_users_use_defaults_without_shared_storage(tool_client) -> None:
    client, store = tool_client

    async def scenario():
        policy = await tool_config.load_policy("")
        with pytest.raises(Exception) as exc_info:
            await tool_config.reset_config("")
        return policy, exc_info.value

    policy, error = asyncio.run(scenario())
    assert policy.enabled_specs()
    assert getattr(error, "status_code", None) == 422

    response = client.patch(
        "/api/v1/tools/config",
        json={
            "user_id": "",
            "changes": [change("tool", "ask_user", False)],
        },
    )
    assert response.status_code == 422
    assert asyncio.run(store.list_tool_configs("")) == []


def test_unknown_target_is_rejected(tool_client) -> None:
    client, _ = tool_client
    response = client.patch(
        "/api/v1/tools/config",
        json={
            "user_id": "user_a",
            "changes": [change("tool", "not_registered", False)],
        },
    )
    assert response.status_code == 422


def test_database_rows_survive_a_new_service_call(tool_client) -> None:
    client, store = tool_client
    request = ToolConfigUpdateRequest(
        user_id="user_a",
        changes=[
            {
                "scope": "service",
                "target": "bocha_search",
                "enabled": False,
            }
        ],
    )

    async def scenario():
        await tool_config.update_config("user_a", request)
        return await tool_config.get_config("user_a")

    data = asyncio.run(scenario())
    web_search = next(item for item in data.tools if item.name == "web_search")
    assert web_search.service_enabled is False
    assert asyncio.run(store.list_tool_configs("user_a"))[0].enabled is False


def test_policy_denies_every_parent_and_fails_closed() -> None:
    definition = next(
        item for item in tool_config.all_tools() if item.spec.name == "web_search"
    )
    assert ToolPolicy().is_user_enabled(definition)

    service_off = ToolPolicy(
        overrides={("service", "bocha_search"): False}
    )
    assert not service_off.is_user_enabled(definition)
    assert not service_off.allows_name("web_search")

    category_off = ToolPolicy(overrides={("category", "mcp"): False})
    assert not category_off.allows_name("web_search")

    tool_off = ToolPolicy(overrides={("tool", "web_search"): False})
    assert [spec.name for spec in tool_off.enabled_specs()] == [
        "ask_user",
        "sandbox_run",
        "sandbox_status",
        "sandbox_history",
    ]
    assert "停用" in tool_off.rejection("web_search")
    database_error = ToolPolicy(load_succeeded=False)
    assert database_error.enabled_specs() == []
    assert not database_error.allows_name("ask_user")


def test_runner_blocks_disabled_tool_before_handler(monkeypatch) -> None:
    """模型依据历史消息强行调用时，停用策略必须在 handler 前拦截。"""
    from app.llm import LLMMessage, LLMToolCall
    from app.services import runner

    calls = []

    async def fake_execute(name, arguments):
        calls.append((name, arguments))
        return '{"ok": true}'

    monkeypatch.setattr(runner, "execute_tool", fake_execute)
    context = runner.RunContext(
        run_id="run_disabled",
        session_id="sess_disabled",
        messages=[LLMMessage(role="user", content="查询天气")],
        tool_policy=ToolPolicy(overrides={("tool", "web_search"): False}),
    )
    call = LLMToolCall(
        id="call_disabled", name="web_search", arguments={"query": "杭州天气"}
    )

    result, error, _duration, _cached = asyncio.run(
        runner._run_tool(context, call)
    )
    request = runner._prepare_llm_request(context, allow_tools=True)

    assert calls == []
    assert "停用" in error
    assert "web_search" not in [spec.name for spec in request.tools]
    assert "ask_user" in [spec.name for spec in request.tools]


def test_missing_credentials_hide_tool_from_model(monkeypatch) -> None:
    monkeypatch.setattr(
        tool_config,
        "get_settings",
        lambda: SimpleNamespace(bocha_api_key=""),
    )
    response = tool_config.build_response("user_a", [])
    web_search = next(item for item in response.tools if item.name == "web_search")
    assert web_search.available is False
    assert web_search.effective_enabled is False
    assert "BOCHA_API_KEY" in web_search.unavailable_reason

    policy = ToolPolicy()
    assert [spec.name for spec in policy.enabled_specs()] == [
        "ask_user",
        "sandbox_run",
        "sandbox_status",
        "sandbox_history",
    ]
    # 密钥缺失只影响模型声明；执行层仍由用户策略和注册表兜底。
    assert policy.allows_name("web_search") is True
