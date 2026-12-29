---
skill: api-contract-validation
description: 验证前后端 API 契约一致性，确保前端调用和后端实现完全匹配
priority: high
trigger:
  - "API 契约验证"
  - "前后端对接"
  - "检查 API 一致性"
  - "validate API contract"
---

# API 契约验证 (API Contract Validation)

## 🎯 目标

确保前端调用的 API 和后端提供的 API 完全一致，避免：
- 接口路径不匹配
- 参数名称或类型不一致
- 响应格式不符合预期
- 缺少必需字段

---

## ✅ 验证检查清单

### 1. Swagger/OpenAPI 文档验证

#### 1.1 后端 API 文档生成
```bash
cd backend

# 生成 Swagger 文档
swag init -g cmd/server/main.go

# 验证 Swagger 文档有效性
swagger validate docs/swagger.json

# 启动服务并访问文档
go run cmd/server/main.go
# 访问: http://localhost:8000/swagger/index.html
```

**检查项：**
- [ ] 所有 API 端点都有文档
- [ ] 参数定义完整（路径参数、查询参数、请求体）
- [ ] 响应定义明确（成功、失败、各种状态码）
- [ ] 数据模型定义清晰

#### 1.2 前端 API 类型定义
```bash
cd frontend

# 从 Swagger 生成 TypeScript 类型
npm run generate-api-types

# 或手动检查类型文件
cat src/services/*.ts
cat src/types/*.ts
```

**检查项：**
- [ ] 前端有对应的 TypeScript 接口定义
- [ ] 类型定义与后端 Swagger 一致
- [ ] Request/Response 类型完整

---

### 2. API 端点对比

#### 2.1 路径和方法匹配

**创建对比脚本：**
```bash
# backend/scripts/compare-api-endpoints.sh
#!/bin/bash

echo "=== 后端 API 端点 ==="
grep -r "@Router" internal/handlers/*.go | \
  sed 's/@Router//' | \
  awk '{print $1 " " $2}' | \
  sort

echo ""
echo "=== 前端 API 调用 ==="
grep -r "axios\|fetch" frontend/src/services/*.ts | \
  grep -E "(get|post|put|patch|delete)" | \
  sort
```

**检查项：**
- [ ] 每个前端 API 调用都有对应的后端端点
- [ ] HTTP 方法一致（GET、POST、PUT、DELETE）
- [ ] URL 路径一致（包括路径参数）

**对比表格：**

| 前端调用 | 后端端点 | 方法 | 状态 |
|---------|---------|------|------|
| `/api/v1/chat/sessions` | `/api/v1/chat/sessions` | GET | ✅ |
| `/api/v1/memories` | `/api/v1/memories` | GET | ✅ |
| `/api/v1/memories/:id` | `/api/v1/memories/{id}` | PATCH | ✅ |

---

### 3. 请求参数验证

#### 3.1 路径参数
```typescript
// 前端：src/services/memory.ts
export async function updateMemory(id: number, content: string): Promise<void> {
  await request(`/api/v1/memories/${id}`, {  // ✅ 使用 :id
    method: 'PATCH',
    body: JSON.stringify({ content }),
  })
}
```

```go
// 后端：internal/handlers/memory.go
// @Router /api/v1/memories/{id} [patch]  // ✅ 定义 {id}
func (h *MemoryHandler) Update(c *gin.Context) {
    id, _ := strconv.ParseInt(c.Param("id"), 10, 64)  // ✅ 获取 id
    // ...
}
```

**检查项：**
- [ ] 路径参数名称一致
- [ ] 参数类型一致（number, string）
- [ ] 必需参数都传递

#### 3.2 查询参数
```typescript
// 前端
interface ListMemoriesParams {
  offset?: number
  limit?: number
  status?: string
}

export async function listMemories(params: ListMemoriesParams): Promise<MemoryList> {
  const query = new URLSearchParams()
  if (params.offset) query.set('offset', String(params.offset))
  if (params.limit) query.set('limit', String(params.limit))
  if (params.status) query.set('status', params.status)
  return request<MemoryList>(`/api/v1/memories?${query}`)
}
```

```go
// 后端
// @Param offset query int false "偏移"
// @Param limit query int false "条数"
// @Param status query string false "状态"
func (h *MemoryHandler) List(c *gin.Context) {
    offset, _ := strconv.Atoi(c.Query("offset"))
    limit, _ := strconv.Atoi(c.Query("limit"))
    status := c.Query("status")
    // ...
}
```

**检查项：**
- [ ] 查询参数名称完全一致
- [ ] 参数类型匹配（number → int, string → string）
- [ ] 可选参数标记正确（optional）

#### 3.3 请求体
```typescript
// 前端：创建记忆的请求体
interface CreateMemoryRequest {
  content: string
  memory_type: string
}

export async function createMemory(content: string, memoryType: string): Promise<MemoryItem> {
  return request<MemoryItem>('/api/v1/memories', {
    method: 'POST',
    body: JSON.stringify({
      content,           // ✅ 字段名：content
      memory_type: memoryType  // ✅ 字段名：memory_type（snake_case）
    }),
  })
}
```

```go
// 后端
type CreateMemoryRequest struct {
    Content    string `json:"content" binding:"required"`      // ✅ content
    MemoryType string `json:"memory_type" binding:"required"`  // ✅ memory_type
}
```

**检查项：**
- [ ] 字段名称一致（注意前端用 camelCase 还是 snake_case）
- [ ] 字段类型匹配
- [ ] 必需字段标记一致
- [ ] 嵌套对象结构一致

---

### 4. 响应格式验证

#### 4.1 成功响应
```typescript
// 前端期望的响应类型
export interface MemoryItem {
  id: number
  user_id: string
  content: string
  memory_type: MemoryType
  status: MemoryStatus
  created_at: string
  updated_at: string
}
```

```go
// 后端实际返回
type MemoryItem struct {
    ID         int64  `json:"id"`
    UserID     string `json:"user_id"`
    Content    string `json:"content"`
    MemoryType string `json:"memory_type"`
    Status     string `json:"status"`
    CreatedAt  string `json:"created_at"`
    UpdatedAt  string `json:"updated_at"`
}
```

**检查项：**
- [ ] 所有字段都存在
- [ ] 字段名称一致（JSON tag）
- [ ] 字段类型匹配
- [ ] 时间格式一致（ISO 8601）

#### 4.2 错误响应
```typescript
// 前端错误处理
interface ErrorResponse {
  detail: string
}

try {
  await createMemory(content, type)
} catch (error) {
  const err = error as { detail: string }
  console.error(err.detail)  // ✅ 期望有 detail 字段
}
```

```go
// 后端错误返回
c.JSON(http.StatusBadRequest, gin.H{
    "detail": "无效的参数",  // ✅ 返回 detail 字段
})
```

**检查项：**
- [ ] 错误响应格式统一
- [ ] 错误信息字段名一致
- [ ] HTTP 状态码使用正确

---

### 5. 实际接口测试

#### 5.1 自动化契约测试

**使用 Postman/Insomnia 导出的测试：**
```bash
# 安装 newman (Postman CLI)
npm install -g newman

# 运行 API 测试
newman run postman-collection.json \
  --environment postman-env.json \
  --reporters cli,json
```

**或使用自定义脚本：**
```bash
# backend/scripts/test-api-contract.sh
#!/bin/bash

BASE_URL="http://localhost:8000/api/v1"

# 测试：创建记忆
echo "测试：创建记忆"
response=$(curl -s -X POST "$BASE_URL/memories" \
  -H "Content-Type: application/json" \
  -d '{
    "content": "测试记忆",
    "memory_type": "fact"
  }')

# 验证响应包含必需字段
echo "$response" | jq -e '.id' > /dev/null || echo "❌ 缺少字段: id"
echo "$response" | jq -e '.content' > /dev/null || echo "❌ 缺少字段: content"
echo "$response" | jq -e '.memory_type' > /dev/null || echo "❌ 缺少字段: memory_type"

echo "✅ API 契约验证通过"
```

#### 5.2 前后端集成测试
```typescript
// frontend/src/__tests__/api-integration.test.ts
describe('API Integration Tests', () => {
  it('should create memory with correct fields', async () => {
    const response = await createMemory('test content', 'fact')
    
    // 验证响应包含所有必需字段
    expect(response).toHaveProperty('id')
    expect(response).toHaveProperty('content')
    expect(response).toHaveProperty('memory_type')
    expect(response).toHaveProperty('created_at')
    
    // 验证字段类型
    expect(typeof response.id).toBe('number')
    expect(typeof response.content).toBe('string')
  })
})
```

---

### 6. 类型安全检查

#### 6.1 TypeScript 严格模式
```json
// frontend/tsconfig.json
{
  "compilerOptions": {
    "strict": true,
    "noImplicitAny": true,
    "strictNullChecks": true
  }
}
```

**运行检查：**
```bash
cd frontend
npm run type-check
```

#### 6.2 API 类型生成工具

**方案 1：使用 openapi-typescript**
```bash
npm install -D openapi-typescript

# 从 Swagger 生成 TypeScript 类型
npx openapi-typescript http://localhost:8000/swagger/doc.json \
  --output src/types/api.d.ts
```

**方案 2：使用 swagger-typescript-api**
```bash
npm install -D swagger-typescript-api

npx swagger-typescript-api \
  -p http://localhost:8000/swagger/doc.json \
  -o src/services \
  -n api.ts
```

---

## 🔄 验证流程

### Step 1: 后端准备
1. 确保所有 API 有 Swagger 注释
2. 生成并验证 Swagger 文档
3. 启动后端服务

```bash
cd backend
swag init -g cmd/server/main.go
go run cmd/server/main.go
```

### Step 2: 前端准备
1. 从 Swagger 生成 TypeScript 类型（如果使用自动生成）
2. 或手动对比类型定义
3. 运行类型检查

```bash
cd frontend
npm run generate-api-types  # 如果有
npm run type-check
```

### Step 3: 契约对比
1. 对比 API 端点列表
2. 对比参数定义
3. 对比响应格式

```bash
bash backend/scripts/compare-api-endpoints.sh
```

### Step 4: 实际测试
1. 运行 API 契约测试脚本
2. 运行前端集成测试
3. 手动测试关键流程

```bash
# API 测试
bash backend/scripts/test-api-contract.sh

# 前端集成测试
cd frontend
npm run test:integration
```

---

## 📋 验收标准

**通过标准：**
- [ ] 所有 API 端点有文档
- [ ] 前后端 API 路径完全匹配
- [ ] 请求参数名称和类型一致
- [ ] 响应格式符合定义
- [ ] TypeScript 类型检查无错误
- [ ] API 契约测试全部通过
- [ ] 集成测试全部通过

**常见问题检查：**
- [ ] ❌ 前端用 `userId` 后端是 `user_id`
- [ ] ❌ 前端期望 `number` 后端返回 `string`
- [ ] ❌ 前端调用 `/api/v1/memory` 后端是 `/api/v1/memories`
- [ ] ❌ 前端期望数组后端返回对象
- [ ] ❌ 时间格式不一致

---

## 🛠️ 推荐工具

### API 文档
- **Swagger UI**: 后端 API 文档可视化
- **Redoc**: 更美观的 API 文档

### 类型生成
- **openapi-typescript**: 从 OpenAPI 生成 TypeScript 类型
- **swagger-typescript-api**: 生成完整的 API 客户端

### 测试工具
- **Postman**: API 测试和文档
- **Insomnia**: API 客户端
- **newman**: Postman 测试自动化
- **Pact**: 契约测试框架

### 对比工具
- **openapi-diff**: 比较两个 OpenAPI 规范的差异
- **Rift**: 检测前后端契约偏移

---

## 📚 参考资源

- [OpenAPI Specification](https://swagger.io/specification/)
- [API Contract Testing Best Practices](https://martinfowler.com/articles/practical-test-pyramid.html#ContractTests)
- [Pact - Contract Testing](https://docs.pact.io/)
- [TypeScript Integration with OpenAPI](https://github.com/drwpow/openapi-typescript)

---

**最后更新**: 2024-12-27
