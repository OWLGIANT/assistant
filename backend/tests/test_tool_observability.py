"""工具事件、搜索去重与模型流超时测试;不访问真实模型/搜索。"""

import asyncio
import json
import logging
from types import SimpleNamespace

import pytest

from app.llm import LLMMessage, LLMToolCall
from app.schemas.chat import ChatStreamEventName, ToolCallStatus
from app.services import chat as chat_service


class FakeStreamLLM:
    """只返回预设工具调用或慢分片的假 LLM。"""

    def __init__(self, tool_calls=None, *, slow: bool = False) -> None:
        self.tool_calls = tool_calls or []
        self.slow = slow
        self.config = SimpleNamespace(stream_total_timeout=0.02)

    async def stream_events(self, _request):
        """模拟一次流式响应。"""
        if self.slow:
            yield SimpleNamespace(text="", tool_calls=[])
            await asyncio.sleep(1)
            return
        yield SimpleNamespace(text="", tool_calls=self.tool_calls)


def make_context() -> chat_service._RunContext:
    """构造仅包含用户消息的最小运行上下文。"""
    return chat_service._RunContext(
        run_id="run_test",
        session_id="sess_test",
        messages=[LLMMessage(role="user", content="查询天气")],
    )


async def collect_turn(context):
    """收集一轮模型调用产生的全部事件。"""
    return [event async for event in chat_service._run_llm_turn(context)]


def completed_events(events):
    """只取工具完成事件。"""
    return [
        event.data
        for event in events
        if event.event == ChatStreamEventName.TOOL_CALL_COMPLETED
    ]


def test_duplicate_search_is_cached_and_logged(monkeypatch, caplog) -> None:
    """同 run 相同 query 第二次复用结果,日志包含调用 ID/query/耗时。"""
    calls = [
        LLMToolCall(id="call_1", name="web_search", arguments={"query": "杭州天气"}),
        LLMToolCall(id="call_2", name="web_search", arguments={"query": "杭州天气"}),
    ]
    monkeypatch.setattr(chat_service, "_llm_client", FakeStreamLLM(calls))
    execute_count = 0

    async def fake_execute(_name, _arguments):
        nonlocal execute_count
        execute_count += 1
        return json.dumps({"results": [{"title": "晴"}]}, ensure_ascii=False)

    monkeypatch.setattr(chat_service, "execute_tool", fake_execute)
    caplog.set_level(logging.INFO, logger="app.services.chat")

    events = asyncio.run(collect_turn(make_context()))
    completed = completed_events(events)

    assert execute_count == 1
    assert len(completed) == 2
    assert completed[0].status == ToolCallStatus.SUCCESS
    assert completed[0].cached is False
    assert completed[1].cached is True
    assert completed[1].error_message == ""
    assert all(event.duration_ms >= 0 for event in completed)
    assert "tool_call_id=call_1" in caplog.text
    assert "query='杭州天气'" in caplog.text
    assert "duration_ms=" in caplog.text


def test_tool_failure_event_contains_reason(monkeypatch) -> None:
    """工具返回 error JSON 时,完成事件标记失败并携带原始原因。"""
    call = LLMToolCall(id="call_fail", name="web_search", arguments={"query": "天气"})
    monkeypatch.setattr(chat_service, "_llm_client", FakeStreamLLM([call]))

    async def fake_execute(_name, _arguments):
        return json.dumps({"error": "Bing 与 DDG 均不可用: timeout"})

    monkeypatch.setattr(chat_service, "execute_tool", fake_execute)
    completed = completed_events(asyncio.run(collect_turn(make_context())))

    assert len(completed) == 1
    assert completed[0].status == ToolCallStatus.ERROR
    assert completed[0].error is True
    assert "timeout" in completed[0].error_message


def test_model_stream_total_timeout(monkeypatch) -> None:
    """模型流超过总超时后抛出带秒数的 TimeoutError。"""
    monkeypatch.setattr(chat_service, "_llm_client", FakeStreamLLM(slow=True))
    context = make_context()

    async def scenario():
        with pytest.raises(TimeoutError, match="0.02 秒"):
            await collect_turn(context)

    asyncio.run(asyncio.wait_for(scenario(), timeout=2))
