"""手写循环、LangChain Agent、LangGraph 图的同任务对比 Demo。

三种实现都使用同一组“预置模型响应”：
1. 第一次模型调用：要求执行 web_search；
2. 第二次模型调用：根据搜索结果给出最终回答。

因此不需要 API Key，也不会真实联网。这里的模型是测试替身，
只用于对比编排方式，不用于评价真实大模型选择工具的准确率。

运行（在 backend 目录）：
    python .docs/demo/demo.py
    python -m pytest .docs/demo -q
"""

from __future__ import annotations

import json
from collections.abc import Sequence
from dataclasses import dataclass, field
from typing import Any, TypedDict

from langchain.agents import create_agent
from langchain_core.language_models.chat_models import BaseChatModel
from langchain_core.messages import AIMessage, BaseMessage, HumanMessage
from langchain_core.outputs import ChatGeneration, ChatResult
from langchain_core.tools import tool
from langgraph.checkpoint.memory import InMemorySaver
from langgraph.graph import END, START, MessagesState, StateGraph
from langgraph.prebuilt import ToolNode, tools_condition
from langgraph.types import Command, interrupt
from pydantic import Field

QUESTION = "杭州今天天气怎么样？"
SEARCH_ANSWER = "杭州今天晴，20°C。"
SEARCH_RESULT = json.dumps(
    {"query": "杭州天气", "results": [{"title": "杭州天气", "body": "晴，20°C"}]},
    ensure_ascii=False,
)


# ---------------------------------------------------------------------------
# 1. 手写循环：对应当前 app/services/runner.py 的核心执行方式（精简版）
# ---------------------------------------------------------------------------


@dataclass
class HandwrittenToolCall:
    """模型生成的一次工具调用指令。"""

    id: str
    name: str
    arguments: dict[str, Any]


@dataclass
class HandwrittenResponse:
    """模型一次响应：文本与工具调用可以同时存在。"""

    text: str = ""
    tool_calls: list[HandwrittenToolCall] = field(default_factory=list)


class HandwrittenModel:
    """按调用次数返回预设响应，模拟真实模型的两轮决策。"""

    def __init__(self) -> None:
        self.calls = 0
        self.seen_messages: list[list[dict[str, Any]]] = []

    def next(self, messages: list[dict[str, Any]]) -> HandwrittenResponse:
        self.seen_messages.append(list(messages))
        self.calls += 1
        if self.calls == 1:
            return HandwrittenResponse(
                tool_calls=[
                    HandwrittenToolCall(
                        id="call_1",
                        name="web_search",
                        arguments={"query": "杭州天气"},
                    )
                ]
            )
        return HandwrittenResponse(text=SEARCH_ANSWER)


def handwritten_search(arguments: dict[str, Any]) -> str:
    """本地工具执行函数；真实项目里这里会调用 DuckDuckGo。"""

    if not str(arguments.get("query", "")).strip():
        return json.dumps({"error": "query 不能为空"}, ensure_ascii=False)
    return SEARCH_RESULT


def run_handwritten_agent(question: str = QUESTION) -> dict[str, Any]:
    """while 循环自己控制：调模型 -> 执行工具 -> 回填结果 -> 再调模型。"""

    model = HandwrittenModel()
    messages: list[dict[str, Any]] = [{"role": "user", "content": question}]
    final_text = ""

    # 对应 runner.py 中 MAX_TOOL_TURNS：防止模型无限调用工具。
    for _ in range(4):
        response = model.next(messages)
        messages.append(
            {
                "role": "assistant",
                "content": response.text,
                "tool_calls": response.tool_calls,
            }
        )

        # 没有工具调用：模型已经给出最终答案，退出循环。
        if not response.tool_calls:
            final_text = response.text
            break

        for call in response.tool_calls:
            # 对应 app/tool/base.py 的白名单分派；未知工具返回错误给模型。
            if call.name == "web_search":
                result = handwritten_search(call.arguments)
            else:
                result = json.dumps(
                    {"error": f"未知工具: {call.name}"}, ensure_ascii=False
                )

            # 工具结果必须带 tool_call_id，下一轮模型才能对应到调用指令。
            messages.append(
                {
                    "role": "tool",
                    "tool_call_id": call.id,
                    "name": call.name,
                    "content": result,
                }
            )

    return {
        "answer": final_text,
        "messages": messages,
        "model_calls": model.calls,
    }


# ---------------------------------------------------------------------------
# LangChain / LangGraph 共用的模型与工具
# ---------------------------------------------------------------------------


class ScriptedChatModel(BaseChatModel):
    """可绑定工具的 LangChain 测试模型，按顺序返回 AIMessage。

    LangChain Agent 和 LangGraph 都通过标准 BaseChatModel 接口调用它，
    因此可以单独验证框架的消息协议和编排逻辑，不依赖外部模型服务。
    """

    responses: list[AIMessage]
    calls: int = 0
    seen_messages: list[list[BaseMessage]] = Field(default_factory=list)

    @property
    def _llm_type(self) -> str:
        return "scripted-demo"

    def bind_tools(
        self,
        tools: Sequence[Any],
        *,
        tool_choice: str | None = None,
        **kwargs: Any,
    ) -> ScriptedChatModel:
        # 测试模型不需要真正转换工具 Schema；真实模型会在这里绑定 tools。
        return self

    def _generate(
        self,
        messages: list[BaseMessage],
        stop: list[str] | None = None,
        run_manager: Any = None,
        **kwargs: Any,
    ) -> ChatResult:
        index = min(self.calls, len(self.responses) - 1)
        self.calls += 1
        self.seen_messages.append(list(messages))
        message = self.responses[index]
        return ChatResult(generations=[ChatGeneration(message=message)])


@tool
def web_search(query: str) -> str:
    """搜索互联网，获取天气、新闻等实时信息。"""

    if not query.strip():
        return "错误：query 不能为空"
    return SEARCH_RESULT


def new_scripted_model() -> ScriptedChatModel:
    """第一次返回工具调用，第二次返回最终答案。"""

    return ScriptedChatModel(
        responses=[
            AIMessage(
                content="",
                tool_calls=[
                    {
                        "name": "web_search",
                        "args": {"query": "杭州天气"},
                        "id": "call_1",
                        "type": "tool_call",
                    }
                ],
            ),
            AIMessage(content=SEARCH_ANSWER),
        ]
    )


# ---------------------------------------------------------------------------
# 2. LangChain：使用高层 create_agent，不自己写循环和条件边
# ---------------------------------------------------------------------------


def run_langchain_agent(question: str = QUESTION) -> dict[str, Any]:
    """create_agent 内部已经包含“模型 <-> 工具”的 Agent 循环。"""

    model = new_scripted_model()
    agent = create_agent(
        model=model,
        tools=[web_search],
        system_prompt="需要实时信息时先调用工具，再根据工具结果简洁回答。",
    )
    result = agent.invoke({"messages": [HumanMessage(content=question)]})
    return {
        "answer": result["messages"][-1].text,
        "messages": result["messages"],
        "model_calls": model.calls,
    }


# ---------------------------------------------------------------------------
# 3. LangGraph：显式画出 agent -> tools -> agent，并在执行工具前暂停
# ---------------------------------------------------------------------------


def build_tool_graph(model: ScriptedChatModel):
    """构建带检查点的工具循环图。

    START -> agent -> tools_condition
                      ├─ tools -> agent
                      └─ END

    interrupt_before=["tools"] 表示模型提出工具调用后、真正执行工具前暂停。
    真实项目可把这里替换为人工审批、权限校验或参数确认。
    """

    builder = StateGraph(MessagesState)

    def agent_node(state: MessagesState) -> dict[str, list[AIMessage]]:
        response = model.invoke(state["messages"])
        return {"messages": [response]}

    builder.add_node("agent", agent_node)
    builder.add_node("tools", ToolNode([web_search]))
    builder.add_edge(START, "agent")
    builder.add_conditional_edges("agent", tools_condition)
    builder.add_edge("tools", "agent")

    return builder.compile(
        checkpointer=InMemorySaver(),
        interrupt_before=["tools"],
    )


def run_langgraph_tool_loop(question: str = QUESTION) -> dict[str, Any]:
    """演示图执行、工具前暂停、从检查点恢复和状态历史。"""

    model = new_scripted_model()
    graph = build_tool_graph(model)
    config = {"configurable": {"thread_id": "demo-tool-thread"}}

    # 第一次执行到 tools 节点前暂停；此时工具尚未执行。
    paused = graph.invoke(
        {"messages": [HumanMessage(content=question)]},
        config=config,
    )
    paused_state = graph.get_state(config)
    calls_before_resume = model.calls

    # 传入 None 表示从已保存的暂停点继续，而不是重新开始一轮对话。
    final = graph.invoke(None, config=config)
    history = list(graph.get_state_history(config))

    return {
        "answer": final["messages"][-1].text,
        "messages": final["messages"],
        "paused_next": paused_state.next,
        "paused_message": paused["messages"][-1],
        "calls_before_resume": calls_before_resume,
        "model_calls": model.calls,
        "checkpoint_count": len(history),
    }


class QuestionState(TypedDict, total=False):
    """人工提问 Demo 的最小状态。"""

    question: str
    answer: str


def build_question_graph():
    """演示 LangGraph 原生 interrupt/resume，对应 ask_user 的通用场景。"""

    def ask_user(state: QuestionState) -> dict[str, str]:
        # 第一次执行到这里会抛出中断；用户回答后，节点从头重新执行，
        # interrupt() 直接返回 Command(resume=...) 提交的答案。
        answer = interrupt(
            {
                "title": state["question"],
                "selection_mode": "single",
                "options": [
                    {"value": "sunny", "label": "晴"},
                    {"value": "rainy", "label": "雨"},
                ],
            }
        )
        return {"answer": answer}

    builder = StateGraph(QuestionState)
    builder.add_node("ask_user", ask_user)
    builder.add_edge(START, "ask_user")
    builder.add_edge("ask_user", END)
    return builder.compile(checkpointer=InMemorySaver())


def run_langgraph_question_resume() -> dict[str, Any]:
    """第一次调用暂停等待答案，第二次用 Command(resume=...) 恢复。"""

    graph = build_question_graph()
    config = {"configurable": {"thread_id": "demo-question-thread"}}

    paused = graph.invoke({"question": "明天天气如何？"}, config=config)
    paused_state = graph.get_state(config)
    resumed = graph.invoke(Command(resume="sunny"), config=config)

    return {
        "paused": paused,
        "paused_next": paused_state.next,
        "interrupt_count": len(paused_state.tasks[0].interrupts),
        "answer": resumed["answer"],
    }


def main() -> None:
    """依次运行三个示例，打印可直接观察的差异。"""

    handwritten = run_handwritten_agent()
    print("\n[1] 手写循环")
    print(f"回答: {handwritten['answer']}")
    print(f"模型调用次数: {handwritten['model_calls']}")
    print(f"消息数（含 user/assistant/tool）: {len(handwritten['messages'])}")

    langchain = run_langchain_agent()
    print("\n[2] LangChain create_agent")
    print(f"回答: {langchain['answer']}")
    print(f"模型调用次数: {langchain['model_calls']}")
    print(f"消息数（含 user/ai/tool）: {len(langchain['messages'])}")

    langgraph = run_langgraph_tool_loop()
    print("\n[3] LangGraph StateGraph")
    print(f"暂停后的下一节点: {langgraph['paused_next']}")
    print(f"恢复前模型调用次数: {langgraph['calls_before_resume']}")
    print(f"回答: {langgraph['answer']}")
    print(f"恢复后模型调用次数: {langgraph['model_calls']}")
    print(f"检查点快照数（版本相关）: {langgraph['checkpoint_count']}")

    question = run_langgraph_question_resume()
    print("\n[4] LangGraph interrupt/resume")
    print(f"暂停后的下一节点: {question['paused_next']}")
    print(f"待处理中断数: {question['interrupt_count']}")
    print(f"用户回答恢复后的状态: {question['answer']}")


if __name__ == "__main__":
    main()
