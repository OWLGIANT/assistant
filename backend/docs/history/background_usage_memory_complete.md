# 后台任务 / 用量记录 / 记忆管理可用化完成报告

## 📅 完成时间
2026-12-27

## 🎯 背景
三个新模块（后台与定时任务、用量与调用记录、记忆管理）此前只有骨架，均未达到可用状态。本次工作将其补齐到实际可用的程度。

---

## ✅ 一、后台与定时任务

### 修复的关键缺陷
1. **Cron 解析缺失**：`calculateNextRun` 原为 TODO（永远返回"明天此刻"）。新增 `internal/schedule` 包（基于 `robfig/cron/v3`，兼容 5 段与 6 段表达式），创建定时任务时校验表达式并计算首次执行时间。
2. **任务领取非原子**：`FetchNextPendingTask` 的 `FOR UPDATE SKIP LOCKED` 未包在事务中，锁随语句结束立即释放。重写为 `ClaimNextPendingTask`：事务内"行锁选取 + 置 running"一步完成。
3. **定时任务重复触发**：多 Worker 轮询会重复创建执行记录。改为 `ClaimScheduledTaskTrigger` 条件更新抢占触发权（`RowsAffected == 1` 者获胜），抢不到的 Worker 跳过。
4. **滞留任务卡死**：进程重启后 running 任务无人推进。新增 `RecoverStaleRunningTasks` + `WorkerPool.RecoverStaleTasks()`，启动时重置为 pending 重新排队。
5. **取消被覆盖**：任务完成后直接写 completed 会覆盖用户已发起的取消。新增 `FinishTask`/`UpdateTaskIfStatus`，仅当任务仍为 running 时写入终态。
6. **Enabled 默认值 Bug**：`CreateTaskRequest.Enabled` 为非指针 bool，JSON 省略时为 false，定时任务永远不触发。改为 `*bool`，默认 true。
7. **`background_tasks` 未注册 AutoMigrate**：全新数据库上任务功能直接报"表不存在"。已补注册。

### 新增能力
- 定时任务启用/停用 API：`POST /api/v1/tasks/:id/enable`、`POST /api/v1/tasks/:id/disable`（启用时重算下次执行时间；Cron 非法的任务在触发时自动停用并记录错误）。
- 前端 TasksPage 增加启停按钮、Cron 表达式与启用状态展示。

---

## ✅ 二、用量与调用记录

### 修复的关键缺陷
**`execution_records` 表 / API / 前端页面齐全，但全项目无任何写入点，页面永远为空。**

### 本次打通的写入链路
1. **LLM 调用**：`pkg/runner` 的 `PersistRun` 在记录用量时同步 upsert 一条 `llm_call` 执行记录（execution_id = run_id，含 question/answer、token、耗时、步数、状态）。幂等：答题恢复等重放场景重复写入安全。
2. **后台任务**：Worker 领取任务时创建 `background_task` 执行记录（running），完成/失败/超时/重回重试队列时更新终态与输出，task_id 字段可回链任务详情。
3. **历史数据回填**：新增 `migrations/backfill_execution_records.sql`，从 `assistant_usage` 幂等回填（`ON CONFLICT DO NOTHING`，execution_id 前缀 `usage_`），含对齐校验查询。
4. Store 层新增 `UpsertExecution`（按 execution_id 幂等写入）。

---

## ✅ 三、记忆管理

### 修复的关键缺陷
1. **用户画像不落库**：`GetProfile`/`UpdateProfile` 原为占位 TODO。新增 `user_profiles` 表（models.UserProfile）与 store 层 `GetUserProfile`/`UpsertUserProfile`，画像真实持久化。
2. **统计错误**：`GetStats` 的"本周新增"恒等于总数，且拉取上万行在内存统计。重写为 `store.GetMemoryStats` SQL 聚合（total/active/this_week/by_type/by_source，本周按周一 00:00 起算；注意 Count 为 finisher，各统计独立构建查询）。
3. **前端期望字段缺失**：`user_memories` 新增 `importance_score`（默认 50）/`access_count`/`last_accessed_at` 列；列表接口附加 `source`（assistant_derived → auto_extracted 映射）与 `decay_status`（active/decaying/expired 推导）；向量检索命中时自动累计访问次数。

---

## 📝 涉及文件
| 类别 | 文件 |
|------|------|
| 新增 | `internal/schedule/schedule.go`、`migrations/backfill_execution_records.sql` |
| 重写/修改 | `pkg/worker/worker.go`（原子领取、抢占触发、执行记录、自愈）、`internal/store/task.go`、`internal/services/task_service.go`、`internal/handlers/task.go`、`internal/router/task.go`、`internal/store/user_memory.go`、`internal/handlers/memory.go`、`internal/models/models.go`、`internal/store/store.go`、`internal/store/execution_store.go`、`pkg/runner/runner.go`、`cmd/server/main.go` |
| 前端 | `src/pages/tasks/TasksPage.tsx`（启停按钮、定时状态展示） |

## 🧪 验证
- `go build ./...` 通过；`go vet ./...` 无告警。
- `go test ./internal/... ./pkg/...`：除 `TestSaveUserIngestDefaults`、`TestGetUserIngestDefaults_Concurrent` 两个存量失败（SQLite 内存库表锁/唯一约束问题，提交 408407c 引入的既有 flaky，与本次改动无关）外全部通过。
- 前端 `tsc --noEmit` 通过。

## 🚀 部署提示
1. 重启后端即可（AutoMigrate 自动补 `background_tasks`/`user_profiles` 及 `user_memories` 新列）。
2. 存量用量数据如需出现在执行记录页面，执行：
   ```bash
   psql "$DATABASE_URL" -f backend/migrations/backfill_execution_records.sql
   ```
3. 定时任务 Cron 表达式为 5 段（分 时 日 月 周），如 `0 9 * * *`。

## ⚠️ 已知问题
- ingest defaults 两个测试为存量 flaky，建议后续单独修复（SQLite 内存库并发写锁）。
- `pkg/worker`、`pkg/runner` 依赖 `internal/` 属历史结构，如需严格分层可后续将 worker 迁入 `internal/worker`。
- 执行记录暂无成本计价（cost 字段保留为 0），待接入模型定价配置。

---

## 📚 相关文档
- [worker_architecture.md](./worker_architecture.md) - Worker 架构设计
- [execution_records_design.md](./execution_records_design.md) - 执行记录设计
- [memory_system_completion_report.md](./memory_system_completion_report.md) - 记忆系统首轮报告（本次修复了其中列出的高优先级问题）
