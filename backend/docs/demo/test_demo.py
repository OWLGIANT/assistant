"""验证三种编排方式的执行闭环；全部使用预置模型，不访问外部服务。"""

from demo import (
    SEARCH_ANSWER,
    run_handwritten_agent,
    run_langchain_agent,
    run_langgraph_question_resume,
    run_langgraph_tool_loop,
)


def test_handwritten_loop_executes_tool_and_returns_answer():
    result = run_handwritten_agent()

    assert result["answer"] == SEARCH_ANSWER
    assert result["model_calls"] == 2
    assert [message["role"] for message in result["messages"]] == [
        "user",
        "assistant",
        "tool",
        "assistant",
    ]
    assert "晴，20°C" in result["messages"][2]["content"]


def test_langchain_agent_executes_same_tool_loop():
    result = run_langchain_agent()

    assert result["answer"] == SEARCH_ANSWER
    assert result["model_calls"] == 2
    assert [message.type for message in result["messages"]] == [
        "human",
        "ai",
        "tool",
        "ai",
    ]


def test_langgraph_pauses_before_tool_and_resumes_from_checkpoint():
    result = run_langgraph_tool_loop()

    # 第一次模型调用后停在 tools 前，工具尚未执行。
    assert result["paused_next"] == ("tools",)
    assert result["calls_before_resume"] == 1

    # 恢复后执行工具并第二次调用模型，最终得到答案。
    assert result["answer"] == SEARCH_ANSWER
    assert result["model_calls"] == 2
    assert [message.type for message in result["messages"]] == [
        "human",
        "ai",
        "tool",
        "ai",
    ]
    assert result["checkpoint_count"] >= 4


def test_langgraph_interrupt_receives_user_answer_and_resumes():
    result = run_langgraph_question_resume()

    assert result["paused_next"] == ("ask_user",)
    assert result["interrupt_count"] == 1
    assert "__interrupt__" in result["paused"]
    assert result["answer"] == "sunny"
