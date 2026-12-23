package store

import (
	"time"

	"github.com/OWLGIANT/assistant/internal/models"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// ConversationStoreMixin 会话语义状态（标签/工作记忆/长期记忆）与消息格式化结果读写。
type ConversationStoreMixin struct{}

// StoredConversationState 从存储层读取的完整会话状态。
type StoredConversationState struct {
	Summary         string
	SummaryUntil    int64
	Tags            []string
	ShortTermMemory string
}

// GetConversationState 一次读取摘要和扩展记忆。
func (s *Store) GetConversationState(sessionID string) (*StoredConversationState, error) {
	var chatSession models.ChatSession
	var memory models.SessionMemory

	state := &StoredConversationState{}
	if err := s.db.Where("id = ?", sessionID).First(&chatSession).Error; err == nil {
		state.Summary = chatSession.Summary
		state.SummaryUntil = chatSession.SummaryUntil
	}
	if err := s.db.Where("session_id = ?", sessionID).First(&memory).Error; err == nil {
		state.Tags = jsonToStringSlice(memory.Tags)
		state.ShortTermMemory = memory.ShortTermMemory
	}
	return state, nil
}

// SaveConversationState 只更新非 None 字段；expectedSummaryUntil 用于并发冲突校验。
func (s *Store) SaveConversationState(sessionID string, values *ConversationStateUpdate) error {
	if values == nil {
		return nil
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		if values.Summary != nil || values.SummaryUntil != nil {
			updates := map[string]interface{}{}
			if values.Summary != nil {
				updates["summary"] = *values.Summary
			}
			if values.SummaryUntil != nil {
				updates["summary_until"] = *values.SummaryUntil
			}
			q := tx.Model(&models.ChatSession{}).Where("id = ?", sessionID)
			if values.ExpectedSummaryUntil != nil {
				q = q.Where("summary_until = ?", *values.ExpectedSummaryUntil)
			}
			result := q.Updates(updates)
			if result.Error != nil {
				return result.Error
			}
			if values.ExpectedSummaryUntil != nil && values.SummaryUntil != nil && result.RowsAffected != 1 {
				return gorm.ErrRecordNotFound
			}
		}

		var memory models.SessionMemory
		err := tx.Where("session_id = ?", sessionID).First(&memory).Error
		if err == gorm.ErrRecordNotFound {
			memory = models.SessionMemory{SessionID: sessionID}
			if err := tx.Create(&memory).Error; err != nil {
				return err
			}
		} else if err != nil {
			return err
		}
		if values.Tags != nil {
			memory.Tags = stringSliceToJSON(*values.Tags)
		}
		if values.ShortTermMemory != nil {
			memory.ShortTermMemory = *values.ShortTermMemory
		}
		if values.LongTermMemory != nil {
			memory.LongTermMemory = stringSliceToJSON(*values.LongTermMemory)
		}
		memory.UpdatedAt = time.Now().UTC()
		return tx.Save(&memory).Error
	})
}

// ConversationStateUpdate 会话状态增量更新参数。
type ConversationStateUpdate struct {
	Summary              *string
	SummaryUntil         *int64
	ExpectedSummaryUntil *int64
	Tags                 *[]string
	ShortTermMemory      *string
	LongTermMemory       *[]string
}

// GetMessageNormalizations 返回会话内用户消息 ID -> 格式化文本。
func (s *Store) GetMessageNormalizations(sessionID string) (map[int64]string, error) {
	var rows []struct {
		MessageID         int64
		NormalizedContent string
	}
	err := s.db.Table("message_analyses").
		Select("message_analyses.message_id, message_analyses.normalized_content").
		Joins("JOIN chat_messages ON chat_messages.id = message_analyses.message_id").
		Where("chat_messages.session_id = ?", sessionID).
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	result := make(map[int64]string, len(rows))
	for _, r := range rows {
		if r.NormalizedContent != "" {
			result[r.MessageID] = r.NormalizedContent
		}
	}
	return result, nil
}

// SaveMessageNormalization 保存或更新一条用户消息的格式化文本。
func (s *Store) SaveMessageNormalization(messageID int64, normalizedContent string) error {
	var row models.MessageAnalysis
	err := s.db.Where("message_id = ?", messageID).First(&row).Error
	if err == gorm.ErrRecordNotFound {
		row = models.MessageAnalysis{MessageID: messageID, NormalizedContent: normalizedContent}
		return s.db.Create(&row).Error
	} else if err != nil {
		return err
	}
	row.NormalizedContent = normalizedContent
	return s.db.Save(&row).Error
}

func jsonToStringSlice(j datatypes.JSON) []string {
	if len(j) == 0 {
		return nil
	}
	var out []string
	if err := jsonUnmarshal(j, &out); err != nil {
		return nil
	}
	return out
}

func stringSliceToJSON(v []string) datatypes.JSON {
	b, _ := jsonMarshal(v)
	return b
}
