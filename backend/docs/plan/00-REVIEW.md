# 计划评审结论

> 评审日期：2026-12-25。评审对象：`docs/plan/01`–`05` 五份设计文档。方法：逐份核对项目现状（代码、依赖、部署配置），并查证主流开源项目的公开文档与源码。

## 结论

**这五份计划不能直接开工。** 问题不在细节，而在三处根基：

1. **计划建立在一个不存在的项目上。** 前端框架、配置方式、数据库迁移方式都与现状不符，文档里的代码大部分无法使用。
2. **有一个比所有计划都紧急的问题没有覆盖：接口没有认证。** 在它解决之前，计费和 API Key 加密都没有意义。
3. **部分设计落后于主流做法，或含有会导致故障和安全漏洞的错误。** 最典型的是 MCP 和计费两份。

建议的顺序：先修根基（认证、提交、测试），再整理代码，最后按缩小的范围逐个实现功能。详见文末「修正后的路线图」。

---

## 一、先决问题（优先级高于五份计划）

### 1. 接口没有认证

- 会话、知识库、工具配置、链路追踪这几类接口共 28 处，用户身份直接取自请求里的 `user_id` 参数（`c.Query("user_id")`），全项目没有任何令牌校验。登录接口存在，但登录后服务端不校验任何东西。
- 后果：任何人只要改一下 `user_id`，就能读取或删除他人的全部对话、知识库和记忆。
- 按 `deploy/docker-compose.yml` 的默认 CORS 配置，服务部署在公网 IP 上，这个问题是实际暴露的，不只是理论风险。
- 影响：计划 01（配额）、02（API Key 存储）都依赖「知道请求者是谁」。认证不修，这两项功能等于虚设。

### 2. 工作区有 74 个文件未提交

约 3,800 行新增代码尚未提交，其中包含检索、父子检索、查询计划等核心改动。在此之上继续大规模改动，出问题时无法回退，也无法审查。

### 3. 测试覆盖不到核心链路

全项目只有 5 个测试文件，集中在分块、查询计划、元数据过滤。对话主流程（`chat_service`、`runner`）、LLM 客户端、工具系统、所有 HTTP 接口都没有测试。重构这些代码时没有安全网。

### 4. `go test ./...` 在根包失败

`backend/` 根目录下有两个临时脚本 `test_retrieve.go` 和 `check_docs.go`，各自声明了 `main`，导致根包无法编译。其余包的测试全部通过。

### 5. 文档与现状脱节

- `backend/README.md` 仍写着知识库、LLM、流式响应是「占位实现」。
- `backend/docs/` 下有 8 份互相重叠的阶段总结文档，仓库根目录还有 4 份。
- 仓库里的 `deploy/docker-compose.yml` 构建路径指向 `./backend-go` 和 `./frontend`，从仓库目录无法直接启动（服务器上的目录结构可能不同，需确认）。

---

## 二、计划与项目现状不符之处

| 计划的假设 | 项目实际情况 |
|---|---|
| 前端用 Ant Design、React Query、Recharts | React 19 + Vite + zustand + 手写 CSS，三者都没装。五份文档的前端代码全部不可用 |
| 配置写在 `config.yaml` | 只用 `.env` + 环境变量（`internal/config/config.go`） |
| 用 `make migrate-up`、`cmd/migrate` 做迁移 | 用 GORM `AutoMigrate`，没有迁移工具 |
| 用量统计「完全缺失」，需新建 4 张表 | 已有 `assistant_usage` 表和空的 `UsageStoreMixin`，只是从未写入 |
| 有 `response.Success` / `response.Error` 包 | 不存在，接口统一返回 `gin.H{"detail": ...}` |
| 有管理员角色和管理接口 | 没有角色系统 |
| 向量维度 1536 | 代码默认 1536，线上配置是 1024，`user_memories.embedding` 列未固定维度 |
| 有 Redis | 没有 Redis 依赖，部署里也没有 |
| 工期 45 天 | 按上述偏差，估算不成立 |

---

## 三、逐份评审

### 01 计费与用量统计

**方向正确，实现方案过度设计，且有几处错误。**

| 问题 | 说明 |
|---|---|
| 检查与扣减分离，有并发漏洞 | `CheckQuota` 和 `IncrementQuotaUsage` 是两步。并发请求可以同时通过检查再一起扣减，配额会被突破。文档开头引用了 quota-gate 的「先预留后结算」，但正文没有采用 |
| 接口可越权查询 | `GET /billing/usage` 和 `/billing/quota` 从 URL 参数取 `user_id`，任何人可查他人用量 |
| 重复造表 | 已有 `assistant_usage`，计划又设计了 `usage_records` |
| 引入 Redis 没有必要 | 当前是单实例部署。LiteLLM 的做法是只用 PostgreSQL：明细表（`SpendLogs`）+ 按天聚合表（`DailyUserSpend` 等）+ 预算配置表（`BudgetTable`），预算超额返回 422。本项目的量级用一张表原子更新即可 |
| Token 估算按字节数 | `len(msg.Content)` 对中文是每字 3 字节，再乘 1.2，估算会偏高数倍 |
| 金额用 `float64` | 建议只存 token 数为事实来源，成本在查询时按价格表计算。这样改价后历史数据也能修正 |
| 失败时可能空指针 | 迁移示例在 `defer` 里直接读 `response.Usage`，调用出错时 `response` 为空 |
| 示例测试逻辑有误 | `TestQuotaEnforcement` 连续调用 10 次检查却不记录用量，第 11 次不会被拒绝 |

**建议改法**：启用现有 `assistant_usage` 表并补齐字段（会话、来源、状态、延迟）；新增一张按天聚合表供页面展示；新增一张配额表；扣减用一条 `INSERT ... ON CONFLICT DO UPDATE` 原子完成并返回结果，超限即拒绝；不引入 Redis。配额超限返回 429。

### 02 多模型管理与 BYOK

**方向正确，范围过大，有几处会直接出错的代码。**

| 问题 | 说明 |
|---|---|
| 加密密钥长度错误 | `openssl rand -hex 32` 生成 64 个字符，直接传给 `aes.NewCipher` 会报错（只接受 16/24/32 字节） |
| 脱敏脱的是密文 | 列表接口对已加密的字符串做掩码，用户看到的是乱码的末四位。应写入时另存一个「末四位」字段 |
| 模型 ID 解析会崩溃 | `ResolveModel` 用 `:` 和 `/` 切分字符串且不检查长度，传入 `user:abc` 会数组越界；模型名本身含冒号时也会解析错 |
| 密文未绑定记录 | 加密时没有把记录 ID 作为附加数据，攻击者可把 A 用户的密文复制到 B 用户行上 |
| Embedding 模型不能按用户切换 | 知识库向量是按固定的 embedding 模型生成的。用户自带不同的 embedding 模型后，新旧向量无法互相检索。计划允许用户设置 `DefaultEmbeddingModel`，这与知识库的设计冲突 |
| 能力表需要长期人工维护 | 速度、质量、是否支持视觉等标注很快过时。Open WebUI 的做法是直接使用服务商的 `/models` 接口返回的列表 |
| 系统 Key 有两个来源 | `config.yaml` 和数据库各存一份，没有说明以哪个为准 |
| 多余功能 | 「智能推荐模型」、场景专用模型、按用户配额等，当前没有使用场景 |

**主流参考（Open WebUI）**：用户可在设置里添加自己的「连接」（地址 + Key），是否开放由管理员权限控制；密钥用从主密钥派生的密钥加密存储；界面配置一旦保存即优先于环境变量。

**建议改法**：
- 服务商类型只保留一种：OpenAI 兼容端点（地址 + Key + 模型名）。DeepSeek、通义、Moonshot、GLM 等都支持，当前项目的 `LLM_PROVIDER` 本来就是 `openai_compatible`。
- 系统 Key 继续走环境变量，不进数据库。
- 加密密钥由主密钥经 SHA-256 派生；加密时把记录 ID 作为附加数据；另存末四位用于展示。
- Embedding 和重排模型保持全局固定，不纳入 BYOK。
- 自带 Key 的用户不占平台预算，但仍受每分钟请求数限制，以保护服务本身。

### 03 记忆管理 UI

**需求合理（后端已有、缺界面），但新增字段大多无用，代码有多处错误。**

| 问题 | 说明 |
|---|---|
| 分页参数读不到 | `c.GetInt("page")` 读的是中间件设置的上下文值，不是 URL 参数，结果永远是 0 |
| 路由注册会 panic | `/:memory_id` 注册在 `/search`、`/stats` 之前，Gin 会因路由冲突在启动时直接退出 |
| 排序字段可注入 SQL | `req.Sort` 未做白名单，直接拼进 `ORDER BY` |
| 物理删除不校验归属 | 硬删除只按 ID，没有带 `user_id` |
| 类型转换无法编译 | `datatypes.JSON(req.Tags)` 中 `Tags` 是字符串切片 |
| 新增字段缺少写入方 | `related_memories`、`was_useful` 没有任何流程会产生这些数据。`importance`、`confidence`、过期时间也没有使用它们的功能 |
| 对 Mem0 的描述不准确 | 文档里的 Mem0 数据模型和流程是推测的。Mem0 开源版当前的做法是：一次模型调用只做「提取并新增」，由系统自行按相似度去重；检索用向量 + 关键词 + 实体三路混合；每条记忆保留修改历史 |

**建议改法**：只做列表（分页、按类型筛选、按内容搜索）、编辑内容、删除、手动添加、查看来源会话。不新增字段；需要的话只加一列「最后使用时间」。记忆类型沿用现有提取逻辑实际产出的值。

### 04 MCP 协议支持

**这份问题最多，按文档实现会得到一个不合规且有安全漏洞的实现。**

| 问题 | 说明 |
|---|---|
| 「主流系统都没有 MCP」不成立 | Dify 从 v1.6.0 起内置双向 MCP 支持（可把任意 MCP 服务器当工具，也可把应用发布为 MCP 服务器），只支持基于 HTTP 的服务器 |
| 协议版本和传输方式过时 | 文档写的是 `2024-11-05`，并列为「Stdio / HTTP+SSE / WebSocket」。实际上独立的 HTTP+SSE 传输自 `2025-03-26` 起已弃用，由 Streamable HTTP 取代；WebSocket 不是协议定义的标准传输 |
| 握手不完整 | `initialize` 请求缺少 `capabilities`，之后也没有发送 `notifications/initialized` |
| 手写 JSON-RPC 客户端不可用 | 每次调用新建一个 `Scanner` 读一行：服务器发来通知时会被当成响应；不支持并发请求；不读 `stderr`，管道写满会卡死；默认缓冲区 64KB，大结果会报错 |
| **远程命令执行漏洞** | 接口允许用户提交任意 `command` 和 `args`，服务端直接启动子进程。多用户部署下等于任何人可在服务器上执行命令 |
| 子进程生命周期错误 | 用请求的 context 启动进程，HTTP 请求结束时进程随之被杀 |
| 持久化进程 ID | 进程 ID 是临时的，存进数据库没有意义 |
| 分层违规 | `pkg/mcp` 引用 `internal/store`，违反本项目「pkg 只放纯逻辑」的约定 |
| 与现有代码重名 | 项目已有 `pkg/mcp`，是博查搜索的 Streamable HTTP 客户端 |
| 丢失错误信息 | 工具执行失败在协议里是 `isError: true` 的正常结果，文档没有处理 |

**建议改法**：
- 只支持远程的 Streamable HTTP 服务器，把现有 `pkg/mcp/websearch.go` 的客户端泛化为通用客户端（列出工具、调用工具），加 `isError` 处理。这与 Dify 的取舍一致，也避开了子进程问题。
- 用户配置的服务器地址需做校验（禁止内网地址），防止被用来探测服务器内部网络。
- stdio 方式暂不支持。以后确需支持，使用现成 SDK（官方 `github.com/modelcontextprotocol/go-sdk`，或 `mark3labs/mcp-go`）而不是手写，并且只允许管理员配置。
- MCP 协议仍在频繁修订（2024-11-05 至 2025-11-25 之间有四个版本，搜索到的规范页面显示 2026-07-28 版又移除了协议层会话），这也是应当使用 SDK 的理由。

### 05 评估与调度

**评估部分可做可缓，调度部分建议本期不做。**

评估：
- 评估逻辑（`pkg/knowledge/retrieve/evaluation.go`）和命令行工具（`cmd/eval-knowledge`）已存在，问题只是没有页面。
- 用「分块键」做标注不可靠：文档重新入库后分块 ID 会变，标注全部失效。应改为按文档 ID 标注。
- 四张表偏多，评测集、用例、任务可以合并简化。

调度：
| 问题 | 说明 |
|---|---|
| 修改配置后不生效 | 定时任务闭包捕获的是启动时读取的任务对象，编辑后仍按旧配置执行，直到重启 |
| 时区字段没有使用 | 保存了 `Timezone`，创建任务时没有应用 |
| 没有防重入 | 上一次执行未结束时下一次到点会并发执行 |
| 多实例重复执行 | 进程内的 cron 在每个实例上都会触发 |
| 「HTTP 请求」任务类型是安全风险 | 用户可让服务器向任意地址发请求，可用来访问内网 |
| 依赖不存在的功能 | 「知识库同步」需要从 URL 抓取文档，项目没有这个能力；「评估报告」没有通知渠道 |
| 表达式位数不一致 | 代码启用了秒字段（6 位），文档里的说明没有提 |

当前是单实例、用户量很小的部署，定时任务没有明确的使用场景，建议从本期范围中移除。

---

## 四、代码结构问题

**整体判断**：分层是清楚的（`cmd` 装配、`internal` 业务、`pkg` 纯逻辑），构建和 `go vet` 都干净。难读的原因主要是三点：函数太长、同一件事分散在多处、接口返回值没有类型。

### 1. 函数过长

项目自己的规范要求函数不超过 50 行，实际有 38 个函数超过 60 行，其中：

| 行数 | 位置 |
|---|---|
| 283 | `pkg/knowledge/retrieve/retriever.go` `retrieveKnowledge` |
| 184 | `pkg/knowledge/ingest/split_markdown.go` `SplitMarkdown` |
| 151 | `pkg/knowledge/retrieve/selector.go` `SelectFinalChunks` |
| 149 | `internal/store/knowledge_search.go` `SearchGraphChunks` |
| 136 | `pkg/runner/runner.go` `runLLMTurn` |
| 130 | `internal/services/chat_service.go` `PrepareAnswer` |
| 129 | `internal/services/analyzer.go` `AnalyzeConversation` |
| 124 | `internal/services/knowledge_service.go` `GetRAGSettings`（一个读取配置的函数） |

`retrieveKnowledge` 一个函数里串了：前置检查、读取设置、向量化、混合检索、自适应实体召回、重排、选择、父子扩展、失败降级。

### 2. 同一件事写在多处

- **检索设置**：一个设置项（如「章节字符数」）的名字出现在 9 个文件里。`GetRetrievalSettings` 是 26 段几乎相同的「不为空则覆盖」，`GetRAGSettings` 的 126 行里有 32 处同样的判断。每新增一个设置项都要改这 9 处。
- **重复的工具函数**：`actorUserID`（chat_service）、`ActorUserID`（knowledge_service）、`actorID`（retrieve）是同一个功能；`validateBindingIDs` 在两个 Service 里各写了一份。
- **`pkg/rag` 与 `pkg/knowledge` 职责重叠**：分块、图谱、实体抽取两边都有。`pkg/rag` 同时被业务层和 `pkg/knowledge` 引用，位置尴尬。

### 3. 没有类型约束

- `KnowledgeService` 几乎所有方法返回 `map[string]interface{}`，前端类型靠手工同步，改字段名时编译器无法发现问题。
- `pkg/knowledge/retrieve` 反向依赖 `internal/store` 的记录类型。

### 4. 单个文件承担过多职责

`chat_service.go`（986 行）同时负责：会话准备、消息改写、记忆提取、工具策略、检索接入、会话增删改查、提问恢复。

### 整理建议（不改行为）

1. 设置项改为单一来源：用一张定义表（键名、环境变量名、默认值、类型、范围）同时生成环境变量读取、用户默认值覆盖和接口输出。
2. 先拆上表中最长的 6 个函数，每个拆成若干只做一件事的小函数。拆之前先补测试。
3. 合并重复的工具函数；`pkg/rag` 中仍被使用的部分并入 `pkg/knowledge`，其余删除。
4. `chat_service.go` 按职责拆成会话、记忆、运行编排几个文件。
5. 接口返回值按模块逐步换成具名结构体，不要求一次改完。
6. 清理过时文档，README 按现状重写。

---

## 五、修正后的路线图

### 第 0 步：可以定稿的前提

1. 提交当前工作区的改动。
2. 实现认证：登录成功后签发会话令牌，前端在请求头中携带，中间件统一解析出用户并替换全部 28 处 `user_id` 参数读取。未登录的请求一律拒绝。
3. 把根目录的两个临时脚本移到 `cmd/` 下的独立目录，恢复 `go test ./...` 可运行。
4. 为对话主流程和检索主流程补测试，作为后续重构的依据。

### 第 1 步：代码整理

只改结构，不改行为，每一步都以上一步的测试通过为准。按第四节「整理建议」执行。

### 第 2 步：功能实现（范围已调整）

| 顺序 | 功能 | 相对原计划的变化 |
|---|---|---|
| 1 | 用量与配额 | 保留。只用数据库，复用现有表，原子扣减 |
| 2 | 记忆管理界面 | 保留。砍掉无用的字段，只做基础管理 |
| 3 | 多模型与自带 Key | 保留但缩小。只支持 OpenAI 兼容端点；Embedding 不纳入；修复加密相关问题 |
| 4 | MCP | 保留但缩小。只支持远程 Streamable HTTP；复用现有客户端；不对普通用户开放 stdio |
| 5 | 评估界面 | 可选，最后做。标注改为按文档 ID |
| — | 调度 | 本期不做 |

前端实现一律沿用现有的 React + zustand + 手写 CSS，不引入新的界面库。

---

## 六、查证来源

- MCP 规范（传输方式、生命周期）：`modelcontextprotocol.info/zh-cn/specification/2026-07-28/basic/transports/streamable-http`
- MCP 官方 Go SDK：`go.sdk.modelcontextprotocol.io/quick_start/`；备选 `mcp-go.dev/clients/transports/`
- Dify 内置 MCP：Dify v1.6.0 发布说明「Built-in Two-Way MCP Support」；`enterprise-docs.dify.ai/zh/3.5.x/use/build/mcp`
- LiteLLM 预算与数据表：`docs.litellm.ai/docs/proxy/users`、`docs.litellm.ai/docs/proxy/db_info`
- Open WebUI 密钥加密与配置优先级：`docs.openwebui.com/reference/env-configuration`、`docs.openwebui.com/getting-started/advanced-topics/hardening/`
- Mem0 新记忆算法：`docs.mem0.ai/open-source/graph_memory/overview`
