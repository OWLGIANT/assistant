"""会话语义分析契约：按需生成标题、格式化消息和增量记忆状态。

标题只在会话首轮请求；摘要、标签和记忆每轮基于旧状态更新。
本结构只负责分析输入/输出，不判断会话是否首轮，也不负责持久化。
"""

from enum import StrEnum  # 标准库：枚举约束可生成字段

from pydantic import BaseModel, Field, field_validator, model_validator


class MemoryType(StrEnum):
    """长期记忆的业务类型。"""

    FACT = "fact"             # 稳定事实或项目背景
    PREFERENCE = "preference"  # 用户偏好
    RULE = "rule"             # 长期规则、约束
    PROJECT = "project"       # 持续项目/目标背景


class MemoryStatus(StrEnum):
    """记忆生命周期；普通召回只允许 active。"""

    ACTIVE = "active"          # 已确认且可召回
    TENTATIVE = "tentative"    # 助手推导、等待用户确认
    SUPERSEDED = "superseded"  # 被新信息取代
    RETRACTED = "retracted"    # 用户删除或明确失效


class MemorySourceKind(StrEnum):
    """记忆来源；助手推导不能直接成为用户事实。"""

    USER_ASSERTED = "user_asserted"        # 用户在对话中明确表达
    USER_CONFIRMED = "user_confirmed"      # 用户确认了候选记忆
    ASSISTANT_DERIVED = "assistant_derived"  # 助手回答中的推导


class MemoryAction(StrEnum):
    """模型可对当前用户长期记忆执行的操作。"""

    ADD = "add"        # 新增一条记忆
    UPDATE = "update"  # 按 ID 修正当前用户的记忆
    REPLACE = "replace"  # 按 ID 取代旧记忆，保留新旧来源关系
    FORGET = "forget"  # 按 ID 使当前用户的记忆失效


class ManagedMemory(BaseModel):
    """提供给分析模型的当前用户记忆快照，不含向量等内部字段。"""

    id: int
    content: str
    memory_type: MemoryType
    status: MemoryStatus
    source_kind: MemorySourceKind


class LongTermMemoryOperation(BaseModel):
    """一条结构化记忆变更；user_id、状态和来源由服务端确定。"""

    action: MemoryAction
    memory_id: int | None = None
    content: str | None = Field(default=None, max_length=10000)
    memory_type: MemoryType = MemoryType.FACT
    # 用户原话片段；服务层会与当前/历史用户消息做确定性比对，不信任模型自报来源。
    source_text: str | None = Field(default=None, max_length=10000)

    @field_validator("content")
    @classmethod
    def normalize_content(cls, value: str | None) -> str | None:
        """记忆正文去首尾空白；空字符串按未提供处理。"""
        if value is None:
            return None
        content = value.strip()
        return content or None

    @model_validator(mode="after")
    def validate_operation_fields(self) -> "LongTermMemoryOperation":
        """更新/失效必须带 ID；新增/更新必须有正文。"""
        if self.action in (
            MemoryAction.UPDATE,
            MemoryAction.REPLACE,
            MemoryAction.FORGET,
        ):
            if self.memory_id is None or self.memory_id <= 0:
                raise ValueError("update/replace/forget 必须提供有效 memory_id")
        if self.action in (
            MemoryAction.ADD,
            MemoryAction.UPDATE,
            MemoryAction.REPLACE,
        ):
            if not self.content:
                raise ValueError("add/update/replace 必须提供非空 content")
        return self


class AnalysisField(StrEnum):
    """一次分析允许生成的字段；枚举值同时作为模型 JSON 的键名。"""

    TITLE              = "title"                # 仅首轮生成的会话标题
    NORMALIZED_MESSAGE = "normalized_message"   # 消除口语歧义后的用户消息
    SUMMARY            = "summary"              # 截至当前对话的滚动摘要
    TAGS               = "tags"                 # 截至当前对话的主题标签
    SHORT_TERM_MEMORY  = "short_term_memory"     # 当前任务的短期工作记忆
    LONG_TERM_MEMORY   = "long_term_memory"      # 更新后的完整长期记忆条目


class ConversationState(BaseModel):
    """调用前已保存的会话状态；每轮作为增量更新的基准。"""

    summary: str = ""                                      # 上一版滚动摘要
    tags: list[str] = Field(default_factory=list, max_length=10)  # 上一版标签
    short_term_memory: str = ""                            # 上一版短期记忆
    # 当前用户可供管理的记忆快照；模型只能引用其中的 ID 做更新或失效。
    long_term_memory: list[ManagedMemory] = Field(default_factory=list, max_length=50)


class ConversationAnalysisRequest(BaseModel):
    """一轮对话的分析输入；generate_* 开关决定本次要求模型返回的字段。"""

    # 本轮用户原始消息，持久化时不得替换为 normalized_message。
    message: str = Field(min_length=1)
    conversation: str = ""                    # 仍保留原文的近期对话，用于消解指代
    archived_conversation: str = ""           # 本次需要并入摘要的窗口外旧对话
    state: ConversationState = Field(default_factory=ConversationState)  # 旧状态
    is_first_message: bool = False            # 是否首条用户消息，由后端查库确定
    generate_normalized_message: bool = True  # 是否格式化本轮消息
    generate_summary: bool = True             # 是否更新滚动摘要
    generate_tags: bool = True                # 是否更新主题标签
    generate_short_term_memory: bool = True   # 是否更新短期工作记忆
    generate_long_term_memory: bool = True    # 是否更新长期记忆
    generate_title: bool = True               # 是否允许首轮生成标题；非首轮始终不生成

    @field_validator("message")
    @classmethod
    def normalize_message(cls, value: str) -> str:
        """拒绝纯空白消息，并去掉首尾无意义空白。"""
        message = value.strip()
        if not message:
            raise ValueError("用户消息不能为空")
        return message

    @model_validator(mode="after")
    def validate_requested_fields(self) -> "ConversationAnalysisRequest":
        """至少请求一个字段，避免无意义的模型调用。"""
        if not self.requested_fields:
            raise ValueError("至少选择一个分析输出字段")
        return self

    @property
    def title_requested(self) -> bool:
        """标题只在首轮生成；非首轮无论开关如何都不请求模型。"""
        return self.is_first_message and self.generate_title

    @property
    def requested_fields(self) -> list[AnalysisField]:
        """按固定顺序返回本次请求生成的字段。"""
        enabled = (
            (AnalysisField.TITLE, self.title_requested),
            (AnalysisField.NORMALIZED_MESSAGE, self.generate_normalized_message),
            (AnalysisField.SUMMARY, self.generate_summary),
            (AnalysisField.TAGS, self.generate_tags),
            (AnalysisField.SHORT_TERM_MEMORY, self.generate_short_term_memory),
            (AnalysisField.LONG_TERM_MEMORY, self.generate_long_term_memory),
        )
        return [field for field, requested in enabled if requested]


class ConversationAnalysisResult(BaseModel):
    """分析结果；未请求的字段保持 None，与“生成为空”明确区分。"""

    title: str | None = Field(default=None, min_length=1, max_length=64)
    normalized_message: str | None = Field(default=None, min_length=1, max_length=10000)
    summary: str | None = Field(default=None, max_length=2000)
    tags: list[str] | None = Field(default=None, max_length=10)
    short_term_memory: str | None = Field(default=None, max_length=4000)
    long_term_memory: list[LongTermMemoryOperation] | None = Field(
        default=None, max_length=20
    )
