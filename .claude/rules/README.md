# 项目编码规范索引

本目录包含项目的所有编码规范文档，按类型分为两个子目录。

## 📂 目录结构

```
.claude/rules/
├── README.md              # 本索引文件
├── general/              # 通用编码规范（适用于任何 Go 项目）
│   ├── go-style-core.md
│   ├── go-comments.md
│   ├── go-error-handling.md
│   ├── go-concurrency.md
│   ├── go-memory-optimization.md
│   ├── go-testing.md
│   ├── go-router-quick.md
│   ├── go-swagger-quick.md
│   ├── database-mysql.md
│   ├── database-postgres.md
│   └── database-redis.md
│
└── project/              # 本项目特定规范（针对 assistant 项目）
    ├── claude-document-output.md
    ├── llm-tool-design.md
    ├── prompt-management.md
    └── store.md
```

---

## 📚 规范文件列表

### 🌐 通用规范 (general/)

#### Go 核心规范（带 frontmatter，AI 自动加载）
- [`go-style-core.md`](./general/go-style-core.md) - 风格总纲与分层架构约定
- [`go-comments.md`](./general/go-comments.md) - 注释与文档规范
- [`go-error-handling.md`](./general/go-error-handling.md) - 错误处理规范
- [`go-concurrency.md`](./general/go-concurrency.md) - 并发与 context 规范
- [`go-memory-optimization.md`](./general/go-memory-optimization.md) - 内存优化规范 ⭐
- [`go-testing.md`](./general/go-testing.md) - 测试规范

#### Go 专项规范（按需查阅）
- [`go-router-quick.md`](./general/go-router-quick.md) - Router 路由快速参考
- [`go-swagger-quick.md`](./general/go-swagger-quick.md) - Swagger 注解快速参考

#### 数据库规范
- [`database-mysql.md`](./general/database-mysql.md) - MySQL 数据库规范
- [`database-postgres.md`](./general/database-postgres.md) - PostgreSQL 数据库规范
- [`database-redis.md`](./general/database-redis.md) - Redis 数据库规范

**说明：** 这些规范适用于任何 Go 项目，可以复用到其他项目中。

---

### 🎯 本项目规范 (project/)

- [`store.md`](./project/store.md) - Store 层规范（本项目架构）
- [`prompt-management.md`](./project/prompt-management.md) - Prompt 管理规范 ⭐
- [`llm-tool-design.md`](./project/llm-tool-design.md) - LLM 工具描述与 Prompt 设计规范 ⭐
- [`claude-document-output.md`](./project/claude-document-output.md) - Claude 文档输出规范 ⭐

**说明：** 这些规范是针对本 assistant 项目的特定规范，包含项目架构、业务逻辑等。

---

## 🤖 自动加载说明

**总纲规范**（带 frontmatter `globs`/`alwaysApply`）会被 AI 编码助手自动加载。

**专项规范**需要时手动查阅或由 AI 按需加载。

---

## 🎯 快速导航

### 编写新代码时
1. 遵循 [`general/go-style-core.md`](./general/go-style-core.md) - 风格总纲
2. 添加注释参考 [`general/go-comments.md`](./general/go-comments.md)
3. 错误处理参考 [`general/go-error-handling.md`](./general/go-error-handling.md)

### 修改特定层次时
- **Store 层** → [`project/store.md`](./project/store.md)
- **Router 层** → [`general/go-router-quick.md`](./general/go-router-quick.md)
- **添加 API** → [`general/go-swagger-quick.md`](./general/go-swagger-quick.md)
- **LLM Prompt** → [`project/prompt-management.md`](./project/prompt-management.md)

### 编写测试时
- 参考 [`general/go-testing.md`](./general/go-testing.md)

### 设计 LLM 工具描述时
- 参考 [`project/llm-tool-design.md`](./project/llm-tool-design.md)

### 使用并发时
- 参考 [`general/go-concurrency.md`](./general/go-concurrency.md)

### 优化内存 / 排查内存占用高时
- 参考 [`general/go-memory-optimization.md`](./general/go-memory-optimization.md)

### 使用数据库时
- **MySQL** → [`general/database-mysql.md`](./general/database-mysql.md)
- **PostgreSQL** → [`general/database-postgres.md`](./general/database-postgres.md)
- **Redis** → [`general/database-redis.md`](./general/database-redis.md)

### Claude 输出文档时
- 遵循 [`project/claude-document-output.md`](./project/claude-document-output.md)

---

## 📋 规范概览

### 通用规范 (general/)

#### go-style-core.md
- 清晰、简单、简洁三原则
- 分层架构（Handler → Service → Store）
- 命名规范、包组织、错误处理基础

#### go-comments.md
- 导出函数必须有注释
- 注释写 why 不写 what
- 中文注释规范

#### go-error-handling.md
- 不要吞错误
- 错误要包含上下文
- 使用 fmt.Errorf 包装错误

#### go-concurrency.md
- context 传递规范
- goroutine 使用规范
- channel 和 mutex 使用

#### go-memory-optimization.md
- 减少堆分配（预分配 / strings.Builder / sync.Pool）
- 流式处理与防泄漏
- GOMEMLIMIT 与 pprof

#### go-testing.md
- 表驱动测试
- 边界必测
- 子测试用 t.Run()

#### go-router-quick.md
- Gin 路由注册规范
- 参数绑定和验证
- 中间件使用

#### go-swagger-quick.md
- Swagger 注解格式
- 常用注解示例
- 文档生成命令

#### database-mysql.md
- MySQL 连接池配置
- 查询优化建议
- 事务处理规范

#### database-postgres.md
- PostgreSQL 连接池配置
- pgvector 使用规范
- 查询优化建议

#### database-redis.md
- Redis 连接池配置
- 缓存策略
- 数据结构使用建议

---

### 本项目规范 (project/)

#### store.md
- Store 层方法命名
- 事务处理规范
- 查询优化建议

#### prompt-management.md
- Prompt 文本放在模板文件
- 使用结构化输出（JSON）
- 实现构建、解析、验证函数
- 编写单元测试

#### llm-tool-design.md
- LLM 工具描述编写规范
- Prompt 设计最佳实践
- 参数设计与验证

#### claude-document-output.md
- Claude 自动生成文档的输出位置
- 文件命名规范（小写 + 下划线）
- 文档分类和索引维护

---

## 📝 相关文档

### 项目文档
- [后端文档历史归档](../../backend/docs/history/)
- [后端脚本集合](../../backend/scripts/)
- [Prompt 包文档](../../backend/pkg/prompt/README.md)

### 外部参考
- [Google Go Style Guide](https://google.github.io/styleguide/go/)
- [Uber Go Style Guide](https://github.com/uber-go/guide/blob/master/style.md)
- [Effective Go](https://go.dev/doc/effective_go)
- [Go Wiki: CodeReviewComments](https://go.dev/wiki/CodeReviewComments)
- [Gin 框架文档](https://gin-gonic.com/docs/)
- [Swagger 规范](https://swagger.io/specification/)

---

## 🔄 规范分类说明

### 为什么要分类？

**通用规范 (general/)：**
- 适用于任何 Go 项目
- 可以直接复用到其他项目
- 包含编程语言、数据库的最佳实践
- 不包含业务逻辑

**本项目规范 (project/)：**
- 针对本 assistant 项目
- 包含项目架构、业务逻辑
- 包含 Claude 工作流规范
- 不能直接复用到其他项目

### 如何选择规范？

1. **学习 Go 编程** → 查看 `general/` 目录
2. **了解项目架构** → 查看 `project/` 目录
3. **解决具体问题** → 使用快速导航查找

---

**最后更新：** 2024-12-27

**变更记录：**
- 2024-12-27：规范分类为 general/ 和 project/ 两个目录；添加 claude-document-output.md
- 2024-12-26：添加 Prompt 管理规范；简化为平铺结构
- 2024-12-25：规范按总纲与分层手册分类
- 2024-12-23：添加 Router 和 Swagger 规范
- 2024-12-12：添加 Store 层规范
