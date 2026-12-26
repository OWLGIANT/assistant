# Prompt 管理规范

## 目录结构

```
pkg/prompt/
├── templates/           # Prompt 模板文件
│   ├── query_plan.txt  # 查询计划 Prompt
│   └── ...             # 其他 Prompt 模板
├── query_plan.go        # 查询计划工具函数
├── query_plan_test.go   # 单元测试
└── README.md           # 本文档
```

---

## 设计原则

### 1. 分离关注点
- ✅ Prompt 文本放在独立的 `.txt` 文件中
- ✅ Go 代码只负责参数填充和解析
- ✅ 模板和代码分离，便于维护

### 2. 版本管理
- ✅ Prompt 文件纳入 Git 版本控制
- ✅ 修改 Prompt 时有完整的 diff 记录
- ✅ 可以回滚到历史版本

### 3. 结构化
- ✅ 使用明确的 JSON Schema
- ✅ 字段含义清晰
- ✅ 有验证机制

### 4. 可测试
- ✅ 有单元测试覆盖
- ✅ 解析和验证可独立测试

---

## 使用方法

### 基础用法

```go
package main

import (
    "context"
    "fmt"
    
    "github.com/OWLGIANT/assistant/pkg/prompt"
    "github.com/OWLGIANT/assistant/pkg/llm"
)

func main() {
    // 1. 构建请求
    req := prompt.QueryPlanRequest{
        Query: "X100 和 X300 的区别",
    }
    
    // 2. 生成 Prompt
    promptText := prompt.BuildQueryPlanPrompt(req)
    
    // 3. 调用 LLM
    llmClient := llm.NewClient(cfg)
    response, err := llmClient.Complete(context.Background(), promptText)
    if err != nil {
        panic(err)
    }
    
    // 4. 解析响应
    plan, err := prompt.ParseQueryPlanResponse(response)
    if err != nil {
        panic(err)
    }
    
    // 5. 验证响应
    if err := plan.Validate(); err != nil {
        panic(err)
    }
    
    // 6. 使用结果
    fmt.Printf("重写查询: %s\n", plan.RewrittenQuery)
    fmt.Printf("子查询: %v\n", plan.Subqueries)
}
```

---

### 带对话历史

```go
req := prompt.QueryPlanRequest{
    Query: "那 X300 呢",
    History: []string{
        "用户: X100 Pro 电池能用几天",
        "助手: X100 Pro 电池续航约 2-3 天",
    },
}

promptText := prompt.BuildQueryPlanPrompt(req)
```

---

### 带额外上下文

```go
req := prompt.QueryPlanRequest{
    Query:   "会员多少钱",
    Context: "用户正在查看会员页面",
}

promptText := prompt.BuildQueryPlanPrompt(req)
```

---

## 响应字段说明

### QueryPlanResponse 结构

```go
type QueryPlanResponse struct {
    // 查询意图：compare, fact, troubleshoot, other
    Intent string `json:"intent"`
    
    // 简短中文分析（1-2句话）
    Analysis string `json:"analysis"`
    
    // 检索化重写（最多160字）
    RewrittenQuery string `json:"rewritten_query"`
    
    // 假设答案 HyDE（50-200字）
    HypotheticalAnswer string `json:"hypothetical_answer"`
    
    // 识别的实体
    Entities []string `json:"entities"`
    
    // 型号别名（最多8个）
    Aliases []string `json:"aliases"`
    
    // 子查询列表（最多4条）
    Subqueries []string `json:"subqueries"`
}
```

---

## 验证规则

### 自动验证

```go
plan, _ := prompt.ParseQueryPlanResponse(response)

// 自动验证
if err := plan.Validate(); err != nil {
    // 处理验证错误
    fmt.Printf("验证失败: %v\n", err)
}
```

### 验证规则

| 字段 | 规则 |
|------|------|
| `rewritten_query` | 不能为空，最多 160 字 |
| `intent` | 必须是 compare/fact/troubleshoot/other |
| `subqueries` | 最多 4 条 |
| `aliases` | 最多 8 个 |

---

## 测试

### 运行单元测试

```bash
cd pkg/prompt
go test -v

# 输出示例：
=== RUN   TestBuildQueryPlanPrompt
=== RUN   TestBuildQueryPlanPrompt/简单查询
=== RUN   TestBuildQueryPlanPrompt/带对话历史
=== RUN   TestBuildQueryPlanPrompt/带上下文
--- PASS: TestBuildQueryPlanPrompt (0.00s)
=== RUN   TestParseQueryPlanResponse
--- PASS: TestParseQueryPlanResponse (0.00s)
=== RUN   TestValidateQueryPlanResponse
--- PASS: TestValidateQueryPlanResponse (0.00s)
PASS
```

---

## 添加新 Prompt

### 步骤

1. **创建模板文件**
   ```
   pkg/prompt/templates/new_prompt.txt
   ```

2. **创建 Go 工具文件**
   ```go
   // pkg/prompt/new_prompt.go
   package prompt
   
   import _ "embed"
   
   //go:embed templates/new_prompt.txt
   var newPromptTemplate string
   
   type NewPromptRequest struct {
       // 定义请求参数
   }
   
   type NewPromptResponse struct {
       // 定义响应结构
   }
   
   func BuildNewPrompt(req NewPromptRequest) string {
       // 实现 Prompt 构建
   }
   
   func ParseNewPromptResponse(response string) (*NewPromptResponse, error) {
       // 实现响应解析
   }
   ```

3. **创建测试**
   ```go
   // pkg/prompt/new_prompt_test.go
   package prompt
   
   func TestBuildNewPrompt(t *testing.T) {
       // 测试用例
   }
   ```

4. **更新文档**
   ```markdown
   在本 README 中添加使用说明
   ```

---

## 最佳实践

### ✅ DO：应该做的

1. **Prompt 文本放在模板文件中**
   ```
   ✅ templates/query_plan.txt
   ❌ 硬编码在 .go 文件中
   ```

2. **使用结构化输出（JSON）**
   ```
   ✅ 明确的 JSON Schema
   ❌ 自然语言输出（难以解析）
   ```

3. **添加字段验证**
   ```go
   ✅ func (r *Response) Validate() error
   ❌ 不验证直接使用
   ```

4. **写单元测试**
   ```
   ✅ 测试解析、验证逻辑
   ❌ 只在集成测试中测试
   ```

5. **占位符使用双花括号**
   ```
   ✅ {{USER_QUERY}}
   ❌ $USER_QUERY 或 {USER_QUERY}
   ```

---

### ❌ DON'T：不要做的

1. **不要硬编码 Prompt**
   ```go
   ❌ const prompt = "你是..."
   ✅ //go:embed templates/xxx.txt
   ```

2. **不要在 Prompt 中混入代码逻辑**
   ```
   ❌ 在模板中写 Go 代码
   ✅ 模板只有文本和占位符
   ```

3. **不要跳过验证**
   ```go
   ❌ 直接使用未验证的响应
   ✅ 先验证再使用
   ```

4. **不要忽略解析错误**
   ```go
   ❌ plan, _ := ParseResponse(resp)
   ✅ plan, err := ParseResponse(resp); if err != nil {...}
   ```

---

## 相关文档

- [LLM 客户端文档](../llm/README.md)
- [查询规划设计文档](../../docs/QUERY_ENHANCEMENT.md)
- [知识库检索文档](../../docs/kb_corpus/retrieval_capabilities/)

---

## 变更记录

| 日期 | 变更 | 作者 |
|------|------|------|
| 2024-12-26 | 初始版本：查询计划 Prompt | - |

---

## 维护指南

### 修改 Prompt 时

1. ✅ 在 `templates/` 目录中修改模板文件
2. ✅ 提交 Git commit，说明修改原因
3. ✅ 运行单元测试确保解析不受影响
4. ✅ 在评测集上验证效果
5. ✅ 更新本 README 的变更记录

### 添加新字段时

1. ✅ 更新模板文件中的 JSON Schema
2. ✅ 更新 Go 结构体定义
3. ✅ 更新 Validate() 方法
4. ✅ 添加测试用例
5. ✅ 更新文档

---

## 总结

**核心优势**：
- ✅ Prompt 和代码分离
- ✅ 有版本管理
- ✅ 易于维护和测试
- ✅ 结构化输出
- ✅ 自动验证

**对比硬编码**：
- ❌ 硬编码：修改 Prompt 要改代码
- ✅ 模板文件：只需修改 .txt 文件
- ❌ 硬编码：难以查看历史版本
- ✅ 模板文件：Git 有完整历史
