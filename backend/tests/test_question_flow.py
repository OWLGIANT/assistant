"""结构化提问流程测试:答案规则 + API 暂停/恢复(使用隔离 SQLite 与假模型)。"""

import json
from collections.abc import AsyncIterator, Iterator

import pytest
from fastapi.testclient import TestClient

from app.llm import LLMResponse, LLMToolCall, LLMUsage
from app.schemas.question import (
    ChatQuestion,
    QuestionAnswer,
    QuestionOption,
    QuestionSelectionMode,
)
from app.services import question as question_service
from app.services import user as user_service
from app.store.chat_store import ChatStore


def make_question(**overrides) -> ChatQuestion:
    """构造含两个选项的标准单选题。"""
    data = {
        "question_id": "q_test",
        "title": "选择范围",
        "selection_mode": QuestionSelectionMode.SINGLE,
        "options": [
            QuestionOption(value="core", label="核心"),
            QuestionOption(value="all", label="全部"),
        ],
    }
    data.update(overrides)
    return ChatQuestion(**data)


def test_answer_validation_rejects_unknown_option_and_skip() -> None:
    """未知选项、不足选择和禁止跳过都必须由确定性代码拒绝。"""
    question = make_question(allow_skip=False)

    with pytest.raises(question_service.QuestionFlowError):
        question_service.validate_answer(
            question, QuestionAnswer(selected_values=["unknown"])
        )

    with pytest.raises(question_service.QuestionFlowError):
        question_service.validate_answer(question, QuestionAnswer(skipped=True))

    question_service.validate_answer(
        question, QuestionAnswer(selected_values=["core"])
    )
    question_service.validate_answer(
        question, QuestionAnswer(custom_text="我们自己指定范围")
    )

    multiple = make_question(
        selection_mode=QuestionSelectionMode.MULTIPLE,
        min_selections=1,
        max_selections=2,
    )
    question_service.validate_answer(
        multiple, QuestionAnswer(selected_values=["core", "all"])
    )
    with pytest.raises(ValueError):
        QuestionAnswer(selected_values=["core", "all", "core"])

    limited = make_question(
        selection_mode=QuestionSelectionMode.MULTIPLE,
        min_selections=1,
        max_selections=1,
    )
    with pytest.raises(question_service.QuestionFlowError):
        question_service.validate_answer(
            limited, QuestionAnswer(selected_values=["core", "all"])
        )


def test_message_round_trip_preserves_tool_call() -> None:
    """暂停前后必须保留 tool_call_id 与 assistant.tool_calls。"""
    from app.llm import LLMMessage

    messages = [
        LLMMessage(
            role="assistant",
            content="",
            tool_calls=[
                LLMToolCall(id="call_1", name="ask_user", arguments={"title": "继续?"})
            ],
        )
    ]
    restored = question_service.deserialize_messages(
        question_service.serialize_messages(messages)
    )
    assert restored[0].tool_calls[0].id == "call_1"

    resumed = question_service.append_answer_to_messages(
        restored, "call_1", '{"selected_values":["core"]}'
    )
    assert resumed[-1].tool_call_id == "call_1"


class FakeLLM:
    """按请求消息判断当前应提问还是输出最终答案。"""

    def __init__(self) -> None:
        self.ask_response = LLMResponse(
            text="",
            tool_calls=[
                LLMToolCall(
                    id="call_ask_1",
                    name="ask_user",
                    arguments={
                        "title": "确认迁移范围?",
                        "description": "只生成 ORM 类",
                        "selection_mode": "single",
                        "options": [
                            {"value": "core", "label": "核心四表"},
                            {"value": "all", "label": "全部表"},
                        ],
                    },
                )
            ],
            usage=LLMUsage(input_tokens=3, output_tokens=2, total_tokens=5),
        )

    def _response(self, request) -> LLMResponse:
        """按是否已有 ask_user 答案决定提问或完成。"""
        has_answer = any(
            message.role == "tool" and message.name == "ask_user"
            for message in request.messages
        )
        if not has_answer:
            return self.ask_response
        return LLMResponse(
            text="已按选择继续",
            usage=LLMUsage(input_tokens=4, output_tokens=3, total_tokens=7),
        )

    async def invoke(self, request) -> LLMResponse:
        """非流式假模型,用于验证 waiting_input 与 token 用量。"""
        return self._response(request)

    async def stream_events(self, request) -> AsyncIterator:
        """流式返回文本或完整工具调用。"""
        response = self._response(request)
        yield type(
            "Chunk",
            (),
            {"text": response.text, "tool_calls": response.tool_calls},
        )()


@pytest.fixture
def question_client(tmp_path, monkeypatch) -> Iterator[TestClient]:
    """隔离数据库并替换 LLM,避免测试访问真实模型/线上数据库。"""
    from app.main import app
    from app.services import chat as chat_service

    store = ChatStore(f"sqlite+aiosqlite:///{tmp_path / 'question.db'}")
    monkeypatch.setattr(user_service, "_store", store)
    monkeypatch.setattr(chat_service, "_llm_client", FakeLLM())
    monkeypatch.setattr(chat_service, "llm_enabled", lambda: True)

    with TestClient(app) as client:
        yield client


def read_sse(response) -> list[tuple[str, dict]]:
    """解析测试客户端的完整 SSE 响应。"""
    events: list[tuple[str, dict]] = []
    for frame in response.text.strip().split("\n\n"):
        name = ""
        data = ""
        for line in frame.splitlines():
            if line.startswith("event: "):
                name = line[7:]
            elif line.startswith("data: "):
                data += line[6:]
        if name and data:
            events.append((name, json.loads(data)))
    return events


def test_stream_question_answer_and_duplicate(question_client: TestClient) -> None:
    """完整 SSE 流程:提问 → 答案续跑 → 重复答案 409。"""
    response = question_client.post(
        "/api/v1/chat/run",
        json={"message": "开始迁移", "session_id": "", "stream": True},
    )
    assert response.status_code == 200
    events = read_sse(response)
    assert [name for name, _ in events][-1] == "QuestionRequested"
    question = events[-1][1]["question"]
    question_id = question["question_id"]
    assert question["selection_mode"] == "single"

    bad = question_client.post(
        f"/api/v1/chat/questions/{question_id}/answer",
        json={"selected_values": ["not-exist"], "stream": True},
    )
    assert bad.status_code == 422

    answer = question_client.post(
        f"/api/v1/chat/questions/{question_id}/answer",
        json={"selected_values": ["core"], "stream": True},
    )
    assert answer.status_code == 200
    resumed = read_sse(answer)
    assert any(name == "RunContent" for name, _ in resumed)
    assert resumed[-1][0] == "RunCompleted"
    assert resumed[-1][1]["content"] == "已按选择继续"

    duplicate = question_client.post(
        f"/api/v1/chat/questions/{question_id}/answer",
        json={"selected_values": ["core"], "stream": True},
    )
    assert duplicate.status_code == 409


def test_non_stream_waiting_input(question_client: TestClient) -> None:
    """非流式首次请求返回 waiting_input,而不是误报 completed。"""
    response = question_client.post(
        "/api/v1/chat/run",
        json={"message": "开始迁移", "stream": False},
    )
    assert response.status_code == 200
    payload = response.json()
    assert payload["status"] == "waiting_input"
    assert payload["question"]["question_id"].startswith("q_")
