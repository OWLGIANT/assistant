package store

import (
	"time"

	"github.com/OWLGIANT/assistant/internal/models"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// SessionStoreMixin 会话与聊天消息表读写。
type SessionStoreMixin struct{}

// ChatMessageRecord 批量写入一条消息所需字段。
type ChatMessageRecord struct {
	Role      string
	Content   string
	ToolCalls datatypes.JSON
	TokensIn  int
	TokensOut int
	Citations datatypes.JSON
}

// EnsureChatSession 按 session_id 幂等创建会话，已存在时不覆盖。
func (s *Store) EnsureChatSession(sessionID, userID, title string) (*models.ChatSession, error) {
	var row models.ChatSession
	err := s.db.Where("id = ?", sessionID).First(&row).Error
	if err == gorm.ErrRecordNotFound {
		if title == "" {
			title = "新会话"
		}
		if len(title) > 64 {
			title = title[:64]
		}
		row = models.ChatSession{ID: sessionID, UserID: userID, Title: title}
		if err := s.db.Create(&row).Error; err != nil {
			return nil, err
		}
		return &row, nil
	} else if err != nil {
		return nil, err
	}
	return &row, nil
}

// TouchChatSession 刷新会话更新时间，可选补充标题。
func (s *Store) TouchChatSession(sessionID string, title *string) error {
	values := map[string]interface{}{"updated_at": time.Now().UTC()}
	if title != nil {
		t := *title
		if len(t) > 64 {
			t = t[:64]
		}
		values["title"] = t
	}
	return s.db.Model(&models.ChatSession{}).Where("id = ?", sessionID).Updates(values).Error
}

// UpdateGeneratedTitle 只在默认标题或降级标题上替换为模型生成的标题。
func (s *Store) UpdateGeneratedTitle(sessionID, title string, replaceTitles []string) error {
	if title == "" || len(replaceTitles) == 0 {
		return nil
	}
	return s.db.Model(&models.ChatSession{}).
		Where("id = ? AND title IN ?", sessionID, replaceTitles).
		Updates(map[string]interface{}{"title": truncate(title, 64), "updated_at": time.Now().UTC()}).Error
}

// AddChatMessage 追加一条消息并返回带自增 ID 的记录。
func (s *Store) AddChatMessage(sessionID, role, content string, toolCalls datatypes.JSON, tokensIn, tokensOut int, citations datatypes.JSON) (*models.ChatMessage, error) {
	row := &models.ChatMessage{
		SessionID: sessionID,
		Role:      role,
		Content:   content,
		ToolCalls: toolCalls,
		TokensIn:  tokensIn,
		TokensOut: tokensOut,
		Citations: citations,
	}
	if err := s.db.Create(row).Error; err != nil {
		return nil, err
	}
	return row, nil
}

// AddChatMessages 同一事务追加一轮产生的多条消息。
func (s *Store) AddChatMessages(sessionID string, messages []ChatMessageRecord) error {
	if len(messages) == 0 {
		return nil
	}
	rows := make([]models.ChatMessage, 0, len(messages))
	for _, m := range messages {
		rows = append(rows, models.ChatMessage{
			SessionID: sessionID,
			Role:      m.Role,
			Content:   m.Content,
			ToolCalls: m.ToolCalls,
			TokensIn:  m.TokensIn,
			TokensOut: m.TokensOut,
			Citations: m.Citations,
		})
	}
	return s.db.Create(&rows).Error
}

// UpdateChatMessage 按消息 ID 局部更新。
func (s *Store) UpdateChatMessage(messageID int64, values map[string]interface{}) error {
	if len(values) == 0 {
		return nil
	}
	return s.db.Model(&models.ChatMessage{}).Where("id = ?", messageID).Updates(values).Error
}

// ListChatSessions 按最近更新时间返回用户会话列表。
func (s *Store) ListChatSessions(userID string, limit int) ([]models.ChatSession, error) {
	if limit <= 0 {
		limit = 50
	}
	var rows []models.ChatSession
	err := s.db.Where("user_id = ?", userID).
		Order("updated_at DESC, id DESC").Limit(limit).Find(&rows).Error
	return rows, err
}

// GetChatSessionByID 仅按 ID 查询会话（内部恢复流程用，不做授权）。
func (s *Store) GetChatSessionByID(sessionID string) (*models.ChatSession, error) {
	var row models.ChatSession
	err := s.db.Where("id = ?", sessionID).First(&row).Error
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// GetChatSession 按会话 ID + 归属用户查询。
func (s *Store) GetChatSession(sessionID, userID string) (*models.ChatSession, error) {
	var row models.ChatSession
	err := s.db.Where("id = ? AND user_id = ?", sessionID, userID).First(&row).Error
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// HasUserMessages 判断会话是否已有用户消息。
func (s *Store) HasUserMessages(sessionID string) bool {
	var id int64
	err := s.db.Model(&models.ChatMessage{}).
		Where("session_id = ? AND role = ?", sessionID, "user").
		Select("id").Limit(1).Scan(&id).Error
	return err == nil && id > 0
}

// HasNoToolCalls 判断消息是否为可见的纯文本消息（导出供 services 层复用）。
func HasNoToolCalls(j datatypes.JSON) bool {
	return hasNoToolCalls(j)
}

// hasNoToolCalls 判断消息是否为可见的纯文本消息。
// JSON "null"（历史脏数据）与空数组都视为无工具调用，与 Python 端
// `not row.tool_calls` 的 None/[] 判定语义保持一致。
func hasNoToolCalls(j datatypes.JSON) bool {
	if len(j) == 0 {
		return true
	}
	return string(j) == "null" || string(j) == "[]"
}

// listVisibleRows 返回会话内可见消息（user/assistant 且有正文且无 tool_calls），按时间倒序。
func (s *Store) listVisibleRows(sessionID string, beforeMessageID int64, hasBefore bool) ([]models.ChatMessage, error) {
	q := s.db.Where("session_id = ? AND role IN ? AND content != ?",
		sessionID, []string{"user", "assistant"}, "")
	if hasBefore {
		q = q.Where("id < ?", beforeMessageID)
	}
	var rows []models.ChatMessage
	if err := q.Order("id DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	// 过滤带 tool_calls 的记录（对应 Python 端在应用层过滤 JSON 字段）。
	visible := make([]models.ChatMessage, 0, len(rows))
	for _, r := range rows {
		if hasNoToolCalls(r.ToolCalls) {
			visible = append(visible, r)
		}
	}
	return visible, nil
}

// ListVisibleChatMessages 返回历史展示消息，按时间正序。
func (s *Store) ListVisibleChatMessages(sessionID string, limit int) ([]models.ChatMessage, error) {
	if limit <= 0 {
		limit = 200
	}
	rows, err := s.listVisibleRows(sessionID, 0, false)
	if err != nil {
		return nil, err
	}
	if len(rows) > limit {
		rows = rows[:limit]
	}
	return reverseMessages(rows), nil
}

// ListChatMessages 返回模型可见历史，按时间正序，可选 before_message_id 边界。
func (s *Store) ListChatMessages(sessionID string, limit int, beforeMessageID *int64) ([]models.ChatMessage, error) {
	if limit <= 0 {
		limit = 50
	}
	var rows []models.ChatMessage
	var err error
	if beforeMessageID != nil {
		rows, err = s.listVisibleRows(sessionID, *beforeMessageID, true)
	} else {
		rows, err = s.listVisibleRows(sessionID, 0, false)
	}
	if err != nil {
		return nil, err
	}
	if len(rows) > limit {
		rows = rows[:limit]
	}
	return reverseMessages(rows), nil
}

// ListArchivedChatMessages 按时间正序读取边界之后、近期窗口之前的一批可见旧消息。
func (s *Store) ListArchivedChatMessages(sessionID string, afterMessageID, beforeMessageID int64, limit int) ([]models.ChatMessage, error) {
	if limit <= 0 {
		limit = 100
	}
	var rows []models.ChatMessage
	err := s.db.Where("session_id = ? AND role IN ? AND content != ? AND id > ? AND id < ?",
		sessionID, []string{"user", "assistant"}, "", afterMessageID, beforeMessageID).
		Order("id ASC").Find(&rows).Error
	if err != nil {
		return nil, err
	}
	visible := make([]models.ChatMessage, 0, len(rows))
	for _, r := range rows {
		if hasNoToolCalls(r.ToolCalls) {
			visible = append(visible, r)
		}
	}
	if len(visible) > limit {
		visible = visible[:limit]
	}
	return visible, nil
}

func reverseMessages(rows []models.ChatMessage) []models.ChatMessage {
	for i, j := 0, len(rows)-1; i < j; i, j = i+1, j-1 {
		rows[i], rows[j] = rows[j], rows[i]
	}
	return rows
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// DeleteChatSession 删除指定会话及其所有消息，校验用户归属。
func (s *Store) DeleteChatSession(sessionID, userID string) (bool, error) {
	// 先校验归属
	var session models.ChatSession
	err := s.db.Where("id = ? AND user_id = ?", sessionID, userID).First(&session).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return false, nil
		}
		return false, err
	}

	// 使用事务删除会话和消息
	err = s.db.Transaction(func(tx *gorm.DB) error {
		for _, model := range []interface{}{&models.QueuedPrompt{}, &models.QuestionRun{}} {
			if err := tx.Where("session_id = ?", sessionID).Delete(model).Error; err != nil {
				return err
			}
		}
		// 删除关联消息
		if err := tx.Where("session_id = ?", sessionID).Delete(&models.ChatMessage{}).Error; err != nil {
			return err
		}
		// 删除会话
		if err := tx.Delete(&session).Error; err != nil {
			return err
		}
		return nil
	})

	if err != nil {
		return false, err
	}
	return true, nil
}

// DeleteChatSessionsBatch 批量删除会话及其消息，只删除属于该用户的会话。
func (s *Store) DeleteChatSessionsBatch(sessionIDs []string, userID string) (int64, error) {
	if len(sessionIDs) == 0 {
		return 0, nil
	}

	// 查询属于该用户的会话
	var validIDs []string
	err := s.db.Model(&models.ChatSession{}).
		Where("id IN ? AND user_id = ?", sessionIDs, userID).
		Pluck("id", &validIDs).Error
	if err != nil {
		return 0, err
	}

	if len(validIDs) == 0 {
		return 0, nil
	}

	// 使用事务批量删除
	var deletedCount int64
	err = s.db.Transaction(func(tx *gorm.DB) error {
		for _, model := range []interface{}{&models.QueuedPrompt{}, &models.QuestionRun{}} {
			if err := tx.Where("session_id IN ?", validIDs).Delete(model).Error; err != nil {
				return err
			}
		}
		// 删除关联消息
		if err := tx.Where("session_id IN ?", validIDs).Delete(&models.ChatMessage{}).Error; err != nil {
			return err
		}
		// 删除会话
		result := tx.Where("id IN ?", validIDs).Delete(&models.ChatSession{})
		if result.Error != nil {
			return result.Error
		}
		deletedCount = result.RowsAffected
		return nil
	})

	if err != nil {
		return 0, err
	}
	return deletedCount, nil
}
