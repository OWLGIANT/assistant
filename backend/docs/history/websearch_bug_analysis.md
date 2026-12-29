# Web Search 工具调用 Bug 分析

## 🐛 问题描述

**现象**：工具调用成功，但大模型并没有结合搜索结果来回答用户

**位置**：
- `/Users/akd/Documents/GitHub/python/assistant/backend/pkg/runner/runner.go`
- `/Users/akd/Documents/GitHub/python/assistant/backend/pkg/tool/websearch.go`

---

## 📋 当前流程分析

### 1. 工具调用流程（正常）

```go
// runner.go:330 - runLLMTurn()
func (r *Runner) runLLMTurn(ctx context.Context, rc *RunContext, out chan<- StreamEvent, allowTools bool) error {
    // 1. 调用模型
    turn, err := r.invokeModel(ctx, rc, out, allowTools)
    
    // 2. 记录状态
    r.recordTurnState(rc, turn)
    
    // 3. 如果没有工具调用，直接结束
    if len(turn.toolCalls) == 0 {
        // 保存最终回答
        return nil
    }
    
    // 4. 执行工具调用
    r.executeToolCalls(rc, out, &messages, turn)
    
    // 5. 更新消息列表
    rc.Messages = messages
    
    // 6. 保存新消息
    r.PersistNewMessages(rc, messages[previousCount:], &turn.usage)
    return nil
}
```

### 2. 工具执行流程（正常）

```go
// runner.go:456 - executeToolCalls()
func (r *Runner) executeToolCalls(rc *RunContext, out chan<- StreamEvent, messages *[]llm.Message, turn modelTurn) {
    for _, call := range turn.toolCalls {
        // 发出工具调用开始事件
        out <- StreamEvent{Event: EventToolCallStarted, ...}
        
        // 执行工具
        result, errMsg, durationMs, cached := r.runTool(rc, call)
        
        // 发出工具调用完成事件
        out <- StreamEvent{Event: EventToolCallCompleted, ...}
        
        // ⚠️ 关键：将工具结果添加到消息列表
        *messages = append(*messages, toolMessage(call, result))
    }
}
```

### 3. 工具结果格式（正常）

```go
// websearch.go:80 - 返回的结果
{
    "searched_at": "2024-12-26 20:00 UTC+8",
    "query": "今天北京天气",
    "engine": "bocha",
    "result": "搜索结果内容..."
}
```

---

## 🔍 问题定位

### 检查点 1：工具结果是否正确添加到消息列表？

```go
// runner.go:480
*messages = append(*messages, toolMessage(call, result))

// runner.go:110
func toolMessage(call llm.ToolCall, content string) llm.Message {
    return llm.Message{
        Role: llm.RoleTool,
        Content: content,
        ToolCallID: call.ID,
        Name: call.Function.Name
    }
}
```

**结论**：✅ 工具结果正确添加为 `tool` 角色的消息

---

### 检查点 2：消息是否正确传回给模型？

```go
// runner.go:381
rc.Messages = messages  // ✅ 更新到运行上下文

// runner.go:510 - StreamUntilPause()
for rc.ToolTurns < r.maxToolTurns {
    // ⚠️ 下一轮循环，rc.Messages 应该包含工具结果
    if err := r.runLLMTurn(ctx, rc, out, true); err != nil {
        return
    }
    
    // 如果没有工具调用了，就退出循环
    if !rc.LastHadToolCall {
        break
    }
}
```

**结论**：✅ 消息列表应该正确传递

---

### 检查点 3：模型调用时是否包含了工具结果？

```go
// runner.go:386 - invokeModel()
func (r *Runner) invokeModel(ctx context.Context, rc *RunContext, out chan<- StreamEvent, allowTools bool) (modelTurn, error) {
    // ⚠️ 关键：这里使用 rc.Messages 调用模型
    req := llm.Request{
        Messages: rc.Messages,  // 应该包含历史对话 + 工具结果
        Temperature: r.cfg.LLMTemperature
    }
    
    if allowTools && rc.ToolPolicy != nil {
        req.Tools = policyToLLMTools(rc.ToolPolicy)
    }
    
    // 调用 LLM
    if rc.StreamOutput {
        streamCh, err := r.llmClient.Stream(ctx, req)
        // ...
    }
}
```

**结论**：✅ 理论上模型应该收到工具结果

---

## 🚨 可能的问题原因

### 原因 1：LLM 客户端没有正确发送 `tool` 角色消息

需要检查 `pkg/llm/` 中的实现：

```bash
# 检查 LLM 客户端如何处理 tool 角色
grep -r "RoleTool" backend/pkg/llm/
```

**可能的 bug**：
- LLM 客户端在序列化消息时，跳过了 `tool` 角色
- 或者 `tool` 消息的格式不符合 OpenAI API 规范

---

### 原因 2：工具结果被截断或丢失

```go
// runner.go:463 - 工具结果被截断存储
rc.Tools = append(rc.Tools, map[string]interface{}{
    "result": truncateRun(result, 4000),  // ⚠️ 只保留 4000 字符用于日志
})

// 但实际发给模型的是完整的 result
*messages = append(*messages, toolMessage(call, result))  // ✅ 这里是完整的
```

**结论**：✅ 发给模型的是完整结果

---

### 原因 3：消息顺序错误

根据 OpenAI API 规范，消息顺序必须是：

```
user -> assistant(with tool_calls) -> tool -> assistant(final answer)
```

检查代码：

```go
// runner.go:352-353
messages := append(append([]llm.Message{}, rc.Messages...),
    llm.Message{Role: llm.RoleAssistant, Content: turn.text, ToolCalls: turn.toolCalls})
```

**结论**：✅ 顺序正确

---

## 🎯 最可能的问题

### **LLM 客户端没有正确处理 `tool` 角色消息**

需要检查：

```go
// pkg/llm/client.go 或类似文件
// 在序列化消息时，可能：
// 1. 跳过了 role="tool" 的消息
// 2. 或者没有正确设置 tool_call_id
// 3. 或者 tool 消息的格式不符合 API 要求
```

---

## 🔧 下一步调试

### 1. 添加日志查看实际发送给模型的消息

```go
// runner.go:386 invokeModel() 函数中添加
func (r *Runner) invokeModel(ctx context.Context, rc *RunContext, out chan<- StreamEvent, allowTools bool) (modelTurn, error) {
    req := llm.Request{Messages: rc.Messages, Temperature: r.cfg.LLMTemperature}
    
    // 🔍 添加调试日志
    msgsJSON, _ := json.MarshalIndent(rc.Messages, "", "  ")
    fmt.Printf("📤 发送给模型的消息:\n%s\n", string(msgsJSON))
    
    // ... 继续执行
}
```

### 2. 检查 LLM 客户端的实现

```bash
# 查看 LLM 客户端如何序列化消息
cat backend/pkg/llm/openai.go  # 或其他 LLM 实现文件
```

### 3. 检查工具调用的完整日志

在前端查看：
- 工具调用事件（ToolCallStarted）
- 工具结果（ToolCallCompleted）
- 模型的最终回答

---

## 📝 临时解决方案

如果确认是 LLM 客户端的问题，可以：

### 方案 1：在工具调用后，显式提示模型使用结果

```go
// runner.go:482 在 executeToolCalls 结束后
func (r *Runner) executeToolCalls(...) {
    for _, call := range turn.toolCalls {
        // ... 执行工具
        *messages = append(*messages, toolMessage(call, result))
    }
    
    // ⚠️ 添加提示消息（临时方案）
    *messages = append(*messages, llm.Message{
        Role: llm.RoleUser,
        Content: "请根据上面工具返回的搜索结果回答我的问题，记得注明信息来源。",
    })
}
```

### 方案 2：将工具结果合并到 user 消息中（不推荐）

```go
// 将 tool 结果转换为 user 消息
*messages = append(*messages, llm.Message{
    Role: llm.RoleUser,
    Content: fmt.Sprintf("搜索结果：\n%s\n\n请根据以上结果回答。", result),
})
```

---

## 🎓 相关文档

### OpenAI Function Calling 消息格式

```json
[
  {"role": "user", "content": "今天北京天气怎么样？"},
  {
    "role": "assistant",
    "content": null,
    "tool_calls": [
      {
        "id": "call_abc123",
        "type": "function",
        "function": {
          "name": "web_search",
          "arguments": "{\"query\":\"今天北京天气\"}"
        }
      }
    ]
  },
  {
    "role": "tool",
    "tool_call_id": "call_abc123",
    "content": "{\"result\":\"北京今天晴，10-20度\"}"
  },
  {
    "role": "assistant",
    "content": "根据搜索结果，北京今天天气晴朗，温度在10-20度之间。"
  }
]
```

**关键点**：
- `tool` 消息必须有 `tool_call_id` 字段
- `tool_call_id` 必须匹配前面 `assistant` 消息中的 `tool_calls[].id`

---

## 总结

**Bug 位置**：很可能在 `pkg/llm/` 的 LLM 客户端实现中

**需要检查的文件**：
- `backend/pkg/llm/openai.go`（或类似文件）
- 查看消息序列化部分，确认 `tool` 角色是否正确处理

**测试方法**：
1. 添加日志打印实际发送给 API 的消息
2. 对比 OpenAI API 文档的标准格式
3. 确认 `tool_call_id` 是否正确设置
