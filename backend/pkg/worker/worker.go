// Package worker 后台任务执行引擎
package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/OWLGIANT/assistant/internal/models"
	"github.com/OWLGIANT/assistant/internal/schedule"
	"github.com/OWLGIANT/assistant/internal/store"
	"gorm.io/datatypes"
)

// Executor 任务执行器接口
type Executor interface {
	Execute(ctx context.Context, task *models.BackgroundTask) error
}

// Worker 后台任务执行器
type Worker struct {
	id              string
	store           *store.Store
	executors       map[string]Executor
	defaultExecutor Executor // 未按类型注册时使用的统一执行器
	pollInterval    time.Duration
	maxRetries      int
	timeout         time.Duration
}

// NewWorker 创建 Worker
func NewWorker(id string, store *store.Store) *Worker {
	return &Worker{
		id:           id,
		store:        store,
		executors:    make(map[string]Executor),
		pollInterval: 5 * time.Second, // 默认 5 秒轮询一次
		maxRetries:   3,               // 默认最多重试 3 次
		timeout:      1 * time.Hour,   // 默认超时 1 小时
	}
}

// RegisterExecutor 注册任务执行器
func (w *Worker) RegisterExecutor(taskType string, executor Executor) {
	w.executors[taskType] = executor
}

// SetDefaultExecutor 设置统一默认执行器（代码任务模型下按任务字段路由）。
func (w *Worker) SetDefaultExecutor(executor Executor) {
	w.defaultExecutor = executor
}

// Start 启动 Worker
func (w *Worker) Start(ctx context.Context) error {
	log.Printf("[Worker %s] 启动", w.id)

	ticker := time.NewTicker(w.pollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			// 处理待执行任务（可能一次领取多个，尽快清空队列）
			for i := 0; i < 4; i++ {
				claimed := w.claimAndExecute(ctx)
				if !claimed {
					break
				}
			}

			// 检查定时任务
			w.checkScheduledTasks(ctx)

		case <-ctx.Done():
			log.Printf("[Worker %s] 停止", w.id)
			return ctx.Err()
		}
	}
}

// claimAndExecute 原子领取并执行一个任务；返回是否领取到了任务。
func (w *Worker) claimAndExecute(ctx context.Context) bool {
	task, err := w.store.ClaimNextPendingTask(w.id)
	if err != nil {
		log.Printf("[Worker %s] 领取任务失败: %v", w.id, err)
		return false
	}
	if task == nil {
		return false
	}

	log.Printf("[Worker %s] 开始执行任务: %s (模板: %s)", w.id, task.ID, task.TemplateID)

	// 写入统一执行记录（running），结束时更新终态
	executionID := w.startExecutionRecord(task)
	w.executeTask(ctx, task, executionID)
	return true
}

// executionIDForTask 生成后台任务对应的执行记录 ID。
func executionIDForTask(taskID string) string {
	return "task_" + taskID
}

// startExecutionRecord 为领取到的后台任务创建 running 状态的执行记录。
func (w *Worker) startExecutionRecord(task *models.BackgroundTask) string {
	executionID := executionIDForTask(task.ID)
	taskID := task.ID
	now := time.Now()

	exec := &models.ExecutionRecord{
		ExecutionID: executionID,
		UserID:      task.UserID,
		Type:        models.ExecutionTypeBackgroundTask,
		TaskID:      &taskID,
		Status:      models.ExecutionStatusRunning,
		Progress:    task.Progress,
		WorkerID:    w.id,
		CreatedAt:   now,
		StartedAt:   &now,
	}
	if err := w.store.UpsertExecution(context.Background(), exec); err != nil {
		log.Printf("[Worker %s] 写入执行记录失败 task_id=%s: %v", w.id, task.ID, err)
	}
	return executionID
}

// finishExecutionRecord 更新执行记录的终态。
//
// 执行记录只是后台任务的影子数据，写失败不回滚任务状态，仅记日志便于排查。
func (w *Worker) finishExecutionRecord(executionID string, status models.ExecutionStatus, updates map[string]interface{}) {
	ctx := context.Background()
	if err := w.store.UpdateExecution(ctx, executionID, map[string]interface{}{
		"status": status,
	}); err != nil {
		log.Printf("[Worker %s] 更新执行记录状态失败: %s: %v", w.id, executionID, err)
	}
	if len(updates) > 0 {
		if err := w.store.UpdateExecution(ctx, executionID, updates); err != nil {
			log.Printf("[Worker %s] 更新执行记录详情失败: %s: %v", w.id, executionID, err)
		}
	}
}

// executeTask 执行任务
func (w *Worker) executeTask(ctx context.Context, task *models.BackgroundTask, executionID string) {
	start := time.Now()

	// 获取执行器：优先按类型注册，否则走统一默认执行器
	executor, ok := w.executors[task.TemplateID]
	if !ok {
		if w.defaultExecutor == nil {
			log.Printf("[Worker %s] 任务无执行器: %s", w.id, task.TemplateID)
			if err := w.store.FinishTask(task.ID, models.TaskStatusFailed, map[string]interface{}{
				"error":        fmt.Sprintf("任务无可用执行器: %s", task.TemplateID),
				"error_type":   "not_implemented",
				"completed_at": time.Now(),
				"duration_ms":  int(time.Since(start).Milliseconds()),
			}); err != nil {
				log.Printf("[Worker %s] 写入无执行器任务终态失败: %s: %v", w.id, task.ID, err)
			}
			w.finishExecutionRecord(executionID, models.ExecutionStatusFailed, map[string]interface{}{
				"error":        fmt.Sprintf("任务无可用执行器: %s", task.TemplateID),
				"error_type":   "not_implemented",
				"completed_at": time.Now(),
			})
			return
		}
		executor = w.defaultExecutor
	}

	// 设置超时：优先用任务自带的时长上限
	timeout := w.timeout
	if task.TimeoutMinutes > 0 {
		timeout = time.Duration(task.TimeoutMinutes) * time.Minute
	}

	execCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// 执行任务
	err := executor.Execute(execCtx, task)
	durationMs := int(time.Since(start).Milliseconds())

	// 检查是否超时
	if execCtx.Err() == context.DeadlineExceeded {
		log.Printf("[Worker %s] 任务超时: %s (耗时: %v)", w.id, task.ID, durationMs)
		if err := w.store.FinishTask(task.ID, models.TaskStatusTimeout, map[string]interface{}{
			"duration_ms":  durationMs,
			"completed_at": time.Now(),
			"error":        fmt.Sprintf("任务执行超时（%v）", timeout),
			"error_type":   "timeout",
		}); err != nil {
			log.Printf("[Worker %s] 写入任务超时终态失败: %s: %v", w.id, task.ID, err)
		}
		w.finishExecutionRecord(executionID, models.ExecutionStatusTimeout, map[string]interface{}{
			"duration_ms":  durationMs,
			"completed_at": time.Now(),
			"error":        fmt.Sprintf("任务执行超时（%v）", timeout),
			"error_type":   "timeout",
		})
		return
	}

	// 处理执行结果
	if err != nil {
		log.Printf("[Worker %s] 任务执行失败: %s (错误: %v, 耗时: %v)", w.id, task.ID, err, durationMs)
		w.handleTaskFailure(task, err, durationMs)
		// 达到最大重试次数时任务已终态，同步执行记录；未达次数时任务重回 pending，执行记录恢复 pending
		if task.RetryCount+1 >= task.MaxRetries {
			w.finishExecutionRecord(executionID, models.ExecutionStatusFailed, map[string]interface{}{
				"error":        err.Error(),
				"error_type":   "execution_error",
				"duration_ms":  durationMs,
				"completed_at": time.Now(),
			})
		} else {
			w.finishExecutionRecord(executionID, models.ExecutionStatusPending, map[string]interface{}{
				"error":        err.Error(),
				"duration_ms":  durationMs,
				"completed_at": nil,
			})
		}
	} else {
		log.Printf("[Worker %s] 任务执行成功: %s (耗时: %v)", w.id, task.ID, durationMs)
		// FinishTask 仅在任务仍为 running 时写入，用户取消不会被覆盖
		if finishErr := w.store.FinishTask(task.ID, models.TaskStatusCompleted, map[string]interface{}{
			"duration_ms":  durationMs,
			"progress":     100,
			"completed_at": time.Now(),
		}); finishErr != nil {
			log.Printf("[Worker %s] 写入任务完成状态失败（可能已被取消）: %s: %v", w.id, task.ID, finishErr)
		}

		execUpdates := map[string]interface{}{
			"status":       models.ExecutionStatusCompleted,
			"progress":     100,
			"duration_ms":  durationMs,
			"completed_at": time.Now(),
		}
		if task.Output != nil {
			if outputJSON, mErr := json.Marshal(task.Output); mErr == nil {
				execUpdates["output"] = datatypes.JSON(outputJSON)
			}
		}
		w.finishExecutionRecord(executionID, models.ExecutionStatusCompleted, execUpdates)
	}
}

// handleTaskFailure 处理任务失败
func (w *Worker) handleTaskFailure(task *models.BackgroundTask, err error, durationMs int) {
	retryCount := task.RetryCount + 1

	if retryCount < task.MaxRetries {
		// 重置为 pending，稍后重试
		log.Printf("[Worker %s] 任务失败，将重试 (%d/%d): %s",
			w.id, retryCount, task.MaxRetries, task.ID)

		if updErr := w.store.UpdateTaskIfStatus(task.ID, models.TaskStatusRunning, map[string]interface{}{
			"status":       models.TaskStatusPending,
			"retry_count":  retryCount,
			"error":        err.Error(),
			"duration_ms":  durationMs,
			"started_at":   nil,
			"completed_at": nil,
			"progress":     0,
		}); updErr != nil {
			log.Printf("[Worker %s] 重置任务重试状态失败: %s: %v", w.id, task.ID, updErr)
		}
	} else {
		// 达到最大重试次数，标记为失败
		log.Printf("[Worker %s] 任务失败，已达最大重试次数: %s", w.id, task.ID)

		if finishErr := w.store.FinishTask(task.ID, models.TaskStatusFailed, map[string]interface{}{
			"error":        fmt.Sprintf("重试 %d 次后仍然失败: %s", retryCount, err.Error()),
			"error_type":   "execution_error",
			"retry_count":  retryCount,
			"duration_ms":  durationMs,
			"completed_at": time.Now(),
		}); finishErr != nil {
			log.Printf("[Worker %s] 写入任务失败状态出错（可能已被取消）: %s: %v", w.id, task.ID, finishErr)
		}
	}
}

// checkScheduledTasks 检查定时任务（抢占式触发，避免多 Worker 重复创建执行记录）
func (w *Worker) checkScheduledTasks(ctx context.Context) {
	tasks, err := w.store.ListDueScheduledTasks()
	if err != nil {
		log.Printf("[Worker %s] 获取定时任务失败: %v", w.id, err)
		return
	}

	now := time.Now()
	for _, task := range tasks {
		// 先计算下次执行时间；表达式非法时停用任务并记录错误，避免无限重扫
		nextRun, err := schedule.NextRun(task.Schedule, now)
		if err != nil {
			log.Printf("[Worker %s] 定时任务 %s 的 Cron 表达式非法，已停用: %v", w.id, task.ID, err)
			_ = w.store.UpdateTask(task.ID, map[string]interface{}{
				"enabled": false,
				"error":   fmt.Sprintf("Cron 表达式非法，任务已自动停用: %v", err),
			})
			continue
		}

		// 创建新的执行任务（子任务）：完整复制代码任务产物与环境配置。
		// 父任务的下次触发时间和子任务在同一个事务中提交，避免崩溃时漏跑。
		executionTask := &models.BackgroundTask{
			UserID:         task.UserID,
			TemplateID:     task.TemplateID,
			Name:           fmt.Sprintf("%s (定时执行 %s)", task.Name, now.Format("01-02 15:04")),
			Requirement:    task.Requirement,
			Code:           task.Code,
			Runtime:        task.Runtime,
			Image:          task.Image,
			MemoryGB:       task.MemoryGB,
			CPU:            task.CPU,
			TimeoutMinutes: task.TimeoutMinutes,
			ConfirmStatus:  models.ConfirmConfirmed, // 定时触发基于已确认的父任务
			Status:         models.TaskStatusPending,
			Priority:       task.Priority,
			MaxRetries:     task.MaxRetries,
			ParentTaskID:   &task.ID,
		}

		claimed, err := w.store.ClaimScheduledTaskTrigger(task.ID, now, nextRun, executionTask)
		if err != nil {
			log.Printf("[Worker %s] 抢占并创建定时任务执行记录失败: %s: %v", w.id, task.ID, err)
			continue
		}
		if !claimed {
			// 已被其他 Worker 触发，或任务已被禁用/取消。
			continue
		}

		log.Printf("[Worker %s] 定时任务触发: %s -> 执行记录 %s (下次执行: %s)",
			w.id, task.ID, executionTask.ID, nextRun.Format(time.RFC3339))
	}
}

// WorkerPool Worker 池
type WorkerPool struct {
	workers []*Worker
	store   *store.Store
	mu      sync.Mutex
}

// NewWorkerPool 创建 Worker 池
func NewWorkerPool(store *store.Store, numWorkers int) *WorkerPool {
	if numWorkers <= 0 {
		numWorkers = 1
	}

	pool := &WorkerPool{
		workers: make([]*Worker, numWorkers),
		store:   store,
	}

	// 创建 Workers
	for i := 0; i < numWorkers; i++ {
		pool.workers[i] = NewWorker(fmt.Sprintf("worker-%d", i), store)
	}

	return pool
}

// RegisterExecutor 为所有 Worker 注册执行器
func (p *WorkerPool) RegisterExecutor(taskType string, executor Executor) {
	p.mu.Lock()
	defer p.mu.Unlock()

	for _, worker := range p.workers {
		worker.RegisterExecutor(taskType, executor)
	}
}

// SetDefaultExecutor 为所有 Worker 设置统一默认执行器。
func (p *WorkerPool) SetDefaultExecutor(executor Executor) {
	p.mu.Lock()
	defer p.mu.Unlock()

	for _, worker := range p.workers {
		worker.SetDefaultExecutor(executor)
	}
}

// RecoverStaleTasks 恢复滞留的 running 任务（进程重启后调用）。
//
// 单实例部署下，重启后不可能再有 Worker 推进旧的 running 任务，
// 因此直接将全部滞留任务重置为 pending 重新排队。
func (p *WorkerPool) RecoverStaleTasks() {
	// 单实例：重启后所有 running 任务都已失去执行者，全部恢复
	recovered, err := p.store.RecoverStaleRunningTasks(0)
	if err != nil {
		log.Printf("[WorkerPool] 恢复滞留任务失败: %v", err)
		return
	}
	if recovered > 0 {
		log.Printf("[WorkerPool] 已恢复 %d 个滞留任务为待执行状态", recovered)
	}
}

// Start 启动 Worker 池
func (p *WorkerPool) Start(ctx context.Context) error {
	log.Printf("[WorkerPool] 启动 %d 个 Workers", len(p.workers))

	var wg sync.WaitGroup
	errChan := make(chan error, len(p.workers))

	for _, worker := range p.workers {
		wg.Add(1)
		go func(w *Worker) {
			defer wg.Done()
			if err := w.Start(ctx); err != nil && err != context.Canceled {
				errChan <- err
			}
		}(worker)
	}

	// 等待所有 Worker 退出
	wg.Wait()
	close(errChan)

	// 收集错误
	var errs []error
	for err := range errChan {
		errs = append(errs, err)
	}

	if len(errs) > 0 {
		return fmt.Errorf("Worker 池错误: %v", errs)
	}

	log.Printf("[WorkerPool] 已停止")
	return nil
}
