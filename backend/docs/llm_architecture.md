# LLM 包架构说明

> 路径：`backend/pkg/llm/`

## 📐 架构设计：适配器模式

这个包采用**适配器模式（Adapter Pattern）**，将不同大模型提供商的 API 统一为内部使用的接口。

```
┌─────────────────────────────────────────────────────────┐
│                   业务层（Services）                      │
│        runner.go, chat_service.go, etc.                 │
└─────────────────────────────────────────────────────────┘
                           ↓
                   使用统一接口
                           ↓
┌─────────────────────────────────────────────────────────┐
│              统一接口层（types.go）                       │
│    Request, Response, Message, Client 接口               │
│         ✅ 固定接口 - 项目内部标准                        │
└─────────────────────────────────────────────────────────┘
                           ↓
                   实现 Client 接口
                           ↓
┌──────────────┬──────────────┬──────────────┬────────────┐
│ Anthropic    │   OpenAI     │   Gemini     │   Mock     │
│ anthropic.go │  (待实现)    │  (待实现)    │ types.go   │
│              │              │              │            │
│ 🔄 适配转换  │  🔄 适配转换 │  🔄 适配转换 │  🔄 占位   │
└──────────────┴──────────────┴──────────────┴────────────┘
                           ↓
                   调用各自的 API
                           ↓
┌──────────────┬──────────────┬──────────────────────────┐
│ Anthropic    │   OpenAI     │   Google Gemini          │
│ Messages API │   Chat API   │   Generative AI API      │
│ ❌ 自定义格式│  ❌ 自定义格式│  ❌ 自定义格式           │
└──────────────┴──────────────┴──────────────────────────┘
```

---

## 🎯 核心概念

### 1️⃣ 固定接口（统一层）

**位置**: `types.go`

这些是**项目内部使用的标准格式**，所有业务代码只使用这些接口，不关心具体是哪个提供商。

#### 请求结构 (`Request`)

```go
type Request struct {
    Messages    []Message  // 必需：对话历史
    Tools       []Tool     // 可选：可用工具列表
    Temperature float64    // 可选：生成温度 (0-1)
    MaxTokens   int        // 可选：最大生成 token 数
    Stream      bool       // 可选：是否流式输出
}
```

**说明**：
- ✅ **固定字段**：所有提供商都支持的核心功能
- ✅ **统一语义**：字段含义在所有提供商中一致
- ✅ **业务无感**：业务层不需要知道底层是哪个模型

#### 响应结构 (`Response`)

```go
type Response struct {
    Content      string      // 必需：生成的文本内容
    ToolCalls    []ToolCall  // 可选：模型请求的工具调用
    Usage        Usage       // 必需：token 用量统计
    Model        string      // 必需：实际使用的模型名
    FinishReason string      // 可选：结束原因 (stop/tool_use/max_tokens)
}
```

**说明**：
- ✅ **统一返回**：无论哪个提供商，返回格式相同
- ✅ **完整信息**：包含内容、工具调用、用量等核心数据

#### 消息结构 (`Message`)

```go
type Message struct {
    Role       MessageRole  // 必需：system/user/assistant/tool
    Content    string       // 必需：消息文本内容
    Name       string       // 可选：工具名（用于 tool 角色）
    ToolCallID string       // 可选：工具调用 ID（用于 tool 角色）
    ToolCalls  []ToolCall   // 可选：助手发起的工具调用
}
```

**说明**：
- ✅ **统一角色**：4 种角色覆盖所有场景
- ✅ **灵活扩展**：可选字段支持工具调用等高级功能

---

### 2️⃣ 自定义格式（提供商特定层）

**位置**: `anthropic.go`, `openai.go`, `gemini.go` 等

每个提供商有自己的 API 格式，这些是**完全按照官方文档定义**的。

#### Anthropic 特定结构示例

```go
// Anthropic Messages API 请求格式
type anthropicRequest struct {
    Model       string                `json:"model"`          // 必需
    MaxTokens   int                   `json:"max_tokens"`     // 必需
    System      string                `json:"system,omitempty"` // ⚠️ 特殊：顶层字段
    Messages    []anthropicMessage    `json:"messages"`       // 必需
    Tools       []anthropicTool       `json:"tools,omitempty"`
    Temperature float64               `json:"temperature,omitempty"`
    Stream      bool                  `json:"stream,omitempty"`
}

// Anthropic 消息格式
type anthropicMessage struct {
    Role    string                   `json:"role"` // "user" | "assistant"
    Content []anthropicContentBlock  `json:"content"` // ⚠️ 块列表，不是字符串
}

// Anthropic 内容块
type anthropicContentBlock struct {
    Type      string                 `json:"type"` // "text" | "tool_use" | "tool_result"
    Text      string                 `json:"text,omitempty"`
    ID        string                 `json:"id,omitempty"`
    Name      string                 `json:"name,omitempty"`
    Input     map[string]interface{} `json:"input,omitempty"`
    ToolUseID string                 `json:"tool_use_id,omitempty"`
    Content   string                 `json:"content,omitempty"`
}
```

**Anthropic 的特殊之处**：
- ❌ **System 是顶层字段**：不在 messages 列表中
- ❌ **Content 是块列表**：一条消息可以包含多个块（文本、工具调用、工具结果）
- ❌ **Tool 结果在 user 消息中**：不是独立的 role
- ❌ **必须以 user 开头**：消息列表第一条必须是用户消息

---

### 3️⃣ 适配转换层

**位置**: 每个提供商实现文件中的 `buildRequest` 和 `parseResponse` 方法

这是**核心的适配逻辑**，负责在统一接口和提供商格式之间转换。

#### Anthropic 的转换规则

**请求转换 (`buildRequest`)**：

```go
// 1. System 消息提升
统一接口：Message{Role: "system", Content: "你是助手"}
    ↓
Anthropic：Request.System = "你是助手"  // 顶层字段

// 2. User 消息转换
统一接口：Message{Role: "user", Content: "你好"}
    ↓
Anthropic：{
    Role: "user",
    Content: [{Type: "text", Text: "你好"}]  // 包装成块
}

// 3. Assistant 消息 + 工具调用
统一接口：Message{
    Role: "assistant",
    Content: "让我查一下",
    ToolCalls: [{ID: "1", Name: "search", Arguments: {...}}]
}
    ↓
Anthropic：{
    Role: "assistant",
    Content: [
        {Type: "text", Text: "让我查一下"},
        {Type: "tool_use", ID: "1", Name: "search", Input: {...}}
    ]
}

// 4. Tool 结果消息
统一接口：Message{Role: "tool", ToolCallID: "1", Content: "结果"}
    ↓
Anthropic：{
    Role: "user",  // ⚠️ 变成 user 消息
    Content: [{Type: "tool_result", ToolUseID: "1", Content: "结果"}]
}

// 5. 工具定义
统一接口：Tool{Function: {Parameters: {...}}}
    ↓
Anthropic：{InputSchema: {...}}  // ⚠️ 字段名不同
```

**响应转换 (`parseResponse`)**：

```go
// 1. 文本内容提取
Anthropic：Content: [{Type: "text", Text: "答案"}]
    ↓
统一接口：Content: "答案"  // 合并所有文本块

// 2. 工具调用提取
Anthropic：Content: [{Type: "tool_use", ID: "1", Name: "search", Input: {...}}]
    ↓
统一接口：ToolCalls: [{ID: "1", Function: {Name: "search", Arguments: {...}}}]

// 3. Usage 映射
Anthropic：Usage: {InputTokens: 10, OutputTokens: 5}
    ↓
统一接口：Usage: {InputTokens: 10, OutputTokens: 5, TotalTokens: 15}
```

---

## 🔄 完整调用流程

### 非流式调用示例

```go
// 1. 业务层构造统一请求
req := llm.Request{
    Messages: []llm.Message{
        {Role: llm.RoleSystem, Content: "你是助手"},
        {Role: llm.RoleUser, Content: "你好"},
    },
    Temperature: 0.7,
    MaxTokens: 1000,
}

// 2. 调用统一接口
client := llm.NewClient(cfg)  // 根据配置自动选择 Anthropic/OpenAI 等
resp, err := client.Invoke(ctx, req)

// 3. 内部流程（以 Anthropic 为例）：
//    a. buildRequest: 统一格式 → Anthropic 格式
//       - System 消息提升到顶层
//       - Messages 转换为块结构
//    
//    b. doRequest: 发送 HTTP 请求
//       - 添加 x-api-key 和 anthropic-version 头
//       - POST 到 /v1/messages
//    
//    c. parseResponse: Anthropic 格式 → 统一格式
//       - 提取所有文本块合并为 Content
//       - 提取 tool_use 块转为 ToolCalls
//       - 映射 Usage 结构

// 4. 业务层使用统一响应
fmt.Println(resp.Content)  // 不关心底层是哪个提供商
fmt.Println(resp.Usage.TotalTokens)
```

---

## 📋 字段对比表

### 请求字段对比

| 统一接口字段 | Anthropic API | OpenAI API | 说明 |
|-------------|--------------|-----------|------|
| `Messages` | `messages` + `system`（顶层） | `messages` | Anthropic 的 system 是顶层字段 |
| `Tools` | `tools` (用 `input_schema`) | `tools` (用 `parameters`) | 字段名不同 |
| `Temperature` | `temperature` (上限 1.0) | `temperature` (上限 2.0) | 范围不同 |
| `MaxTokens` | `max_tokens` (**必需**) | `max_tokens` (可选) | Anthropic 要求必填 |
| `Stream` | `stream` | `stream` | 相同 |

### 响应字段对比

| 统一接口字段 | Anthropic API | OpenAI API | 说明 |
|-------------|--------------|-----------|------|
| `Content` | 合并所有 `text` 块 | `message.content` | Anthropic 需要提取和合并 |
| `ToolCalls` | 提取 `tool_use` 块 | `message.tool_calls` | 结构需要转换 |
| `Usage` | `usage` | `usage` | 相同结构 |
| `Model` | `model` | `model` | 相同 |
| `FinishReason` | `stop_reason` | `finish_reason` | 字段名不同 |

### 消息角色对比

| 统一接口 | Anthropic | OpenAI | 说明 |
|---------|----------|--------|------|
| `system` | 提升到顶层 `system` 字段 | `messages[].role="system"` | Anthropic 特殊 |
| `user` | `messages[].role="user"` | `messages[].role="user"` | 相同 |
| `assistant` | `messages[].role="assistant"` | `messages[].role="assistant"` | 相同 |
| `tool` | 转为 `user` 消息 + `tool_result` 块 | `messages[].role="tool"` | Anthropic 无独立 tool 角色 |

---

## 🎨 设计优势

### ✅ 对业务层透明

业务代码（`runner.go`, `chat_service.go`）只使用统一接口：

```go
// ✅ 业务层代码
messages := []llm.Message{
    llm.SystemMessage("你是助手"),
    llm.UserMessage("你好"),
}
resp, err := client.Invoke(ctx, llm.Request{Messages: messages})
```

**优势**：
- 切换提供商**不需要修改业务代码**
- 新增提供商**不影响现有功能**
- 测试时可以用 `MockClient` 替换

### ✅ 类型安全

所有字段都有明确的类型定义：

```go
type MessageRole string  // 枚举类型

const (
    RoleSystem    MessageRole = "system"
    RoleUser      MessageRole = "user"
    RoleAssistant MessageRole = "assistant"
    RoleTool      MessageRole = "tool"
)
```

**优势**：
- 编译期检查，减少运行时错误
- IDE 自动补全，开发体验好

### ✅ 易于扩展

新增提供商只需：

1. 定义提供商特定结构（如 `geminiRequest`）
2. 实现 `Client` 接口的 3 个方法：
   - `Invoke(ctx, Request) (*Response, error)`
   - `Stream(ctx, Request) (<-chan StreamEvent, error)`
   - `Close() error`
3. 在 `NewClient` 中添加分支

**示例**：

```go
case "gemini":
    return NewGeminiClient(llmConfig), nil
```

---

## 🔍 关键设计决策

### 为什么不直接用提供商的 SDK？

**问题**：
- 每个提供商的 SDK 接口不同
- 业务代码需要为每个提供商写不同逻辑
- 切换提供商成本高

**解决方案**：
- 自己实现轻量级客户端
- 统一接口，业务层无感知
- 只依赖标准 `net/http`，无额外依赖

### 为什么不用泛型？

**原因**：
- Go 1.18+ 才支持泛型
- 当前设计已经足够简洁
- 接口方式更符合 Go 惯用法

### 为什么有些字段是 `omitempty`？

**规则**：
- **必需字段**：所有提供商都需要（如 `Messages`, `Content`）
- **可选字段**：标记 `omitempty`，零值时不序列化（如 `Tools`, `Temperature`）

**好处**：
- JSON 更简洁
- 兼容提供商的默认值逻辑

---

## 📚 相关文件

| 文件 | 作用 | 关键点 |
|-----|------|--------|
| `types.go` | 统一接口定义 | ✅ 固定接口 - 业务层使用 |
| `anthropic.go` | Anthropic 实现 | 🔄 适配转换 - System 提升、块结构 |
| `openai.go` | OpenAI 实现（待完善） | 🔄 适配转换 |
| `gemini.go` | Gemini 实现（待完善） | 🔄 适配转换 |
| `embedding.go` | 嵌入向量接口 | 独立功能 |

---

## 🎓 总结

### 固定部分（统一接口）

✅ **完全固定**，所有业务代码只使用这些：
- `Request`: Messages, Tools, Temperature, MaxTokens, Stream
- `Response`: Content, ToolCalls, Usage, Model, FinishReason
- `Message`: Role, Content, Name, ToolCallID, ToolCalls
- `Client` 接口: Invoke, Stream, Complete, Close

### 自定义部分（提供商特定）

❌ **完全自定义**，每个提供商都不同：
- `anthropicRequest`, `anthropicResponse`, `anthropicMessage` 等
- OpenAI、Gemini 也有各自的结构
- 适配转换逻辑（`buildRequest`, `parseResponse`）

### 核心理念

> **统一接口 + 适配器模式 = 业务层无感知切换提供商**

---

**最后更新**: 2026-12-29
