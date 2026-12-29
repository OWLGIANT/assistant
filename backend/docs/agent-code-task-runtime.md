# Agent 代码任务与运行时设计

## 目标

让用户用对话描述量化回测、脚本和行情播报，由 Agent 生成代码；在隔离环境检查后，由用户确认，再交给适合的运行时执行。一次性计算、定时触发和持续在线服务是三类生命周期，不能用一个 K8s Job 表示。

## GitHub 项目采用的模式

| 项目 | 可借鉴的做法 | 对本项目的含义 |
| --- | --- | --- |
| [OpenHands](https://github.com/All-Hands-AI/OpenHands) | Agent 通过独立 runtime 执行 shell、文件操作和代码，把执行结果作为 observation 返回。 | Agent 只提交受控动作；运行容器与 API/Agent 进程隔离。 |
| [E2B](https://github.com/e2b-dev/E2B) | Sandbox 有独立 ID、模板、生命周期/过期时间和快照能力。 | Sandbox 是有明确生命周期的执行资源，不等同于调度器或业务任务。 |
| [LangGraph](https://github.com/langchain-ai/langgraph) | 持久化 checkpoint、可暂停等待人工输入、恢复运行；副作用需幂等。 | 代码生成和用户审批要作为可恢复状态机步骤；不能依赖 HTTP 请求进程内存。 |
| [Prefect](https://github.com/PrefectHQ/prefect) | Deployment 保存参数与 schedule，Worker 从 work pool 领取独立 flow run。 | 定时任务是持久化定义，触发后创建独立运行记录；Worker 负责派发和重试。 |

## 推荐生命周期

1. **Draft**：对话收集输入、代码、依赖、数据来源、运行方式、资源和时区。Agent 可迭代修复，代码有版本/hash。
2. **Preflight**：静态检查、依赖/镜像检查、沙箱运行。结果绑定代码 hash、镜像 digest、输入/数据版本和检查器版本。预检仅证明这组输入在这个环境下可启动并结束，不代表策略正确或线上行情 API 可用。
3. **Approval**：用户确认同一代码版本与运行计划。任何代码、依赖、权限或计划变更都使确认和预检失效。
4. **Run / Deployment**：一次性回测用 Job；定时播报用 CronJob（每次产生独立 Run）；常驻行情连接/推送服务用 Deployment + Service。长期运行的服务通过探针、重启策略、版本发布和停止/回滚管理。
5. **Observe**：数据库存 task 定义、run 状态、版本、退出码和状态摘要；日志/产物存对象存储或持久卷。API 提供取消、重试、停止、日志、产物和版本回滚。

## 目标数据模型/API

- `task_definitions`：`id/user_id/name/requirement/code_revision/runtime_kind/image_digest/dependencies/resources/schedule/timezone/state/approved_revision`。
- `task_runs`：`id/task_id/revision/trigger/status/runtime_resource_id/started_at/finished_at/exit_code/log_ref/artifact_refs/error`。多次 Cron 运行各有独立行，不覆盖定义或上次结果。
- `POST /tasks/generate`、`POST /tasks/:id/preflight`、`POST /tasks/:id/approve`、`POST /tasks/:id/runs`。
- `POST /tasks/:id/enable|disable|stop`，`GET /tasks/:id/runs`，`GET /runs/:run_id/logs`，`GET /runs/:run_id/artifacts`。
- Agent 工具只调用上述业务层；运行时实现 `Preflight/Submit/Get/Cancel/Logs` 接口。Agent 不传任意 Kubernetes spec、宿主路径、命名空间或安全上下文。

## 必须先补的安全与可靠性边界

- 把用户代码通过受限对象/代码包交付到 Pod；不能把 API 容器的宿主机路径当作 K3s 节点的共享路径。
- 任务容器使用非 root、只读根文件系统、资源配额、PID/执行时长限制、无服务账号 token；默认网络隔离。若业务要访问行情源，用经审查的域名策略/代理和 Secret 引用，不把密钥写进生成代码、日志或镜像。
- 依赖通过锁定的 requirements 和构建出的不可变镜像提供；禁止任务运行时 `pip install`。预检与线上使用同一个镜像 digest 和挂载输入。
- 定时调度以数据库唯一触发键/运行 ID 做幂等；Worker 重启或多副本不能重复执行同一计划槽位。将任务定义和运行记录分表，避免现在的父子 BackgroundTask 同时承担两种职责。
- K8s Job 适合有限时任务；CronJob 适合重复创建 Job；Deployment 适合常驻进程。三者的取消、完成条件、日志和重试语义不同。

## 当前代码状态与已做修正

现有 `/tasks` 已有草稿、代码修改、Docker 预检、确认、后台 Worker、循环字段和执行详情，但任务定义与每次执行仍共用 `background_tasks`。Docker 预检固定断网，因此不能验证线上行情源连通性。

Agent 从需求中识别单次任务、循环计划或常驻服务；循环计划由 Agent 转成服务端保存的 Cron 表达式，前端只收自然语言需求。一次性任务显示执行进度；循环任务和常驻服务显示运行状态，不显示百分比进度。常驻服务预检只做 Python 编译检查，避免把不会退出的服务脚本当作一次性任务运行。

K3s 常驻服务通过 Deployment 持续运行，进程退出后由 Kubernetes 重启；代码通过 ConfigMap 交付，停止操作会删除 Deployment、ConfigMap 和 NetworkPolicy。服务模式自动路由到 K3s。一次性 `k3s_run` 也只接受内联脚本并通过 ConfigMap 交付，不再挂载宿主机路径。常驻服务当前允许 DNS 和公网 HTTP/HTTPS 出站，NetworkPolicy 必须由集群 CNI 实际执行；Secret 注入、域名级 egress 策略、依赖镜像构建和应用级健康探针仍需补齐。任务定义和每次执行仍共用 `background_tasks`。

Kubernetes 部署需应用 `backend-task-runner-rbac.yaml`，后端 ServiceAccount 只在 `assistant` namespace 管理受限的 Job、ConfigMap、Pod 日志、Deployment 和 NetworkPolicy。代码 ConfigMap 限制在 900 KiB 内；任务容器以非 root、只读根文件系统、无 service account token 和资源上限运行。默认 Job 网络策略拒绝所有出站连接，因此预检不能证明行情 API 的线上连通性。

## 实施顺序

1. 修复执行基线：模板镜像/依赖锁定、K3s RBAC/网络策略、真实镜像下的预检与运行一致性。
2. 拆分 task definition 与 run，补幂等调度、取消、日志/产物持久化和并发控制。
3. 完善 Deployment 健康检查、日志查看、依赖镜像、Secret 注入和版本更新/回滚。
