package models

import "time"

// ReservationStatus 预留状态
type ReservationStatus string

const (
	ReservationStatusReserved ReservationStatus = "reserved" // 已预留
	ReservationStatusSettled  ReservationStatus = "settled"  // 已结算
	ReservationStatusRefunded ReservationStatus = "refunded" // 已退还
	ReservationStatusExpired  ReservationStatus = "expired"  // 已过期
)

// BudgetReservation 预算预留记录（Reservation Pattern）
type BudgetReservation struct {
	// 基本信息
	ID            int64  `gorm:"primaryKey;autoIncrement" json:"id"`
	ReservationID string `gorm:"type:varchar(64);uniqueIndex;not null" json:"reservation_id"`
	UserID        string `gorm:"type:varchar(64);index;not null" json:"user_id"`
	ExecutionID   string `gorm:"type:varchar(64);index;not null" json:"execution_id"`

	// 估算值
	EstimatedTokens int     `gorm:"not null" json:"estimated_tokens"`
	EstimatedCost   float64 `gorm:"type:decimal(10,6);not null" json:"estimated_cost"`

	// 实际值（结算后填入）
	ActualTokens *int     `gorm:"" json:"actual_tokens,omitempty"`
	ActualCost   *float64 `gorm:"type:decimal(10,6)" json:"actual_cost,omitempty"`

	// 退还金额
	RefundedCost *float64 `gorm:"type:decimal(10,6)" json:"refunded_cost,omitempty"`

	// 预留状态
	Status ReservationStatus `gorm:"type:varchar(20);not null;default:'reserved'" json:"status"`

	// 时间戳
	CreatedAt time.Time  `gorm:"not null;index" json:"created_at"`
	SettledAt *time.Time `gorm:"" json:"settled_at,omitempty"`
	ExpiredAt *time.Time `gorm:"" json:"expired_at,omitempty"`
}

// TableName 指定表名
func (BudgetReservation) TableName() string {
	return "budget_reservations"
}

// IsActive 是否为活跃预留
func (r *BudgetReservation) IsActive() bool {
	return r.Status == ReservationStatusReserved
}

// IsSettled 是否已结算
func (r *BudgetReservation) IsSettled() bool {
	return r.Status == ReservationStatusSettled
}

// IsRefunded 是否已退还
func (r *BudgetReservation) IsRefunded() bool {
	return r.Status == ReservationStatusRefunded
}

// IsExpired 是否已过期
func (r *BudgetReservation) IsExpired() bool {
	return r.Status == ReservationStatusExpired
}

// GetRefundAmount 计算退还金额
func (r *BudgetReservation) GetRefundAmount() float64 {
	if r.RefundedCost != nil {
		return *r.RefundedCost
	}
	if r.ActualCost != nil {
		// 实际成本低于估算，退还差额
		if *r.ActualCost < r.EstimatedCost {
			return r.EstimatedCost - *r.ActualCost
		}
	}
	return 0
}
