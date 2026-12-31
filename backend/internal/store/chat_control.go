package store

import (
	"errors"
	"time"

	"github.com/OWLGIANT/assistant/internal/models"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

var ErrChatChanged = errors.New("会话状态已变化，请刷新后重试")

func (s *Store) PendingQuestion(sessionID string) (*models.QuestionRun, error) {
	var row models.QuestionRun
	result := s.db.Select("question_id", "question_json", "run_id", "expires_at").
		Where("session_id = ? AND status = ? AND expires_at > ?", sessionID, "pending", time.Now().UTC()).
		Order("updated_at DESC").Limit(1).Find(&row)
	if result.Error != nil || result.RowsAffected == 0 {
		return nil, result.Error
	}
	return &row, nil
}

func (s *Store) ListPrompts(sessionID, userID string) ([]models.QueuedPrompt, error) {
	var items []models.QueuedPrompt
	err := s.db.Where("session_id = ? AND user_id = ?", sessionID, userID).Order("id").Find(&items).Error
	return items, err
}

func (s *Store) SetQueuePaused(sessionID, userID string, paused bool) error {
	return s.db.Model(&models.ChatSession{}).Where("id = ? AND user_id = ?", sessionID, userID).UpdateColumn("queue_paused", paused).Error
}

func (s *Store) EnqueuePrompt(item *models.QueuedPrompt) error {
	return s.db.Create(item).Error
}

func (s *Store) RemovePrompt(sessionID, userID string, id int64) error {
	res := s.db.Where("id = ? AND session_id = ? AND user_id = ?", id, sessionID, userID).Delete(&models.QueuedPrompt{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != 1 {
		return ErrChatChanged
	}
	return nil
}

// StartPrompt 队首出队和用户消息入库一起提交，撤回和发送只能成功一个。
func (s *Store) StartPrompt(sessionID, userID string, id int64, text string) (*models.ChatMessage, error) {
	var message *models.ChatMessage
	err := s.db.Transaction(func(tx *gorm.DB) error {
		st := &Store{db: tx}
		session, err := st.GetChatSession(sessionID, userID)
		if err != nil {
			return err
		}
		if session.QueuePaused {
			return ErrChatChanged
		}
		if err := st.RemovePrompt(sessionID, userID, id); err != nil {
			return err
		}
		message, err = st.AddChatMessage(sessionID, "user", text, datatypes.JSON("[]"), 0, 0, datatypes.JSON("[]"))
		return err
	})
	return message, err
}

func (s *Store) LastPrompt(sessionID string) (*models.ChatMessage, error) {
	var row models.ChatMessage
	result := s.db.Where("session_id = ? AND role = ?", sessionID, "user").Order("id DESC").Limit(1).Find(&row)
	if result.Error != nil || result.RowsAffected == 0 {
		return nil, result.Error
	}
	return &row, nil
}

// WithdrawPrompt 仅撤回最后一轮，保留用量与运行审计，避免旧页面误删后续对话。
func (s *Store) WithdrawPrompt(sessionID, userID string, id int64) (string, error) {
	var text string
	err := s.db.Transaction(func(tx *gorm.DB) error {
		st := &Store{db: tx}
		if _, err := st.GetChatSession(sessionID, userID); err != nil {
			return err
		}
		last, err := st.LastPrompt(sessionID)
		if err != nil {
			return err
		}
		if last == nil || last.ID != id {
			return ErrChatChanged
		}
		text = last.Content
		if err := tx.Where("session_id = ? AND status = ?", sessionID, "pending").Delete(&models.QuestionRun{}).Error; err != nil {
			return err
		}
		if err := tx.Where("message_id = ?", id).Delete(&models.MessageAnalysis{}).Error; err != nil {
			return err
		}
		if err := tx.Where("session_id = ? AND id >= ?", sessionID, id).Delete(&models.ChatMessage{}).Error; err != nil {
			return err
		}
		if err := tx.Model(&models.SessionMemory{}).Where("session_id = ?", sessionID).Update("short_term_memory", "").Error; err != nil {
			return err
		}
		if err := tx.Model(&models.UserMemory{}).Where("user_id = ? AND source_session_id = ? AND source_message_id = ? AND status = ?", userID, sessionID, id, "active").Update("status", "retracted").Error; err != nil {
			return err
		}
		previous, err := st.LastPrompt(sessionID)
		if err != nil {
			return err
		}
		if previous == nil {
			title := "新会话"
			return st.TouchChatSession(sessionID, &title)
		}
		return st.TouchChatSession(sessionID, nil)
	})
	return text, err
}
