# 会话记忆分层改造 - 实施计划

## Task 1: 可见历史查询、跨层复用与当前消息精确排除
- **Status**: `completed`
- **Completion Evidence**:
  - TR-1.1/TR-1.2/TR-1.3: `pytest .docs/tests/test_memory_context.py .docs/tests/test_conversation_analysis_integration.py -q` → `5 passed in 0.23s`；覆盖工具消息过滤、单次历史查询、按 ID 排除当前消息及两轮聊天回归。
  - 额外修复前置分析完成日志将 `ChatMessage` 列表按字符串拼接导致第二轮误降级的问题，改为记录历史条数。
- **Priority**: high
- **Depends On**: None
- **Description**:
  - 为存储层可见消息查询增加 `before_message_id` 等必要参数，模型历史只读取 user/assistant、有正文且无 tool_calls 的记录。
  - `_prepare_run` 返回本轮前历史行和当前用户消息 ID，经 `_initial_messages` 传给 `build_context`，取消第二次历史查询。
  - 历史转换按当前消息 ID 排除，保留最近固定窗口；消息格式化结果仍按消息 ID 应用。
- **Acceptance Criteria Addressed**: AC-1, AC-7
- **Test Requirements**:
  - `rule` TR-1.1: 构造含工具调用、工具结果和重复文本的历史，断言主模型历史仅含目标可见消息，当前用户消息只出现一次；以 pytest 验证。
  - `rule` TR-1.2: 使用假 Store 记录查询次数，断言同一轮历史只查询一次，且传入的排除 ID 为当前用户消息 ID。
  - `rule` TR-1.3: 运行现有聊天持久化/历史测试，原有数据库原话与展示接口行为不变。

## Task 2: 增量滚动摘要与短期记忆职责拆分
- **Status**: `completed`
- **Completion Evidence**:
  - TR-2.1: `test_summary_only_archives_messages_outside_recent_window`、`test_summary_not_requested_without_archived_messages`、`test_summary_failure_does_not_advance_boundary` 覆盖旧消息、无旧消息和失败；重复执行由 `after_message_id=summary_until` 查询条件保证不再次取回已处理消息。
  - TR-2.2: `save_conversation_state` 在同一数据库会话中更新 summary 与 summary_until 并统一提交；分析异常发生在保存之前，失败测试断言二者保持空/0。
  - TR-2.3: 自评 5/5；摘要提示词和独立 `<archived_conversation>` 输入限定为窗口外旧对话，短期提示词明确“不是历史纪要、完成/失效/旧任务内容必须删除、切换任务时覆盖”。
  - 汇总回归：`pytest test_conversation_summary.py test_conversation_analysis_integration.py test_memory_context.py -q` → `8 passed in 0.43s`。
- **Priority**: high
- **Depends On**: Task 1
- **Description**:
  - 在 `StoredConversationState` 中加入 `summary_until`；摘要输入严格限定为近期窗口之外、边界之后的旧可见消息。
  - 仅当存在待摘要旧消息时请求 summary 字段；摘要结果与 `summary_until` 在同一存储事务中更新，失败不推进边界。
  - 调整 analyzer 请求结构和提示词，分开“近期对话”“待摘要旧对话”，明确摘要记录旧脉络、短期记忆只记录当前任务状态。
- **Acceptance Criteria Addressed**: AC-2, AC-3, AC-7
- **Test Requirements**:
  - `rule` TR-2.1: 覆盖存在旧消息、无旧消息、重复执行和模型失败四种场景，断言摘要输入、更新次数及 `summary_until` 正确。
  - `rule` TR-2.2: 断言摘要与边界通过同一次状态保存提交，异常时二者保持原值。
  - `rubric` TR-2.3: 提示词职责区分；scale 1-5；anchors 1 = 明显重复，3 = 有说明但重叠，5 = 输入材料和输出职责均明确且完成即清理；threshold >= 4；证据为提示词与请求快照审查。

## Task 3: 用户级记忆表、Embedding 客户端与 pgvector 检索
- **Status**: `completed`
- **Completion Evidence**:
  - TR-3.1: `test_user_memory_store.py` 三个测试通过，覆盖用户/状态过滤、向量排序、K 限制和跨用户修改/失效隔离。
  - TR-3.2: update/forget 均使用 `UserMemory.id == memory_id, UserMemory.user_id == user_id`；跨用户测试返回 False 且内容不变。
  - TR-3.3: `test_embedding_client.py` 覆盖 OpenAI 兼容请求、未配置和维度错误；`pytest test_embedding_client.py test_user_memory_store.py -q` → `6 passed in 0.09s`。
  - TR-3.4: PostgreSQL 分支使用 pgvector `Vector` 与 `cosine_distance`，查询包含 user_id/status/embedding 非空条件；初始化仅在 PG 执行 `CREATE EXTENSION IF NOT EXISTS vector`。未连接线上库执行安装或写入。
- **Priority**: high
- **Depends On**: Task 1
- **Description**:
  - 新增 `UserMemory` ORM、记忆类型/来源/状态枚举及存储方法；字段包含 user_id、content、memory_type、status、source_kind、来源会话/消息、embedding 和时间。
  - PostgreSQL 使用 pgvector `Vector` 与 `<=>` 距离排序；SQLite 使用 JSON 向量和 Python 余弦相似度。初始化时仅在 PostgreSQL 创建 vector 扩展。
  - 新增独立 `EMBEDDING_*` 配置和 OpenAI 兼容 `/embeddings` 客户端；未配置或调用失败由记忆服务降级。
  - 实现按 user_id/status 过滤的 Top-K 查询，以及新增、按 ID+user_id 修改、软失效和供分析器使用的近期记忆列表。
- **Acceptance Criteria Addressed**: AC-4, AC-5, AC-6, AC-7
- **Test Requirements**:
  - `rule` TR-3.1: 在 SQLite 中构造两个用户和 active/tentative/superseded/retracted 记录，断言只召回当前用户 active 且 embedding 非空的记录，排序和 K 限制正确。
  - `rule` TR-3.2: 断言 update/forget 的实际 SQL 条件或执行结果同时包含记忆 ID 与 user_id，跨用户操作不改变原记录。
  - `rule` TR-3.3: 使用假 Embedding 验证请求解析、数量/维度校验；未配置和抛异常时检索返回空或跳过写入，不向聊天层抛出。
  - `rule` TR-3.4: 审查 PostgreSQL 方言分支包含 vector 类型、`<=>` 排序、user_id/status 条件；不在本次连接线上库执行安装或写入。

## Task 4: 长期记忆增删改契约与主模型相关性注入
- **Status**: `completed`
- **Completion Evidence**:
  - TR-4.1: `test_apply_add_update_forget_and_cross_user_guard` 验证 add/update/forget、来源会话/消息和跨用户 ID 无副作用；新增固定为 user_asserted，存储层对 assistant_derived 强制 tentative。
  - TR-4.2: `test_build_context_injects_only_relevant_current_user_memories` 验证 Top-K=1 时仅注入当前用户最相关记忆，其他用户和低相似度内容不进入 system。
  - TR-4.3: `test_embedding_failure_does_not_block_chat` 及未配置 Embedding 的两轮聊天测试通过；记忆写入/召回异常均为 INFO 且不阻断主聊天。
  - TR-4.4: 更新 `AnalysisAwareLLM` 为结构化操作；相关汇总 `pytest test_conversation_analysis_integration.py test_user_memory_flow.py -q` → `7 passed in 0.35s`。
- **Priority**: high
- **Depends On**: Task 2, Task 3
- **Description**:
  - 将 `long_term_memory` 分析输出改为结构化 add/update/forget 操作；旧状态改为当前用户可供管理的记忆条目，不再读取 session_memory 中的旧列表。
  - 服务层执行操作：新增归属当前用户；用户明确来源可为 active，助手推导强制 tentative；update/forget 不接受模型传入 user_id 或直接指定状态。
  - `build_context` 使用本轮问题 Embedding 召回当前用户 Top-K active 记忆，与摘要、短期记忆、RAG 合并到唯一 system 消息；无 Embedding 时跳过长期记忆注入。
  - 保留 session_memory.long_term_memory 历史列但不再读写它作为主模型记忆来源。
- **Acceptance Criteria Addressed**: AC-4, AC-5, AC-6, AC-7
- **Test Requirements**:
  - `rule` TR-4.1: 验证 add/update/forget 的归属、来源状态和来源会话/消息；跨用户 ID 被拒绝且无副作用。
  - `rule` TR-4.2: 验证主模型 system 只包含召回的当前用户记忆，不包含其他用户、非 active 或未召回条目；仍然只有一个 system 消息。
  - `rule` TR-4.3: Embedding 未配置/异常及记忆写入异常时，聊天仍完成，原话或格式化消息和其他状态按原逻辑处理，日志为 INFO。
  - `rule` TR-4.4: 更新现有会话语义分析集成测试的假模型与断言，覆盖两轮聊天和分析失败降级。

## Task 5: 全量相关回归、静态检查与变更核对
- **Status**: `completed`
- **Completion Evidence**:
  - TR-5.1: `.venv/bin/python -m pytest .docs/tests -q` → `31 passed in 1.92s`；覆盖聊天、历史、持久化、SSE、会话分析、摘要边界、Embedding 降级和用户记忆隔离。
  - TR-5.2: 本次新增/重写的 `chat.py`、`conversation_preparation.py`、`conversation_analyzer.py`、`memory/__init__.py`、`schemas/conversation.py`、`store/conversation.py`、`store/user_memory.py`、`store/chat_store.py`、`llm/embedding.py` → `All checks passed!`。`config.py`/`session.py` 仅有原文件已存在的 E501 长行，未做无关格式化。
  - TR-5.3: DDL 编译确认 PostgreSQL 为 `embedding VECTOR(1536)`、外键 `ON DELETE SET NULL`，SQLite 为 JSON；PG 查询编译确认包含 user/status 过滤、`<=>` 和 LIMIT。未执行线上建表、部署、提交或推送。
  - 启用真实长期记忆还需提供支持 `/embeddings` 的独立 `EMBEDDING_BASE_URL`、`EMBEDDING_MODEL`、`EMBEDDING_API_KEY`，并确保维度与 `EMBEDDING_DIMENSIONS` 一致；当前聊天中转未发现 Embedding 模型，因此真实向量召回未做线上验证。

## Issue I-1: 修复独立复核发现的会话归属与记忆来源问题
- **Status**: `completed`
- **Completion Evidence**:
  - TR-I-1.1: `test_cannot_continue_another_users_session` 验证跨用户续用返回 404，原会话仅有原始一条消息，未进入分析/写入。
  - TR-I-1.2: `test_apply_add_update_forget_and_cross_user_guard` 覆盖无 source_text、伪造 source_text、完整用户原文三种情况；仅合法操作执行，新增为 active/user_asserted 且保存来源消息 ID。
- **Priority**: high
- **Depends On**: Task 4
- **Discovered By**: Review R1
- **Description**:
  - 续用 session 前校验 session_id + user_id，跨用户或不存在时拒绝。
  - 用可核验的用户原话片段约束 add/update/forget；无证据的变更不执行。
- **Acceptance Criteria Addressed**: AC-4, AC-7
- **Test Requirements**:
  - `rule` TR-I-1.1: 攻击者续用他人 session 时在读取历史和写入消息前得到 404，原会话消息数不变。
  - `rule` TR-I-1.2: 无 source_text、伪造 source_text 和有有效用户原话三种操作分别被跳过/跳过/执行，并验证新增来源与消息 ID。

## Issue I-2: 修复并发摘要覆盖与记忆读取降级
- **Status**: `completed`
- **Completion Evidence**:
  - TR-I-2.1: `test_stale_summary_boundary_cannot_overwrite_newer_state` 验证旧 expected 边界抛出 `ConversationStateConflict`，新摘要和 42 边界保持不变；前置编排捕获冲突后只保存 tags/短期记忆。
  - TR-I-2.2: `test_state_read_failures_fall_back_to_raw_history` 同时注入格式化和会话状态读取异常，`build_context` 仍返回原始用户历史且 system 为 None。
- **Priority**: high
- **Depends On**: Task 2, Task 4
- **Discovered By**: Review R1
- **Description**:
  - 摘要保存使用 expected_summary_until 条件更新，边界冲突时不覆盖新摘要。
  - 主模型历史格式化/会话状态读取异常分别降级，不阻断聊天。
- **Acceptance Criteria Addressed**: AC-2, AC-6
- **Test Requirements**:
  - `rule` TR-I-2.1: 条件更新未命中时抛出冲突且不覆盖新边界；正常更新仍成功。
  - `rule` TR-I-2.2: 格式化或会话状态读取抛错时，build_context 仍返回近期原文/空状态且不抛出。

## Issue I-4: 修复 R2 来源一致性、空身份与流式预检
- **Status**: `completed`
- **Priority**: high
- **Depends On**: I-1, I-2
- **Discovered By**: Review R2
- **Description**:
  - add/update 的 content 必须与 source_text 为同一条用户原话，来源映射到具体消息 ID；重复文本无法唯一确定时跳过。
  - 显式续写拒绝空 user_id；HTTP SSE 在建立响应前预检，跨用户返回 404。
- **Acceptance Criteria Addressed**: AC-4, AC-7
- **Test Requirements**:
  - `rule` TR-I-4.1: 内容与来源不一致的记忆被跳过；合法内容保存正确来源消息 ID。
  - `rule` TR-I-4.2: HTTP 跨用户 SSE 返回 404 且无 RunStarted、无分析请求、无消息追加。
- **Completion Evidence**:
  - `test_apply_add_update_forget_and_cross_user_guard` 增加“今天天气不错”不能支持“偏好所有回答用表格”的反例，并验证合法来源 ID。
  - `test_http_sse_cross_user_continuation_returns_404` 通过；全量 `.docs/tests` → `36 passed in 1.87s`。

## Issue I-5: 修复归档重叠计数与更新来源
- **Status**: `completed`
- **Priority**: medium
- **Depends On**: I-4
- **Discovered By**: Review R3
- **Description**:
  - 用户原话索引按消息 ID 去重；UPDATE 同步回写新来源会话/消息；修复测试 Ruff。
- **Acceptance Criteria Addressed**: AC-4, AC-7
- **Test Requirements**:
  - `rule` TR-I-5.1: `test_user_message_index_deduplicates_overlapping_rows` 通过，重复 ID 不被当成多条同名消息。
  - `rule` TR-I-5.2: 全部 37 个 `.docs/tests` 通过，本次 app 与测试文件 Ruff `All checks passed!`。
- **Completion Evidence**:
  - 37 passed in 2.23s；Ruff 对本次 16 个 app/测试文件全部通过。

## Issue I-3: 补齐复核证据并限定变更说明
- **Status**: `completed`
- **Completion Evidence**:
  - TR-I-3.1: `test_summary_only_archives_messages_outside_recent_window` 增加第二次执行不请求 summary、边界不变；`test_search_filters_user_and_status...` 增加 superseded；`test_empty_user_skips_memory_recall`、唯一 system 断言和新增来源字段断言均通过。
  - 全量 `.docs/tests` → `35 passed in 2.17s`；核心文件 Ruff → `All checks passed!`；本次相关测试和 app 文件 `git diff --check` 退出 0。
  - 工作区仍有本次开始前即存在的前端、deploy、.idea、runner/tool 等改动及 `backend/.docs/tests/test001.py` 空白问题；未回退、未修改、未归因于本任务。
- **Priority**: medium
- **Depends On**: I-1, I-2
- **Discovered By**: Review R1
- **Description**:
  - 补重复摘要、superseded、空 user_id、唯一 system 和来源字段断言。
  - 区分本次修改与工作区既有改动；不回退用户已有变更，不修改无关测试。
- **Acceptance Criteria Addressed**: AC-5, AC-7
- **Test Requirements**:
  - `rule` TR-I-3.1: 新增/更新测试覆盖上述缺口并通过；最终报告明确既有未归因变更和 `git diff --check` 的既有 test001.py 问题。
