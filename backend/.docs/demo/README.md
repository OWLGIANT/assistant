# runner.py 是否引入 LangChain / LangGraph

## 结论

**当前不建议仅为了使用框架而重写 [runner.py](../../app/services/runner.py)。**

现有 runner 已覆盖本项目需要的核心闭环：模型流式调用、工具注册与执行、搜索去重、轮数上限、`ask_user` 暂停恢复、SSE 事件、token 统计和异常转换。当前只有 `web_search` 与 `ask_user` 两个工具，继续维护显式循环的成本较低。

建议按实际需求分阶段引入：

1. **只想减少模型、工具、RAG、向量库等适配代码**：可评估 LangChain，但先做一个独立工具或 RAG 模块，不必替换 runner。
2. **出现多分支工作流、多 Agent 协作、并行节点、通用人工审批、任意节点断点恢复**：再引入 LangGraph，并把它限制在 `services` 编排层。
3. **不要同时长期维护两套运行状态**：若 LangGraph 接管 `ask_user`，需要明确 `question_runs` 与 checkpointer 谁是唯一事实来源，避免问题状态、消息历史和会话记录不一致。

## 三者区别

| 对比项 | 当前手写 runner | LangChain | LangGraph |
|---|---|---|---|
| 本质 | 项目自己的 `while` 工具循环 | LLM 应用组件、集成与高层 Agent API | 有状态的图式工作流运行时 |
| 流程控制 | 代码显式控制 | `create_agent` 封装常见 Agent 循环 | 显式定义节点、条件边、并行分支和结束条件 |
| 模型/工具接入 | 项目自己的 `LLMClient`、`LLMToolSpec`、注册表 | 标准 `BaseChatModel`、Tool、Retriever 及大量集成 | 复用 LangChain 模型与工具，重点负责编排和状态 |
| 状态 | `RunContext` 与数据库中的消息/问题记录 | 高层 Agent 内部维护消息状态，也可接 checkpointer | 显式 State、reducer、检查点和状态历史 |
| 暂停与恢复 | 专用 `ask_user` + `question_runs` | 可通过 Agent 中间件或 LangGraph 能力实现 | 原生 `interrupt`、`Command(resume=...)`、节点前/后中断 |
| 流式输出 | 直接转换为项目自己的 SSE 事件 | 提供模型/Agent 流式事件，需要适配为项目契约 | 提供 values/updates/messages 等流模式，也需要适配 |
| 适合场景 | 工具少、流程固定、定制事件和业务状态多 | 想快速复用模型、工具、RAG 等生态 | 流程复杂、需要可控分支、持久化恢复和人工介入 |
| 主要成本 | 复杂流程需要继续自行实现 | 新增依赖与版本升级成本；高层封装会隐藏部分细节 | 需要设计图结构、状态 schema 和持久化，简单问答会显得偏重 |

需要特别注意：**LangChain 1.x 的 `create_agent` 本身就是构建在 LangGraph 之上的高层 Agent。** 它和 LangGraph 不是简单的二选一：

- `create_agent`：用较少代码获得通用 ReAct Agent；
- `StateGraph`：自己控制节点、边、状态和中断时机。

## Demo 内容

[demo.py](./demo.py) 使用同一个预置脚本模型完成“杭州天气 -> web_search -> 最终回答”，不读取真实 API Key，也不联网。

1. `run_handwritten_agent`：精简版手写循环，对应 runner 的核心机制。
2. `run_langchain_agent`：使用 `create_agent`，不亲自编写循环和条件边。
3. `run_langgraph_tool_loop`：使用 `StateGraph + ToolNode + tools_condition`，在执行工具前暂停，再从检查点恢复。
4. `run_langgraph_question_resume`：使用 `interrupt` 和 `Command(resume=...)` 演示通用用户问答恢复。

[test_demo.py](./test_demo.py) 验证：

- 三种方式都执行工具并得到最终回答；
- 均经历两次模型调用，消息顺序为用户/AI/工具/AI；
- LangGraph 首次暂停在 `tools` 节点前，恢复后才执行工具；
- `ask_user` 式中断可以携带问题数据，并通过用户答案恢复。

## 运行

在 `backend` 目录执行：

```bash
python -m pip install -r .docs/demo/requirements.txt
python .docs/demo/demo.py
python -m pytest .docs/demo -q
```

如需隔离环境：

```bash
python3 -m venv /tmp/assistant-langchain-demo-venv
/tmp/assistant-langchain-demo-venv/bin/pip install -r .docs/demo/requirements.txt
/tmp/assistant-langchain-demo-venv/bin/python .docs/demo/demo.py
/tmp/assistant-langchain-demo-venv/bin/python -m pytest .docs/demo -q
```

本次实际验证版本：

```text
langchain==1.6.0
langchain-core==1.9.4
langgraph==1.3.3
pytest==8.4.2
```

实际测试结果：

```text
4 passed in 0.34s
```

`InMemorySaver` 只用于演示，进程退出后状态会丢失。生产环境若使用 LangGraph 持久化，需要接入数据库 checkpointer，并处理状态保留期限、消息序列化和多实例并发；不能把这个内存实现直接视为现有 `question_runs` 的生产级替代。

## 若未来迁移，建议边界

- `api/routes`：继续只做 HTTP/SSE 适配；
- `services`：放置 LangGraph 图、节点和运行恢复编排；
- `llm`、`tool`：逐步适配标准接口，或保留现有客户端并包装成 LangChain Runnable；
- `schemas`：继续使用项目现有 API 契约，不把 LangChain 消息对象直接暴露给前端；
- `store`：明确会话消息、`question_runs`、checkpoint 的职责与迁移顺序。

不建议一次性重写。可先选一个真实但低风险的新流程（例如带人工确认的工具调用）做 LangGraph 试点，再决定是否替换现有 runner。
