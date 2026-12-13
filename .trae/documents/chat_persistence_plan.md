# 聊天持久化完善实施计划

## 调研结论

- `user`、`question_runs` 已有实际读写；`chat_sessions`、`chat_messages`、`agent_traces`、`assistant_usage` 仅有 ORM 模型，未注册建表，也没有 Store 方法和业务写入。
- `memory.build_context` 是空实现，因此即使前端传回相同 `session_id`，模型也读不到上一轮对话。
- 聊天请求目前没有 `user_id`。已确认本次扩展该字段，由前端从登录状态读取并随请求传递；问题续跑沿用首次运行的用户与会话。
- 当前没有鉴权依赖，`user_id` 只能作为调用方传入的归属字段，不能视为可信身份或权限校验。
- 流式响应的 token usage 当前未解析，流式运行只能记录 0；本次顺带补齐 OpenAI 兼容协议的流式 usage 采集，其他协议维持 0，不臆造数据。
- 工作区已有较多未提交改动，本次只修改持久化相关文件和必要的调用点，不处理既有无关问题，不提交、不部署。

## 改动文件

- `backend/app/schemas/chat.py`：为 `ChatRunRequest` 增加可选 `user_id`，默认空串，保持旧请求兼容。
- `backend/app/store/chat_store.py`：注册四张缺失表，组合 Session、Trace、Usage 的 Store Mixin。
- `backend/app/store/session.py`：补充会话创建/获取/更新，消息批量追加、按会话查询、历史消息读取等数据库方法。
- `backend/app/store/trace.py`：补充 Agent 运行轨迹写入方法。
- `backend/app/store/usage.py`：补充模型用量台账写入方法。
- `backend/app/services/chat.py`：新会话建档；用户消息、助手消息和工具消息落库；从已保存历史恢复上下文；运行结束写轨迹与用量。
- `backend/app/services/runner.py`：在 `RunContext` 中补充 `user_id`、原始问题、运行状态/错误、工具步骤、开始时间、模型名等运行期审计字段；收集真实工具调用与 token 用量；保证暂停、完成、失败均有一致状态。
- `backend/app/services/question_run.py`：恢复 `user_id`、原始问题和计时起点；答题续跑结束后同样保存轨迹与用量，避免重复记录首次运行。
- `backend/app/memory/__init__.py`：短期历史从 `chat_messages` 读取并转换为 `LLMMessage`，排除 system 与不适合直接回传的中间工具消息；保留现有摘要/长期记忆 TODO。
- `frontend/src/services/chat.ts`、`frontend/src/pages/chat/AssistantPage.tsx`：新对话请求携带当前登录用户 ID；不新增会话管理页面。
- `backend/tests/`：补充隔离 SQLite 测试，覆盖多轮历史恢复、消息/轨迹/用量落库、提问暂停与失败状态；更新必要的测试夹具。

## 实施步骤

1. **补齐 Store 能力**
   - 注册并组合 `ChatSession`、`ChatMessage`、`AgentTrace`、`UsageRow`。
   - 会话按 `session_id` 幂等创建，首条用户消息截断生成标题，每次对话更新 `updated_at`。
   - 消息保存角色、内容、工具调用 JSON、token 用量和创建时间；不把 system/rag 注入内容混入聊天历史。
2. **打通多轮上下文**
   - 新请求先确保会话存在，再读取已有历史，追加本轮用户消息。
   - 用户消息先落库；后续模型助手消息、工具结果消息按运行过程追加。
   - 答题暂停时仍以 `question_runs.messages_json` 作为恢复断点；续跑完成后将新增消息补齐到 `chat_messages`，避免重复写入暂停前已有消息。
3. **记录运行轨迹和用量**
   - 每次完整业务运行（含首次提问暂停、答题续跑、错误）对应一条 `agent_traces`；以 `run_id` 作为幂等键，防止同一运行在暂停和续跑时重复插入。
   - 记录问题、最终答案、状态、工具序列、模型轮数、token、耗时、用户和会话。
   - 每次最终完成/失败写一条 `assistant_usage`；等待作答的暂停只记录轨迹，不提前记为完成问答。答题续跑结束时补记用量。
   - 数据库审计写入失败只记录日志，不覆盖模型回答或向用户抛出额外业务错误。
4. **补齐流式 usage**
   - OpenAI 兼容请求开启 `stream_options.include_usage`（通过扩展字段按网关兼容性最小处理），解析最后一个 usage chunk；无 usage 时保持 0。
5. **前端传递 user_id**
   - `streamChat`/`runChat` 增加可选用户 ID 参数，页面从 `useAuthStore` 传入；答题接口无需增加字段。

## 验证

- 使用 `backend/.venv` 或现有可用 Python 环境运行相关 pytest，全部通过。
- 使用临时 SQLite 数据库执行存储层验证，确认四类表自动创建。
- 用假 LLM 跑两轮对话：第二轮请求包含第一轮用户与助手历史；数据库中消息、轨迹、用量记录数量与状态正确。
- 跑提问→答题续跑测试：不重复插入首次运行消息，轨迹按 `run_id` 更新，最终答案和用量完整。
- 执行 Python 编译检查及可用的 Ruff 检查；前端执行 TypeScript 构建检查。
- 不连接/修改生产数据库，不部署，不提交代码。

## 风险与处理

- **生产库已有同名表**：`create_all` 只建不存在的表，不会补列或迁移；本次不声称完成生产表结构迁移。若线上旧表结构与模型不一致，需要另行提供迁移 SQL 并确认后执行。
- **历史工具消息协议不完整**：恢复时只转换具有完整 `tool_call_id` 且能与 assistant 工具调用对应的记录；无法可靠回传的中间消息不直接塞入模型上下文。
- **流式供应商不返回 usage**：token 记 0，不使用字符数估算。
- **user_id 可伪造**：当前仅用于记录归属；后续接入鉴权后应由服务端从登录态覆盖，不能信任请求体。
- **重复写消息/轨迹**：以运行 ID、已持久化消息数量及轨迹唯一约束/更新方法控制；测试覆盖暂停后续跑。
