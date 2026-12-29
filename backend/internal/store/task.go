package store

import (
	"fmt"
	"time"

	"github.com/OWLGIANT/assistant/internal/models"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// CreateTask 创建任务
func (s *Store) CreateTask(task *models.BackgroundTask) error {
	// 生成 UUID
	if task.ID == "" {
		task.ID = generateUUID()
	}

	// 设置默认值
	if task.Status == "" {
		task.Status = models.TaskStatusPending
	}
	if task.Priority == 0 {
		task.Priority = 5
	}
	if task.MaxRetries == 0 {
		task.MaxRetries = 3
	}

	return s.db.Create(task).Error
}

// GetTask 获取任务详情
func (s *Store) GetTask(id string) (*models.BackgroundTask, error) {
	var task models.BackgroundTask
	err := s.db.Where("id = ? AND deleted_at IS NULL", id).First(&task).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("任务不存在: %s", id)
		}
		return nil, err
	}
	return &task, nil
}

// GetTaskByUser 获取用户的任务（检查权限）
func (s *Store) GetTaskByUser(id, userID string) (*models.BackgroundTask, error) {
	var task models.BackgroundTask
	err := s.db.Where("id = ? AND user_id = ? AND deleted_at IS NULL", id, userID).First(&task).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("任务不存在或无权限")
		}
		return nil, err
	}
	return &task, nil
}

// TaskListFilters 任务列表过滤条件
type TaskListFilters struct {
	Status      string // 状态过滤
	Type        string // 类型过滤
	IsRecurring *bool  // 是否定时任务
	Limit       int    // 每页数量
	Offset      int    // 偏移量
	OrderBy     string // 排序字段（created_at, started_at）
	Order       string // 排序方向（asc, desc）
}

// ListTasks 获取任务列表
func (s *Store) ListTasks(userID string, filters TaskListFilters) ([]*models.BackgroundTask, int64, error) {
	var tasks []*models.BackgroundTask
	var total int64

	// 构建查询
	query := s.db.Model(&models.BackgroundTask{}).Where("user_id = ? AND deleted_at IS NULL", userID)

	// 应用过滤条件
	if filters.Status != "" {
		query = query.Where("status = ?", filters.Status)
	}
	if filters.Type != "" {
		query = query.Where("template_id = ?", filters.Type)
	}
	if filters.IsRecurring != nil {
		query = query.Where("is_recurring = ?", *filters.IsRecurring)
	}

	// 计算总数
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// 排序
	orderBy := "created_at"
	if filters.OrderBy != "" {
		orderBy = filters.OrderBy
	}
	order := "DESC"
	if filters.Order == "asc" {
		order = "ASC"
	}
	query = query.Order(fmt.Sprintf("%s %s", orderBy, order))

	// 分页
	if filters.Limit <= 0 {
		filters.Limit = 20
	}
	if filters.Limit > 100 {
		filters.Limit = 100
	}
	query = query.Limit(filters.Limit).Offset(filters.Offset)

	// 执行查询
	if err := query.Find(&tasks).Error; err != nil {
		return nil, 0, err
	}

	return tasks, total, nil
}

// UpdateTask 更新任务
func (s *Store) UpdateTask(id string, updates map[string]interface{}) error {
	updates["updated_at"] = time.Now()
	return s.db.Model(&models.BackgroundTask{}).Where("id = ? AND deleted_at IS NULL", id).Updates(updates).Error
}

// UpdateTaskStatus 更新任务状态
func (s *Store) UpdateTaskStatus(id string, status models.TaskStatus, workerID string) error {
	updates := map[string]interface{}{
		"status": status,
	}

	if workerID != "" {
		updates["worker_id"] = workerID
	}

	// 记录开始时间
	if status == models.TaskStatusRunning {
		updates["started_at"] = time.Now()
	}

	// 记录完成时间
	if status == models.TaskStatusCompleted || status == models.TaskStatusFailed || status == models.TaskStatusTimeout {
		updates["completed_at"] = time.Now()
	}

	return s.UpdateTask(id, updates)
}

// CompleteTask 完成任务
func (s *Store) CompleteTask(id string, output map[string]interface{}, durationMs, exitCode int) error {
	updates := map[string]interface{}{
		"status":       models.TaskStatusCompleted,
		"output":       output,
		"duration_ms":  durationMs,
		"exit_code":    exitCode,
		"completed_at": time.Now(),
		"progress":     100,
	}
	return s.UpdateTask(id, updates)
}

// FailTask 任务失败
func (s *Store) FailTask(id string, errorMsg string, errorType string) error {
	updates := map[string]interface{}{
		"status":       models.TaskStatusFailed,
		"error":        errorMsg,
		"error_type":   errorType,
		"completed_at": time.Now(),
	}
	return s.UpdateTask(id, updates)
}

// UpdateTaskProgress 更新任务进度
func (s *Store) UpdateTaskProgress(id string, progress int, message string) error {
	if progress < 0 {
		progress = 0
	}
	if progress > 100 {
		progress = 100
	}

	updates := map[string]interface{}{
		"progress": progress,
	}
	if message != "" {
		updates["progress_message"] = message
	}

	return s.UpdateTask(id, updates)
}

// AppendTaskLogs 追加任务日志
func (s *Store) AppendTaskLogs(id string, logs string) error {
	// 获取当前日志
	var task models.BackgroundTask
	if err := s.db.Select("logs").Where("id = ?", id).First(&task).Error; err != nil {
		return err
	}

	// 追加新日志
	newLogs := task.Logs
	if newLogs != "" {
		newLogs += "\n"
	}
	newLogs += logs

	// 限制日志长度（最多 100KB）
	if len(newLogs) > 100000 {
		newLogs = newLogs[len(newLogs)-100000:]
	}

	return s.UpdateTask(id, map[string]interface{}{"logs": newLogs})
}

// DeleteTask 删除任务（软删除）
func (s *Store) DeleteTask(id string) error {
	return s.db.Model(&models.BackgroundTask{}).
		Where("id = ? AND deleted_at IS NULL", id).
		Update("deleted_at", time.Now()).Error
}

// CancelTask 取消任务
func (s *Store) CancelTask(id, userID string) error {
	// 只能取消 pending 或 running 状态的任务
	result := s.db.Model(&models.BackgroundTask{}).
		Where("id = ? AND user_id = ? AND status IN (?, ?) AND deleted_at IS NULL",
			id, userID, models.TaskStatusPending, models.TaskStatusRunning).
		Updates(map[string]interface{}{
			"status":       models.TaskStatusCancelled,
			"completed_at": time.Now(),
		})

	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return fmt.Errorf("任务不存在、无权限或无法取消")
	}

	return nil
}

// RetryTask 重试任务
func (s *Store) RetryTask(id, userID string) error {
	// 只能重试 failed 或 timeout 状态的任务
	result := s.db.Model(&models.BackgroundTask{}).
		Where("id = ? AND user_id = ? AND status IN (?, ?) AND deleted_at IS NULL",
			id, userID, models.TaskStatusFailed, models.TaskStatusTimeout).
		Updates(map[string]interface{}{
			"status":       models.TaskStatusPending,
			"retry_count":  gorm.Expr("retry_count + 1"),
			"error":        nil,
			"error_type":   nil,
			"started_at":   nil,
			"completed_at": nil,
			"progress":     0,
		})

	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return fmt.Errorf("任务不存在、无权限或无法重试")
	}

	return nil
}

// ClaimNextPendingTask 原子领取下一个待执行任务（Worker 使用）。
//
// 必须在同一事务内完成「行锁选取 + 状态置为 running」，否则 FOR UPDATE
// 的锁会随语句结束立即释放，多个 Worker 会拿到同一个任务。
func (s *Store) ClaimNextPendingTask(workerID string) (*models.BackgroundTask, error) {
	var task models.BackgroundTask

	// FOR UPDATE SKIP LOCKED 仅 PostgreSQL 支持；SQLite 用普通事务（写操作天然串行）
	lockClause := "FOR UPDATE SKIP LOCKED"
	if s.db.Dialector.Name() == "sqlite" {
		lockClause = ""
	}

	err := s.db.Transaction(func(tx *gorm.DB) error {
		err := tx.Raw(fmt.Sprintf(`
			SELECT * FROM background_tasks
			WHERE status = ? AND deleted_at IS NULL AND is_recurring = FALSE AND mode != ?
			ORDER BY priority ASC, created_at ASC
			LIMIT 1
			%s
		`, lockClause), models.TaskStatusPending, models.TaskModeService).Scan(&task).Error
		if err != nil {
			return err
		}
		if task.ID == "" {
			return nil // 没有待执行任务
		}

		now := time.Now()
		return tx.Model(&models.BackgroundTask{}).Where("id = ?", task.ID).Updates(map[string]interface{}{
			"status":     models.TaskStatusRunning,
			"worker_id":  workerID,
			"started_at": now,
			"updated_at": now,
		}).Error
	})
	if err != nil {
		return nil, err
	}
	if task.ID == "" {
		return nil, nil
	}

	task.Status = models.TaskStatusRunning
	task.WorkerID = workerID
	now := time.Now()
	task.StartedAt = &now
	return &task, nil
}

// ListDueScheduledTasks 读取到期的定时任务（只读，触发权由 ClaimScheduledTaskTrigger 抢占）。
func (s *Store) ListDueScheduledTasks() ([]*models.BackgroundTask, error) {
	var tasks []*models.BackgroundTask

	err := s.db.Where(
		"is_recurring = TRUE AND enabled = TRUE AND status = ? AND confirm_status = ? AND preflight_status = 'passed' AND deleted_at IS NULL AND next_run_at IS NOT NULL AND next_run_at <= ?",
		models.TaskStatusPending,
		models.ConfirmConfirmed,
		time.Now(),
	).Find(&tasks).Error
	if err != nil {
		return nil, err
	}
	return tasks, nil
}

// ClaimScheduledTaskTrigger 原子抢占一次定时任务触发权。
//
// 只有当 next_run_at 仍处于到期状态时才允许更新，多 Worker 并发触发时
// 只有第一个能成功（RowsAffected == 1），其余全部跳过，避免重复创建执行任务。
// nextRun 为计算好的下一次执行时间。
func (s *Store) ClaimScheduledTaskTrigger(id string, dueBefore, nextRun time.Time, executionTask *models.BackgroundTask) (bool, error) {
	claimed := false
	err := s.db.Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&models.BackgroundTask{}).
			Where("id = ? AND is_recurring = TRUE AND enabled = TRUE AND status = ? AND confirm_status = ? AND preflight_status = 'passed' AND deleted_at IS NULL AND next_run_at IS NOT NULL AND next_run_at <= ?",
				id, models.TaskStatusPending, models.ConfirmConfirmed, dueBefore).
			Updates(map[string]interface{}{
				"next_run_at": nextRun,
				"last_run_at": time.Now(),
				"updated_at":  time.Now(),
			})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return nil
		}
		if executionTask.ID == "" {
			executionTask.ID = generateUUID()
		}
		if err := tx.Create(executionTask).Error; err != nil {
			return err
		}
		claimed = true
		return nil
	})
	return claimed, err
}

// RecoverStaleRunningTasks 将滞留在 running 状态超过 maxAge 的任务重置为 pending。
//
// 用于 Worker 崩溃/进程重启后的自愈：单实例部署下所有 running 任务在重启后
// 都不会再有 Worker 继续推进，超过阈值即认为已滞留。
func (s *Store) RecoverStaleRunningTasks(maxAge time.Duration) (int64, error) {
	result := s.db.Model(&models.BackgroundTask{}).
		Where("status = ? AND deleted_at IS NULL AND mode != ? AND started_at IS NOT NULL AND started_at < ?",
			models.TaskStatusRunning, models.TaskModeService, time.Now().Add(-maxAge)).
		Updates(map[string]interface{}{
			"status":       models.TaskStatusPending,
			"worker_id":    "",
			"started_at":   nil,
			"completed_at": nil,
			"progress":     0,
			"updated_at":   time.Now(),
		})
	return result.RowsAffected, result.Error
}

// UpdateTaskIfStatus 仅当任务当前处于 expected 状态时更新，防止覆盖用户操作结果。
func (s *Store) UpdateTaskIfStatus(id string, expected models.TaskStatus, updates map[string]interface{}) error {
	updates["updated_at"] = time.Now()
	result := s.db.Model(&models.BackgroundTask{}).
		Where("id = ? AND status = ? AND deleted_at IS NULL", id, expected).
		Updates(updates)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return fmt.Errorf("任务 %s 已不在 %s 状态，跳过更新", id, expected)
	}
	return nil
}

// FinishTask 仅当任务仍处于 running 状态时写入终态，避免覆盖用户已发起的取消。
func (s *Store) FinishTask(id string, status models.TaskStatus, updates map[string]interface{}) error {
	updates["status"] = status
	updates["updated_at"] = time.Now()
	result := s.db.Model(&models.BackgroundTask{}).
		Where("id = ? AND status = ? AND deleted_at IS NULL", id, models.TaskStatusRunning).
		Updates(updates)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		// 任务已被取消或状态已被他人变更，不覆盖。
		return fmt.Errorf("任务 %s 已不在 running 状态，跳过终态写入", id)
	}
	return nil
}

// SetTaskEnabled 启用/停用定时任务；启用时若没有有效的下次执行时间则重新计算。
func (s *Store) SetTaskEnabled(id, userID string, enabled bool, nextRun *time.Time) error {
	updates := map[string]interface{}{
		"enabled":    enabled,
		"updated_at": time.Now(),
	}
	if enabled && nextRun != nil {
		updates["next_run_at"] = *nextRun
	}
	result := s.db.Model(&models.BackgroundTask{}).
		Where("id = ? AND user_id = ? AND is_recurring = TRUE AND deleted_at IS NULL", id, userID).
		Updates(updates)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return fmt.Errorf("定时任务不存在、无权限或非定时任务")
	}
	return nil
}

// UpdateTaskNextRun 更新定时任务的下次执行时间
func (s *Store) UpdateTaskNextRun(id string, nextRun time.Time) error {
	return s.UpdateTask(id, map[string]interface{}{
		"next_run_at": nextRun,
		"last_run_at": time.Now(),
	})
}

// GetTaskStats 获取任务统计信息
func (s *Store) GetTaskStats(userID string) (map[string]interface{}, error) {
	var stats struct {
		Total     int64
		Pending   int64
		Running   int64
		Completed int64
		Failed    int64
		Timeout   int64
	}

	// 总数
	s.db.Model(&models.BackgroundTask{}).
		Where("user_id = ? AND deleted_at IS NULL", userID).
		Count(&stats.Total)

	// 各状态数量
	s.db.Model(&models.BackgroundTask{}).
		Where("user_id = ? AND status = ? AND is_recurring = FALSE AND deleted_at IS NULL", userID, models.TaskStatusPending).
		Count(&stats.Pending)

	s.db.Model(&models.BackgroundTask{}).
		Where("user_id = ? AND status = ? AND deleted_at IS NULL", userID, models.TaskStatusRunning).
		Count(&stats.Running)

	var activeRecurring int64
	s.db.Model(&models.BackgroundTask{}).
		Where("user_id = ? AND is_recurring = TRUE AND enabled = TRUE AND status = ? AND confirm_status = ? AND deleted_at IS NULL",
			userID, models.TaskStatusPending, models.ConfirmConfirmed).
		Count(&activeRecurring)
	stats.Running += activeRecurring

	s.db.Model(&models.BackgroundTask{}).
		Where("user_id = ? AND status = ? AND deleted_at IS NULL", userID, models.TaskStatusCompleted).
		Count(&stats.Completed)

	s.db.Model(&models.BackgroundTask{}).
		Where("user_id = ? AND status = ? AND deleted_at IS NULL", userID, models.TaskStatusFailed).
		Count(&stats.Failed)

	s.db.Model(&models.BackgroundTask{}).
		Where("user_id = ? AND status = ? AND deleted_at IS NULL", userID, models.TaskStatusTimeout).
		Count(&stats.Timeout)

	// 按模板统计
	var typeStats []struct {
		Type  string
		Count int64
	}
	s.db.Model(&models.BackgroundTask{}).
		Select("template_id as type, COUNT(*) as count").
		Where("user_id = ? AND deleted_at IS NULL", userID).
		Group("template_id").
		Scan(&typeStats)

	byType := make(map[string]int64)
	for _, ts := range typeStats {
		byType[ts.Type] = ts.Count
	}

	return map[string]interface{}{
		"total":     stats.Total,
		"pending":   stats.Pending,
		"running":   stats.Running,
		"completed": stats.Completed,
		"failed":    stats.Failed,
		"timeout":   stats.Timeout,
		"by_type":   byType,
	}, nil
}

// generateUUID 生成 UUID
func generateUUID() string {
	return uuid.New().String()
}
