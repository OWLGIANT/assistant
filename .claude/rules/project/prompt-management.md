# Backend Prompt 管理规范

## 位置

所有 LLM Prompt 统一管理在：
```
backend/pkg/prompt/
```

---

## 文件结构

```
pkg/prompt/
├── templates/              # Prompt 模板文件（.txt）
│   ├── query_plan.txt
│   ├── multi_turn_rewrite.txt
│   └── ...
├── query_plan.go           # 对应的工具函数
├── query_plan_test.go      # 单元测试
└── README.md               # 使用文档
```

---

## 核心原则

### ✅ DO：必须做的

1. **Prompt 文本放在独立的 .txt 文件中**
   ```
   ✅ pkg/prompt/templates/xxx.txt
   ❌ 硬编码在 .go 文件中
   ```

2. **使用结构化输出（JSON）**
   - 明确定义 JSON Schema
   - 在 Prompt 模板中说明每个字段

3. **添加请求/响应结构体**
   ```go
   type XXXRequest struct {
       Query   string
       Context string
   }
   
   type XXXResponse struct {
       Field1 string `json:"field1"`
       Field2 string `json:"field2"`
   }
   ```

4. **实现三个核心函数**
   ```go
   // 构建 Prompt
   func BuildXXXPrompt(req XXXRequest) string
   
   // 解析响应
   func ParseXXXResponse(response string) (*XXXResponse, error)
   
   // 验证响应（使用 Validate 方法）
   func (r *XXXResponse) Validate() error
   ```

5. **写单元测试**
   - 测试 Prompt 构建
   - 测试响应解析（包括边界情况）
   - 测试字段验证

6. **使用 go:embed 加载模板**
   ```go
   import _ "embed"
   
   //go:embed templates/query_plan.txt
   var queryPlanTemplate string
   ```

7. **占位符使用双花括号**
   ```
   ✅ {{USER_QUERY}}
   ✅ {{HISTORY}}
   ❌ $USER_QUERY
   ❌ {USER_QUERY}
   ```

---

### ❌ DON'T：不要做的

1. **不要硬编码 Prompt**
   ```go
   ❌ const prompt = "你是..."  // 硬编码
   ✅ //go:embed templates/xxx.txt  // 模板文件
   ```

2. **不要在模板中混入代码逻辑**
   ```
   ❌ 模板中写 Go 代码
   ✅ 模板只有文本和占位符
   ```

3. **不要跳过验证**
   ```go
   ❌ resp, _ := ParseResponse(text)  // 忽略错误
   ✅ resp, err := ParseResponse(text)
      if err := resp.Validate(); err != nil { ... }
   ```

4. **不要使用自然语言输出**
   ```
   ❌ Prompt 让 LLM 自由回答
   ✅ Prompt 要求输出 JSON
   ```

---

## 模板文件格式

### 标准结构

```markdown
# [功能名称] Prompt

## 角色定义
你是...

## 任务目标
1. 目标1
2. 目标2

## 输出格式
只输出一个 JSON 对象，不要输出 Markdown 代码块。

## 输出字段说明

### field1 (string)
说明...

### field2 (array)
说明...

## 核心规则

### ⚠️ 规则1
说明...

### ⚠️ 规则2
说明...

## JSON Schema
```json
{
  "field1": "...",
  "field2": []
}
```

---

## 用户输入

{{PLACEHOLDER1}}

{{PLACEHOLDER2}}

用户问题：{{USER_QUERY}}

请输出 JSON：
```

---

## Go 代码模板

### 1. 请求/响应结构

```go
package prompt

import _ "embed"

//go:embed templates/xxx.txt
var xxxPromptTemplate string

// XXXRequest 请求参数
type XXXRequest struct {
    Query   string
    Context string
}

// XXXResponse 响应结构
type XXXResponse struct {
    Field1 string   `json:"field1"`
    Field2 []string `json:"field2"`
}
```

---

### 2. 构建函数

```go
// BuildXXXPrompt 构建 Prompt
func BuildXXXPrompt(req XXXRequest) string {
    prompt := xxxPromptTemplate
    
    // 替换占位符
    prompt = strings.ReplaceAll(prompt, "{{USER_QUERY}}", req.Query)
    prompt = strings.ReplaceAll(prompt, "{{CONTEXT}}", req.Context)
    
    return prompt
}
```

---

### 3. 解析函数

```go
// ParseXXXResponse 解析响应
func ParseXXXResponse(response string) (*XXXResponse, error) {
    // 去除可能的 Markdown 代码块
    response = strings.TrimSpace(response)
    response = strings.TrimPrefix(response, "```json")
    response = strings.TrimPrefix(response, "```")
    response = strings.TrimSuffix(response, "```")
    response = strings.TrimSpace(response)
    
    var result XXXResponse
    if err := json.Unmarshal([]byte(response), &result); err != nil {
        return nil, fmt.Errorf("解析响应失败: %w", err)
    }
    
    return &result, nil
}
```

---

### 4. 验证函数

```go
// Validate 验证响应字段
func (r *XXXResponse) Validate() error {
    if r.Field1 == "" {
        return fmt.Errorf("field1 不能为空")
    }
    
    if len(r.Field1) > 200 {
        return fmt.Errorf("field1 超过 200 字")
    }
    
    return nil
}
```

---

### 5. 单元测试

```go
package prompt

import "testing"

func TestBuildXXXPrompt(t *testing.T) {
    tests := []struct {
        name string
        req  XXXRequest
        want string
    }{
        {
            name: "基础测试",
            req: XXXRequest{
                Query: "测试问题",
            },
            want: "测试问题",
        },
    }
    
    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            got := BuildXXXPrompt(tt.req)
            if !strings.Contains(got, tt.want) {
                t.Errorf("未包含预期内容: %s", tt.want)
            }
        })
    }
}

func TestParseXXXResponse(t *testing.T) {
    tests := []struct {
        name    string
        input   string
        wantErr bool
    }{
        {
            name: "标准 JSON",
            input: `{"field1": "test", "field2": []}`,
            wantErr: false,
        },
        {
            name: "带 Markdown",
            input: "```json\n{\"field1\": \"test\"}\n```",
            wantErr: false,
        },
        {
            name: "无效 JSON",
            input: "{invalid}",
            wantErr: true,
        },
    }
    
    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            _, err := ParseXXXResponse(tt.input)
            if (err != nil) != tt.wantErr {
                t.Errorf("错误不匹配: got %v, wantErr %v", err, tt.wantErr)
            }
        })
    }
}

func TestValidateXXXResponse(t *testing.T) {
    tests := []struct {
        name    string
        resp    XXXResponse
        wantErr bool
    }{
        {
            name: "有效响应",
            resp: XXXResponse{
                Field1: "test",
                Field2: []string{},
            },
            wantErr: false,
        },
        {
            name: "field1 为空",
            resp: XXXResponse{
                Field1: "",
            },
            wantErr: true,
        },
    }
    
    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            err := tt.resp.Validate()
            if (err != nil) != tt.wantErr {
                t.Errorf("验证错误不匹配: got %v, wantErr %v", err, tt.wantErr)
            }
        })
    }
}
```

---

## 使用流程

### 1. 创建新 Prompt

```bash
# 1. 创建模板文件
vim pkg/prompt/templates/new_prompt.txt

# 2. 创建 Go 文件
vim pkg/prompt/new_prompt.go

# 3. 创建测试文件
vim pkg/prompt/new_prompt_test.go

# 4. 运行测试
go test ./pkg/prompt -v
```

---

### 2. 使用 Prompt

```go
// 在业务代码中
import "github.com/OWLGIANT/assistant/pkg/prompt"

// 1. 构建请求
req := prompt.NewPromptRequest{
    Query: userQuery,
}

// 2. 生成 Prompt
promptText := prompt.BuildNewPrompt(req)

// 3. 调用 LLM
response := llmClient.Complete(ctx, promptText)

// 4. 解析和验证
result, err := prompt.ParseNewPromptResponse(response)
if err != nil {
    return err
}

if err := result.Validate(); err != nil {
    return err
}

// 5. 使用结果
// ...
```

---

### 3. 修改 Prompt

```bash
# 只需修改模板文件
vim pkg/prompt/templates/xxx.txt

# 提交变更
git add pkg/prompt/templates/xxx.txt
git commit -m "优化 XXX Prompt：添加 YYY 规则"
```

---

## 验证清单

创建新 Prompt 时，确保：

- [ ] 模板文件在 `pkg/prompt/templates/` 目录
- [ ] 有对应的 `.go` 文件实现三个核心函数
- [ ] 有 `_test.go` 文件，包含至少 3 个测试
- [ ] 测试通过：`go test ./pkg/prompt -v`
- [ ] 有 Validate 方法验证响应字段
- [ ] 使用 JSON 结构化输出
- [ ] 占位符使用 `{{NAME}}` 格式
- [ ] 提交时有清晰的 commit message

---

## 示例参考

完整示例：
```
pkg/prompt/query_plan.go
pkg/prompt/query_plan_test.go
pkg/prompt/templates/query_plan.txt
```

详细文档：
```
pkg/prompt/README.md
```

---

## 常见错误

### ❌ 错误 1：硬编码 Prompt
```go
❌ const prompt = "你是知识库助手..."
```

**解决**：
```go
✅ //go:embed templates/xxx.txt
   var xxxTemplate string
```

---

### ❌ 错误 2：不验证响应
```go
❌ result, _ := ParseResponse(resp)
   // 直接使用
```

**解决**：
```go
✅ result, err := ParseResponse(resp)
   if err != nil { return err }
   if err := result.Validate(); err != nil { return err }
```

---

### ❌ 错误 3：自然语言输出
```
❌ Prompt: "请分析用户问题"
   LLM: "这个问题是关于..."  // 难以解析
```

**解决**：
```
✅ Prompt: "只输出 JSON：{\"intent\": \"...\", \"analysis\": \"...\"}"
   LLM: {"intent": "fact", "analysis": "..."}  // 易于解析
```

---

## 相关文档

- [Prompt 包完整文档](../../backend/pkg/prompt/README.md)
- [查询规划设计文档](../../backend/docs/QUERY_ENHANCEMENT.md)
- [重构完成报告](../../backend/docs/PROMPT_REFACTOR_COMPLETE.md)

---

## 总结

**核心思想**：
- Prompt 和代码分离
- 结构化输出（JSON）
- 有验证、有测试
- 有版本管理

**参考标准**：
- LangChain
- LlamaIndex
- OpenAI Cookbook
