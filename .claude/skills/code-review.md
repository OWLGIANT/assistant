---
skill: code-review
description: 对新开发功能进行全面的代码质量和业务逻辑审查
applies_to: ["*.go", "*.ts", "*.tsx", "*.js"]
priority: high
trigger:
  - "审查代码"
  - "code review"
  - "检查代码质量"
  - "review PR"
---

# 代码审查流程 (Code Review)

## 🎯 使用场景

- 审查新功能的 Pull Request
- 检查代码质量和业务逻辑
- 合并前的最后质量把关
- 重构代码的安全性验证

---

## ✅ 代码审查检查清单

### 1. 代码质量 (Code Quality)

#### 1.1 编码规范
- [ ] 遵循项目编码规范（参考 `.claude/rules/`）
- [ ] 命名清晰且符合约定（变量、函数、类型）
- [ ] 缩进和格式统一
- [ ] 无多余的注释或调试代码
- [ ] 注释清晰，解释 WHY 不是 WHAT

**检查命令：**
```bash
# Go 代码格式检查
gofmt -l .
go vet ./...
golangci-lint run

# TypeScript/JavaScript 检查
npm run lint
npm run type-check
```

#### 1.2 代码复杂度
- [ ] 函数不超过 50 行（复杂函数应拆分）
- [ ] 文件不超过 500 行
- [ ] 嵌套层级不超过 4 层
- [ ] 避免重复代码（DRY 原则）
- [ ] 单一职责原则（SRP）

**检查工具：**
```bash
# Go 复杂度检查
gocyclo -over 15 .

# 代码行数统计
wc -l $(find . -name "*.go" -not -path "./vendor/*")
```

---

### 2. 架构与设计 (Architecture)

#### 2.1 分层架构
- [ ] 遵循 Handler → Service → Store 分层
- [ ] 层次职责清晰，无跨层调用
- [ ] Handler 层不包含业务逻辑
- [ ] Store 层不包含业务逻辑

#### 2.2 依赖管理
- [ ] 依赖方向正确（上层依赖下层）
- [ ] 无循环依赖
- [ ] 外部依赖版本明确（go.mod, package.json）

**检查命令：**
```bash
# 检查 Go 依赖
go mod graph | grep -E "循环依赖关键词"
go mod tidy
go mod verify

# 检查 npm 依赖
npm audit
```

---

### 3. 业务逻辑 (Business Logic)

#### 3.1 功能正确性
- [ ] 实现符合需求文档/用户故事
- [ ] 边界条件处理正确
- [ ] 错误情况处理完整
- [ ] 状态转换正确

#### 3.2 数据处理
- [ ] 输入验证完整（参数、类型、范围）
- [ ] 数据库事务使用正确
- [ ] 并发安全（如使用 mutex、channel）
- [ ] 资源正确释放（defer, close）

**关键问题：**
- 空值/nil 如何处理？
- 并发访问是否安全？
- 大数据量如何处理？
- 失败如何回滚？

---

### 4. 错误处理 (Error Handling)

#### 4.1 错误传播
- [ ] 不吞掉错误（所有 error 都要处理或返回）
- [ ] 错误信息包含上下文（使用 `fmt.Errorf`）
- [ ] 关键路径有详细错误日志
- [ ] 错误类型明确（使用 errors.Is/As）

#### 4.2 HTTP 错误响应
- [ ] 状态码正确（200, 400, 404, 500）
- [ ] 错误信息对用户友好
- [ ] 不泄露敏感信息（如堆栈、SQL）

**检查示例：**
```go
// ❌ 错误示例：吞掉错误
if err := doSomething(); err != nil {
    log.Println("error:", err)
    // 继续执行，没有返回
}

// ✅ 正确示例：传播错误
if err := doSomething(); err != nil {
    return fmt.Errorf("failed to do something: %w", err)
}
```

---

### 5. 安全性 (Security)

#### 5.1 输入验证
- [ ] SQL 注入防护（使用参数化查询）
- [ ] XSS 防护（前端输入过滤）
- [ ] CSRF 防护（使用 token）
- [ ] 文件上传验证（类型、大小）

#### 5.2 认证与授权
- [ ] 敏感操作需要认证
- [ ] 权限检查正确
- [ ] 密码/Token 不明文存储
- [ ] Session 管理正确

#### 5.3 敏感数据
- [ ] 密码、密钥不出现在代码中
- [ ] 敏感日志不包含密码/Token
- [ ] API 响应不返回敏感字段

**安全检查命令：**
```bash
# 搜索可能的密码泄露
grep -r "password\s*=\s*\"" --include="*.go" --include="*.ts"

# 检查硬编码的密钥
grep -r "api[_-]key\|secret" --include="*.go" --include="*.ts"
```

---

### 6. 性能 (Performance)

#### 6.1 数据库查询
- [ ] N+1 查询问题（使用 JOIN 或预加载）
- [ ] 适当使用索引
- [ ] 大数据量使用分页
- [ ] 避免 SELECT *

#### 6.2 内存使用
- [ ] 避免内存泄漏（goroutine、channel 正确关闭）
- [ ] 大对象及时释放
- [ ] 循环内不创建大量对象
- [ ] 使用对象池（sync.Pool）当适用时

#### 6.3 并发
- [ ] 合理使用 goroutine（不过度创建）
- [ ] Context 传递正确
- [ ] 超时控制（context.WithTimeout）

**性能检查工具：**
```bash
# Go 性能分析
go test -bench=. -benchmem
go test -cpuprofile=cpu.prof
go tool pprof cpu.prof

# 数据库查询日志
tail -f /var/log/postgresql/slow-queries.log
```

---

### 7. 测试 (Testing)

#### 7.1 单元测试
- [ ] 核心业务逻辑有单元测试
- [ ] 测试覆盖率 >= 70%
- [ ] 边界条件有测试
- [ ] 错误场景有测试

#### 7.2 集成测试
- [ ] API 端点有集成测试
- [ ] 数据库操作有测试
- [ ] 关键流程有 E2E 测试

**运行测试：**
```bash
# Go 测试
go test ./... -v -cover
go test -coverprofile=coverage.out
go tool cover -html=coverage.out

# 前端测试
npm test
npm run test:coverage
```

---

### 8. 文档 (Documentation)

#### 8.1 代码文档
- [ ] 导出函数/类型有注释
- [ ] 复杂逻辑有说明
- [ ] API 有 Swagger 注释

#### 8.2 变更文档
- [ ] PR 描述清晰（做了什么、为什么）
- [ ] 有截图/GIF（如果是 UI 变更）
- [ ] 更新 CHANGELOG（如果有）

---

## 🔍 审查流程

### Step 1: 自动化检查

```bash
# 运行所有自动化检查
cd backend
make lint      # 代码格式检查
make test      # 运行测试
make build     # 编译检查

cd ../frontend
npm run lint   # 前端格式检查
npm test       # 前端测试
npm run build  # 前端构建检查
```

### Step 2: 人工审查

**按优先级审查：**

1. **安全性** - 最高优先级
   - 检查 SQL 注入、XSS 等漏洞
   - 验证认证和授权逻辑

2. **业务逻辑** - 高优先级
   - 验证功能是否正确
   - 检查边界条件和错误处理

3. **代码质量** - 中优先级
   - 检查命名、格式、复杂度
   - 验证架构分层

4. **性能** - 中优先级
   - 检查数据库查询
   - 验证并发安全

5. **文档和测试** - 低优先级（但必须有）
   - 确保有测试覆盖
   - 验证文档完整

### Step 3: 给出反馈

**反馈格式：**

```markdown
## 🔴 必须修改（Blocking）
1. [安全] 第 42 行存在 SQL 注入风险
2. [业务逻辑] 第 108 行未处理 nil 情况

## 🟡 建议修改（Non-blocking）
1. [性能] 第 55 行可以使用 JOIN 避免 N+1 查询
2. [代码质量] 第 73-120 行函数过长，建议拆分

## ✅ 做得好的地方
1. 测试覆盖完整
2. 错误处理规范
```

---

## 📋 审查检查表总结

**必查项（Critical）：**
- [ ] 安全性：无 SQL 注入、XSS 等漏洞
- [ ] 业务逻辑：功能正确，边界处理完整
- [ ] 错误处理：所有错误都正确处理或传播
- [ ] 测试：核心逻辑有测试覆盖

**重要项（Important）：**
- [ ] 代码质量：符合编码规范，无明显坏味道
- [ ] 架构：遵循分层架构，职责清晰
- [ ] 性能：无明显性能问题
- [ ] 文档：PR 描述清晰，代码有必要注释

**建议项（Nice to have）：**
- [ ] 优化：代码可以更简洁、更高效
- [ ] 扩展性：设计考虑未来扩展
- [ ] 可读性：命名更清晰、逻辑更易懂

---

## 🛠️ 相关工具

### 静态分析
- **Go**: golangci-lint, go vet, gocyclo
- **TypeScript**: ESLint, TSLint
- **安全**: gosec, npm audit

### 测试工具
- **Go**: go test, testify
- **前端**: Jest, React Testing Library, Cypress

### 文档工具
- **API**: Swagger/OpenAPI
- **代码**: godoc, JSDoc

---

## 📚 参考资源

- [Google Go Code Review](https://github.com/golang/go/wiki/CodeReviewComments)
- [Uber Go Style Guide](https://github.com/uber-go/guide/blob/master/style.md)
- [GitHub Code Review Best Practices](https://github.com/resources/articles/how-to-improve-code-with-code-reviews)
- 项目编码规范：`.claude/rules/general/` 和 `.claude/rules/project/`

---

**最后更新**: 2024-12-27
