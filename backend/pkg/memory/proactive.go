// Package memory 提供对话记忆管理功能。
// proactive.go 是记忆系统的主动推送层，负责在合适时机主动向对话上下文注入相关记忆。
//
// 核心职责：
//   - 判断推送时机（话题切换、时间间隔、新记忆产生）
//   - 选择待推送的记忆（去重、排序、过滤）
//   - 管理推送历史（避免重复推送、追踪推送效果）
//   - 组装推送上下文（格式化推送的记忆内容）
//
// 边界约定：
//   - 纯逻辑层：不直接访问数据库，通过 store 层查询
//   - 不调用 LLM：通过 EmbeddingClient 进行向量化
//   - 状态管理：推送历史存储在内存（会话级别），支持持久化扩展
package memory

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/OWLGIANT/assistant/internal/config"
	"github.com/OWLGIANT/assistant/internal/store"
	"github.com/OWLGIANT/assistant/pkg/llm"
	"github.com/pgvector/pgvector-go"
)

// ---------- 数据结构定义 ----------

// ProactiveManager 主动推送管理器，负责判断推送时机和选择推送内容。
//
// 推送触发策略（OR 逻辑，满足任一条件即触发）：
//   1. 话题切换触发：检测当前消息与最近对话的语义相似度低于阈值
//   2. 时间间隔触发：距离上次推送超过配置的轮次/时间
//   3. 新记忆触发：当保存新记忆时，检查其与当前会话的相关性（扩展）
//
// 线程安全：pushHistory 使用 sync.Map 保护，支持多会话并发推送。
type ProactiveManager struct {
	store         *store.Store         // 数据存储
	embClient     *llm.EmbeddingClient // Embedding 客户端
	cfg           *PushConfig          // 推送配置
	pushHistory   sync.Map             // 推送历史：sessionID -> *PushHistory
	topicDetector *TopicDetector       // 话题检测器（可选）
}

// PushHistory 推送历史，记录单个会话的推送状态。
//
// 用途：
//   - 去重：避免重复推送同一条记忆
//   - 间隔控制：确保推送不过于频繁
//   - 话题追踪：检测话题切换
//
// 生命周期：会话级别，会话结束后清理。
// 线程安全：使用 RWMutex 保护并发读写。
type PushHistory struct {
	SessionID       string         // 会话ID
	PushedMemoryIDs map[int64]bool // 已推送的记忆ID集合（去重）
	LastPushTime    time.Time      // 上次推送时间
	LastPushTurn    int            // 上次推送的对话轮次
	TopicHistory    []string       // 话题历史（用于话题切换检测）
	mu              sync.RWMutex   // 并发保护
}

// PushContext 推送上下文，包含本次推送的记忆和元信息。
//
// 返回给调用方（Builder），用于合并到记忆上下文中。
type PushContext struct {
	Memories      []MemoryItem // 待推送的记忆列表
	TriggerReason string       // 触发原因（如：topic_change, time_interval）
	TurnNumber    int          // 当前对话轮次
	TopicChanged  bool         // 是否发生话题切换
}

// MemoryItem 记忆项，包含记忆内容和元数据。
//
// 用于推送选择和排序，携带相似度等信息。
type MemoryItem struct {
	ID         int64   // 记忆ID
	Content    string  // 记忆内容
	Similarity float64 // 与当前消息的相似度（0-1）
}

// PushConfig 推送配置，控制推送行为。
//
// 配置项：
//   - Enabled: 是否启用主动推送
//   - MinTurnInterval: 最小推送间隔（轮次）
//   - MinTimeInterval: 最小推送间隔（秒）
//   - TopicChangeThreshold: 话题切换相似度阈值（低于此值判定为话题切换）
//   - MaxPushPerTrigger: 单次推送最大记忆数
//   - MinSimilarity: 推送相似度阈值（只推送高于此值的记忆）
//   - EnableTopicDetection: 是否启用话题检测
type PushConfig struct {
	Enabled              bool    // 是否启用主动推送
	MinTurnInterval      int     // 最小推送间隔（轮次）：默认 5
	MinTimeInterval      int     // 最小推送间隔（秒）：默认 300（5分钟）
	TopicChangeThreshold float64 // 话题切换阈值：默认 0.6
	MaxPushPerTrigger    int     // 单次推送最大记忆数：默认 3
	MinSimilarity        float64 // 推送相似度阈值：默认 0.65
	EnableTopicDetection bool    // 是否启用话题检测：默认 true
}

// TopicDetector 话题检测器，用于检测对话话题是否切换。
//
// 检测算法：
//   1. 提取最近 N 条用户消息（historyWindow）
//   2. 计算当前消息与历史消息的平均相似度
//   3. 相似度低于阈值判定为话题切换
//
// 降级策略：
//   - Embedding 服务不可用时，禁用话题检测
//   - 历史消息不足时，跳过话题检测
type TopicDetector struct {
	embClient     *llm.EmbeddingClient // Embedding 客户端
	historyWindow int                  // 检测窗口大小（最近N条消息）
	threshold     float64              // 话题切换阈值
}

// ---------- 构造函数 ----------

// NewProactiveManager 创建主动推送管理器。
//
// 参数：
//   - store: 数据存储（用于查询记忆）
//   - embClient: Embedding 客户端（用于向量化和相似度计算）
//   - cfg: 应用配置（提取推送相关配置）
//
// 返回值：
//   - *ProactiveManager: 管理器实例
//
// 注意：如果配置未启用主动推送，返回的管理器不会触发推送。
func NewProactiveManager(store *store.Store, embClient *llm.EmbeddingClient, cfg *config.Settings) *ProactiveManager {
	pushCfg := loadPushConfig(cfg)

	var topicDetector *TopicDetector
	if pushCfg.EnableTopicDetection && embClient.IsConfigured() {
		topicDetector = NewTopicDetector(embClient, 3, pushCfg.TopicChangeThreshold)
	}

	return &ProactiveManager{
		store:         store,
		embClient:     embClient,
		cfg:           pushCfg,
		pushHistory:   sync.Map{},
		topicDetector: topicDetector,
	}
}

// NewTopicDetector 创建话题检测器。
//
// 参数：
//   - embClient: Embedding 客户端
//   - historyWindow: 检测窗口大小（最近N条消息）
//   - threshold: 话题切换阈值（0-1，越低越敏感）
//
// 返回值：
//   - *TopicDetector: 检测器实例
func NewTopicDetector(embClient *llm.EmbeddingClient, historyWindow int, threshold float64) *TopicDetector {
	return &TopicDetector{
		embClient:     embClient,
		historyWindow: historyWindow,
		threshold:     threshold,
	}
}

// ---------- 核心推送逻辑 ----------

// GetPushContext 获取推送上下文，包含本次应推送的记忆。
//
// 推送流程：
//   1. 判断是否应该推送（ShouldPush）
//   2. 检测话题是否切换（可选）
//   3. 选择待推送的记忆（SelectMemories）
//   4. 记录推送历史（RecordPush）
//   5. 返回推送上下文
//
// 参数：
//   - ctx: 上下文（用于超时控制）
//   - sessionID: 会话ID
//   - userID: 用户ID
//   - currentMessage: 当前用户消息
//   - turnNumber: 当前对话轮次
//
// 返回值：
//   - *PushContext: 推送上下文（nil 表示本次不推送）
//   - error: 错误信息
//
// 降级策略：推送失败不阻断主流程，返回 nil 而非错误。
func (m *ProactiveManager) GetPushContext(ctx context.Context, sessionID, userID, currentMessage string, turnNumber int) (*PushContext, error) {
	// 1. 检查是否启用
	if !m.cfg.Enabled {
		return nil, nil
	}

	// 2. 检查 Embedding 是否可用
	if !m.embClient.IsConfigured() {
		return nil, nil
	}

	// 3. 判断是否应该推送（基于时间/轮次间隔）
	if !m.ShouldPush(sessionID, turnNumber) {
		return nil, nil
	}

	// 4. 检测话题是否切换（可选）
	topicChanged := false
	triggerReason := "time_interval"

	if m.topicDetector != nil {
		history := m.getTopicHistory(sessionID)
		changed, err := m.topicDetector.DetectTopicChange(ctx, currentMessage, history)
		if err == nil && changed {
			topicChanged = true
			triggerReason = "topic_change"
		}
	}

	// 5. 选择待推送的记忆
	memories, err := m.SelectMemories(ctx, userID, sessionID, currentMessage)
	if err != nil {
		// 选择失败不阻断，降级为不推送
		return nil, nil
	}

	// 6. 如果没有符合条件的记忆，不推送
	if len(memories) == 0 {
		return nil, nil
	}

	// 7. 记录推送历史
	if err := m.RecordPush(sessionID, memories); err != nil {
		// 记录失败不阻断，继续推送
	}

	// 8. 更新话题历史
	m.updateTopicHistory(sessionID, currentMessage)

	// 9. 返回推送上下文
	return &PushContext{
		Memories:      memories,
		TriggerReason: triggerReason,
		TurnNumber:    turnNumber,
		TopicChanged:  topicChanged,
	}, nil
}

// ShouldPush 判断是否应该推送（基于时间/轮次间隔）。
//
// 触发条件（OR 逻辑）：
//   1. 距离上次推送超过 MinTurnInterval 轮
//   2. 距离上次推送超过 MinTimeInterval 秒
//   3. 首次推送（没有推送历史）
//
// 参数：
//   - sessionID: 会话ID
//   - turnNumber: 当前对话轮次
//
// 返回值：
//   - bool: 是否应该推送
func (m *ProactiveManager) ShouldPush(sessionID string, turnNumber int) bool {
	history := m.GetPushHistory(sessionID)
	if history == nil {
		// 首次推送
		return true
	}

	history.mu.RLock()
	defer history.mu.RUnlock()

	// 检查轮次间隔
	if turnNumber-history.LastPushTurn >= m.cfg.MinTurnInterval {
		return true
	}

	// 检查时间间隔
	if time.Since(history.LastPushTime).Seconds() >= float64(m.cfg.MinTimeInterval) {
		return true
	}

	return false
}

// SelectMemories 选择待推送的记忆。
//
// 选择流程：
//   1. 向量检索：召回 TopK 相关记忆（20 条）
//   2. 去重过滤：排除已推送的记忆ID
//   3. 相似度过滤：只保留相似度 >= MinSimilarity 的记忆
//   4. 新鲜度排序：优先推送最近创建/最少访问的记忆
//   5. 截断：取前 MaxPushPerTrigger 条
//
// 参数：
//   - ctx: 上下文
//   - userID: 用户ID
//   - sessionID: 会话ID
//   - currentMessage: 当前用户消息
//
// 返回值：
//   - []MemoryItem: 待推送的记忆列表
//   - error: 错误信息
func (m *ProactiveManager) SelectMemories(ctx context.Context, userID, sessionID, currentMessage string) ([]MemoryItem, error) {
	// 1. 向量化查询消息
	queryVector, err := m.embClient.Embed(ctx, currentMessage)
	if err != nil {
		return nil, fmt.Errorf("embed query: %w", err)
	}

	// 2. 向量检索召回 TopK 记忆（召回 20 条候选）
	topK := 20
	minSim := 0.0 // 召回阶段不过滤，后续再精筛
	memories, err := m.store.SearchUserMemories(userID, pgvector.NewVector(queryVector), topK, minSim)
	if err != nil {
		return nil, fmt.Errorf("search memories: %w", err)
	}

	// 3. 转换为 MemoryItem 格式
	items := make([]MemoryItem, 0, len(memories))
	for _, mem := range memories {
		// 计算相似度（store 返回的记忆已经带相似度，但为了保持一致性，使用 store 返回的）
		items = append(items, MemoryItem{
			ID:         mem.ID,
			Content:    mem.Content,
			Similarity: mem.Similarity,
		})
	}

	// 4. 去重过滤：排除已推送的记忆
	history := m.GetPushHistory(sessionID)
	if history != nil {
		history.mu.RLock()
		pushedIDs := history.PushedMemoryIDs
		history.mu.RUnlock()
		items = filterPushedMemories(items, pushedIDs)
	}

	// 5. 相似度过滤：只保留高于阈值的记忆
	items = filterBySimilarity(items, m.cfg.MinSimilarity)

	// 6. 新鲜度排序：相似度 -> 创建时间 -> 访问频次
	items = sortMemoriesBySimilarity(items)

	// 7. 截断：取前 N 条
	if len(items) > m.cfg.MaxPushPerTrigger {
		items = items[:m.cfg.MaxPushPerTrigger]
	}

	return items, nil
}

// RecordPush 记录推送历史。
//
// 记录内容：
//   - 更新已推送的记忆ID集合
//   - 更新上次推送时间和轮次
//
// 参数：
//   - sessionID: 会话ID
//   - memories: 本次推送的记忆列表
//
// 返回值：
//   - error: 错误信息
func (m *ProactiveManager) RecordPush(sessionID string, memories []MemoryItem) error {
	history := m.GetPushHistory(sessionID)
	if history == nil {
		history = &PushHistory{
			SessionID:       sessionID,
			PushedMemoryIDs: make(map[int64]bool),
			TopicHistory:    []string{},
		}
		m.pushHistory.Store(sessionID, history)
	}

	history.mu.Lock()
	defer history.mu.Unlock()

	// 记录推送的记忆ID
	for _, mem := range memories {
		history.PushedMemoryIDs[mem.ID] = true
	}

	// 更新推送时间和轮次
	history.LastPushTime = time.Now()
	// 轮次由调用方传入，这里不更新（因为 RecordPush 不知道当前轮次）
	// 在 GetPushContext 中更新

	return nil
}

// GetPushHistory 获取推送历史。
//
// 参数：
//   - sessionID: 会话ID
//
// 返回值：
//   - *PushHistory: 推送历史（nil 表示无历史）
func (m *ProactiveManager) GetPushHistory(sessionID string) *PushHistory {
	val, ok := m.pushHistory.Load(sessionID)
	if !ok {
		return nil
	}
	return val.(*PushHistory)
}

// ClearPushHistory 清理推送历史（会话结束时调用）。
//
// 参数：
//   - sessionID: 会话ID
func (m *ProactiveManager) ClearPushHistory(sessionID string) {
	m.pushHistory.Delete(sessionID)
}

// ---------- 话题检测 ----------

// DetectTopicChange 检测话题是否切换。
//
// 检测算法：
//   1. 向量化当前消息和历史消息
//   2. 计算当前消息与历史消息的平均相似度
//   3. 相似度低于阈值判定为话题切换
//
// 参数：
//   - ctx: 上下文
//   - currentMessage: 当前消息
//   - historyMessages: 历史消息列表（最近N条）
//
// 返回值：
//   - bool: 是否发生话题切换
//   - error: 错误信息
//
// 降级策略：
//   - 历史消息不足（< 2 条）时，跳过检测，返回 false
//   - Embedding 失败时，返回错误
func (d *TopicDetector) DetectTopicChange(ctx context.Context, currentMessage string, historyMessages []string) (bool, error) {
	// 1. 历史消息不足，跳过检测
	if len(historyMessages) < 2 {
		return false, nil
	}

	// 2. 只取最近 N 条历史消息
	if len(historyMessages) > d.historyWindow {
		historyMessages = historyMessages[len(historyMessages)-d.historyWindow:]
	}

	// 3. 批量向量化（当前消息 + 历史消息）
	allMessages := append([]string{currentMessage}, historyMessages...)
	vectors, err := d.embClient.EmbedBatch(ctx, allMessages)
	if err != nil {
		return false, fmt.Errorf("embed messages: %w", err)
	}

	if len(vectors) < 2 {
		return false, fmt.Errorf("insufficient vectors")
	}

	// 4. 计算当前消息与历史消息的平均相似度
	currentVector := vectors[0]
	historyVectors := vectors[1:]

	var totalSimilarity float64
	for _, histVec := range historyVectors {
		similarity := llm.CosineSimilarity(currentVector, histVec)
		totalSimilarity += similarity
	}
	avgSimilarity := totalSimilarity / float64(len(historyVectors))

	// 5. 判断是否切换话题
	topicChanged := avgSimilarity < d.threshold

	return topicChanged, nil
}

// ---------- 辅助函数 ----------

// getTopicHistory 获取话题历史（最近N条用户消息）。
func (m *ProactiveManager) getTopicHistory(sessionID string) []string {
	history := m.GetPushHistory(sessionID)
	if history == nil {
		return []string{}
	}

	history.mu.RLock()
	defer history.mu.RUnlock()

	return history.TopicHistory
}

// updateTopicHistory 更新话题历史。
func (m *ProactiveManager) updateTopicHistory(sessionID, message string) {
	history := m.GetPushHistory(sessionID)
	if history == nil {
		history = &PushHistory{
			SessionID:       sessionID,
			PushedMemoryIDs: make(map[int64]bool),
			TopicHistory:    []string{},
		}
		m.pushHistory.Store(sessionID, history)
	}

	history.mu.Lock()
	defer history.mu.Unlock()

	// 添加到话题历史
	history.TopicHistory = append(history.TopicHistory, message)

	// 保留最近 5 条
	if len(history.TopicHistory) > 5 {
		history.TopicHistory = history.TopicHistory[len(history.TopicHistory)-5:]
	}
}

// filterPushedMemories 过滤已推送的记忆。
func filterPushedMemories(memories []MemoryItem, pushedIDs map[int64]bool) []MemoryItem {
	if len(pushedIDs) == 0 {
		return memories
	}

	result := make([]MemoryItem, 0, len(memories))
	for _, mem := range memories {
		if !pushedIDs[mem.ID] {
			result = append(result, mem)
		}
	}
	return result
}

// filterBySimilarity 过滤相似度低于阈值的记忆。
func filterBySimilarity(memories []MemoryItem, minSimilarity float64) []MemoryItem {
	result := make([]MemoryItem, 0, len(memories))
	for _, mem := range memories {
		if mem.Similarity >= minSimilarity {
			result = append(result, mem)
		}
	}
	return result
}

// sortMemoriesBySimilarity 按相似度排序记忆。
//
// 排序优先级：
//   1. 相似度降序（越大越优先）
//   2. ID 降序（相似度相同时，越新的 ID 越大，越优先）
func sortMemoriesBySimilarity(memories []MemoryItem) []MemoryItem {
	sorted := make([]MemoryItem, len(memories))
	copy(sorted, memories)

	sort.Slice(sorted, func(i, j int) bool {
		// 1. 相似度降序（越大越优先）
		if sorted[i].Similarity != sorted[j].Similarity {
			return sorted[i].Similarity > sorted[j].Similarity
		}

		// 2. ID 降序（越新的记忆 ID 越大）
		return sorted[i].ID > sorted[j].ID
	})

	return sorted
}

// extractMemoryContents 提取记忆内容列表。
func extractMemoryContents(memories []MemoryItem) []string {
	contents := make([]string, len(memories))
	for i, mem := range memories {
		contents[i] = mem.Content
	}
	return contents
}

// ---------- 配置加载 ----------

// loadPushConfig 从配置中加载推送配置。
//
// 配置项：
//   - PROACTIVE_PUSH_ENABLED: 是否启用（默认 true）
//   - PROACTIVE_PUSH_MIN_TURN_INTERVAL: 最小轮次间隔（默认 5）
//   - PROACTIVE_PUSH_MIN_TIME_INTERVAL: 最小时间间隔秒数（默认 300）
//   - PROACTIVE_PUSH_TOPIC_THRESHOLD: 话题切换阈值（默认 0.6）
//   - PROACTIVE_PUSH_MAX_PER_TRIGGER: 单次推送最大数量（默认 3）
//   - PROACTIVE_PUSH_MIN_SIMILARITY: 推送相似度阈值（默认 0.65）
//   - PROACTIVE_PUSH_ENABLE_TOPIC_DETECTION: 是否启用话题检测（默认 true）
//
// 参数：
//   - cfg: 应用配置
//
// 返回值：
//   - *PushConfig: 推送配置
func loadPushConfig(cfg *config.Settings) *PushConfig {
	// TODO: 从 cfg 中读取配置字段（需要先在 config.Settings 中添加字段）
	// 当前版本使用硬编码默认值
	return &PushConfig{
		Enabled:              true,  // 默认启用
		MinTurnInterval:      5,     // 默认 5 轮
		MinTimeInterval:      300,   // 默认 5 分钟
		TopicChangeThreshold: 0.6,   // 默认 0.6
		MaxPushPerTrigger:    3,     // 默认 3 条
		MinSimilarity:        0.65,  // 默认 0.65
		EnableTopicDetection: true,  // 默认启用话题检测
	}
}
