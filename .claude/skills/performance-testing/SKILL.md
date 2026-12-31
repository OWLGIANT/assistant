---
name: performance-testing
description: "仅用户显式调用时执行性能基准、资源剖析或授权压测。"
disable-model-invocation: true
---

# 性能验证

1. 约定目标、对照版本、数据规模、并发、时间和停止条件。默认本机隔离环境，使用合成数据和模拟依赖。不得把压测发到未授权主机或真实计费服务。
2. 在 backend/ 用 `go test -list '^Benchmark' ./...` 确认是否存在基准。选定包和基准后用 -run '^$'、-bench、-benchmem、-count=5 比较。没有基准时明确说明，不能把编译时间当成结果。
3. 固定输入、模型、缓存冷热与机器参数。报告样本数、吞吐、p50/p95、错误率、分配和峰值内存。RAG 同时跟踪召回质量、调用次数和费用。发现错误激增、资源超限或影响其他人时停止。
4. 分配或泄漏问题可按需查阅 [Go 内存优化笔记](references/go-memory-optimization.md)。以当前 Go 版本和实测为准。仅在本地分析 profile，不开放公网调试端口。
