"""ask_user 工具声明:让 Agent 在缺少必要决策时向用户发起结构化提问。

该工具由 services/chat 特殊拦截:生成 question_id、保存暂停点并推送
QuestionRequested,不会像普通工具一样立即执行 handler。
"""

from app.llm import LLMToolSpec  # 内部:模型工具 Schema

from .base import ToolDefinition, ToolServiceId, ToolSource, register_tool  # 内部:工具定义与注册


async def _handle(_arguments: dict) -> str:
    """兜底执行器;正常路径会被聊天编排层拦截,不应走到这里。"""
    return '{"error":"ask_user 必须由聊天编排层暂停等待用户输入"}'


ASK_USER = ToolDefinition(
    spec=LLMToolSpec(
        name="ask_user",
        description=(
            "当继续执行前确实需要用户确认、选择范围或补充信息时,向用户提问。"
            "优先给出明确选项;用户也可以选择其他并自由输入。"
            "一次只问一个关键问题,且必须单独调用,不要与其他工具并行调用。"
            "已经获得答案后不要重复询问;非必要不打断用户。"
        ),
        parameters={
            "type": "object",
            "properties": {
                "title": {
                    "type": "string",
                    "description": "问题标题,清楚说明需要用户决定什么",
                },
                "description": {
                    "type": "string",
                    "description": "补充背景、影响或推荐项;没有可留空",
                },
                "selection_mode": {
                    "type": "string",
                    "enum": ["single", "multiple", "none"],
                    "description": "单选、多选或仅文本输入;有选项时默认 single,无选项时为 none",
                },
                "options": {
                    "type": "array",
                    "description": "可选项;每项包含稳定的 value、展示标题 label 和可选说明 description",
                    "items": {
                        "type": "object",
                        "properties": {
                            "value": {"type": "string"},
                            "label": {"type": "string"},
                            "description": {"type": "string"},
                        },
                        "required": ["value", "label"],
                    },
                },
                "allow_custom": {
                    "type": "boolean",
                    "description": "是否允许用户选择其他并输入自定义内容,默认 true",
                },
                "allow_skip": {
                    "type": "boolean",
                    "description": "是否允许跳过;非必要决策可设 true,强制确认设 false",
                },
                "min_selections": {
                    "type": "integer",
                    "description": "多选时最少选择数;单选无需填写",
                },
                "max_selections": {
                    "type": "integer",
                    "description": "多选时最多选择数;默认不超过选项总数",
                },
                "max_custom_length": {
                    "type": "integer",
                    "description": "自定义输入最大长度,默认 500",
                },
            },
            "required": ["title"],
        },
    ),
    handler=_handle,
    title="向用户提问",
    summary="缺少必要决策时生成选项卡片，暂停运行并等待用户回答",
    source=ToolSource.LOCAL,
    service=ToolServiceId.INTERACTION,
)


def register() -> None:
    """注册提问工具(由 app.tool 包统一调用)。"""
    register_tool(ASK_USER)
