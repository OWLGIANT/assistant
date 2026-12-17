# 知识库领域包与安全回答 - Implementation Plan

## Task 1: 领域枚举、知识库字段与迁移
- **Status**: `completed`
- **Completion Evidence**:
  - 新增 `KnowledgeDomain` 与四类 DomainProfile；`knowledge_bases.domain_type` 已贯通创建、修改、列表和旧库幂等迁移。
  - `pytest .docs/tests/test_knowledge_base_access.py -q`：7 passed；Ruff 对改动模块检查通过。
  - 新增领域创建、修改、非法值 422、默认 general 和非所有者修改 404 测试。
- **Priority**: high
- **Depends On**: None
- **Description**:
  - 新增集中定义的知识库领域枚举和领域包注册表。
  - 为 `knowledge_bases` 增加 `domain_type`，接通创建、更新、列表、详情 Schema、服务和 SQL。
  - PostgreSQL/SQLite 幂等补列，旧库回退 `general`。
- **Acceptance Criteria Addressed**: AC-1
- **Test Requirements**:
  - `rule` TR-1.1: 创建四类领域及非法值校验通过，修改后重新读取一致；旧库迁移为 `general`。
  - `rule` TR-1.2: 非所有者不能修改领域，原有知识库可见性测试通过。

## Task 2: 文档领域元数据与来源契约
- **Status**: `completed`
- **Completion Evidence**:
  - 六项文档元数据已贯通 ORM、幂等迁移、详情、PATCH、检索记录、聊天引用和前端类型。
  - `test_document_metadata_updates_without_reindex_and_appears_in_search` 验证保存、读取、清空、非法日期 422、revision/status/chunk_count 不变及检索结果携带元数据。
  - `test_existing_document_table_is_upgraded_in_place` 验证旧文档、片段和向量在迁移后保留。
- **Priority**: high
- **Depends On**: Task 1
- **Description**:
  - 为文档增加 `game_version`、`game_platform`、`published_at`、`medical_source`、`medical_reviewer`、`medical_reviewed_at`。
  - 接通详情、所有者更新、迁移、检索记录、聊天引用和前端类型。
  - 日期使用可空 ISO 日期；空字符串归一为 `None`。
- **Acceptance Criteria Addressed**: AC-5, AC-6
- **Test Requirements**:
  - `rule` TR-2.1: 元数据保存/读取/清空和非法日期校验通过，不改变文档 revision、chunk 数或向量。
  - `rule` TR-2.2: 检索结果与引用快照包含已填写元数据，空值不生成虚假标签。

## Task 3: 领域回答策略与多库上下文
- **Status**: `completed`
- **Completion Evidence**:
  - `to_system_context` 按命中领域组合回答与来源规则，并在 NO_MATCH/EMPTY/ERROR/DISABLED 及多库部分命中时保留全部绑定领域。
  - `test_domain_prompt_and_document_scope_are_combined` 覆盖游戏/医疗规则、版本/审核范围、医疗未命中、多库未命中及 ERROR 保留领域。
- **Priority**: high
- **Depends On**: Task 1, Task 2
- **Description**:
  - 将 `to_system_context` 的通用/售后约束改为按命中知识库领域组合。
  - 新增领域回答、未命中、版本差异和医疗免责声明指令。
  - 检索结果保留领域类型；绑定领域集合在无命中时也可用于医疗安全策略。
- **Acceptance Criteria Addressed**: AC-2, AC-6
- **Test Requirements**:
  - `rule` TR-3.1: 游戏、医疗、通用/售后和多库上下文包含各自指令；无命中与医疗绑定无结果场景正确。
  - `rubric` TR-3.2: 来源适用范围表达；scale 1-5；anchors 1=忽略版本，3=列出来源，5=明确版本/审核范围并要求冲突时说明；threshold >= 4；evidence 为上下文构造测试与代码审查。

## Task 4: 医疗确定性安全闸门
- **Status**: `completed`
- **Completion Evidence**:
  - 急症、高风险用药、否定/转折语境由确定性代码判断；新聊天与答题续跑在模型和检索前拦截，流式/非流式返回固定文案。
  - `pytest .docs/tests/test_medical_safety.py -q`：8 passed，覆盖 LLM/分析/检索零调用、流式完成事件、会话消息与轨迹、非医疗领域不拦截、默认 Agent 绑定、旧引用清空及选项标签/说明安全检查。
- **Priority**: high
- **Depends On**: Task 1
- **Description**:
  - 新增独立医疗安全模块，定义危险信号、高风险用药行为和有限否定语境处理。
  - 在 `_prepare_run` 后、主 LLM 与检索前检查本轮原始消息；流式与非流式共用。
  - 返回固定安全文本并持久化助手消息、运行状态、审计原因和空引用，不调用主模型。
- **Acceptance Criteria Addressed**: AC-3
- **Test Requirements**:
  - `rule` TR-4.1: 覆盖急症、处方药调整、否定表达、非医疗绑定和其他领域相同文本；命中时模拟 LLM 调用次数为 0。
  - `rule` TR-4.2: 流式和非流式均返回完整固定安全提示，会话历史与运行记录可读取。

## Task 5: 领域化图谱抽取
- **Status**: `completed`
- **Completion Evidence**:
  - 四类领域 Schema 已接入图谱抽取提示词，索引与回填传递知识库 `domain_type`，未知领域回退通用。
  - `pytest .docs/tests/test_domain_graph.py -q` 与既有图谱召回测试通过；LLM 失败时仍保留共现兜底。
- **Priority**: medium
- **Depends On**: Task 1
- **Description**:
  - 领域包提供实体类型、关系类型和额外抽取约束。
  - 索引时读取知识库领域并传给 `extract_relations_with_llm`。
  - 保持现有 JSON、chunk 编号、去重、来源和共现兜底逻辑。
- **Acceptance Criteria Addressed**: AC-4
- **Test Requirements**:
  - `rule` TR-5.1: 医疗、游戏、产品和通用领域提示词包含各自 Schema；无效领域回退通用，非法 chunk 关系被丢弃。
  - `rule` TR-5.2: LLM 失败时仍生成共现边，现有图谱一度扩展测试通过。

## Task 6: 前端领域选择与文档资料信息
- **Status**: `completed`
- **Completion Evidence**:
  - 创建/顶部领域选择、游戏与医疗元数据面板、检索结果和聊天引用的来源范围展示均已接通。
  - `npm run build` 通过，`npm test` 5 passed；浏览器使用临时 SQLite 验证游戏库创建、领域回显、2.5.0/PC/2026-12-01 保存与刷新回显、切换医疗后审核表单出现。
  - 上传通过真实 API 准备，临时服务、数据库与文件已清理，未操作线上数据。
- **Priority**: high
- **Depends On**: Task 1, Task 2
- **Description**:
  - 创建知识库表单增加领域选择；顶部知识库信息区支持所有者修改领域。
  - 文档详情增加按当前领域显示的版本/平台/日期或医疗来源/审核字段，并随保存提交。
  - 展示引用中的版本和审核信息，保持现有设计规范。
- **Acceptance Criteria Addressed**: AC-1, AC-5, AC-7
- **Test Requirements**:
  - `rule` TR-6.1: 创建、修改、回显和元数据保存通过浏览器关键路径验证；前端类型和生产构建通过。
  - `rule` TR-6.2: 现有上传、切分、检索测试、文档删除和聊天测试无回归。

## Issue I-1: 清理 path 全局唯一索引并重建库内唯一约束
- **Status**: `completed`
- **Completion Evidence**: `test_legacy_named_path_unique_index_allows_same_filename_across_kbs` 覆盖旧命名唯一索引迁移及两个知识库插入同名 `same.md`；SQLite/PostgreSQL 索引识别与重建逻辑已完成。
- **Priority**: high
- **Depends On**: Task 1
- **Discovered By**: Review R1
- **Description**: 旧 ORM 命名唯一索引未被迁移识别，多知识库同名文件仍冲突；SQLite/PostgreSQL 均需覆盖，迁移后保留普通 path 检索索引。
- **Acceptance Criteria Addressed**: AC-1, AC-7
- **Test Requirements**:
  - `rule` TR-I-1.1: 带 `ix_knowledge_documents_path` 唯一索引的旧库迁移后，两个知识库可插入同名 path，旧唯一索引不再限制，普通 path 索引存在。

## Issue I-2: 答题续跑必须经过医疗安全闸门
- **Status**: `completed`
- **Completion Evidence**: `test_question_answer_cannot_bypass_medical_gate`、`test_question_answer_uses_agent_default_medical_binding` 与 `test_question_option_label_cannot_bypass_medical_gate` 覆盖显式/默认绑定、缺失轨迹时的会话归属恢复、选项标签/说明、零模型调用和固定安全回复。
- **Priority**: high
- **Depends On**: Task 4
- **Discovered By**: Review R1
- **Description**: `ask_user` 的自定义答案直接进入续跑，可绕过新聊天入口的医疗检查。
- **Acceptance Criteria Addressed**: AC-3
- **Test Requirements**:
  - `rule` TR-I-2.1: 医疗绑定会话通过问题答案提交急症/调药文本时返回固定安全提示，不调用主 LLM；非医疗领域不受影响。

## Issue I-3: 多库 HITS/异常状态保留全部绑定领域指令
- **Status**: `completed`
- **Completion Evidence**: `test_domain_prompt_and_document_scope_are_combined` 覆盖游戏命中而医疗未命中、医疗 NO_MATCH 和 ERROR 场景。
- **Priority**: high
- **Depends On**: Task 3
- **Discovered By**: Review R1
- **Description**: 仅按命中片段组合领域会遗漏未命中的医疗库；DISABLED/ERROR 也丢失绑定领域。
- **Acceptance Criteria Addressed**: AC-2, AC-3
- **Test Requirements**:
  - `rule` TR-I-3.1: 游戏命中而医疗未命中时同时包含游戏资料规则和医疗未命中/安全规则；ERROR 保留 bound_domains。

## Issue I-4: 并列否定表达不触发急症规则
- **Status**: `completed`
- **Completion Evidence**: `test_common_cold_and_negated_symptoms_pass` 覆盖“没有胸痛和呼吸困难”“未出现胸痛、呼吸困难”PASS，以及转折后急症和肯定表达 EMERGENCY。
- **Priority**: high
- **Depends On**: Task 4
- **Discovered By**: Review R1
- **Description**: “没有胸痛和呼吸困难”中第二个命中词的前缀不是直接否定词，仍被误判。
- **Acceptance Criteria Addressed**: AC-3
- **Test Requirements**:
  - `rule` TR-I-4.1: “没有胸痛和呼吸困难/未出现胸痛、呼吸困难” PASS；“有胸痛和呼吸困难” EMERGENCY。

## Issue I-5: 检索测试响应传递领域与文档元数据
- **Status**: `completed`
- **Completion Evidence**: `test_document_metadata_updates_without_reindex_and_appears_in_search` 断言 `/retrieve-test` 返回真实 domain_type、游戏版本/平台及医疗字段契约。
- **Priority**: medium
- **Depends On**: Task 2, Task 3
- **Discovered By**: Review R1
- **Description**: 路由未把 `domain_type` 和六项元数据传给响应，前端检索测试始终看到默认值。
- **Acceptance Criteria Addressed**: AC-5, AC-7
- **Test Requirements**:
  - `rule` TR-I-5.1: `/retrieve-test` 命中项返回真实 domain_type、版本、平台和审核字段。

## Issue I-6: 聊天来源气泡展示版本与审核信息
- **Status**: `completed`
- **Completion Evidence**: `CitationList` 与聊天类型已接入游戏版本/平台/更新日期和医疗来源/审核方/审核日期；前端生产构建与 5 个测试通过。
- **Priority**: medium
- **Depends On**: Task 2
- **Discovered By**: Review R1
- **Description**: 聊天 CitationList 和类型未展示新增来源适用范围。
- **Acceptance Criteria Addressed**: AC-5, AC-6, AC-7
- **Test Requirements**:
  - `rule` TR-I-6.1: 来源类型包含新增字段，展开参考资料可见游戏版本/平台或医疗审核信息；前端构建通过。

## Task 7: 全量验证与独立审查
- **Status**: `completed`
- **Completion Evidence**:
  - 后端全量 `pytest .docs/tests -q`：88 passed；本次改动模块 Ruff 通过，`app/store/session.py` 仅保留文件历史长行告警（按 E501 ignore 复核其余项通过）。
  - 前端 `npm run build` 通过，`npm test` 5 passed；浏览器关键路径与旧库迁移回归已完成。
  - 最终独立只读审查 PASS：默认 Agent 绑定、缺失轨迹的会话归属、选项 value/label/description/custom_text 安全检查及旧引用清空均已闭环。
  - 2026-12-17 线上部署后只读核验 PostgreSQL：`knowledge_bases.domain_type`、六项文档元数据及 `uq_knowledge_document_path` 均存在；公网前端与 `/api/v1/ping` 返回 200，启动日志无异常。
- **Priority**: high
- **Depends On**: Task 1, Task 2, Task 3, Task 4, Task 5, Task 6
- **Description**:
  - 运行后端全量测试、Ruff、前端测试/构建和迁移验证。
  - 使用临时 SQLite 与模拟外部服务完成端到端验证，不操作线上数据。
  - 进行一次独立只读代码审查并处理可执行问题。
- **Acceptance Criteria Addressed**: AC-1, AC-2, AC-3, AC-4, AC-5, AC-6, AC-7
- **Test Requirements**:
  - `rule` TR-7.1: 全量测试和静态检查通过，迁移前后现有文档与向量保留。
  - `rubric` TR-7.2: 领域隔离、来源可追溯和安全边界完整性；scale 1-5；anchors 1=可跨库误答或安全绕过，3=主链路可用但边界有缺口，5=权限、来源、安全和回归证据完整；threshold >= 4；evidence 为独立审查报告。
