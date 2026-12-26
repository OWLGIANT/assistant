---
description: Go 错误处理规范。写错误返回、包装、降级逻辑时遵循本文件。
globs: backend/**/*.go
alwaysApply: true
---

# Go 错误处理规范（backend）

基准：[Uber Go Style Guide - Error Handling](https://github.com/uber-go/guide/blob/master/style.md#error-handling)、[Go Blog - Errors are values](https://go.dev/blog/errors-are-values)。

## 核心规则

1. **错误只处理一次**：要么返回给调用方，要么记日志/降级，不要既返回又打日志（重复噪音）
2. **包装错误保留链路**：需要调用方判断底层错误时用 `%w`，否则用 `%v`：
   ```go
   return nil, fmt.Errorf("queryplan: 解析 LLM 响应失败: %w", err)
   ```
   前缀说明出错的模块/动作，不要写 "failed to"（中文场景直接写动作描述）
3. **不吞错误**：`_ = someFunc()` 必须写注释说明为什么可以忽略，且仅限「失败也无影响」的调用
4. **不用 panic**：可预期失败（解析失败、网络超时、配置缺失）一律返回 error
5. **类型断言必须 comma-ok**：`value, ok := x.(T)`，禁止裸断言

## 本项目约定

- HTTP 层错误用 `internal/services` 里现成的 `errUnprocessable(msg)` / `httpError{status, msg}` 模式，消息用中文、面向用户可读
- service 层收到 store/pkg 的错误后**组合上下文再返回**，handler 不再二次包装
- pkg 层的错误消息保持英文或简洁中文短语，由上层决定展示语言
- 降级路径必须可观测：回退时把原因写入结果结构体的 `FallbackReason`/`Warnings` 之类的字段（参考 `queryplan.Result`），而不是只打日志

## 校验模式

- 入参校验卫语句提前返回，参数问题用 422（`errUnprocessable`），资源不存在用 404，权限用 403
- 解析 LLM/外部 API 的响应时，先做格式校验（JSON 解析失败 → 返回带原始截断内容的 error），错误信息用 `TruncateError` 之类的工具截断，避免把超长响应塞进错误消息
