// Package memory 提供对话记忆管理功能。
// 本文件实现记忆巩固（Memory Consolidation）模块：
// 通过自动摘要、去重、压缩和淘汰机制，避免长期记忆爆炸，保持记忆库的可管理性和检索效率。
package memory

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/OWLGIANT/assistant/internal/config"
	"github.com/OWLGIANT/assistant/internal/models"
	"github.com/OWLGIANT/assistant/internal/store"
	"github.com/OWLGIANT/assistant/pkg/llm"
	"github.com/pgvector/pgvector-go"
)

// ---------- 核心结构体定义 ----------

// Consolidator 记忆巩固器，负责记忆的摘要、去重、压缩和淘汰。
// 通过多种策略保持记忆库的可管理性：
//   - 会话摘要：将长对话压缩为结构化摘要
//   - 去重合并：识别并合并重复的记忆
//   - 分层压缩：按时间分组压缩旧记忆
//   - 重要性评分：根据时间衰减和来源权重计算记忆价值
//   - 自动淘汰：清理低价值记忆
type Consolidator struct {
	store     *store.Store         // 数据存储（访问记忆、消息等）
	llmClient llm.Client           // LLM 客户端（用于摘要和去重判断）
	embClient *llm.EmbeddingClient // Embedding 客户端（用于向量化）
	cfg       *config.Settings     // 配置（记忆相关参数）
}

// CompactResult 压缩操作的统计结果。
type CompactResult struct {
	DeduplicatedCount int `json:"deduplicated_count"` // 去重合并的记忆数量
	ConsolidatedCount int `json:"consolidated_count"` // 时间压缩的记忆数量
	ArchivedCount     int `json:"archived_count"`     // 归档的记忆数量
	EvictedCount      int `json:"evicted_count"`      // 淘汰的记忆数量
	TotalBefore       int `json:"total_before"`       // 压缩前的记忆总数
	TotalAfter        int `json:"total_after"`        // 压缩后的记忆总数
}

// SessionSummary 会话摘要的结构化输出。
type SessionSummary struct {
	KeyFacts        []string `json:"key_facts"`         // 关键事实
	Decisions       []string `json:"decisions"`         // 决策记录
	UserPreferences []string `json:"user_preferences"`  // 用户偏好
	TechnicalDetails []string `json:"technical_details"` // 技术细节
}

// DeduplicationResult 去重判断的结果。
type DeduplicationResult struct {
	IsDuplicate bool   `json:"is_duplicate"` // 是否重复
	Reason      string `json:"reason"`       // 判断理由
}

// MemorySummary 多记忆压缩的结果。
type MemorySummary struct {
	Summary   string   `json:"summary"`    // 压缩后的摘要
	KeyPoints []string `json:"key_points"` // 关键要点
}


// ---------- 配置常量（默认值）----------

const (
	// 记忆数量阈值
	defaultMaxActiveMemories = 500 // 活跃记忆上限
	defaultArchiveDays       = 90  // 归档阈值天数
	defaultImportanceDecay   = 30  // 重要性衰减周期（天）

	// 相似度阈值
	defaultDeduplicateSimilarity = 0.9  // 去重相似度阈值
	defaultMinSimilarity         = 0.85 // 最低相似度

	// 时间分组
	defaultConsolidateInterval = 30 // 时间压缩间隔（天）

	// 来源权重（用于重要性评分）
	weightUserAsserted     = 1.0 // 用户明确声明的记忆
	weightSessionSummary   = 0.8 // 会话摘要生成的记忆
	weightAssistantDerived = 0.5 // 助手推导的记忆
)

// ---------- 构造函数 ----------

// NewConsolidator 创建记忆巩固器实例。
// 注入 store、LLM 客户端、Embedding 客户端和配置。
func NewConsolidator(store *store.Store, cfg *config.Settings) (*Consolidator, error) {
	llmClient, err := llm.NewClient(cfg)
	if err != nil {
		return nil, fmt.Errorf("创建 LLM 客户端失败: %w", err)
	}

	return &Consolidator{
		store:     store,
		llmClient: llmClient,
		embClient: llm.NewEmbeddingClient(cfg),
		cfg:       cfg,
	}, nil
}

// ---------- 会话摘要 ----------

// SummarizeSession 生成会话摘要并存入长期记忆。
// 从会话的所有消息中提取关键事实、决策、偏好和技术细节，
// 将每个事实向量化后存入用户的长期记忆库。
//
// 流程：
//   1. 查询会话的所有消息（用户和助手消息）
//   2. 构建对话文本
//   3. 调用 LLM 生成结构化摘要（JSON 格式）
//   4. 解析摘要，提取各类事实
//   5. 将每个事实向量化并存入 user_memories
//   6. 标记来源：source_kind="session_summary"
//
// 降级策略：
//   - LLM 调用失败：返回错误（会话摘要依赖 LLM，无法降级）
//   - Embedding 失败：返回错误（记忆必须向量化才能检索）
func (c *Consolidator) SummarizeSession(ctx context.Context, sessionID, userID string) error {
	if sessionID == "" || userID == "" {
		return fmt.Errorf("sessionID 和 userID 不能为空")
	}

	// 1. 查询会话消息
	messages, err := c.fetchSessionMessages(ctx, sessionID)
	if err != nil {
		return fmt.Errorf("查询会话消息失败: %w", err)
	}

	if len(messages) == 0 {
		return nil // 没有消息，不需要摘要
	}

	// 2. 构建对话文本
	dialogueText := c.buildDialogueText(messages)

	// 3. 调用 LLM 生成摘要
	// TODO: 创建 prompt 模板文件 pkg/prompt/templates/memory_summarize_session.txt
	summary, err := c.generateSessionSummary(ctx, dialogueText)
	if err != nil {
		return fmt.Errorf("生成会话摘要失败: %w", err)
	}

	// 4. 存储摘要事实到长期记忆
	facts := c.extractFactsFromSummary(summary)
	for _, fact := range facts {
		if err := c.storeMemoryFact(ctx, userID, sessionID, fact, "session_summary"); err != nil {
			// 单个事实存储失败不阻断整体流程，记录日志继续
			fmt.Printf("存储摘要事实失败: %v\n", err)
		}
	}

	return nil
}

// fetchSessionMessages 查询会话的所有用户和助手消息。
func (c *Consolidator) fetchSessionMessages(ctx context.Context, sessionID string) ([]models.ChatMessage, error) {
	var messages []models.ChatMessage
	err := c.store.DB().Where("session_id = ? AND role IN ?", sessionID, []string{"user", "assistant"}).
		Order("id ASC").Find(&messages).Error
	if err != nil {
		return nil, err
	}
	return messages, nil
}

// buildDialogueText 将消息列表构建为对话文本。
func (c *Consolidator) buildDialogueText(messages []models.ChatMessage) string {
	var parts []string
	for _, msg := range messages {
		if msg.Content == "" {
			continue
		}
		role := "用户"
		if msg.Role == "assistant" {
			role = "助手"
		}
		parts = append(parts, fmt.Sprintf("%s: %s", role, msg.Content))
	}
	return strings.Join(parts, "\n")
}

// generateSessionSummary 调用 LLM 生成会话摘要。
// 返回结构化的摘要对象。
func (c *Consolidator) generateSessionSummary(ctx context.Context, dialogueText string) (*SessionSummary, error) {
	// 构建 prompt（简化版本，实际应使用模板文件）
	prompt := fmt.Sprintf(`分析以下对话，提取关键信息并输出 JSON 格式的摘要。

对话内容：
%s

请输出以下 JSON 结构（不要输出 Markdown 代码块）：
{
  "key_facts": ["事实1", "事实2"],
  "decisions": ["决策1"],
  "user_preferences": ["偏好1"],
  "technical_details": ["技术细节1"]
}

每个字段包含一个字符串数组。如果某类信息不存在，输出空数组。`, dialogueText)

	// 调用 LLM
	resp, err := c.llmClient.Complete(ctx, prompt, "你是一个专业的对话分析助手，擅长提取关键信息。")
	if err != nil {
		return nil, fmt.Errorf("LLM 调用失败: %w", err)
	}

	// 解析响应
	content := strings.TrimSpace(resp.Content)
	content = strings.TrimPrefix(content, "```json")
	content = strings.TrimPrefix(content, "```")
	content = strings.TrimSuffix(content, "```")
	content = strings.TrimSpace(content)

	var summary SessionSummary
	if err := json.Unmarshal([]byte(content), &summary); err != nil {
		return nil, fmt.Errorf("解析摘要 JSON 失败: %w", err)
	}

	return &summary, nil
}

// extractFactsFromSummary 从摘要中提取所有事实。
func (c *Consolidator) extractFactsFromSummary(summary *SessionSummary) []string {
	var facts []string
	facts = append(facts, summary.KeyFacts...)
	facts = append(facts, summary.Decisions...)
	facts = append(facts, summary.UserPreferences...)
	facts = append(facts, summary.TechnicalDetails...)
	return facts
}

// storeMemoryFact 将单个事实向量化并存储到记忆库。
func (c *Consolidator) storeMemoryFact(ctx context.Context, userID, sessionID, fact, sourceKind string) error {
	if !c.embClient.IsConfigured() {
		return fmt.Errorf("embedding 未配置")
	}

	// 向量化
	vector, err := c.embClient.Embed(ctx, fact)
	if err != nil {
		return fmt.Errorf("向量化失败: %w", err)
	}

	// 存储
	v := pgvector.NewVector(vector)
	_, err = c.store.AddUserMemory(userID, fact, "fact", sourceKind, sessionID, nil, &v)
	return err
}

// ---------- 记忆去重与合并 ----------

// DeduplicateMemories 检测并合并重复的记忆。
// 使用向量相似度 + LLM 判断的两阶段去重：
//   1. 向量相似度初筛（> similarityThreshold）
//   2. LLM 语义判断确认是否重复
//
// 返回去重合并的数量。
//
// 降级策略：
//   - LLM 调用失败：回退到纯向量相似度判断（阈值提高到 0.95）
func (c *Consolidator) DeduplicateMemories(ctx context.Context, userID string, similarityThreshold float64) (int, error) {
	if userID == "" {
		return 0, fmt.Errorf("userID 不能为空")
	}

	if similarityThreshold <= 0 {
		similarityThreshold = defaultDeduplicateSimilarity
	}

	// 1. 获取所有活跃记忆
	memories, err := c.store.ListUserMemoriesForAnalysis(userID, 1000)
	if err != nil {
		return 0, fmt.Errorf("获取记忆列表失败: %w", err)
	}

	if len(memories) < 2 {
		return 0, nil // 记忆太少，无需去重
	}

	deduplicatedCount := 0

	// 2. 两两比较，找出相似对
	for i := 0; i < len(memories); i++ {
		for j := i + 1; j < len(memories); j++ {
			mem1 := memories[i]
			mem2 := memories[j]

			// 计算相似度
			if mem1.Embedding == nil || mem2.Embedding == nil {
				continue
			}

			similarity := 1.0 - c.cosineDistance(mem1.Embedding.Slice(), mem2.Embedding.Slice())
			if similarity < similarityThreshold {
				continue
			}

			// 3. 使用 LLM 判断是否语义相同
			isDuplicate, err := c.checkDuplicateWithLLM(ctx, mem1.Content, mem2.Content)
			if err != nil {
				// LLM 失败，回退到高相似度阈值
				isDuplicate = similarity > 0.95
			}

			if !isDuplicate {
				continue
			}

			// 4. 合并记忆（保留更详细的版本）
			if err := c.mergeMemories(ctx, userID, mem1, mem2); err != nil {
				fmt.Printf("合并记忆失败: %v\n", err)
				continue
			}

			deduplicatedCount++
		}
	}

	return deduplicatedCount, nil
}

// cosineDistance 计算两个向量的余弦距离。
func (c *Consolidator) cosineDistance(a, b []float32) float64 {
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

// checkDuplicateWithLLM 使用 LLM 判断两条记忆是否语义相同。
func (c *Consolidator) checkDuplicateWithLLM(ctx context.Context, content1, content2 string) (bool, error) {
	// TODO: 创建 prompt 模板文件 pkg/prompt/templates/memory_deduplicate.txt
	prompt := fmt.Sprintf(`判断以下两条记忆是否语义相同（即表达相同的事实）。

记忆 1：%s
记忆 2：%s

请输出 JSON 格式的判断结果（不要输出 Markdown 代码块）：
{
  "is_duplicate": true,
  "reason": "两条记忆都表达了..."
}`, content1, content2)

	resp, err := c.llmClient.Complete(ctx, prompt, "你是一个语义分析专家。")
	if err != nil {
		return false, err
	}

	// 解析响应
	content := strings.TrimSpace(resp.Content)
	content = strings.TrimPrefix(content, "```json")
	content = strings.TrimPrefix(content, "```")
	content = strings.TrimSuffix(content, "```")
	content = strings.TrimSpace(content)

	var result DeduplicationResult
	if err := json.Unmarshal([]byte(content), &result); err != nil {
		return false, fmt.Errorf("解析去重判断失败: %w", err)
	}

	return result.IsDuplicate, nil
}

// mergeMemories 合并两条重复的记忆（保留更详细的版本）。
func (c *Consolidator) mergeMemories(ctx context.Context, userID string, mem1, mem2 *store.StoredUserMemory) error {
	// 保留内容更长的记忆（通常更详细）
	keepMem, replaceMem := mem1, mem2
	if len(mem2.Content) > len(mem1.Content) {
		keepMem, replaceMem = mem2, mem1
	}

	// 使用 ReplaceUserMemory 标记旧记忆为 superseded，插入新记忆
	_, err := c.store.ReplaceUserMemory(
		replaceMem.ID,
		userID,
		keepMem.Content,
		keepMem.MemoryType,
		keepMem.SourceSessionID,
		0, // source_message_id（会话摘要没有具体消息）
		keepMem.Embedding,
	)
	return err
}

// ---------- 分层压缩 ----------

// ConsolidateByTimeRange 对指定时间范围内的记忆进行分层压缩。
// 按时间分组（如按月），对每组记忆生成摘要，原始记忆标记为 archived。
//
// 流程：
//   1. 查询时间范围内的活跃记忆
//   2. 按时间间隔分组（如 30 天一组）
//   3. 对每组调用 LLM 生成摘要
//   4. 将摘要向量化并存储（source_kind="time_consolidation"）
//   5. 原始记忆标记为 retracted（复用 archived 语义）
//
// 返回压缩的记忆数量。
func (c *Consolidator) ConsolidateByTimeRange(ctx context.Context, userID string, startTime, endTime time.Time) (int, error) {
	if userID == "" {
		return 0, fmt.Errorf("userID 不能为空")
	}

	// 1. 查询时间范围内的记忆
	var memories []models.UserMemory
	err := c.store.DB().Where("user_id = ? AND status = ? AND created_at BETWEEN ? AND ?",
		userID, "active", startTime, endTime).
		Order("created_at ASC").Find(&memories).Error
	if err != nil {
		return 0, fmt.Errorf("查询记忆失败: %w", err)
	}

	if len(memories) == 0 {
		return 0, nil
	}

	// 2. 按时间分组
	groups := c.groupMemoriesByTime(memories, defaultConsolidateInterval)

	consolidatedCount := 0

	// 3. 对每组生成摘要并存储
	for _, group := range groups {
		if len(group) < 2 {
			continue // 单条记忆无需压缩
		}

		// 生成摘要
		summary, err := c.generateMemorySummary(ctx, group)
		if err != nil {
			fmt.Printf("生成记忆摘要失败: %v\n", err)
			continue
		}

		// 存储摘要
		if err := c.storeMemoryFact(ctx, userID, "", summary.Summary, "time_consolidation"); err != nil {
			fmt.Printf("存储压缩摘要失败: %v\n", err)
			continue
		}

		// 标记原始记忆为 archived（使用 retracted 状态）
		for _, mem := range group {
			if _, err := c.store.ForgetUserMemory(mem.ID, userID); err != nil {
				fmt.Printf("归档记忆失败: %v\n", err)
			} else {
				consolidatedCount++
			}
		}
	}

	return consolidatedCount, nil
}

// groupMemoriesByTime 按时间间隔分组记忆。
func (c *Consolidator) groupMemoriesByTime(memories []models.UserMemory, intervalDays int) [][]models.UserMemory {
	if len(memories) == 0 {
		return nil
	}

	var groups [][]models.UserMemory
	var currentGroup []models.UserMemory

	baseTime := memories[0].CreatedAt
	for _, mem := range memories {
		daysDiff := int(mem.CreatedAt.Sub(baseTime).Hours() / 24)
		if daysDiff >= intervalDays && len(currentGroup) > 0 {
			// 开始新组
			groups = append(groups, currentGroup)
			currentGroup = []models.UserMemory{mem}
			baseTime = mem.CreatedAt
		} else {
			currentGroup = append(currentGroup, mem)
		}
	}

	if len(currentGroup) > 0 {
		groups = append(groups, currentGroup)
	}

	return groups
}

// generateMemorySummary 对多条记忆生成压缩摘要。
func (c *Consolidator) generateMemorySummary(ctx context.Context, memories []models.UserMemory) (*MemorySummary, error) {
	// 构建记忆列表文本
	var parts []string
	for i, mem := range memories {
		parts = append(parts, fmt.Sprintf("%d. %s", i+1, mem.Content))
	}
	memoriesText := strings.Join(parts, "\n")

	// TODO: 创建 prompt 模板文件 pkg/prompt/templates/memory_consolidate.txt
	prompt := fmt.Sprintf(`将以下多条记忆压缩为一条摘要，保留关键信息。

记忆列表：
%s

请输出 JSON 格式的压缩结果（不要输出 Markdown 代码块）：
{
  "summary": "压缩后的摘要文本",
  "key_points": ["要点1", "要点2"]
}`, memoriesText)

	resp, err := c.llmClient.Complete(ctx, prompt, "你是一个信息压缩专家。")
	if err != nil {
		return nil, fmt.Errorf("LLM 调用失败: %w", err)
	}

	// 解析响应
	content := strings.TrimSpace(resp.Content)
	content = strings.TrimPrefix(content, "```json")
	content = strings.TrimPrefix(content, "```")
	content = strings.TrimSuffix(content, "```")
	content = strings.TrimSpace(content)

	var summary MemorySummary
	if err := json.Unmarshal([]byte(content), &summary); err != nil {
		return nil, fmt.Errorf("解析摘要 JSON 失败: %w", err)
	}

	return &summary, nil
}

// ---------- 重要性评分与淘汰 ----------

// CalculateImportanceScore 计算记忆的重要性得分。
// 评分公式：score = base_score * time_decay * source_weight
//
// 参数：
//   - memory: 记忆对象
//   - now: 当前时间（用于计算时间衰减）
//
// 评分维度：
//   - 时间衰减：创建时间越久，权重越低（指数衰减）
//   - 来源权重：user_asserted > session_summary > assistant_derived
//
// 返回值在 [0, 1] 区间。
func (c *Consolidator) CalculateImportanceScore(memory *store.StoredUserMemory, now time.Time) float64 {
	// 1. 基础分数（可扩展为 LLM 评估）
	baseScore := 1.0

	// 2. 时间衰减（指数衰减）
	// 创建时间通过 models.UserMemory 获取（这里简化处理，假设有 CreatedAt）
	// 实际应从数据库重新查询或扩展 StoredUserMemory 结构
	daysSinceCreation := 30.0 // 默认值（实际需要查询创建时间）
	timeDecay := math.Exp(-daysSinceCreation / float64(defaultImportanceDecay))

	// 3. 来源权重
	sourceWeight := c.getSourceWeight(memory.SourceKind)

	// 4. 计算最终得分
	score := baseScore * timeDecay * sourceWeight

	return score
}

// getSourceWeight 获取来源权重。
func (c *Consolidator) getSourceWeight(sourceKind string) float64 {
	switch sourceKind {
	case "user_asserted":
		return weightUserAsserted
	case "session_summary":
		return weightSessionSummary
	case "assistant_derived":
		return weightAssistantDerived
	default:
		return 0.5
	}
}

// ScoreAndEvict 对用户的所有活跃记忆进行评分，淘汰低价值记忆。
// 保留 top targetCount 条记忆，其余标记为 retracted。
//
// 返回淘汰的数量。
func (c *Consolidator) ScoreAndEvict(ctx context.Context, userID string, targetCount int) (int, error) {
	if userID == "" {
		return 0, fmt.Errorf("userID 不能为空")
	}

	if targetCount <= 0 {
		targetCount = defaultMaxActiveMemories
	}

	// 1. 获取所有活跃记忆
	memories, err := c.store.ListUserMemoriesForAnalysis(userID, 10000)
	if err != nil {
		return 0, fmt.Errorf("获取记忆列表失败: %w", err)
	}

	if len(memories) <= targetCount {
		return 0, nil // 未超限，无需淘汰
	}

	// 2. 计算每条记忆的重要性得分
	now := time.Now()
	type scoredMemory struct {
		memory *store.StoredUserMemory
		score  float64
	}

	scored := make([]scoredMemory, len(memories))
	for i, mem := range memories {
		scored[i] = scoredMemory{
			memory: mem,
			score:  c.CalculateImportanceScore(mem, now),
		}
	}

	// 3. 按得分排序（降序）
	sort.Slice(scored, func(i, j int) bool {
		return scored[i].score > scored[j].score
	})

	// 4. 淘汰得分最低的记忆
	evictedCount := 0
	for i := targetCount; i < len(scored); i++ {
		mem := scored[i].memory
		if _, err := c.store.ForgetUserMemory(mem.ID, userID); err != nil {
			fmt.Printf("淘汰记忆失败: %v\n", err)
		} else {
			evictedCount++
		}
	}

	return evictedCount, nil
}

// ---------- 记忆归档 ----------

// ArchiveOldMemories 归档超过时间阈值且访问频率低的记忆。
// 将旧记忆标记为 retracted（复用作为 archived 语义）。
//
// 条件：
//   - 创建时间 > dayThreshold 天前
//   - 访问频率低（当前简化处理，未实现访问追踪）
//
// 返回归档的数量。
func (c *Consolidator) ArchiveOldMemories(ctx context.Context, userID string, dayThreshold int) (int, error) {
	if userID == "" {
		return 0, fmt.Errorf("userID 不能为空")
	}

	if dayThreshold <= 0 {
		dayThreshold = defaultArchiveDays
	}

	// 计算时间阈值
	thresholdTime := time.Now().AddDate(0, 0, -dayThreshold)

	// 查询旧记忆
	var oldMemories []models.UserMemory
	err := c.store.DB().Where("user_id = ? AND status = ? AND created_at < ?",
		userID, "active", thresholdTime).Find(&oldMemories).Error
	if err != nil {
		return 0, fmt.Errorf("查询旧记忆失败: %w", err)
	}

	// 归档记忆
	archivedCount := 0
	for _, mem := range oldMemories {
		if _, err := c.store.ForgetUserMemory(mem.ID, userID); err != nil {
			fmt.Printf("归档记忆失败: %v\n", err)
		} else {
			archivedCount++
		}
	}

	return archivedCount, nil
}

// ---------- 完整压缩流程 ----------

// CompactUserMemories 执行完整的记忆压缩流程。
// 组合多种压缩策略：去重 → 时间压缩 → 归档 → 淘汰（如仍超限）。
//
// 流程：
//   1. 执行去重（DeduplicateMemories）
//   2. 执行时间压缩（ConsolidateByTimeRange，压缩 30 天前的记忆）
//   3. 执行归档（ArchiveOldMemories，归档 90 天前的记忆）
//   4. 如果记忆数仍超限，执行淘汰（ScoreAndEvict）
//
// 返回压缩统计结果。
func (c *Consolidator) CompactUserMemories(ctx context.Context, userID string) (*CompactResult, error) {
	if userID == "" {
		return nil, fmt.Errorf("userID 不能为空")
	}

	// 记录压缩前的总数
	memsBefore, err := c.store.ListUserMemoriesForAnalysis(userID, 10000)
	if err != nil {
		return nil, fmt.Errorf("获取记忆列表失败: %w", err)
	}
	totalBefore := len(memsBefore)

	result := &CompactResult{
		TotalBefore: totalBefore,
	}

	// 1. 去重
	deduplicatedCount, err := c.DeduplicateMemories(ctx, userID, c.cfg.MemoryDedupeSimilarity)
	if err != nil {
		fmt.Printf("去重失败: %v\n", err)
	}
	result.DeduplicatedCount = deduplicatedCount

	// 2. 时间压缩（压缩 30 天前的记忆）
	endTime := time.Now().AddDate(0, 0, -defaultConsolidateInterval)
	startTime := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC) // 从最早开始
	consolidatedCount, err := c.ConsolidateByTimeRange(ctx, userID, startTime, endTime)
	if err != nil {
		fmt.Printf("时间压缩失败: %v\n", err)
	}
	result.ConsolidatedCount = consolidatedCount

	// 3. 归档旧记忆（90 天前）
	archivedCount, err := c.ArchiveOldMemories(ctx, userID, defaultArchiveDays)
	if err != nil {
		fmt.Printf("归档失败: %v\n", err)
	}
	result.ArchivedCount = archivedCount

	// 4. 检查是否仍超限，执行淘汰
	memsAfterConsolidate, err := c.store.ListUserMemoriesForAnalysis(userID, 10000)
	if err != nil {
		return nil, fmt.Errorf("获取记忆列表失败: %w", err)
	}

	if len(memsAfterConsolidate) > defaultMaxActiveMemories {
		evictedCount, err := c.ScoreAndEvict(ctx, userID, defaultMaxActiveMemories)
		if err != nil {
			fmt.Printf("淘汰失败: %v\n", err)
		}
		result.EvictedCount = evictedCount
	}

	// 记录压缩后的总数
	memsAfter, err := c.store.ListUserMemoriesForAnalysis(userID, 10000)
	if err != nil {
		return nil, fmt.Errorf("获取记忆列表失败: %w", err)
	}
	result.TotalAfter = len(memsAfter)

	return result, nil
}

// ---------- 辅助函数 ----------

// extractKeyFacts 从对话消息中提取可能的关键事实（预处理）。
// 简化版本，实际可扩展为更复杂的启发式规则。
func (c *Consolidator) extractKeyFacts(messages []models.ChatMessage) []string {
	var facts []string
	for _, msg := range messages {
		if msg.Role != "user" {
			continue
		}
		// 简单规则：用户消息中包含"我"、"记住"等关键词
		content := msg.Content
		if strings.Contains(content, "我") || strings.Contains(content, "记住") {
			facts = append(facts, content)
		}
	}
	return facts
}

// isMemoryOutdated 使用 LLM 判断记忆是否过时（可选，高级功能）。
// 当前未实现，预留接口。
func (c *Consolidator) isMemoryOutdated(ctx context.Context, memory *store.StoredUserMemory) bool {
	// TODO: 实现 LLM 判断记忆是否过时的逻辑
	// 例如：判断技术信息是否已过期、事实是否被新信息取代等
	return false
}
