"""Agent 结构化提问契约:单选、多选、文本输入、自定义补充与跳过。

用途:
- Agent 通过 ask_user 工具提出问题后,后端通过 SSE QuestionRequested 事件下发;
- 前端按 selection_mode/options 渲染卡片,并提交 QuestionAnswerRequest;
- 后端校验答案后,将答案作为 tool 结果回传模型,恢复 Agent 执行。

本文件只定义传输结构,不保存运行状态,也不负责选项归属、题目过期等业务校验。
selected_values 存选项 value,不存展示文案 label;custom_text 是不可信用户输入。
"""

from datetime import datetime  # 标准库:问题过期时间
from enum import StrEnum  # 标准库:枚举——约束选择模式与问题状态

from pydantic import (  # 外部(pydantic):模型、字段约束与校验器
    BaseModel,
    Field,
    field_validator,
    model_validator,
)


class QuestionSelectionMode(StrEnum):
    """问题选择模式:单选、多选、无选项(仅文本输入)。"""

    SINGLE   = "single"    # 单选
    MULTIPLE = "multiple"  # 多选
    NONE     = "none"      # 仅文本输入


class QuestionStatus(StrEnum):
    """问题生命周期状态;submitting 是前端提交中状态,不属于后端契约。"""

    PENDING  = "pending"   # 等待用户作答
    ANSWERED = "answered"  # 已提交答案
    SKIPPED  = "skipped"   # 用户主动跳过
    EXPIRED  = "expired"   # 已过期或运行失效


class QuestionOption(BaseModel):
    """一个可选项:value 用于提交和校验,label/description 用于展示。"""

    value:       str = Field(min_length=1, max_length=64)   # 选项值(题内唯一)
    label:       str = Field(min_length=1, max_length=200)  # 选项主标题
    description: str = Field(default="", max_length=500)    # 选项补充说明


class ChatQuestion(BaseModel):
    """一次完整的结构化提问;question_id 由后端生成后下发。"""

    question_id:       str = Field(min_length=1, max_length=64)   # 问题 ID
    title:             str = Field(min_length=1, max_length=200)  # 问题标题
    description:       str = Field(default="", max_length=1000)  # 背景说明
    selection_mode:    QuestionSelectionMode                     # 选择模式
    options:           list[QuestionOption] = Field(
        default_factory=list, max_length=50
    )                                                             # 选项列表
    allow_custom:      bool = True                                # 允许自定义输入
    allow_skip:        bool = True                                # 允许跳过
    min_selections:    int = Field(default=1, ge=0, le=50)        # 最少选择数
    max_selections:    int = Field(default=1, ge=0, le=50)        # 最多选择数
    max_custom_length: int = Field(default=500, ge=1, le=2000)    # 输入长度上限
    expires_at:        datetime | None = None                     # 过期时间

    @model_validator(mode="after")
    def validate_selection_rules(self) -> "ChatQuestion":
        """校验问题自身的选择规则,避免下发前端无法执行的配置。"""
        if self.min_selections > self.max_selections:
            raise ValueError("min_selections 不能大于 max_selections")

        if self.selection_mode == QuestionSelectionMode.SINGLE:
            if self.min_selections > 1 or self.max_selections != 1:
                raise ValueError("单选题最多只能配置一个选项")

        if self.selection_mode == QuestionSelectionMode.NONE:
            if self.options:
                raise ValueError("NONE 模式不能包含 options")
            if not self.allow_custom:
                raise ValueError("NONE 模式必须允许自定义输入")

        values = [option.value for option in self.options]
        if len(values) != len(set(values)):
            raise ValueError("同一问题内的 option.value 必须唯一")

        return self

    @field_validator("expires_at")
    @classmethod
    def validate_expires_at_timezone(cls, value: datetime | None) -> datetime | None:
        """过期时间必须带时区,避免 sqlite/Postgres 与 UTC 比较时产生歧义。"""
        if value is not None and value.tzinfo is None:
            raise ValueError("expires_at 必须包含时区信息")
        return value


class QuestionAnswer(BaseModel):
    """用户作答:选项值与自定义文本可同时提交,规则由 ChatQuestion 决定。"""

    selected_values: list[str] = Field(
        default_factory=list, max_length=50
    )                                                             # 选中的选项值
    custom_text:     str = Field(default="", max_length=2000)     # 自定义输入
    skipped:         bool = False                                 # 是否跳过

    @field_validator("selected_values")
    @classmethod
    def validate_unique_values(cls, values: list[str]) -> list[str]:
        """同一选项不能重复提交;是否属于本题由 service 校验。"""
        if len(values) != len(set(values)):
            raise ValueError("selected_values 不能包含重复选项")
        return values

    @model_validator(mode="after")
    def validate_skipped_answer(self) -> "QuestionAnswer":
        """跳过与作答互斥,避免恢复 Agent 时收到矛盾结果。"""
        if self.skipped and (self.selected_values or self.custom_text.strip()):
            raise ValueError("跳过问题时不能同时提交选项或自定义内容")
        return self


class QuestionAnswerRequest(QuestionAnswer):
    """答题接口请求:答案字段 + 续跑响应方式。"""

    stream: bool = False  # True:续跑以 SSE 返回;False:返回 ChatRunOutput


class QuestionAnswerResponse(BaseModel):
    """答题受理结果;续跑的最终答案仍由 ChatRunOutput 承载。"""

    question_id: str             # 已作答的问题 ID
    run_id:      str             # Agent 运行 ID
    session_id:  str             # 会话 ID
    status:      QuestionStatus  # answered / skipped
    answer:      QuestionAnswer  # 基础校验后的用户答案


class QuestionRequestedData(BaseModel):
    """SSE QuestionRequested 事件载荷:运行上下文与问题内容。"""

    run_id:     str          # 本轮运行 ID
    session_id: str          # 会话 ID
    question:   ChatQuestion # 结构化问题
