// Package memory 提供记忆系统的核心功能：记忆重要性评分、记忆提取与持久化。
// 本文件实现记忆重要性评分逻辑，不访问数据库，不直接操作存储。
package memory

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/OWLGIANT/assistant/internal/config"
	"github.com/OWLGIANT/assistant/pkg/llm"
	"github.com/OWLGIANT/assistant/pkg/prompt"
)

// ---------- 数据结构定义 ----------

// ImportanceScore 记忆重要性评分结果
// 使用 prompt.DimensionScores 避免重复定义
type ImportanceScore struct {
	TotalScore      int                    // 总分 (0-100)
	Dimensions      prompt.DimensionScores // 各维度评分（引用 prompt 包的定义）
	ShouldPersist   bool                   // 是否应该持久化
	Reason          string                 // 评分理由
	ExtractedMemory string                 // 提取的记忆文本（可能是原文的精炼版）
}

// MemoryCandidate 候选记忆片段
type MemoryCandidate struct {
	Content   string    // 内容
	Role      string    // 角色 (user/assistant)
	Timestamp time.Time // 时间戳
	SessionID string    // 会话 ID
}

// Scorer 重要性评分器，负责评估对话片段的记忆价值
type Scorer struct {
	llmClient llm.Client
	cfg       *config.Settings
}

// ---------- 构造函数 ----------

// NewScorer 创建记忆重要性评分器
// 要求：llmClient 不能为 nil，cfg 中的阈值必须在合理范围内 (0-100)
func NewScorer(llmClient llm.Client, cfg *config.Settings) *Scorer {
	if llmClient == nil {
		panic("memory.NewScorer: llmClient 不能为 nil")
	}
	if cfg == nil {
		panic("memory.NewScorer: cfg 不能为 nil")
	}

	// 验证配置有效性
	if cfg.MemoryImportanceThreshold < 0 || cfg.MemoryImportanceThreshold > 100 {
		panic(fmt.Sprintf("memory.NewScorer: MemoryImportanceThreshold 超出范围 [0,100]: %d", cfg.MemoryImportanceThreshold))
	}

	return &Scorer{
		llmClient: llmClient,
		cfg:       cfg,
	}
}

// ---------- 核心评分函数 ----------

// ScoreMessage 对单条消息进行重要性评分
// 评分流程：规则快速筛选 -> LLM 深度评分 -> 阈值判断
// 失败时返回错误，由调用方决定降级策略（如跳过该消息或使用默认分数）
func (s *Scorer) ScoreMessage(ctx context.Context, candidate MemoryCandidate) (*ImportanceScore, error) {
	// 1. 规则快速筛选：过滤明显不重要的内容
	if !s.ruleBasedFilter(candidate) {
		return &ImportanceScore{
			TotalScore:      0,
			Dimensions:      prompt.DimensionScores{},
			ShouldPersist:   false,
			Reason:          "规则筛选：内容过短或为常见问候/确认词",
			ExtractedMemory: candidate.Content,
		}, nil
	}

	// 2. 构建 Prompt
	req := prompt.ImportanceScoringRequest{
		Role:    candidate.Role,
		Content: candidate.Content,
	}
	promptText := prompt.BuildImportanceScoringPrompt(req)

	// 3. 调用 LLM 评分
	response, err := s.llmClient.Complete(ctx, promptText, "")
	if err != nil {
		return nil, fmt.Errorf("调用 LLM 评分失败: %w", err)
	}

	// 4. 解析响应
	scoringResp, err := prompt.ParseImportanceScoringResponse(response.Content)
	if err != nil {
		return nil, fmt.Errorf("解析评分响应失败: %w", err)
	}

	// 5. 验证响应
	if err := scoringResp.Validate(); err != nil {
		return nil, fmt.Errorf("评分响应验证失败: %w", err)
	}

	// 6. 构建结果
	score := &ImportanceScore{
		TotalScore:      scoringResp.TotalScore,
		Dimensions:      scoringResp.Dimensions, // 直接使用 prompt.DimensionScores
		ShouldPersist:   ShouldPersist(scoringResp.TotalScore, s.cfg.MemoryImportanceThreshold),
		Reason:          scoringResp.Reason,
		ExtractedMemory: scoringResp.ExtractedMemory,
	}

	return score, nil
}

// ruleBasedFilter 规则快速筛选，过滤明显不重要的内容
// 返回 true 表示值得进一步评分，false 表示可以跳过
func (s *Scorer) ruleBasedFilter(candidate MemoryCandidate) bool {
	// 配置中禁用规则筛选时，全部通过
	if !s.cfg.EnableRuleBasedFiltering {
		return true
	}

	content := strings.TrimSpace(candidate.Content)

	// 1. 长度检查：过短的内容直接过滤
	if len(content) < s.cfg.MinMemoryCandidateLength {
		return false
	}

	// 2. 常见问候语模式
	greetings := []string{
		"你好", "您好", "hi", "hello", "嗨",
		"再见", "拜拜", "bye", "goodbye",
		"谢谢", "感谢", "thanks", "thank you",
	}
	contentLower := strings.ToLower(content)
	for _, greeting := range greetings {
		if contentLower == greeting || contentLower == greeting+"!" || contentLower == greeting+"。" {
			return false
		}
	}

	// 3. 常见确认词模式
	confirmations := []string{
		"好的", "好", "嗯", "ok", "okay", "收到",
		"明白了", "知道了", "了解", "懂了",
	}
	for _, confirm := range confirmations {
		if contentLower == confirm || contentLower == confirm+"!" || contentLower == confirm+"。" {
			return false
		}
	}

	// 4. 纯疑问词（无上下文的简单疑问）
	questions := []string{
		"什么", "为什么", "怎么", "哪里", "谁", "when", "what", "why", "how", "where", "who",
		"？", "?",
	}
	for _, q := range questions {
		if contentLower == q || contentLower == q+"?" || contentLower == q+"？" {
			return false
		}
	}

	// 通过所有筛选规则
	return true
}

// ExtractImportantMemories 从候选列表中批量提取重要记忆
// 过滤出值得持久化的记忆，按总分降序排序，限制最大返回数量
// 单个候选评分失败不阻断整体流程，会记录错误但继续处理其他候选
func (s *Scorer) ExtractImportantMemories(ctx context.Context, candidates []MemoryCandidate) ([]ImportanceScore, error) {
	if len(candidates) == 0 {
		return []ImportanceScore{}, nil
	}

	var importantMemories []ImportanceScore
	var lastError error

	// 逐个评分
	for _, candidate := range candidates {
		score, err := s.ScoreMessage(ctx, candidate)
		if err != nil {
			// 单个失败不阻断，记录最后一个错误供调用方参考
			lastError = err
			continue
		}

		// 只保留值得持久化的记忆
		if score.ShouldPersist {
			importantMemories = append(importantMemories, *score)
		}
	}

	// 如果全部失败，返回错误
	if len(importantMemories) == 0 && lastError != nil {
		return nil, fmt.Errorf("批量提取记忆失败，所有候选评分均失败: %w", lastError)
	}

	// 按总分降序排序
	sort.Slice(importantMemories, func(i, j int) bool {
		return importantMemories[i].TotalScore > importantMemories[j].TotalScore
	})

	// 限制最大返回数量
	maxMemories := s.cfg.MaxMemoriesPerSession
	if maxMemories > 0 && len(importantMemories) > maxMemories {
		importantMemories = importantMemories[:maxMemories]
	}

	return importantMemories, nil
}

// ---------- 工具函数 ----------

// ShouldPersist 判断给定的评分是否应该持久化
// 简单的阈值判断，可供外部直接调用
func ShouldPersist(totalScore, threshold int) bool {
	return totalScore >= threshold
}
