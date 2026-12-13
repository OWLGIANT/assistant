"""结构化提问规则：生成题目、校验答案、序列化暂停点消息。"""

import json
import uuid
from dataclasses import asdict
from datetime import UTC, datetime, timedelta

from app.llm import LLMMessage, LLMToolCall, MessageRole
from app.schemas.question import ChatQuestion, QuestionAnswer, QuestionSelectionMode

QUESTION_TTL = timedelta(minutes=30)
MAX_QUESTIONS_PER_RUN = 3
MAX_TOOL_TURNS = 4

_QUESTION_FIELDS = {
    "title",
    "description",
    "options",
    "allow_custom",
    "allow_skip",
    "min_selections",
    "max_selections",
    "max_custom_length",
}


class QuestionFlowError(ValueError):
    """可预期的答题错误，由路由映射为 HTTP 状态码。"""

    def __init__(self, message: str, status_code: int = 422) -> None:
        super().__init__(message)
        self.message = message
        self.status_code = status_code


def build_question(arguments: dict) -> ChatQuestion:
    """把模型参数转为正式问题；ID 和过期时间只能由后端生成。"""
    options = arguments.get("options") or []
    mode = arguments.get("selection_mode") or (
        QuestionSelectionMode.SINGLE if options else QuestionSelectionMode.NONE
    )

    if mode == QuestionSelectionMode.SINGLE:
        arguments = {
            **arguments,
            "min_selections": arguments.get("min_selections", 1),
            "max_selections": arguments.get("max_selections", 1),
        }
    elif mode == QuestionSelectionMode.MULTIPLE:
        count = len(options)
        arguments = {
            **arguments,
            "min_selections": arguments.get("min_selections", 1 if count else 0),
            "max_selections": arguments.get("max_selections", count),
        }
    elif mode == QuestionSelectionMode.NONE:
        arguments = {**arguments, "min_selections": 0, "max_selections": 0}

    data = {key: value for key, value in arguments.items() if key in _QUESTION_FIELDS}
    return ChatQuestion(
        **data,
        question_id=f"q_{uuid.uuid4().hex[:16]}",
        selection_mode=mode,
        expires_at=datetime.now(UTC) + QUESTION_TTL,
    )


def validate_answer(question: ChatQuestion, answer: QuestionAnswer) -> None:
    """校验选项归属、选择数量、自定义输入和跳过权限。"""
    if answer.skipped:
        if not question.allow_skip:
            raise QuestionFlowError("该问题不允许跳过")
        return

    valid_values = {option.value for option in question.options}
    invalid = [value for value in answer.selected_values if value not in valid_values]
    if invalid:
        raise QuestionFlowError(f"包含不属于该问题的选项: {', '.join(invalid)}")

    selected_count = len(answer.selected_values)
    if selected_count > question.max_selections:
        raise QuestionFlowError(f"最多选择 {question.max_selections} 个选项")

    custom_text = answer.custom_text.strip()
    if custom_text:
        if not question.allow_custom:
            raise QuestionFlowError("该问题不允许自定义输入")
        if len(custom_text) > question.max_custom_length:
            raise QuestionFlowError(
                f"自定义输入不能超过 {question.max_custom_length} 字"
            )

    # 自定义文本也算一项；选择选项后仍可补充说明。
    answer_count = selected_count + bool(custom_text)
    if answer_count < question.min_selections:
        raise QuestionFlowError(f"至少需要 {question.min_selections} 项答案")
    if answer_count == 0:
        raise QuestionFlowError("请选择选项或填写自定义内容")


def is_expired(expires_at: datetime) -> bool:
    """sqlite 可能丢失时区，naive 时间统一按 UTC 解释。"""
    if expires_at.tzinfo is None:
        expires_at = expires_at.replace(tzinfo=UTC)
    return expires_at <= datetime.now(UTC)


def answer_tool_payload(answer: QuestionAnswer) -> str:
    return json.dumps(
        {
            "selected_values": answer.selected_values,
            "custom_text": answer.custom_text.strip(),
            "skipped": answer.skipped,
        },
        ensure_ascii=False,
    )


def serialize_messages(messages: list[LLMMessage]) -> str:
    """保留 assistant.tool_calls 和 tool_call_id，供答题后恢复。"""
    return json.dumps([asdict(message) for message in messages], ensure_ascii=False)


def deserialize_messages(raw: str) -> list[LLMMessage]:
    """从 JSON 重建消息；损坏数据直接报错，不静默丢弃上下文。"""
    messages = []
    for item in json.loads(raw):
        data = dict(item)
        data["tool_calls"] = [
            LLMToolCall(**call) for call in data.get("tool_calls", [])
        ]
        messages.append(LLMMessage(**data))
    return messages


def append_answer_to_messages(
    messages: list[LLMMessage], tool_call_id: str, payload: str
) -> list[LLMMessage]:
    return [
        *messages,
        LLMMessage(
            role=MessageRole.TOOL,
            content=payload,
            tool_call_id=tool_call_id,
            name="ask_user",
        ),
    ]
