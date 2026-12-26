# 项目编码规范索引

本目录包含项目的所有编码规范文档，全部平铺存放。

## 📚 规范文件列表

### Go 总纲规范（带 frontmatter，AI 自动加载）
- `go-style-core.md` - 风格总纲与分层架构约定
- `go-comments.md` - 注释与文档规范
- `go-error-handling.md` - 错误处理规范
- `go-concurrency.md` - 并发与 context 规范
- `go-testing.md` - 测试规范

### Backend 专项规范（按需查阅）
- `store.md` - Store 层规范
- `go-router-quick.md` - Router 路由快速参考
- `go-swagger-quick.md` - Swagger 注解快速参考
- `prompt-management.md` - **Prompt 管理规范** ⭐ 新增

---

## 🤖 自动加载说明

**总纲规范**（带 frontmatter `globs`/`alwaysApply`）会被 AI 编码助手自动加载。

**专项规范**需要时手动查阅或由 AI 按需加载。

---

## 🎯 快速导航

### 编写新代码时
1. 遵循 `go-style-core.md` - 风格总纲
2. 添加注释参考 `go-comments.md`
3. 错误处理参考 `go-error-handling.md`

### 修改特定层次时
- **Store 层** → `store.md`
- **Router 层** → `go-router-quick.md`
- **添加 API** → `go-swagger-quick.md`
- **LLM Prompt** → `prompt-management.md`

### 编写测试时
- 参考 `go-testing.md`

### 使用并发时
- 参考 `go-concurrency.md`

---

## 📝 相关文档

### 项目文档
- [后端 Swagger 使用说明](../../backend/docs/SWAGGER.md)
- [Router 模块说明](../../backend/internal/router/README.md)
- [Prompt 包文档](../../backend/pkg/prompt/README.md)

### 外部参考
- [Google Go Style Guide](https://google.github.io/styleguide/go/)
- [Uber Go Style Guide](https://github.com/uber-go/guide/blob/master/style.md)
- [Effective Go](https://go.dev/doc/effective_go)
- [Go Wiki: CodeReviewComments](https://go.dev/wiki/CodeReviewComments)
- [Gin 框架文档](https://gin-gonic.com/docs/)
- [Swagger 规范](https://swagger.io/specification/)

---

## 📋 规范概览

### go-style-core.md
- 清晰、简单、简洁三原则
- 分层架构（Handler → Service → Store）
- 命名规范、包组织、错误处理基础

### go-comments.md
- 导出函数必须有注释
- 注释写 why 不写 what
- 中文注释规范

### go-error-handling.md
- 不要吞错误
- 错误要包含上下文
- 使用 fmt.Errorf 包装错误

### go-concurrency.md
- context 传递规范
- goroutine 使用规范
- channel 和 mutex 使用

### go-testing.md
- 表驱动测试
- 边界必测
- 子测试用 t.Run()

### store.md
- Store 层方法命名
- 事务处理规范
- 查询优化建议

### go-router-quick.md
- Gin 路由注册规范
- 参数绑定和验证
- 中间件使用

### go-swagger-quick.md
- Swagger 注解格式
- 常用注解示例
- 文档生成命令

### prompt-management.md
- Prompt 文本放在模板文件
- 使用结构化输出（JSON）
- 实现构建、解析、验证函数
- 编写单元测试

---

**最后更新：** 2024-12-26

**变更记录：**
- 2024-12-26：添加 Prompt 管理规范；简化为平铺结构
- 2024-12-25：规范按总纲与分层手册分类
- 2024-12-23：添加 Router 和 Swagger 规范
- 2024-12-12：添加 Store 层规范
