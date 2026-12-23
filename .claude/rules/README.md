# Go 项目编码规范索引

本目录包含 Go 项目的所有编码规范文档。

---

## 📚 规范文档列表

### 1. Store 层规范
- **完整文档**：[store.md](./store.md)
- **说明**：数据库访问层的命名规范
- **大小**：1.9K
- **适用**：`internal/store/*.go`

### 2. Router 路由规范
- **完整文档**：[go-router.md](./go-router.md)
- **快速参考**：[go-router-quick.md](./go-router-quick.md)
- **说明**：路由层的组织和命名规范
- **大小**：12K（完整）/ 3.0K（快速）
- **适用**：`internal/router/*.go`

### 3. Swagger API 文档规范
- **完整文档**：[go-swagger.md](./go-swagger.md)
- **快速参考**：[go-swagger-quick.md](./go-swagger-quick.md)
- **说明**：Handler 层的 Swagger 注解规范
- **大小**：18K（完整）/ 1.9K（快速）
- **适用**：`internal/handlers/*.go` 和 DTO 定义

---

## 🎯 快速查找

### 按文件类型查找

| 文件类型 | 适用规范 |
|---------|---------|
| `internal/store/*.go` | [store.md](./store.md) |
| `internal/router/*.go` | [go-router.md](./go-router.md) |
| `internal/handlers/*.go` | [go-swagger.md](./go-swagger.md) |
| `internal/models/dto/*.go` | [go-swagger.md](./go-swagger.md) |

### 按任务查找

| 任务 | 查看文档 |
|------|---------|
| 添加新的路由模块 | [go-router.md](./go-router.md) → 规则 8 |
| 添加新的 API 接口 | [go-swagger.md](./go-swagger.md) → 规则 4 |
| 定义 DTO 结构体 | [go-swagger.md](./go-swagger.md) → 规则 1 |
| 添加数据库方法 | [store.md](./store.md) |
| 生成 Swagger 文档 | [go-swagger.md](./go-swagger.md) → 规则 6 |

---

## 📖 使用建议

### 新手入门
1. 先看**快速参考**文档（`*-quick.md`）
2. 遇到具体问题时查看**完整文档**

### 日常开发
1. 保持**快速参考**文档随手可查
2. 修改代码前查看对应规范的自检清单

### 代码审查
1. 对照规范检查代码
2. 参考**常见错误**部分

---

## 🔄 规范覆盖范围

### Store 层（store.md）
- ✅ 方法命名规范
- ✅ 参数命名规范
- ✅ 错误处理规范
- ✅ SQL 查询规范

### Router 层（go-router.md）
- ✅ 文件组织结构
- ✅ 注册函数命名
- ✅ 路径命名规范
- ✅ 路由分组策略
- ✅ 中间件使用
- ✅ RESTful 风格

### Handler & Swagger（go-swagger.md）
- ✅ DTO 注释规范
- ✅ Swagger Tags 规范
- ✅ @Success 响应类型
- ✅ Handler 方法注解
- ✅ 参数说明规范
- ✅ 文档生成流程

---

## ✨ 规范特点

### 1. 完整性
- 覆盖主要代码层次
- 包含正反示例
- 提供完整模板

### 2. 实用性
- 快速参考版本
- 自检清单
- 常见错误汇总

### 3. 一致性
- 统一的命名风格
- 统一的注释格式
- 统一的组织结构

---

## 📊 规范统计

| 规范 | 文档数 | 总大小 | 覆盖文件数 |
|------|--------|--------|-----------|
| Store | 1 | 1.9K | ~10 |
| Router | 2 | 15K | ~7 |
| Swagger | 2 | 20K | ~6 handlers + DTO |
| **总计** | **5** | **~37K** | **~23+** |

---

## 🔧 维护

### 更新规范
1. 修改对应的规范文档
2. 更新**最后更新**日期
3. 如有重大变更，更新本索引文档

### 新增规范
1. 创建新的规范文档（`{name}.md` 和 `{name}-quick.md`）
2. 在本索引中添加条目
3. 更新相关交叉引用

---

## 📝 相关文档

### 项目文档
- [后端 Swagger 使用说明](../../backend-go/docs/SWAGGER.md)
- [后端 Swagger 完成总结](../../backend-go/docs/SWAGGER_SUMMARY.md)
- [Router 模块说明](../../backend-go/internal/router/README.md)

### 外部参考
- [Go 官方代码规范](https://go.dev/doc/effective_go)
- [Gin 框架文档](https://gin-gonic.com/docs/)
- [Swagger 规范](https://swagger.io/specification/)

---

## 🎓 学习路径

### 第一周：基础规范
1. 熟悉 Store 层规范
2. 熟悉 Router 层规范
3. 了解基本的 Swagger 注解

### 第二周：深入实践
1. 按规范添加新接口
2. 生成并查看 Swagger 文档
3. 参与代码审查

### 持续改进
1. 发现问题及时反馈
2. 提出改进建议
3. 分享最佳实践

---

**维护者：** Backend Team  
**最后更新：** 2024-12-23

**变更记录：**
- 2024-12-23：添加 Router 和 Swagger 规范
- 2024-12-12：添加 Store 层规范
