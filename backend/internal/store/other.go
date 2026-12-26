package store

import (
	"github.com/OWLGIANT/assistant/internal/models"
	"gorm.io/gorm"
	"time"
)

// TraceStoreMixin 问答轨迹读写。
type TraceStoreMixin struct{}

// ListAgentTraces 按用户列出运行轨迹，可按会话过滤，按创建时间倒序。
func (s *Store) ListAgentTraces(userID string, sessionID *string, limit int) ([]models.AgentTrace, error) {
	if limit <= 0 {
		limit = 50
	}
	q := s.db.Where("user_id = ?", userID)
	if sessionID != nil && *sessionID != "" {
		q = q.Where("session_id = ?", *sessionID)
	}
	var rows []models.AgentTrace
	err := q.Order("created_at DESC").Limit(limit).Find(&rows).Error
	return rows, err
}

// GetAgentTrace 按运行 ID 查询轨迹。
func (s *Store) GetAgentTrace(runID string) (*models.AgentTrace, error) {
	var row models.AgentTrace
	err := s.db.Where("run_id = ?", runID).First(&row).Error
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// SaveAgentTrace 新增或更新一次运行轨迹。
func (s *Store) SaveAgentTrace(t *models.AgentTrace) (*models.AgentTrace, error) {
	var row models.AgentTrace
	err := s.db.Where("run_id = ?", t.RunID).First(&row).Error
	if err == gorm.ErrRecordNotFound {
		if err := s.db.Create(t).Error; err != nil {
			return nil, err
		}
		return t, nil
	} else if err != nil {
		return nil, err
	}
	row.UserID = t.UserID
	row.SessionID = t.SessionID
	row.Question = t.Question
	row.Answer = t.Answer
	row.Steps = t.Steps
	row.Tools = t.Tools
	row.Status = t.Status
	row.StepsCount = t.StepsCount
	row.TokensIn = t.TokensIn
	row.TokensOut = t.TokensOut
	row.DurationMs = t.DurationMs
	row.KnowledgeCitations = t.KnowledgeCitations
	if err := s.db.Save(&row).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

// UsageStoreMixin 用量台账读写。
type UsageStoreMixin struct{}

// SaveUsage 新增或更新一次运行的 token 用量。
func (s *Store) SaveUsage(u *models.UsageRow) (*models.UsageRow, error) {
	var row models.UsageRow
	err := s.db.Where("run_id = ?", u.RunID).First(&row).Error
	if err == gorm.ErrRecordNotFound {
		if err := s.db.Create(u).Error; err != nil {
			return nil, err
		}
		return u, nil
	} else if err != nil {
		return nil, err
	}
	row.UserID = u.UserID
	row.Question = u.Question
	row.Model = truncate(u.Model, 64)
	row.TokensIn = u.TokensIn
	row.TokensOut = u.TokensOut
	row.Steps = u.Steps
	row.Agent = u.Agent
	if err := s.db.Save(&row).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

// QuestionRunStoreMixin 结构化提问运行记录读写。
type QuestionRunStoreMixin struct{}

// CreateQuestionRun 保存等待作答的暂停点。
func (s *Store) CreateQuestionRun(q *models.QuestionRun) (*models.QuestionRun, error) {
	var row models.QuestionRun
	err := s.db.Where("run_id = ?", q.RunID).First(&row).Error
	if err == gorm.ErrRecordNotFound {
		if err := s.db.Create(q).Error; err != nil {
			return nil, err
		}
		return q, nil
	} else if err != nil {
		return nil, err
	}
	row.SessionID = q.SessionID
	row.QuestionID = q.QuestionID
	row.ToolCallID = q.ToolCallID
	row.Status = "pending"
	row.QuestionJSON = q.QuestionJSON
	row.MessagesJSON = q.MessagesJSON
	row.AnswerJSON = ""
	row.Turns = q.Turns
	row.QuestionCount = q.QuestionCount
	row.ExpiresAt = q.ExpiresAt
	if err := s.db.Save(&row).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

// GetQuestionRun 按问题 ID 查询运行记录。
func (s *Store) GetQuestionRun(questionID string) (*models.QuestionRun, error) {
	var row models.QuestionRun
	err := s.db.Where("question_id = ?", questionID).First(&row).Error
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// ClaimQuestionRun 原子抢占问题，防止重复提交。
func (s *Store) ClaimQuestionRun(questionID, answerJSON, expectedStatus, newStatus string) (bool, error) {
	result := s.db.Model(&models.QuestionRun{}).
		Where("question_id = ? AND status = ?", questionID, expectedStatus).
		Updates(map[string]interface{}{"status": newStatus, "answer_json": answerJSON, "updated_at": now()})
	return result.RowsAffected == 1, result.Error
}

// UpdateQuestionRun 续跑后更新状态与最新消息。
func (s *Store) UpdateQuestionRun(runID string, values map[string]interface{}) error {
	values["updated_at"] = now()
	return s.db.Model(&models.QuestionRun{}).Where("run_id = ?", runID).Updates(values).Error
}

// KnowledgeAuditStoreMixin 知识库审计日志读写。
type KnowledgeAuditStoreMixin struct{}

// AddKnowledgeAudit 追加一条管理动作。
func (s *Store) AddKnowledgeAudit(action string, knowledgeBaseID, documentID int64, documentPath, actor, detail string) error {
	row := &models.KnowledgeAuditLog{
		Action:          action,
		KnowledgeBaseID: knowledgeBaseID,
		DocumentID:      documentID,
		DocumentPath:    truncate(documentPath, 512),
		Actor:           truncate(actor, 128),
		Detail:          truncate(detail, 4000),
	}
	return s.db.Create(row).Error
}

// ListKnowledgeAuditLogs 按时间倒序返回管理记录。
func (s *Store) ListKnowledgeAuditLogs(limit int, knowledgeBaseIDs []int64) ([]models.KnowledgeAuditLog, error) {
	if knowledgeBaseIDs != nil && len(knowledgeBaseIDs) == 0 {
		return nil, nil
	}
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	q := s.db
	if len(knowledgeBaseIDs) > 0 {
		q = q.Where("knowledge_base_id IN ?", knowledgeBaseIDs)
	}
	var rows []models.KnowledgeAuditLog
	err := q.Order("id DESC").Limit(limit).Find(&rows).Error
	return rows, err
}

// GetUsageByRunID 按运行 ID 查询用量记录，不存在时返回 nil。
func (s *Store) GetUsageByRunID(runID string) (*models.UsageRow, error) {
	var row models.UsageRow
	err := s.db.Where("run_id = ?", runID).First(&row).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &row, nil
}

// UsageDayRow 按天聚合的用量行（本地时区由调用方决定，这里统一 UTC 日期）。
type UsageDayRow struct {
	Day       string `json:"day"`
	TokensIn  int64  `json:"tokens_in"`
	TokensOut int64  `json:"tokens_out"`
	Runs      int64  `json:"runs"`
}

// SumUsageTokensSince 统计用户自指定时间起的 token 总量（入+出）。
func (s *Store) SumUsageTokensSince(userID string, since time.Time) (int64, error) {
	var total int64
	err := s.db.Model(&models.UsageRow{}).
		Where("user_id = ? AND created_at >= ?", userID, since).
		Select("COALESCE(SUM(tokens_in + tokens_out), 0)").
		Scan(&total).Error
	return total, err
}

// ListUsageRecords 返回用户最近 N 次模型调用记录（按时间倒序）。
func (s *Store) ListUsageRecords(userID string, limit int) ([]models.UsageRow, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	var rows []models.UsageRow
	err := s.db.Where("user_id = ?", userID).
		Order("created_at DESC, id DESC").
		Limit(limit).
		Find(&rows).Error
	return rows, err
}

// UsageDailySeries 返回用户最近 N 天（按 UTC 日期）的逐日用量。
func (s *Store) UsageDailySeries(userID string, days int) ([]UsageDayRow, error) {
	if days <= 0 {
		days = 7
	}
	since := now().AddDate(0, 0, -(days - 1))
	since = time.Date(since.Year(), since.Month(), since.Day(), 0, 0, 0, 0, time.UTC)
	var rows []UsageDayRow
	// PostgreSQL: DATE(created_at) 转为日期；SQLite: DATE(created_at) 同样有效
	err := s.db.Model(&models.UsageRow{}).
		Where("user_id = ? AND created_at >= ?", userID, since).
		Select("DATE(created_at) AS day, SUM(tokens_in) AS tokens_in, SUM(tokens_out) AS tokens_out, COUNT(*) AS runs").
		Group("day").Order("day ASC").
		Scan(&rows).Error
	return rows, err
}
