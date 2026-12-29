package store

import (
	"context"
	"fmt"
	"time"

	"github.com/OWLGIANT/assistant/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ExecutionStoreMixin 执行记录存储操作
type ExecutionStoreMixin struct {
	db *gorm.DB
}

// CreateExecution 创建执行记录
func (s *Store) CreateExecution(ctx context.Context, exec *models.ExecutionRecord) error {
	return s.db.WithContext(ctx).Create(exec).Error
}

// UpsertExecution 按 execution_id 幂等写入执行记录：存在则更新核心字段，不存在则插入。
func (s *Store) UpsertExecution(ctx context.Context, exec *models.ExecutionRecord) error {
	return s.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "execution_id"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"status", "progress", "input", "output", "metadata",
			"input_tokens", "output_tokens", "cache_read_tokens",
			"cache_creation_tokens", "reasoning_tokens",
			"estimated_cost_usd", "actual_cost_usd", "duration_ms",
			"model", "agent", "worker_id", "steps",
			"logs", "error", "error_type",
			"started_at", "completed_at",
		}),
	}).Create(exec).Error
}

// GetExecutionByID 根据 execution_id 查询执行记录
func (s *Store) GetExecutionByID(ctx context.Context, executionID string) (*models.ExecutionRecord, error) {
	var exec models.ExecutionRecord
	err := s.db.WithContext(ctx).
		Where("execution_id = ? AND deleted_at IS NULL", executionID).
		First(&exec).Error
	if err != nil {
		return nil, err
	}
	return &exec, nil
}

// GetExecutionByRowID 根据数据库 id 查询执行记录
func (s *Store) GetExecutionByRowID(ctx context.Context, id int64) (*models.ExecutionRecord, error) {
	var exec models.ExecutionRecord
	err := s.db.WithContext(ctx).
		Where("id = ? AND deleted_at IS NULL", id).
		First(&exec).Error
	if err != nil {
		return nil, err
	}
	return &exec, nil
}

// UpdateExecution 更新执行记录
func (s *Store) UpdateExecution(ctx context.Context, executionID string, updates map[string]interface{}) error {
	return s.db.WithContext(ctx).
		Model(&models.ExecutionRecord{}).
		Where("execution_id = ? AND deleted_at IS NULL", executionID).
		Updates(updates).Error
}

// UpdateExecutionStatus 更新执行状态（原子操作）
func (s *Store) UpdateExecutionStatus(ctx context.Context, executionID string, status models.ExecutionStatus) error {
	updates := map[string]interface{}{
		"status": status,
	}

	// 根据状态更新时间戳
	now := time.Now()
	switch status {
	case models.ExecutionStatusClaimed, models.ExecutionStatusRunning:
		if status == models.ExecutionStatusRunning {
			updates["started_at"] = now
		}
	case models.ExecutionStatusCompleted, models.ExecutionStatusFailed, models.ExecutionStatusTimeout, models.ExecutionStatusCancelled:
		updates["completed_at"] = now
	}

	return s.UpdateExecution(ctx, executionID, updates)
}

// ExecutionListParams 执行记录列表查询参数
type ExecutionListParams struct {
	UserID            string                   // 用户过滤
	SessionID         string                   // 会话过滤
	Type              models.ExecutionType     // 类型过滤
	Status            models.ExecutionStatus   // 状态过滤
	ParentExecutionID string                   // 父执行过滤
	FromTime          *time.Time               // 时间范围起始
	ToTime            *time.Time               // 时间范围结束
	Search            string                   // 搜索关键词（模型、agent）
	Page              int                      // 页码（从 1 开始）
	Limit             int                      // 每页数量
	OrderBy           string                   // 排序字段（默认 created_at DESC）
}

// ListExecutions 查询执行记录列表（支持筛选、分页）
func (s *Store) ListExecutions(ctx context.Context, params ExecutionListParams) ([]models.ExecutionRecord, int64, error) {
	query := s.db.WithContext(ctx).Model(&models.ExecutionRecord{}).
		Where("deleted_at IS NULL")

	// 应用筛选条件
	if params.UserID != "" {
		query = query.Where("user_id = ?", params.UserID)
	}
	if params.SessionID != "" {
		query = query.Where("session_id = ?", params.SessionID)
	}
	if params.Type != "" {
		query = query.Where("execution_type = ?", params.Type)
	}
	if params.Status != "" {
		query = query.Where("status = ?", params.Status)
	}
	if params.ParentExecutionID != "" {
		query = query.Where("parent_execution_id = ?", params.ParentExecutionID)
	}
	if params.FromTime != nil {
		query = query.Where("created_at >= ?", params.FromTime)
	}
	if params.ToTime != nil {
		query = query.Where("created_at <= ?", params.ToTime)
	}
	if params.Search != "" {
		searchPattern := "%" + params.Search + "%"
		query = query.Where("model ILIKE ? OR agent ILIKE ?", searchPattern, searchPattern)
	}

	// 统计总数
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// 排序
	orderBy := params.OrderBy
	if orderBy == "" {
		orderBy = "created_at DESC"
	}
	query = query.Order(orderBy)

	// 分页
	if params.Limit == 0 {
		params.Limit = 20
	}
	if params.Page < 1 {
		params.Page = 1
	}
	offset := (params.Page - 1) * params.Limit
	query = query.Offset(offset).Limit(params.Limit)

	// 查询
	var executions []models.ExecutionRecord
	if err := query.Find(&executions).Error; err != nil {
		return nil, 0, err
	}

	return executions, total, nil
}

// CountExecutions 统计执行记录数量
func (s *Store) CountExecutions(ctx context.Context, userID string, fromTime, toTime *time.Time) (int64, error) {
	query := s.db.WithContext(ctx).Model(&models.ExecutionRecord{}).
		Where("deleted_at IS NULL")

	if userID != "" {
		query = query.Where("user_id = ?", userID)
	}
	if fromTime != nil {
		query = query.Where("created_at >= ?", fromTime)
	}
	if toTime != nil {
		query = query.Where("created_at <= ?", toTime)
	}

	var count int64
	err := query.Count(&count).Error
	return count, err
}

// ExecutionStats 执行统计数据
type ExecutionStats struct {
	TotalExecutions int64   `json:"total_executions"`
	TotalTokens     int64   `json:"total_tokens"`
	TotalCost       float64 `json:"total_cost"`
	AvgDurationMs   int64   `json:"avg_duration_ms"`
	ByType          map[models.ExecutionType]TypeStats `json:"by_type"`
	ByStatus        map[models.ExecutionStatus]int64    `json:"by_status"`
}

// TypeStats 按类型统计
type TypeStats struct {
	Count  int64   `json:"count"`
	Tokens int64   `json:"tokens"`
	Cost   float64 `json:"cost"`
}

// GetExecutionStats 获取执行统计数据
func (s *Store) GetExecutionStats(ctx context.Context, userID string, fromTime, toTime *time.Time) (*ExecutionStats, error) {
	query := s.db.WithContext(ctx).Model(&models.ExecutionRecord{}).
		Where("deleted_at IS NULL")

	if userID != "" {
		query = query.Where("user_id = ?", userID)
	}
	if fromTime != nil {
		query = query.Where("created_at >= ?", fromTime)
	}
	if toTime != nil {
		query = query.Where("created_at <= ?", toTime)
	}

	// 总体统计
	var stats struct {
		Count         int64
		TotalTokens   int64
		TotalCost     float64
		AvgDurationMs float64
	}

	err := query.Select(`
		COUNT(*) as count,
		SUM(input_tokens + output_tokens + cache_read_tokens + cache_creation_tokens + reasoning_tokens) as total_tokens,
		SUM(actual_cost_usd) as total_cost,
		AVG(duration_ms) as avg_duration_ms
	`).Scan(&stats).Error

	if err != nil {
		return nil, err
	}

	result := &ExecutionStats{
		TotalExecutions: stats.Count,
		TotalTokens:     stats.TotalTokens,
		TotalCost:       stats.TotalCost,
		AvgDurationMs:   int64(stats.AvgDurationMs),
		ByType:          make(map[models.ExecutionType]TypeStats),
		ByStatus:        make(map[models.ExecutionStatus]int64),
	}

	// 按类型统计
	var typeStats []struct {
		Type   models.ExecutionType
		Count  int64
		Tokens int64
		Cost   float64
	}
	err = query.Select(`
		execution_type as type,
		COUNT(*) as count,
		SUM(input_tokens + output_tokens + cache_read_tokens + cache_creation_tokens + reasoning_tokens) as tokens,
		SUM(actual_cost_usd) as cost
	`).Group("execution_type").Scan(&typeStats).Error

	if err != nil {
		return nil, err
	}

	for _, ts := range typeStats {
		result.ByType[ts.Type] = TypeStats{
			Count:  ts.Count,
			Tokens: ts.Tokens,
			Cost:   ts.Cost,
		}
	}

	// 按状态统计
	var statusStats []struct {
		Status models.ExecutionStatus
		Count  int64
	}
	err = query.Select("status, COUNT(*) as count").
		Group("status").
		Scan(&statusStats).Error

	if err != nil {
		return nil, err
	}

	for _, ss := range statusStats {
		result.ByStatus[ss.Status] = ss.Count
	}

	return result, nil
}

// DailyStats 按天统计
type DailyStats struct {
	Date       string  `json:"date"`
	Executions int64   `json:"executions"`
	Tokens     int64   `json:"tokens"`
	Cost       float64 `json:"cost"`
}

// GetDailyStats 获取按天统计数据
func (s *Store) GetDailyStats(ctx context.Context, userID string, days int) ([]DailyStats, error) {
	fromTime := time.Now().UTC().AddDate(0, 0, -days).Truncate(24 * time.Hour)

	query := s.db.WithContext(ctx).Model(&models.ExecutionRecord{}).
		Where("deleted_at IS NULL").
		Where("created_at >= ?", fromTime)

	if userID != "" {
		query = query.Where("user_id = ?", userID)
	}

	var stats []DailyStats
	err := query.Select(`
		DATE(created_at) as date,
		COUNT(*) as executions,
		SUM(input_tokens + output_tokens + cache_read_tokens + cache_creation_tokens + reasoning_tokens) as tokens,
		SUM(actual_cost_usd) as cost
	`).Group("DATE(created_at)").
		Order("date DESC").
		Scan(&stats).Error

	if err != nil {
		return nil, err
	}

	return stats, nil
}

// DeleteExecution 软删除执行记录
func (s *Store) DeleteExecution(ctx context.Context, executionID string) error {
	now := time.Now()
	return s.db.WithContext(ctx).
		Model(&models.ExecutionRecord{}).
		Where("execution_id = ? AND deleted_at IS NULL", executionID).
		Update("deleted_at", now).Error
}

// ClaimExecution 原子领取待执行的任务（使用 SELECT FOR UPDATE SKIP LOCKED）
func (s *Store) ClaimExecution(ctx context.Context, workerID string, execTypes []models.ExecutionType) (*models.ExecutionRecord, error) {
	var exec models.ExecutionRecord

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 原子领取（跳过已锁定的行）
		query := tx.Where("status = ?", models.ExecutionStatusPending).
			Where("deleted_at IS NULL")

		if len(execTypes) > 0 {
			query = query.Where("execution_type IN ?", execTypes)
		}

		query = query.Order("created_at ASC").
			Limit(1).
			Clauses(clause.Locking{
				Strength: "UPDATE",
				Options:  "SKIP LOCKED",
			})

		if err := query.First(&exec).Error; err != nil {
			return err
		}

		// 更新为已领取
		now := time.Now()
		updates := map[string]interface{}{
			"status":     models.ExecutionStatusClaimed,
			"worker_id":  workerID,
			"started_at": now,
		}

		return tx.Model(&exec).Updates(updates).Error
	})

	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("没有可用的待执行任务")
		}
		return nil, err
	}

	return &exec, nil
}

// CreateExecutionAttempt 创建执行尝试记录
func (s *Store) CreateExecutionAttempt(ctx context.Context, attempt *models.ExecutionAttempt) error {
	return s.db.WithContext(ctx).Create(attempt).Error
}

// GetExecutionAttempts 获取执行的所有尝试记录
func (s *Store) GetExecutionAttempts(ctx context.Context, executionID string) ([]models.ExecutionAttempt, error) {
	var attempts []models.ExecutionAttempt
	err := s.db.WithContext(ctx).
		Where("execution_id = ?", executionID).
		Order("attempt_number DESC").
		Find(&attempts).Error
	return attempts, err
}
