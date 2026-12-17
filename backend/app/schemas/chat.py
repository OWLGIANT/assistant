"""聊天模块请求/响应结构体:固定对齐 quant/assistant 的 chat 契约(POST /agents/analysis/runs)。

契约来源:/Users/akd/Documents/GitHub/OWLGIANT/quant/backend/assistant/src/assistant/api/api/chat.py
  - 入参:message/session_id/stream(+multipart 文件 files)
  - 非流式返回:RunOutput 形 JSON(run_id/session_id/agent_id/content/status/tools/metrics)
  - 流式返回:SSE 事件流,事件顺序 RunStarted → RunContent → ToolCallStarted → ToolCallCompleted
    → RunCompleted(或 RunError)
字段名不得随意增改,前端按此契约解析。
"""

from datetime import datetime  # 标准库:历史会话与消息时间
from enum import Enum  # 标准库:枚举——约束 SSE 事件名,防止手写字符串拼错
from typing import Literal  # 标准库:历史消息角色

from pydantic import BaseModel, ConfigDict, Field  # 外部(pydantic):模型基类与字段约束

from .question import ChatQuestion  # 内部:结构化提问契约


class ChatStreamEventName(str, Enum):
    """SSE 事件名枚举:str 枚举可直接序列化,取值与前端解析的 event 名一一对应。"""

    RUN_STARTED         = "RunStarted"          # 流开始:携带 run_id/session_id/agent_id
    RUN_CONTENT         = "RunContent"          # 输出增量:携带 delta(LLM 逐字/逐段文本)
    TOOL_CALL_STARTED   = "ToolCallStarted"     # 工具调用开始(接真实 LLM 后使用)
    TOOL_CALL_COMPLETED = "ToolCallCompleted"   # 工具调用结束(接真实 LLM 后使用)
    QUESTION_REQUESTED  = "QuestionRequested"   # Agent 暂停,等待用户提交结构化答案
    RUN_COMPLETED       = "RunCompleted"        # 流正常结束:携带完整 content
    RUN_ERROR           = "RunError"            # 流式下的统一错误事件


class ChatRunStatus(str, Enum):
    """一次 Agent 运行的持久化状态。"""

    RUNNING       = "running"        # 正在调用模型或执行工具
    WAITING_INPUT = "waiting_input"  # 已提出结构化问题，等待用户作答
    COMPLETED     = "completed"      # 已生成最终回答
    ERROR         = "error"          # 运行失败


# ---------- 请求结构体 ----------

class ChatRunRequest(BaseModel):
    """聊天请求(application/json 格式;multipart 的 files 字段不在此模型)。

    stream=True 时后端返回 SSE 事件流;False 时返回 RunOutput JSON。
    """

    message:    str = Field(min_length=1)  # Message   用户消息内容(空 → 422)
    session_id: str = ""                   # SessionID 会话 ID(空串=新会话,由后端生成)
    user_id:    str = ""                   # UserID    归属用户 ID(后续由鉴权状态覆盖)
    agent_id:   str = "llm"                # AgentID   默认知识库绑定所属 Agent
    knowledge_base_ids: list[int] | None = Field(default=None, max_length=50)  # 首轮/本轮显式绑定；None 表示沿用会话
    stream:     bool = False               # Stream    是否流式响应(True→SSE,False→JSON)


# ---------- 历史会话响应结构体 ----------


class ChatSessionItem(BaseModel):
    """历史会话列表项；消息内容通过单独接口加载。"""

    model_config = ConfigDict(from_attributes=True)

    id:         str      # 会话 ID，继续对话时作为 session_id 回传
    title:      str      # 会话标题，通常来自首条用户消息
    created_at: datetime # 创建时间
    updated_at: datetime # 最近更新时间


class ChatSessionListOutput(BaseModel):
    """当前用户的历史会话列表。"""

    items: list[ChatSessionItem]


class ChatCitation(BaseModel):
    """回答使用的知识库来源快照，不复制整段正文。"""

    document_id: int = 0
    document_title: str = ""
    knowledge_base_id: int = 0
    knowledge_base_name: str = ""
    source: str = ""
    document_path: str = ""
    section: str = ""
    chunk_index: int = 0
    score: float = 0.0
    match_type: str = "vector"
    domain_type: str = "general"
    game_version: str = ""
    game_platform: str = ""
    published_at: str | None = None
    medical_source: str = ""
    medical_reviewer: str = ""
    medical_reviewed_at: str | None = None


class ChatMessageItem(BaseModel):
    """历史聊天中的一条用户消息或最终助手回答。"""

    model_config = ConfigDict(from_attributes=True)

    id:         int                  # 数据库消息 ID
    role:       Literal["user", "assistant"] # 消息角色
    content:    str                  # 可展示的消息正文
    created_at: datetime             # 消息创建时间
    citations:  list[ChatCitation] = []  # 助手回答的知识库来源快照


class ChatMessageListOutput(BaseModel):
    """某个历史会话的可见消息列表，按时间正序返回。"""

    session_id: str
    items:      list[ChatMessageItem]


# ---------- 非流式响应结构体(RunOutput 契约) ----------

class ToolCallMetrics(BaseModel):
    """单次工具调用的耗时(秒)。"""

    duration: float = 0.0  # 本次工具调用耗时(秒)


class ChatToolCall(BaseModel):
    """工具调用明细(按发生顺序,每条对应一次工具调用)。"""

    tool_name:       str             = ""               # ToolName      工具名(如 get_trader_info)
    tool_call_id:    str             = ""               # ToolCallID    LLM 生成的工具调用 ID
    tool_args:       str             = "{}"             # ToolArgs      工具参数(JSON 字符串)
    content:         str             = ""               # Content       结果摘要(后端截断至 1000 字符)
    tool_call_error: bool            = False            # ToolCallError 是否调用失败
    metrics:         ToolCallMetrics = ToolCallMetrics() # Metrics       耗时(秒)


class ModelTokenUsage(BaseModel):
    """单个模型的 token 用量。"""

    id:           str  = ""       # 模型名(如 gpt-4o)
    provider:     str  = "openai" # 提供商(兼容字段)
    input_tokens: int  = 0        # 输入 token 数
    output_tokens: int = 0        # 输出 token 数
    total_tokens: int  = 0        # 总 token 数


class ChatMetricsDetails(BaseModel):
    """用量明细容器(兼容 agno 的 details.model[] 结构)。"""

    model: list[ModelTokenUsage] = []  # 各模型 token 用量列表


class ChatMetrics(BaseModel):
    """token 用量(计费/评测分账用)。"""

    details: ChatMetricsDetails = ChatMetricsDetails()  # 用量明细(含 model[] 列表)


class ChatRunOutput(BaseModel):
    """非流式聊天响应(RunOutput 契约,字段名与 quant/assistant 完全一致)。

    status: "completed" 或 "error"。
    """

    run_id:     str         = ""            # RunID     本轮运行 ID(run_xxx,追踪/评测用)
    session_id: str         = ""            # SessionID 会话 ID(新建时由后端生成,回传前端)
    agent_id:   str         = ""            # AgentID   agent 标识(如 "analysis")
    content:    str         = ""            # Content   最终答案文本
    status:     str         = "completed"   # Status    completed / error
    tools:      list[ChatToolCall] = []     # Tools     工具调用明细
    metrics:    ChatMetrics  = ChatMetrics() # Metrics   token 用量
    question:   ChatQuestion | None = None  # Question  waiting_input 时的待答问题
    citations:  list[ChatCitation] = []     # Citations 本轮知识库来源


# ---------- 流式响应事件结构体(SSE 契约) ----------

class ChatStreamEvent(BaseModel):
    """SSE 事件(event 字段取下列之一,数据体为模型转 JSON):

    RunStarted → RunContent(LLM 增量) → ToolCallStarted → ToolCallCompleted
    → RunContent(继续) → RunCompleted(或 RunError)
    """

    event: ChatStreamEventName  # Event 事件类型:必须取 ChatStreamEventName 枚举成员
    data:  BaseModel            # Data  事件载荷:对应事件的结构体(如 RunContentData)


# ---------- SSE 各事件的 data 载荷 ----------

class RunStartedData(BaseModel):
    """RunStarted 事件载荷:告知会话与运行 ID。"""

    run_id:     str  # RunID   本轮运行 ID
    session_id: str  # SessionID 会话 ID
    agent_id:   str  # AgentID agent 标识


class RunContentData(BaseModel):
    """RunContent 事件载荷:LLM 输出增量(逐字/逐段)。"""

    delta: str  # Delta 本次增量的文本片段


class RunCompletedData(BaseModel):
    """RunCompleted 事件载荷:流结束,带完整内容用于前端最终校验。"""

    run_id:     str  # RunID   本轮运行 ID
    session_id: str  # SessionID 会话 ID
    content:    str  # Content 完整答案文本
    citations:  list[ChatCitation] = []  # 本轮知识库来源快照


class RunErrorData(BaseModel):
    """RunError 事件载荷:流式下的统一错误事件。"""

    run_id:  str  # RunID   本轮运行 ID
    message: str  # Message 错误信息(给前端展示)


class ToolCallStartedData(BaseModel):
    """ToolCallStarted 事件载荷:模型声明调用某工具,开始执行。"""

    tool_call_id: str  # 工具调用 ID
    tool_name:    str  # 工具名
    tool_args:    str  # 工具参数(JSON 字符串)


class ToolCallStatus(str, Enum):
    """工具执行结果状态;cached 仅作为成功结果上的附加标记。"""

    SUCCESS = "success"  # 工具正常返回且结果中没有 error
    ERROR   = "error"    # 工具异常、未知工具或返回体包含 error


class ToolCallCompletedData(BaseModel):
    """ToolCallCompleted 事件载荷:工具执行结束(成功/失败都发)。"""

    tool_call_id: str  # 工具调用 ID(与 Started 对应)
    tool_name:    str  # 工具名
    content:      str  # 执行结果摘要(截断防大包)
    status:       ToolCallStatus = ToolCallStatus.SUCCESS  # 成功/失败状态
    error:        bool = False  # 是否失败(兼容旧前端,等价于 status=error)
    error_message: str = ""  # 失败原因;成功时为空
    duration_ms:  int = 0    # 本次执行耗时(毫秒;缓存命中接近 0)
    cached:       bool = False  # 是否复用同一 run 内的相同搜索结果
