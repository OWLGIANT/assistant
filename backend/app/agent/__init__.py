"""Agent 编排模块:LangGraph 图、节点、工具调用与 MCP。

规划:
- graph.py   组装 StateGraph(模型节点 / 工具节点 / 记忆节点 / RAG 节点)与条件边;
- state.py   图状态定义(消息列表、turns、tool_steps、usage 等);
- tools/     本地工具与 MCP 工具注册;
- runner.py  对外暴露 SSE 流式运行,由 services/chat.py 调用。

当前对话仍是 chat.py 直接调用 LLM;待图编排接入后,把 LLM 调用替换为
runner 的运行结果即可,路由层与 schemas 契约不变。
"""
