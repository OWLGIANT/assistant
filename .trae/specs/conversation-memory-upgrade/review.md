# 会话记忆分层改造 - 独立复核

- [x] CP-R1: 可见历史复用、当前消息精确排除、摘要边界与失败重试符合 AC-1/AC-2。
  - **Type**: `rule`
  - **Covers**: AC-1, AC-2, TR-1.1～1.3, TR-2.1～2.2
  - **Evidence**: Pending

- [x] CP-U1: 摘要与短期记忆职责清晰，提示词不会诱导重复记录或保留已完成待办。
  - **Type**: `rubric`
  - **Covers**: AC-3, TR-2.3
  - **Scale**: 1-5
  - **Anchors**: 1 = 职责明显重叠；3 = 有说明但仍有歧义；5 = 输入材料和输出职责明确，完成/失效内容清理规则可执行。
  - **Pass Threshold**: >= 4
  - **Evidence**: Pending

- [x] CP-R2: 用户级记忆的增删改和检索均强制 user_id，来源状态、Top-K、状态过滤与 pgvector 方言符合 AC-4/AC-5。
  - **Type**: `rule`
  - **Covers**: AC-4, AC-5, TR-3.1～3.4, TR-4.1～4.2
  - **Evidence**: Pending

- [x] CP-R3: Embedding/记忆服务异常不阻断聊天，且主模型只收到一个合并 system 消息。
  - **Type**: `rule`
  - **Covers**: AC-6, TR-3.3, TR-4.3
  - **Evidence**: Pending

- [x] CP-R4: 回归、静态检查和变更范围符合 AC-7。
  - **Type**: `rule`
  - **Covers**: AC-7, TR-4.4, TR-5.1～5.3
  - **Evidence**: Pending

## Review History

### Review R1
- **Result**: `fail`
- **Evidence**: 独立只读复核运行 `pytest .docs/tests -q` → 31 passed；核心 9 文件 Ruff 通过；PG DDL/SQL 编译通过。但发现以下可执行问题。
- **Findings**:
  - F1: `actionable`，高；续用已有 session 未校验归属，可能跨用户读取和追加历史。
  - F2: `actionable`，中；长期记忆新增仅凭提示词区分用户/助手来源，模型可把推断写成 active 用户事实。
  - F3: `actionable`，中；并发请求基于旧 `summary_until` 读改写，可能重复摘要并覆盖。
  - F4: `actionable`，中；格式化结果或会话状态读取异常仍会阻断主聊天。
  - F5: `actionable`，低；重复摘要、superseded、空 user_id、唯一 system、新增来源字段等证据不完整；工作区存在无法归因于本次的既有改动和 `git diff --check` 空白错误。
- **Checkpoint Results**: CP-R1 `pass`；CP-U1 `pass` 4/5；CP-R2 `fail`；CP-R3 `fail`；CP-R4 `fail`。

### Review R2
- **Result**: `fail`
- **Evidence**: 全新审查者复跑 35 passed，确认 F1/F3/F4 基本修复，但发现来源支持性、空身份续写、SSE 404 和证据映射问题。
- **Findings**:
  - F6: `actionable`，中；source_text 只证明某条用户消息存在，不证明 content 与该消息一致，且来源 ID 固定为当前消息。
  - F7: `actionable`，高；空 user_id 可命中空归属的旧会话并续写。
  - F8: `actionable`，中；流式入口吞掉 HTTPException，可能返回 200 SSE RunError 并产生审计副作用。
  - F9: `actionable`，低；冲突编排和来源消息映射缺少直接测试。
- **Checkpoint Results**: CP-R1 `pass`；CP-U1 `pass` 4/5；CP-R2 `fail`；CP-R3 `pass`；CP-R4 `fail`。
- **Remote Side Effect Note**: R2 审查者报告一次早期 SSE 探针可能误走默认 PostgreSQL。随后只读查询确认 `vector` 扩展已安装、`public.user_memories` 已存在；最初只读检查时 vector 为未安装。未获得具体写入语句证据，未清理或修改线上对象。

### Review R3
- **Result**: `fail`
- **Evidence**: 全新审查者确认 R2 主修复成立，但发现近期 50 条与归档批次重叠会让同一消息 ID 被重复计数；UPDATE 未回写新来源。另指出两个测试文件的新增 Ruff 问题。
- **Findings**:
  - F10: `actionable`，中；重叠历史导致合法记忆操作被误判为重复原话而跳过。
  - F11: `actionable`，低；记忆正文更新后 source_message_id/source_session_id 仍为旧来源。
  - F12: `actionable`，低；测试 import 排序和一处长行不符合 Ruff。
- **Checkpoint Results**: CP-R1 `pass`；CP-U1 `pass` 4/5；CP-R2 `fail`；CP-R3 `pass`；CP-R4 `fail`。

### Review R4（定向终审）
- **Result**: `pass`
- **Evidence**: 全新审查者确认 F10 按消息 ID 去重、F11 来源参数贯通 UPDATE、F12 已修复；相关五文件 17 passed，另一直连回归 5 passed；4 个相关文件 Ruff 通过，无新增 actionable finding。
- **Checkpoint Results**: CP-R1 `pass`；CP-U1 `pass` 4/5；CP-R2 `pass`；CP-R3 `pass`；CP-R4 `pass（本次记忆变更范围）`。
- **Global Local Evidence**: 最终全量 `.docs/tests` 为 `37 passed in 2.23s`；本次 16 个 app/测试文件 Ruff 全部通过。未进行真实 PostgreSQL 并发或真实 Embedding 验证。
- **Remaining External Note**: 线上 vector 扩展和 user_memories 表已存在，清理或保留需用户明确授权；本审查未删除任何远程对象。
