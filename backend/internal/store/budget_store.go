package store

import (
	"context"
	"time"

	"github.com/OWLGIANT/assistant/internal/models"
	"gorm.io/gorm"
)

// BudgetStoreMixin 预算预留存储操作
type BudgetStoreMixin struct {
	db *gorm.DB
}

// CreateReservation 创建预算预留记录
func (s *Store) CreateReservation(ctx context.Context, reservation *models.BudgetReservation) error {
	return s.db.WithContext(ctx).Create(reservation).Error
}

// GetReservationByID 根据 reservation_id 查询预留记录
func (s *Store) GetReservationByID(ctx context.Context, reservationID string) (*models.BudgetReservation, error) {
	var reservation models.BudgetReservation
	err := s.db.WithContext(ctx).
		Where("reservation_id = ?", reservationID).
		First(&reservation).Error
	if err != nil {
		return nil, err
	}
	return &reservation, nil
}

// GetReservationByExecutionID 根据 execution_id 查询预留记录
func (s *Store) GetReservationByExecutionID(ctx context.Context, executionID string) (*models.BudgetReservation, error) {
	var reservation models.BudgetReservation
	err := s.db.WithContext(ctx).
		Where("execution_id = ?", executionID).
		First(&reservation).Error
	if err != nil {
		return nil, err
	}
	return &reservation, nil
}

// UpdateReservation 更新预留记录
func (s *Store) UpdateReservation(ctx context.Context, reservationID string, updates map[string]interface{}) error {
	return s.db.WithContext(ctx).
		Model(&models.BudgetReservation{}).
		Where("reservation_id = ?", reservationID).
		Updates(updates).Error
}

// SettleReservation 结算预留（执行完成后）
func (s *Store) SettleReservation(ctx context.Context, reservationID string, actualTokens int, actualCost float64) error {
	now := time.Now()
	updates := map[string]interface{}{
		"status":        models.ReservationStatusSettled,
		"actual_tokens": actualTokens,
		"actual_cost":   actualCost,
		"settled_at":    now,
	}

	// 计算退还金额（如果实际成本低于估算）
	var reservation models.BudgetReservation
	if err := s.db.WithContext(ctx).Where("reservation_id = ?", reservationID).First(&reservation).Error; err != nil {
		return err
	}

	if actualCost < reservation.EstimatedCost {
		refundAmount := reservation.EstimatedCost - actualCost
		updates["refunded_cost"] = refundAmount
	}

	return s.UpdateReservation(ctx, reservationID, updates)
}

// RefundReservation 退还预留（执行失败时）
func (s *Store) RefundReservation(ctx context.Context, reservationID string) error {
	var reservation models.BudgetReservation
	if err := s.db.WithContext(ctx).Where("reservation_id = ?", reservationID).First(&reservation).Error; err != nil {
		return err
	}

	updates := map[string]interface{}{
		"status":        models.ReservationStatusRefunded,
		"refunded_cost": reservation.EstimatedCost, // 全额退还
		"settled_at":    time.Now(),
	}

	return s.UpdateReservation(ctx, reservationID, updates)
}

// ExpireReservation 标记预留为过期
func (s *Store) ExpireReservation(ctx context.Context, reservationID string) error {
	now := time.Now()
	updates := map[string]interface{}{
		"status":     models.ReservationStatusExpired,
		"expired_at": now,
	}
	return s.UpdateReservation(ctx, reservationID, updates)
}

// GetActiveReservations 获取用户的活跃预留（状态为 reserved）
func (s *Store) GetActiveReservations(ctx context.Context, userID string) ([]models.BudgetReservation, error) {
	var reservations []models.BudgetReservation
	err := s.db.WithContext(ctx).
		Where("user_id = ? AND status = ?", userID, models.ReservationStatusReserved).
		Order("created_at DESC").
		Find(&reservations).Error
	return reservations, err
}

// GetUserDailyReservations 获取用户当日的预留总额（用于预算控制）
func (s *Store) GetUserDailyReservations(ctx context.Context, userID string, date time.Time) (float64, error) {
	// 计算当天的起始和结束时间
	startOfDay := time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.UTC)
	endOfDay := startOfDay.Add(24 * time.Hour)

	var total struct {
		Sum float64
	}

	err := s.db.WithContext(ctx).
		Model(&models.BudgetReservation{}).
		Select("SUM(estimated_cost) as sum").
		Where("user_id = ?", userID).
		Where("created_at >= ? AND created_at < ?", startOfDay, endOfDay).
		Where("status = ?", models.ReservationStatusReserved).
		Scan(&total).Error

	if err != nil {
		return 0, err
	}

	return total.Sum, nil
}

// GetUserDailyUsage 获取用户当日的实际使用（已结算）
func (s *Store) GetUserDailyUsage(ctx context.Context, userID string, date time.Time) (float64, error) {
	startOfDay := time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.UTC)
	endOfDay := startOfDay.Add(24 * time.Hour)

	var total struct {
		Sum float64
	}

	err := s.db.WithContext(ctx).
		Model(&models.BudgetReservation{}).
		Select("SUM(actual_cost) as sum").
		Where("user_id = ?", userID).
		Where("created_at >= ? AND created_at < ?", startOfDay, endOfDay).
		Where("status = ?", models.ReservationStatusSettled).
		Scan(&total).Error

	if err != nil {
		return 0, err
	}

	return total.Sum, nil
}

// ListReservations 查询预留记录列表
func (s *Store) ListReservations(ctx context.Context, userID string, status models.ReservationStatus, limit int) ([]models.BudgetReservation, error) {
	query := s.db.WithContext(ctx).Model(&models.BudgetReservation{})

	if userID != "" {
		query = query.Where("user_id = ?", userID)
	}
	if status != "" {
		query = query.Where("status = ?", status)
	}

	if limit > 0 {
		query = query.Limit(limit)
	}

	var reservations []models.BudgetReservation
	err := query.Order("created_at DESC").Find(&reservations).Error
	return reservations, err
}

// CleanupExpiredReservations 清理过期的预留（定时任务用）
func (s *Store) CleanupExpiredReservations(ctx context.Context, expirationTime time.Time) (int64, error) {
	// 将超过 expirationTime 且仍为 reserved 状态的预留标记为 expired
	result := s.db.WithContext(ctx).
		Model(&models.BudgetReservation{}).
		Where("status = ? AND created_at < ?", models.ReservationStatusReserved, expirationTime).
		Updates(map[string]interface{}{
			"status":     models.ReservationStatusExpired,
			"expired_at": time.Now(),
		})

	if result.Error != nil {
		return 0, result.Error
	}

	return result.RowsAffected, nil
}

// GetReservationStats 获取预留统计数据
func (s *Store) GetReservationStats(ctx context.Context, userID string, fromTime, toTime *time.Time) (map[string]interface{}, error) {
	query := s.db.WithContext(ctx).Model(&models.BudgetReservation{})

	if userID != "" {
		query = query.Where("user_id = ?", userID)
	}
	if fromTime != nil {
		query = query.Where("created_at >= ?", fromTime)
	}
	if toTime != nil {
		query = query.Where("created_at <= ?", toTime)
	}

	var stats struct {
		TotalReservations int64
		TotalEstimated    float64
		TotalActual       float64
		TotalRefunded     float64
	}

	err := query.Select(`
		COUNT(*) as total_reservations,
		SUM(estimated_cost) as total_estimated,
		SUM(COALESCE(actual_cost, 0)) as total_actual,
		SUM(COALESCE(refunded_cost, 0)) as total_refunded
	`).Scan(&stats).Error

	if err != nil {
		return nil, err
	}

	// 按状态统计
	var statusStats []struct {
		Status models.ReservationStatus
		Count  int64
	}
	err = query.Select("status, COUNT(*) as count").
		Group("status").
		Scan(&statusStats).Error

	if err != nil {
		return nil, err
	}

	byStatus := make(map[models.ReservationStatus]int64)
	for _, ss := range statusStats {
		byStatus[ss.Status] = ss.Count
	}

	return map[string]interface{}{
		"total_reservations": stats.TotalReservations,
		"total_estimated":    stats.TotalEstimated,
		"total_actual":       stats.TotalActual,
		"total_refunded":     stats.TotalRefunded,
		"by_status":          byStatus,
	}, nil
}
