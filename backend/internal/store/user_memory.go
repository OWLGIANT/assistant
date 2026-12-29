package store

import (
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/OWLGIANT/assistant/internal/models"
	"github.com/pgvector/pgvector-go"
	"gorm.io/gorm"
)

// UserMemoryStoreMixin 用户长期记忆读写；所有更新和召回强制 user_id 条件。
type UserMemoryStoreMixin struct{}

// StoredUserMemory 供分析器和提示词使用的记忆条目。
type StoredUserMemory struct {
	ID              int64            `json:"id"`
	Content         string           `json:"content"`
	MemoryType      string           `json:"memory_type"`
	Status          string           `json:"status"`
	SourceKind      string           `json:"source_kind"`
	SourceSessionID string           `json:"source_session_id"`
	SourceMessageID *int64           `json:"source_message_id"`
	Similarity      float64          `json:"similarity"`
	Embedding       *pgvector.Vector `json:"-"`
}

func storedMemory(row *models.UserMemory, similarity float64) *StoredUserMemory {
	return &StoredUserMemory{
		ID:              row.ID,
		Content:         row.Content,
		MemoryType:      row.MemoryType,
		Status:          row.Status,
		SourceKind:      row.SourceKind,
		SourceSessionID: row.SourceSessionID,
		SourceMessageID: row.SourceMessageID,
		Similarity:      similarity,
		Embedding:       row.Embedding,
	}
}

// ListUserMemoriesForAnalysis 提供当前用户尚未失效的记忆。
func (s *Store) ListUserMemoriesForAnalysis(userID string, limit int) ([]*StoredUserMemory, error) {
	if limit <= 0 {
		limit = 50
	}
	var rows []models.UserMemory
	err := s.db.Where("user_id = ? AND status IN ?", userID, []string{"active", "tentative"}).
		Order("updated_at DESC, id DESC").Limit(limit).Find(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]*StoredUserMemory, 0, len(rows))
	for i := range rows {
		out = append(out, storedMemory(&rows[i], 0))
	}
	return out, nil
}

// AddUserMemory 新增记忆；助手推导强制 tentative，用户来源默认 active。
func (s *Store) AddUserMemory(userID, content, memoryType, sourceKind, sourceSessionID string, sourceMessageID *int64, embedding *pgvector.Vector) (*StoredUserMemory, error) {
	// 验证并清理 UTF-8：移除非法字节序列
	content = sanitizeUTF8(content)

	status := "active"
	if sourceKind == "assistant_derived" {
		status = "tentative"
	}
	row := &models.UserMemory{
		UserID:          userID,
		Content:         content,
		MemoryType:      memoryType,
		Status:          status,
		SourceKind:      sourceKind,
		SourceSessionID: sourceSessionID,
		SourceMessageID: sourceMessageID,
		Embedding:       embedding,
	}
	if err := s.db.Create(row).Error; err != nil {
		return nil, err
	}
	return storedMemory(row, 0), nil
}

// UpdateUserMemory 按 ID + user_id 修改正文。
func (s *Store) UpdateUserMemory(memoryID int64, userID, content, memoryType string, embedding *pgvector.Vector, sourceSessionID *string, sourceMessageID *int64) (bool, error) {
	// 验证并清理 UTF-8
	content = sanitizeUTF8(content)

	values := map[string]interface{}{"content": content, "memory_type": memoryType, "updated_at": now()}
	if sourceSessionID != nil {
		values["source_session_id"] = *sourceSessionID
	}
	if sourceMessageID != nil {
		values["source_message_id"] = *sourceMessageID
	}
	if embedding != nil {
		values["embedding"] = embedding
	}
	result := s.db.Model(&models.UserMemory{}).Where("id = ? AND user_id = ?", memoryID, userID).Updates(values)
	return result.RowsAffected == 1, result.Error
}

// ReplaceUserMemory 同事务将旧记忆标为 superseded 并插入新记忆。
func (s *Store) ReplaceUserMemory(memoryID int64, userID, content, memoryType, sourceSessionID string, sourceMessageID int64, embedding *pgvector.Vector) (*StoredUserMemory, error) {
	// 验证并清理 UTF-8
	content = sanitizeUTF8(content)

	var created models.UserMemory
	err := s.db.Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&models.UserMemory{}).
			Where("id = ? AND user_id = ? AND status = ?", memoryID, userID, "active").
			Updates(map[string]interface{}{"status": "superseded", "updated_at": now()})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return gorm.ErrRecordNotFound
		}
		created = models.UserMemory{
			UserID:          userID,
			Content:         content,
			MemoryType:      memoryType,
			Status:          "active",
			SourceKind:      "user_asserted",
			SourceSessionID: sourceSessionID,
			SourceMessageID: &sourceMessageID,
			Embedding:       embedding,
		}
		return tx.Create(&created).Error
	})
	if err != nil {
		return nil, err
	}
	return storedMemory(&created, 0), nil
}

// ForgetUserMemory 按 ID + user_id 软失效。
func (s *Store) ForgetUserMemory(memoryID int64, userID string) (bool, error) {
	result := s.db.Model(&models.UserMemory{}).Where("id = ? AND user_id = ?", memoryID, userID).
		Updates(map[string]interface{}{"status": "retracted", "updated_at": now()})
	return result.RowsAffected == 1, result.Error
}

// SearchUserMemories 检索 active 记忆，余弦相似度低于 min_similarity 不返回。
func (s *Store) SearchUserMemories(userID string, queryEmbedding pgvector.Vector, topK int, minSimilarity float64) ([]*StoredUserMemory, error) {
	if topK <= 0 {
		return nil, nil
	}
	var rows []models.UserMemory
	var err error
	if s.IsPostgres() {
		err = s.db.Raw(
			`SELECT * FROM user_memories
			 WHERE user_id = ? AND status = 'active' AND embedding IS NOT NULL
			   AND (embedding <=> ?) <= ?
			 ORDER BY (embedding <=> ?) ASC, id DESC LIMIT ?`,
			userID, queryEmbedding, 1.0-minSimilarity, queryEmbedding, topK,
		).Scan(&rows).Error
	} else {
		err = s.db.Where("user_id = ? AND status = 'active' AND embedding IS NOT NULL", userID).Find(&rows).Error
	}
	if err != nil {
		return nil, err
	}
	out := make([]*StoredUserMemory, 0, len(rows))
	for i := range rows {
		if rows[i].Embedding == nil {
			continue
		}
		sim := 1.0 - cosineDistance(queryEmbedding.Slice(), rows[i].Embedding.Slice())
		if sim >= minSimilarity {
			out = append(out, storedMemory(&rows[i], sim))
		}
	}
	if s.IsPostgres() && len(out) > topK {
		out = out[:topK]
	}

	// 记录召回访问：访问计数是统计信息，更新失败不影响检索结果的正确性
	ids := make([]int64, 0, len(out))
	for _, m := range out {
		ids = append(ids, m.ID)
	}
	_ = s.TouchMemoriesAccess(ids)

	return out, nil
}

// FindSimilarUserMemory 查找 active 近似记忆用于新增去重。
func (s *Store) FindSimilarUserMemory(userID string, embedding pgvector.Vector, minSimilarity float64) (*StoredUserMemory, error) {
	rows, err := s.SearchUserMemories(userID, embedding, 1, minSimilarity)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return rows[0], nil
}

func cosineDistance(a, b []float32) float64 {
	if len(a) != len(b) {
		return 2.0
	}
	var dot, an, bn float64
	for i := range a {
		dot += float64(a[i]) * float64(b[i])
		an += float64(a[i]) * float64(a[i])
		bn += float64(b[i]) * float64(b[i])
	}
	if an == 0 || bn == 0 {
		return 2.0
	}
	return 1.0 - dot/(math.Sqrt(an)*math.Sqrt(bn))
}

// sanitizeUTF8 验证并清理字符串中的非法 UTF-8 字节序列
//
// 问题场景：
//   - 向量化服务截断文本时可能在多字节 UTF-8 字符中间切断
//   - LLM 返回损坏的 Unicode 转义序列
//   - 导致 PostgreSQL 拒绝写入（SQLSTATE 22021）
//
// 解决方案：
//  1. 检查字符串是否为合法 UTF-8
//  2. 如果非法，自动修复：替换非法字节为 � (U+FFFD)
//  3. 去除首尾空白（防止空白字符导致的问题）
//
// 示例：
//
//	输入: "我要详细\xe4\xb8"（损坏的 UTF-8，最后一个字符不完整）
//	输出: "我要详细�"（非法字节被替换为替换字符）
func sanitizeUTF8(s string) string {
	// 步骤 1: 去除首尾空白
	s = strings.TrimSpace(s)

	// 步骤 2: 检查是否为合法 UTF-8
	if utf8.ValidString(s) {
		return s // 合法字符串，直接返回
	}

	// 步骤 3: 自动修复非法 UTF-8
	// strings.ToValidUTF8 会将非法字节替换为替换字符 � (U+FFFD)
	// 这样可以保留大部分内容，只替换损坏部分
	return strings.ToValidUTF8(s, "�")
}

// ---------- 用户画像 ----------

// GetUserProfile 读取用户画像；不存在时返回 nil（不视为错误）。
func (s *Store) GetUserProfile(userID string) (*models.UserProfile, error) {
	var row models.UserProfile
	err := s.db.Where("user_id = ?", userID).First(&row).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &row, nil
}

// UpsertUserProfile 按 user_id 幂等保存用户画像。
func (s *Store) UpsertUserProfile(profile *models.UserProfile) error {
	profile.UpdatedAt = now()
	return s.db.Save(profile).Error
}

// ---------- 记忆统计 ----------

// GetMemoryStats 统计用户的记忆分布。
// total/active/this_week/by_type/by_source 均只统计未失效记忆（active + tentative）。
func (s *Store) GetMemoryStats(userID string, weekStart time.Time) (map[string]interface{}, error) {
	type countRow struct {
		Key   string
		Count int64
	}

	var total, active, thisWeek int64
	// 每个统计独立构建查询：Count 是 finisher，复用同一条链会累积条件
	base := func() *gorm.DB {
		return s.db.Model(&models.UserMemory{}).
			Where("user_id = ? AND status IN ?", userID, []string{"active", "tentative"})
	}
	if err := base().Count(&total).Error; err != nil {
		return nil, err
	}
	if err := base().Where("status = ?", "active").Count(&active).Error; err != nil {
		return nil, err
	}
	if err := base().Where("created_at >= ?", weekStart).Count(&thisWeek).Error; err != nil {
		return nil, err
	}

	byType := make(map[string]int64)
	bySource := make(map[string]int64)

	var typeRows []countRow
	if err := base().Select("memory_type as key, COUNT(*) as count").Group("memory_type").Scan(&typeRows).Error; err != nil {
		return nil, err
	}
	for _, r := range typeRows {
		byType[r.Key] = r.Count
	}

	var sourceRows []countRow
	if err := base().Select("source_kind as key, COUNT(*) as count").Group("source_kind").Scan(&sourceRows).Error; err != nil {
		return nil, err
	}
	for _, r := range sourceRows {
		bySource[r.Key] = r.Count
	}

	return map[string]interface{}{
		"total":     total,
		"active":    active,
		"this_week": thisWeek,
		"by_type":   byType,
		"by_source": bySource,
	}, nil
}

// TouchMemoriesAccess 批量更新记忆的召回计数与最近访问时间。
func (s *Store) TouchMemoriesAccess(ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	return s.db.Model(&models.UserMemory{}).Where("id IN ?", ids).Updates(map[string]interface{}{
		"access_count":     gorm.Expr("access_count + 1"),
		"last_accessed_at": now(),
	}).Error
}

// ---------- 排序与分页 ----------

// memorySortColumns 排序字段白名单（列名 → SQL）。
var memorySortColumns = map[string]string{
	"created_at":  "created_at",
	"updated_at":  "updated_at",
	"content":     "content",
	"memory_type": "memory_type",
}

// ListUserMemoriesPage 分页列出用户记忆（管理界面用）。
// sortBy 只接受白名单列，order 只接受 asc/desc，杜绝注入。
func (s *Store) ListUserMemoriesPage(userID string, offset, limit int, sortBy, order, status string) ([]models.UserMemory, int64, error) {
	column, ok := memorySortColumns[sortBy]
	if !ok {
		column = "updated_at"
	}
	if order != "asc" {
		order = "desc"
	}
	query := s.db.Model(&models.UserMemory{}).Where("user_id = ?", userID)
	switch status {
	case "active", "tentative", "retracted", "superseded":
		query = query.Where("status = ?", status)
	default:
		// 未指定状态时展示未失效记忆。
		query = query.Where("status IN ?", []string{"active", "tentative"})
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []models.UserMemory
	err := query.Order(column + " " + order + ", id " + order).
		Offset(offset).Limit(limit).Find(&rows).Error
	return rows, total, err
}
