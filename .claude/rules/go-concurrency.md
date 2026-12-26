---
description: Go 并发与 context 规范。写 goroutine、channel、超时控制、异步任务时遵循本文件。
globs: backend/**/*.go
alwaysApply: true
---

# Go 并发规范（backend）

基准：[Uber Go Style Guide - Concurrency](https://github.com/uber-go/guide/blob/master/style.md#concurrency)、[Go Blog - Concurrency patterns](https://go.dev/blog/pipeline)。

## context

- `context.Context` 永远是函数第一个参数，命名 `ctx`
- 每个请求的生命周期用 context 传递；下游调用（LLM、数据库、检索）都要能在超时后取消
- 需要限时的地方：`ctx, cancel := context.WithTimeout(...)`，**必须 `defer cancel()`**（或确认用完后显式调用）
- 不用 `context.Background()` 存请求状态；后台任务（如测试里的计划执行）可以独立超时，但要说明理由

## goroutine

- **没有 fire-and-forget**：每个 goroutine 必须有明确的退出机制（ctx 取消、channel 信号）和等待方
- 启动 goroutine 的函数要负责它的生命周期；`sync.WaitGroup` 计数在启动前 `Add`，用 `defer Done`
- 不在 `init()` 里启动 goroutine
- 禁止在循环变量上直接启动 goroutine 捕获变量（Go 1.22+ 已修复循环变量语义，但仍需注意闭包捕获的可变外部变量）

## channel 与共享状态

- channel 默认无缓冲或缓冲 1；更大的缓冲需要注释说明理由
- 优先用 channel 传递数据所有权；保护共享状态用 `sync.Mutex`/`RWMutex`（零值可用，不要 new）
- slice/map 跨边界传递时遵循「边界复制」：存下来的入参要拷贝，暴露内部状态的出参要拷贝
- `defer` 里解锁：`mu.Lock(); defer mu.Unlock()`
