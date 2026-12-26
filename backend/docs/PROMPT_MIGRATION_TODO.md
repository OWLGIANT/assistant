# Backend Prompt 规范化迁移清单

## 📋 待迁移文件

根据扫描，以下文件包含硬编码的 Prompt，需要按照 `prompt-management.md` 规范进行重构：

### 1. ✅ 已完成
- [x] `internal/services/knowledge_retrieval.go` - 查询计划 Prompt
  - 已迁移到：`pkg/prompt/templates/query_plan.txt`
  - 状态：✅ 完成

---

### 2. 🔄 待迁移

#### 2.1 `internal/services/analyzer.go` - 会话分析 Prompt

**当前状态**：硬编码在 `fieldPrompts` map 中

**包含的 Prompt**：
- `title` - 会话标题生成
- `normalized_message` - 消息规范化
- `summary` - 会话摘要更新
- `tags` - 主题标签更新
- `short_term_memory` - 短期记忆更新
- `long_term_memory` - 长期记忆操作

**重构建议**：
```
创建：pkg/prompt/conversation_analysis.go
创建：pkg/prompt/templates/conversation_analysis.txt
创建：pkg/prompt/conversation_analysis_test.go
```

**预计工作量**：2-3 小时

---

#### 2.2 `pkg/tool/sandbox.go` - 工具调用 Prompt

**待确认**：需要查看具体内容

**预计工作量**：待评估

---

## 🎯 迁移优先级

### P0 - 高优先级（建议立即迁移）
1. ✅ `knowledge_retrieval.go` - 查询计划（已完成）

### P1 - 中优先级（近期迁移）
2. `analyzer.go` - 会话分析
   - **理由**：Prompt 较长、逻辑复杂、频繁调用
   - **收益**：便于维护和版本管理

### P2 - 低优先级（按需迁移）
3. `sandbox.go` - 工具调用
   - **理由**：待评估实际情况

---

## 📐 迁移模板

### 步骤 1：创建模板文件

```
pkg/prompt/templates/conversation_analysis.txt
```

模板结构：
```markdown
# 会话语义分析 Prompt

## 角色定义
你是严谨的会话语义分析器。

## 任务目标
根据历史对话、旧状态和本轮用户消息，分析并输出指定字段。

## 输出格式
只输出一个 JSON 对象。

## 输出字段说明

### title (string)
说明...

### normalized_message (string)
说明...

...

## JSON Schema
```json
{
  "title": "...",
  "normalized_message": "...",
  ...
}
```

---

## 用户输入

历史对话：
{{HISTORY}}

旧状态：
{{OLD_STATE}}

本轮消息：
{{USER_MESSAGE}}

请求字段：
{{REQUESTED_FIELDS}}

请输出 JSON：
```

---

### 步骤 2：创建 Go 文件

```go
// pkg/prompt/conversation_analysis.go

package prompt

import _ "embed"

//go:embed templates/conversation_analysis.txt
var conversationAnalysisTemplate string

type ConversationAnalysisRequest struct {
    History          string
    OldState         string
    UserMessage      string
    RequestedFields  []string
}

type ConversationAnalysisResponse struct {
    Title             *string            `json:"title,omitempty"`
    NormalizedMessage *string            `json:"normalized_message,omitempty"`
    Summary           *string            `json:"summary,omitempty"`
    Tags              *[]string          `json:"tags,omitempty"`
    ShortTermMemory   *string            `json:"short_term_memory,omitempty"`
    LongTermMemory    *[]MemoryOperation `json:"long_term_memory,omitempty"`
}

func BuildConversationAnalysisPrompt(req ConversationAnalysisRequest) string {
    // 实现...
}

func ParseConversationAnalysisResponse(response string) (*ConversationAnalysisResponse, error) {
    // 实现...
}

func (r *ConversationAnalysisResponse) Validate() error {
    // 实现...
}
```

---

### 步骤 3：创建测试文件

```go
// pkg/prompt/conversation_analysis_test.go

package prompt

import "testing"

func TestBuildConversationAnalysisPrompt(t *testing.T) {
    // 测试用例...
}

func TestParseConversationAnalysisResponse(t *testing.T) {
    // 测试用例...
}

func TestValidateConversationAnalysisResponse(t *testing.T) {
    // 测试用例...
}
```

---

### 步骤 4：修改现有代码

```go
// internal/services/analyzer.go

// 删除硬编码的 fieldPrompts

// 使用新的 Prompt 系统
import "github.com/OWLGIANT/assistant/pkg/prompt"

func (s *AnalyzerService) Analyze(...) {
    req := prompt.ConversationAnalysisRequest{
        History:         history,
        OldState:        oldState,
        UserMessage:     userMsg,
        RequestedFields: fields,
    }
    
    promptText := prompt.BuildConversationAnalysisPrompt(req)
    response := llmClient.Complete(ctx, promptText)
    result, _ := prompt.ParseConversationAnalysisResponse(response)
    // ...
}
```

---

## ✅ 迁移验证清单

每个 Prompt 迁移后需要确认：

- [ ] 模板文件在 `pkg/prompt/templates/` 目录
- [ ] 有对应的 `.go` 文件实现三个核心函数
- [ ] 有 `_test.go` 文件，包含至少 3 个测试
- [ ] 测试通过：`go test ./pkg/prompt -v`
- [ ] 有 Validate 方法验证响应字段
- [ ] 使用 JSON 结构化输出
- [ ] 占位符使用 `{{NAME}}` 格式
- [ ] 现有代码已修改使用新系统
- [ ] 功能测试通过（与迁移前行为一致）
- [ ] 提交时有清晰的 commit message

---

## 📊 预期收益

### 迁移前的问题
```go
❌ 硬编码在 map 或 string 常量中
❌ 难以追踪历史变更
❌ 修改需要改代码、重新编译
❌ 格式混乱、难以阅读
❌ 无验证、无测试
```

### 迁移后的优势
```go
✅ Prompt 在独立模板文件中
✅ Git 有完整的 diff 历史
✅ 修改只需编辑文本文件
✅ 结构化、章节清晰
✅ 自动验证字段
✅ 完整单元测试
✅ 遵循项目规范
```

---

## 📝 注意事项

### 1. 保持向后兼容
迁移时确保 API 行为不变：
- 输入参数相同
- 输出格式相同
- 错误处理相同

### 2. 增量迁移
不需要一次性迁移所有文件：
- 优先迁移高频调用的 Prompt
- 每次迁移一个文件
- 迁移后充分测试

### 3. 文档同步
迁移完成后更新相关文档：
- 在 `pkg/prompt/README.md` 中添加新 Prompt 说明
- 更新业务文档中的 Prompt 引用

---

## 🚀 下一步行动

### 立即可做
1. ✅ 查询计划 Prompt（已完成）

### 建议近期做
2. 迁移 `analyzer.go` 中的会话分析 Prompt
   - 创建 `pkg/prompt/conversation_analysis.go`
   - 创建模板文件
   - 编写测试
   - 修改现有代码
   - 验证功能

### 可选
3. 评估 `sandbox.go` 的迁移必要性

---

## 📖 参考文档

- [Prompt 管理规范](../.claude/rules/prompt-management.md)
- [Prompt 包文档](../backend/pkg/prompt/README.md)
- [查询计划迁移示例](../backend/docs/PROMPT_REFACTOR_COMPLETE.md)

---

**创建时间**：2024-12-26  
**状态**：待迁移（1/3 已完成）
