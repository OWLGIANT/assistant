# Agent 代码任务与执行架构

## 目标

用户用自然语言描述回测或脚本需求，Agent 生成可审阅的 Python 草稿。草稿在受限环境中预检，用户确认后才能进入执行队列。一次性任务结束后保存输出；周期任务只保存定义和计划，每次到期都创建一个新的短时运行记录。

当前的“长期任务”指按 Cron 周期重复触发，例如行情收盘播报。它不是一个永不退出的 Python 进程。常驻行情服务、WebSocket 消费和需要持续运行的策略进程需要单独的 Deployment 生命周期、健康检查、升级与停止功能，当前不支持。

## GitHub 项目做法

| 项目 | 做法 | 对本项目的启发 |
| --- | --- | --- |
| OpenHands | Agent、workspace/runtime、UI 和自动化后端有独立边界；Docker runtime 可按会话隔离，自动化可按 schedule 或事件触发 | 生成/编辑代码的工作区与最终执行器分离；任务执行不能依赖 API 容器的本地文件系统 |
| LangGraph | Cron 有自己的 ID、schedule、timezone、enabled、next run 和运行 payload，触发独立 run | 定时配置应是父任务定义；每次触发有单独执行状态和结果 |
| Prefect | Deployment 定义执行入口、work pool、schedule、并发限制和运行参数，worker 在目标基础设施启动 flow run | 将“何时运行”与“在哪里运行”解耦，后续可从内置 Worker 演进到队列/独立 worker |
| Kubernetes Agent Sandbox + OpenHands | 通过 SandboxClaim 获取预热 Pod；生命周期、TTL、gVisor、NetworkPolicy、资源限制由集群 runtime 管理 | 不把后端主机目录用 HostPath 传给生成代码；对隔离、网络和资源采用集群边界 |

## 本项目当前链路

```text
自然语言需求
      │
      ▼
AI 生成草稿 ──► 用户检查/编辑
      │
      ▼
Docker sandbox 预检（当前代码 hash 必须匹配）
      │
      ├──失败──► 查看 stdout/stderr，修改或 AI 修复后重新预检
      │
      ▼ 通过 + 用户确认
      ├──一次性──► Worker ──► Docker / K3s Job ──► 保存运行输出
      └──Cron──► 父任务定义 ──► Worker 到期抢占 ──► 创建子运行记录 ──► 同一执行链
```

预检只证明脚本能在预检环境中启动并正常退出，不证明策略收益正确，也不保证目标 K3s 镜像有相同依赖或网络条件。量化回测应使用用户提供/已配置的数据；K3s 外网访问需要单独配置 egress 策略和数据凭据，不能通过默认放开生成代码的网络权限实现。

## 关键实现约束

1. `draft` 不能被 Worker 执行。`confirm` 检查 `preflight_status=passed` 且预检代码 SHA-256 与当前代码一致。
2. 周期任务定义本身不能作为普通待执行任务；只由调度器创建子运行记录。更新父任务下次时间和插入子运行记录放在同一个数据库事务里，避免 Worker 在两步之间崩溃造成漏跑。
3. 周期调度只处理已经确认且预检通过的父任务。禁用任务后不再触发。
4. Docker 预检是唯一的发布门槛。K3s 只接收用户确认的代码，并创建独立 Job。
5. K3s 的生成代码通过 namespace 内 ConfigMap 投递，避免将 API 服务本机路径当成所有集群节点共享路径。运行结束后删除 ConfigMap，Job TTL/owner reference 提供后备清理。
6. K3s Job 使用非 root、只读根文件系统、丢弃 Linux capabilities、禁用 service account token、RuntimeDefault seccomp、CPU/内存/运行时限额。用户代码仍需通过 namespace RBAC、NetworkPolicy 和可选 gVisor 做纵深隔离。
7. 每个子运行保存自己的日志、输出、状态和耗时；父任务保存 schedule、启停和最近/下次触发时间。

## 前后端交互

| 操作 | API | 说明 |
| --- | --- | --- |
| 生成草稿 | `POST /v1/tasks/generate` | 返回 `draft`，不会执行 |
| 预检 | `POST /v1/tasks/:id/preflight` | 在 Docker sandbox 运行当前代码，保存结果与代码 hash |
| 修改代码 | `PUT /v1/tasks/:id/code` | 使旧预检失效 |
| 确认 | `POST /v1/tasks/:id/confirm` | 只允许通过当前代码预检的草稿 |
| 查看/管理 | `GET /v1/tasks`, `POST /:id/enable`, `POST /:id/disable` | 父定义与子运行记录通过 `parent_task_id` 关联 |

UI 要让用户在生成代码前选择一次性或 Cron 周期执行；周期配置应显示时区、下一次触发时间、启停状态。当前页面已提供周期复用代码、独立执行和预检结果说明。下一阶段建议增加子运行列表与单独详情入口，再增加时区字段、并发策略（跳过/排队/允许并发）和到期追赶策略。

## 现阶段边界

- Cron 到期检查由现有 worker 扫描数据库并原子抢占，适用于当前单服务规模；规模扩大后应改成可靠队列或独立 scheduler/worker，保留唯一触发约束。
- 每次 K3s Job 都由 API 调用同步等待。后续应改为提交后立即返回 run ID，再由异步 watcher 更新数据库，以免占用 HTTP/worker goroutine。
- 旧 `k3s_run` 通用工具仍使用本地目录挂载，只接受 `sandbox_runs` 下经解析的目录；它适合单节点开发环境。多节点生产任务走代码任务 ConfigMap 路径，不依赖这个兼容入口。
- 目前没有市场数据 provider、凭据托管、通知渠道或持久化回测文件产物；输出主要是 stdout/stderr 和结构化 JSON。
- 常驻服务需要 separate Deployment、readiness/liveness probe、滚动发布、资源配额与 stop/delete API，不能复用 Job/Cron 的短任务语义。

## 参考

- [OpenHands repository](https://github.com/OpenHands/OpenHands)
- [LangGraph SDK Cron schema](https://github.com/langchain-ai/langgraph/blob/main/libs/sdk-py/langgraph_sdk/schema.py)
- [Prefect flow deployment API](https://github.com/PrefectHQ/prefect/blob/main/src/prefect/flows.py)
- [Kubernetes Agent Sandbox OpenHands integration](https://github.com/kubernetes-sigs/agent-sandbox/tree/main/clients/integrations/openhands)
