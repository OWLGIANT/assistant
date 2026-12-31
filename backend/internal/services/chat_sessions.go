package services

import "encoding/json"

// ---------- 历史会话查询 ----------

// ListSessions 列出用户的历史会话。
func (s *ChatService) ListSessions(userID string) ([]map[string]interface{}, error) {
	if userID == "" {
		return []map[string]interface{}{}, nil
	}
	rows, err := s.store.ListChatSessions(userID, 50)
	if err != nil {
		return nil, err
	}
	items := make([]map[string]interface{}, 0, len(rows))
	for _, r := range rows {
		items = append(items, map[string]interface{}{
			"id": r.ID, "title": r.Title, "created_at": r.CreatedAt, "updated_at": r.UpdatedAt,
		})
	}
	return items, nil
}

// ListMessages 校验会话归属后返回可见消息。
func (s *ChatService) ListMessages(sessionID, userID string) ([]map[string]interface{}, error) {
	if userID == "" {
		return nil, errNotFound("会话不存在")
	}
	if _, err := s.store.GetChatSession(sessionID, userID); err != nil {
		return nil, errNotFound("会话不存在")
	}
	rows, err := s.store.ListVisibleChatMessages(sessionID, 200)
	if err != nil {
		return nil, err
	}
	items := make([]map[string]interface{}, 0, len(rows))
	for _, r := range rows {
		var citations []interface{}
		if len(r.Citations) > 0 {
			_ = json.Unmarshal(r.Citations, &citations)
		}
		items = append(items, map[string]interface{}{
			"id": r.ID, "role": r.Role, "content": r.Content,
			"created_at": r.CreatedAt, "citations": citations,
		})
	}
	return items, nil
}

func (s *ChatService) DeleteSession(sessionID, userID string) (bool, error) {
	if userID == "" {
		return false, errNotFound("会话不存在")
	}
	if err := s.closeChatRun(sessionID, userID); err != nil {
		return false, err
	}
	return s.store.DeleteChatSession(sessionID, userID)
}

// DeleteSessionsBatch 批量删除会话，只删除属于该用户的，返回实际删除数量。
func (s *ChatService) DeleteSessionsBatch(sessionIDs []string, userID string) (int64, error) {
	if userID == "" {
		return 0, nil
	}
	if len(sessionIDs) == 0 {
		return 0, nil
	}
	for _, sessionID := range sessionIDs {
		if err := s.closeChatRun(sessionID, userID); err != nil {
			return 0, err
		}
	}
	return s.store.DeleteChatSessionsBatch(sessionIDs, userID)
}

// 删除会话前停止对应用户的运行，避免暂停过期后重新写入孤立消息。
func (s *ChatService) closeChatRun(session, user string) error {
	for {
		value, ok := s.runs.Load(session)
		if !ok {
			return nil
		}
		run := value.(*chatRun)
		if run.user != user {
			return nil
		}
		if run.paused != nil {
			if s.runs.CompareAndDelete(session, run) {
				run.timer.Stop()
				return nil
			}
			continue
		}
		if run.id == "" {
			return busy()
		}
		run.cancel(errStop)
		<-run.done
	}
}
