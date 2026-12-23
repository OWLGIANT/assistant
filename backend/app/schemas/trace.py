"""问答轨迹(链路追踪)接口契约:列表项与运行详情。"""

from datetime import datetime

from pydantic import BaseModel, Field


class TraceListItem(BaseModel):
    """轨迹列表项:一次 Agent 运行的摘要信息。"""

    run_id: str = Field(description="运行ID")
    session_id: str = Field(description="所属会话ID")
    question: str = Field(default="", description="用户问题")
    status: str = Field(default="ok", description="运行状态:ok/error")
    steps_count: int = Field(default=0, description="步数(模型轮数)")
    tools_count: int = Field(default=0, description="工具调用次数")
    tokens_in: int = Field(default=0, description="输入 token 数")
    tokens_out: int = Field(default=0, description="输出 token 数")
    duration_ms: int = Field(default=0, description="总耗时(毫秒)")
    created_at: datetime = Field(description="创建时间(UTC)")


class TraceListOutput(BaseModel):
    """轨迹列表响应。"""

    items: list[TraceListItem] = Field(default_factory=list, description="轨迹列表")
    total: int = Field(default=0, description="本页数量")


class TraceDetailOutput(BaseModel):
    """轨迹详情:完整步骤与工具调用序列。"""

    run_id: str = Field(description="运行ID")
    session_id: str = Field(description="所属会话ID")
    question: str = Field(default="", description="用户问题")
    answer: str = Field(default="", description="最终答案")
    status: str = Field(default="ok", description="运行状态:ok/error")
    steps: list[dict] = Field(default_factory=list, description="每轮模型决策明细")
    tools: list[dict] = Field(default_factory=list, description="每次工具调用明细")
    steps_count: int = Field(default=0, description="步数")
    tokens_in: int = Field(default=0, description="输入 token 数")
    tokens_out: int = Field(default=0, description="输出 token 数")
    duration_ms: int = Field(default=0, description="总耗时(毫秒)")
    knowledge_citations: list[dict] = Field(
        default_factory=list, description="本轮知识库引用来源"
    )
    created_at: datetime = Field(description="创建时间(UTC)")
