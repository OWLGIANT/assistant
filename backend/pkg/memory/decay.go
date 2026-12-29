// Package memory 提供记忆管理的纯逻辑计算：衰减、过滤、排序。
//
// 本包不访问数据库、不调用 LLM 客户端，所有函数均可单测。
// 记忆衰减基于 Ebbinghaus 遗忘曲线的指数衰减模型，让旧记忆和不重要的记忆降低权重。
package memory

import (
	"math"
	"sort"
	"time"

	"github.com/OWLGIANT/assistant/internal/models"
)

// ---------- 配置结构 ----------

// DecayConfig 记忆衰减配置参数。
//
// 控制时间衰减曲线与阈值过滤，所有参数均为正值且有合理默认值。
type DecayConfig struct {
	// TimeDecayHalfLife 时间衰减半衰期（天数），默认 30 天。
	//
	// 半衰期定义了记忆权重衰减到 50% 所需的时间。
	// 较短的半衰期使记忆更快失去权重（遗忘更快）。
	TimeDecayHalfLife float64

	// MinTimeDecayFactor 最小时间衰减因子，默认 0.1。
	//
	// 防止极老记忆的权重完全归零，保留最低权重下限。
	// 范围：(0, 1]，推荐 0.1 ~ 0.3。
	MinTimeDecayFactor float64

	// ImportanceWeight 重要性权重，当前阶段固定为 1.0。
	//
	// 未来扩展：可结合 access_count、importance_level 等字段动态计算。
	// 范围：[0, 1]。
	ImportanceWeight float64

	// MinFinalScore 最终得分阈值，默认 0.3。
	//
	// 低于此分数的记忆在召回结果中被过滤。
	// 范围：(0, 1]，推荐 0.2 ~ 0.5。
	MinFinalScore float64
}

// NewDefaultDecayConfig 返回默认的衰减配置。
//
// 默认参数平衡了记忆保留时长与召回质量：
//   - 半衰期 30 天，适合大多数个人助手场景
//   - 最小衰减因子 0.1，让极老记忆保留 10% 权重
//   - 重要性权重 1.0，当前阶段不参与计算
//   - 最终得分阈值 0.3，过滤掉低相关度的老记忆
func NewDefaultDecayConfig() *DecayConfig {
	return &DecayConfig{
		TimeDecayHalfLife:  30.0,
		MinTimeDecayFactor: 0.1,
		ImportanceWeight:   1.0,
		MinFinalScore:      0.3,
	}
}

// ---------- 数据结构 ----------

// MemoryWithDecay 带衰减信息的记忆结构，保留中间计算结果以便调试。
type MemoryWithDecay struct {
	// Memory 原始记忆对象
	Memory models.UserMemory

	// OriginalScore 原始相似度得分（向量检索结果）
	OriginalScore float64

	// AgeInDays 记忆年龄（天数）
	AgeInDays float64

	// TimeDecayFactor 时间衰减因子，范围 [MinTimeDecayFactor, 1.0]
	TimeDecayFactor float64

	// ImportanceFactor 重要性因子，当前阶段固定为 1.0
	ImportanceFactor float64

	// FinalScore 最终得分 = OriginalScore × TimeDecayFactor × ImportanceFactor
	FinalScore float64
}

// ---------- 核心计算 ----------

// CalculateTimeDecay 计算时间衰减因子，基于 Ebbinghaus 遗忘曲线。
//
// 使用指数衰减公式：
//   TimeDecayFactor = e^(-λ * age_days)
//   其中 λ = ln(2) / half_life_days
//
// 衰减因子的范围被限制在 [config.MinTimeDecayFactor, 1.0]，
// 防止极老记忆的权重完全归零。
//
// 参数：
//   - createdAt: 记忆创建时间
//   - now: 当前时间（用于计算年龄）
//   - config: 衰减配置
//
// 返回：
//   - 时间衰减因子，范围 [MinTimeDecayFactor, 1.0]
func CalculateTimeDecay(createdAt time.Time, now time.Time, config *DecayConfig) float64 {
	// 计算记忆年龄（天数）
	ageInDays := now.Sub(createdAt).Hours() / 24.0

	// 新记忆或未来时间（时钟漂移）不衰减
	if ageInDays <= 0 {
		return 1.0
	}

	// 计算衰减系数 λ = ln(2) / half_life
	// 在半衰期时，e^(-λ * half_life) = e^(-ln(2)) = 0.5
	lambda := math.Ln2 / config.TimeDecayHalfLife

	// 指数衰减：e^(-λ * age)
	decayFactor := math.Exp(-lambda * ageInDays)

	// 限制在 [MinTimeDecayFactor, 1.0] 范围内
	if decayFactor < config.MinTimeDecayFactor {
		decayFactor = config.MinTimeDecayFactor
	}

	return decayFactor
}

// CalculateImportanceFactor 计算重要性因子，当前阶段简化实现。
//
// 返回固定值 config.ImportanceWeight（默认 1.0），不影响最终得分。
//
// 未来扩展方向：
//   - 结合 access_count（访问频率）
//   - 结合 importance_level（显式标注的重要性）
//   - 结合 last_accessed_at（近期访问加权）
func CalculateImportanceFactor(config *DecayConfig) float64 {
	return config.ImportanceWeight
}

// ---------- 衰减应用 ----------

// ApplyDecay 对记忆列表应用衰减计算，返回带衰减信息的结果。
//
// 输入的 memories 和 scores 长度必须一致，每条记忆对应一个相似度得分。
// 函数计算每条记忆的时间衰减因子和重要性因子，乘以原始得分得到最终得分。
//
// 参数：
//   - memories: 原始记忆列表
//   - scores: 对应的相似度得分（向量检索结果）
//   - config: 衰减配置
//
// 返回：
//   - 带衰减信息的记忆列表，保留所有中间计算结果
//
// 降级策略：
//   - memories 和 scores 长度不一致时返回空列表
//   - 时间字段缺失（零值）时使用当前时间（衰减因子为 1.0）
func ApplyDecay(memories []models.UserMemory, scores []float64, config *DecayConfig) []MemoryWithDecay {
	// 长度不一致时返回空列表（防御性检查）
	if len(memories) != len(scores) {
		return []MemoryWithDecay{}
	}

	now := time.Now()
	results := make([]MemoryWithDecay, 0, len(memories))

	for i, memory := range memories {
		// 处理时间零值：使用当前时间（衰减因子为 1.0）
		createdAt := memory.CreatedAt
		if createdAt.IsZero() {
			createdAt = now
		}

		// 计算衰减因子
		timeDecay := CalculateTimeDecay(createdAt, now, config)
		importanceFactor := CalculateImportanceFactor(config)

		// 计算记忆年龄（用于调试）
		ageInDays := now.Sub(createdAt).Hours() / 24.0
		if ageInDays < 0 {
			ageInDays = 0
		}

		// 最终得分 = 原始得分 × 时间衰减 × 重要性因子
		originalScore := scores[i]
		finalScore := originalScore * timeDecay * importanceFactor

		results = append(results, MemoryWithDecay{
			Memory:           memory,
			OriginalScore:    originalScore,
			AgeInDays:        ageInDays,
			TimeDecayFactor:  timeDecay,
			ImportanceFactor: importanceFactor,
			FinalScore:       finalScore,
		})
	}

	return results
}

// ---------- 排序与过滤 ----------

// ReRankMemories 按最终得分（FinalScore）降序排序记忆列表。
//
// 重新排序后，高分记忆排在前面，低分记忆排在后面。
// 函数会修改输入切片的顺序。
func ReRankMemories(memories []MemoryWithDecay) []MemoryWithDecay {
	sort.SliceStable(memories, func(i, j int) bool {
		return memories[i].FinalScore > memories[j].FinalScore
	})
	return memories
}

// FilterByThreshold 过滤掉最终得分低于阈值的记忆。
//
// 参数：
//   - memories: 记忆列表（建议先调用 ReRankMemories 排序）
//   - threshold: 最终得分阈值（通常使用 config.MinFinalScore）
//
// 返回：
//   - 得分 >= threshold 的记忆列表
func FilterByThreshold(memories []MemoryWithDecay, threshold float64) []MemoryWithDecay {
	filtered := make([]MemoryWithDecay, 0, len(memories))
	for _, mem := range memories {
		if mem.FinalScore >= threshold {
			filtered = append(filtered, mem)
		}
	}
	return filtered
}
