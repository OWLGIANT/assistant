"""会话记忆最小示例：近期原文 + 摘要 + 短期记忆 + 长期记忆。

不调用真实模型，只用固定分析结果演示数据流。
运行：python .docs/demo/memory_simple.py
"""

import json
from dataclasses import asdict, dataclass, field


@dataclass
class Memory:
    """每轮增量更新的会话状态。"""

    summary: str = ""                            # 之前发生了什么
    short_term: str = ""                         # 当前任务还要做什么
    long_term: list[str] = field(default_factory=list)  # 用户明确表达的稳定偏好


def recent_messages(history: list[dict], limit: int = 20) -> list[dict]:
    """只给分析模型可见的 user/assistant 消息，不带工具协议。"""
    visible = [
        message
        for message in history
        if message["role"] in ("user", "assistant") and message["content"]
    ]
    return visible[-limit:]


def analyze_memory(history: list[dict], memory: Memory, user_text: str) -> Memory:
    """真实项目在这里调用一次 LLM，并要求返回 JSON。

    输入包含此前的助手回答，否则摘要无法记录已经给出的方案和结论。
    长期记忆只保存用户明确确认的信息，不把助手猜测当成用户偏好。
    """
    prompt = {
        "recent_messages": recent_messages(history),
        "old_memory": asdict(memory),
        "current_user_message": user_text,
    }
    print("发给分析模型的内容：")
    print(json.dumps(prompt, ensure_ascii=False, indent=2))

    # 模拟模型基于上述输入生成的“完整新状态”，不是只返回本轮增量。
    return Memory(
        summary="用户在准备 APISIX 面试；助手建议从现状、价值和方案准备。",
        short_term="当前待办：选定一个具体议题，再整理现状、价值和初步方案。",
        long_term=["用户偏好简洁的回答"],
    )


def build_main_messages(
    history: list[dict], memory: Memory, user_text: str
) -> list[dict]:
    """近期原文保留细节，记忆放入 system，最后追加本轮用户消息。"""
    system = f"""【此前对话摘要】
{memory.summary}

【当前任务工作记忆】
{memory.short_term}

【长期记忆】
{chr(10).join(f'- {item}' for item in memory.long_term)}"""

    return [
        {"role": "system", "content": system},
        *recent_messages(history, limit=4),
        {"role": "user", "content": user_text},
    ]


def main() -> None:
    # 本轮之前的历史：包含助手回答；当前用户消息尚未加入。
    history = [
        {"role": "user", "content": "我在准备 APISIX 面试，回答尽量简洁。"},
        {"role": "assistant", "content": "建议按问题现状、改进价值和初步方案准备。"},
    ]
    memory = Memory()
    user_text = "那下一步具体做什么？"

    memory = analyze_memory(history, memory, user_text)
    messages = build_main_messages(history, memory, user_text)

    print("\n发给主模型的消息：")
    print(json.dumps(messages, ensure_ascii=False, indent=2))

    # 主模型回答后，把本轮 user 和 assistant 都追加到 history。
    # 下一轮分析时，这段助手回答就会进入 recent_messages。
    answer = "先选定一个具体的 APISIX 议题。"
    history.extend(
        [
            {"role": "user", "content": user_text},
            {"role": "assistant", "content": answer},
        ]
    )
    print(f"\n主模型回答：{answer}")
    print(f"下一轮可分析的历史消息数：{len(recent_messages(history))}")


if __name__ == "__main__":
    main()
