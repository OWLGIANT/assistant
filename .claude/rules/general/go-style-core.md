---
description: Go 代码风格总纲与分层架构规范。编写、重构任何 Go 代码前先读本文件。
globs: **/*.go
alwaysApply: true
---

# Go 风格总纲（backend）

依据：[Google Go Style Guide](https://google.github.io/styleguide/go/)、[Uber Go Style Guide](https://github.com/uber-go/guide/blob/master/style.md)、[Effective Go](https://go.dev/doc/effective_go)、[Go Code Review Comments](https://go.dev/wiki/CodeReviewComments)，并结合项目架构约定。

## 阅读顺序原则（Google 五原则，按重要性排序）

1. **清晰**：代码的用途和理由对读者一目了然；命名让调用处不需要跳转定义就能看懂
2. **简单**：自上而下可读、不假设读者记住了前面的代码、没有不必要的抽象层
3. **简洁**：高信噪比，但不为省行数牺牲清晰
4. **可维护**：改一个需求只需要动一个地方
5. **一致**：与项目现有代码保持一致；不一致必须有理由（典型理由是性能）

## 分层架构（本项目硬约定）

```
cmd/        入口：只做装配（配置、依赖注入、路由注册），不写业务逻辑
internal/   业务层：handler → service → store，依赖只能向下
pkg/        可复用纯逻辑：不 import internal/，不访问数据库、不调用外部服务客户端
```

- **service 层只做编排**：参数解析、调用 pkg/ store/、组装响应；单个函数不超过 50 行，超过就拆
- **不碰数据库、不碰外部服务的纯计算逻辑一律放 `pkg/`**，保证可单测、可复用
- 一个包一个职责；包名全小写、不用下划线、不用 `common/util/shared` 这类废词
- 文件名小写下划线（`user_service.go`）；一个文件只承载一个主题，超过约 400 行考虑按主题拆文件

## 函数与结构

- 函数只做一件事；`if err != nil` 的卫语句（guard clause）提前返回，避免深嵌套，嵌套不超过 3 层
- 不写「一大坨」：参数解析、核心计算、响应组装至少分成三个函数
- 常量优先魔法数字；相关常量用 `const` 块分组并加注释
- 结构体初始化必须带字段名：`Result{Enabled: true}`；测试表驱动中 ≤3 字段可例外
- 零值可用的类型优先（如 `sync.Mutex`、`bytes.Buffer`），构造函数只做必要的初始化

### 枚举类型规范

**有固定取值集合的字段必须使用枚举类型**，不得使用裸 `string` 或 `int`：

```go
// ✅ 正确：定义枚举类型
type MessageRole string

const (
    RoleSystem    MessageRole = "system"
    RoleUser      MessageRole = "user"
    RoleAssistant MessageRole = "assistant"
    RoleTool      MessageRole = "tool"
)

type Message struct {
    Role    MessageRole `json:"role"`    // ✅ 使用枚举类型
    Content string      `json:"content"`
}

// ❌ 错误：使用裸字符串
type Message struct {
    Role    string `json:"role"`    // ❌ 应该用 MessageRole 枚举
    Content string `json:"content"`
}
```

**枚举类型命名规范**：
- 类型名用名词：`MessageRole`、`OrderStatus`、`PaymentMethod`
- 常量值用类型名作前缀：`RoleSystem`、`StatusPending`、`MethodAlipay`
- 底层类型优先用 `string`（便于序列化与调试）；性能敏感场景可用 `int`/`int8`

**跨包使用的枚举必须导出**：
- 枚举类型和所有枚举值都导出（首字母大写）
- 包内枚举可以不导出（首字母小写）

**JSON 序列化自动支持**：
- 基于 `string` 的枚举自动序列化为字符串值
- 基于 `int` 的枚举需要实现 `MarshalJSON`/`UnmarshalJSON` 或使用 `json:",string"` tag

## 禁止行为

- ❌ handler 直接操作数据库（必须经过 service → store）
- ❌ 用全局变量存请求状态；可变全局配置只在 `main` 装配阶段初始化
- ❌ 生产代码 `panic`（仅限程序启动时的不可恢复状态）；`log.Fatal/os.Exit` 只允许出现在 `main`
- ❌ `init()` 里做 I/O 或启动 goroutine
- ❌ 遮蔽预声明标识符（把变量命名为 `error`、`string`、`new`）
