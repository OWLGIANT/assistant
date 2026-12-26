/*
文件职责：bm25.go - BM25 相关性打分算法
用途：基于词频和逆文档频率计算文档与查询的相关性得分

流程图：
┌─────────────────────────────────────────────────────────────┐
│                    bm25.go 核心流程                          │
├─────────────────────────────────────────────────────────────┤
│                                                              │
│  BM25Scores (批量计算文档得分)                               │
│                                                              │
│  输入示例:                                                    │
│    queryTokens      = ["x100", "pro"]                       │
│    documentsTokens  = [                                     │
│      "x100 pro 相机",                                        │
│      "x100 专业 拍照",                                       │
│      "相机 推荐"                                             │
│    ]                                                         │
│                                                              │
│  ┌────────────────────────────────────────────────────┐    │
│  │ 步骤 1: 预处理文档                                  │    │
│  │   文档切词:                                         │    │
│  │     doc[0] = ["x100", "pro", "相机"]     len=3     │    │
│  │     doc[1] = ["x100", "专业", "拍照"]    len=3     │    │
│  │     doc[2] = ["相机", "推荐"]            len=2     │    │
│  │   平均长度 = (3+3+2)/3 = 2.67                      │    │
│  └────────────────────────────────────────────────────┘    │
│                        ↓                                     │
│  ┌────────────────────────────────────────────────────┐    │
│  │ 步骤 2: 计算文档频率 (DF)                          │    │
│  │   统计每个词出现在多少文档中:                       │    │
│  │     "x100"  → 2 篇 (doc[0], doc[1])               │    │
│  │     "pro"   → 1 篇 (doc[0])                       │    │
│  │     "相机"  → 2 篇 (doc[0], doc[2])               │    │
│  └────────────────────────────────────────────────────┘    │
│                        ↓                                     │
│  ┌────────────────────────────────────────────────────┐    │
│  │ 步骤 3: 统计查询词频                                │    │
│  │   queryCounts = {x100: 1, pro: 1}                 │    │
│  └────────────────────────────────────────────────────┘    │
│                        ↓                                     │
│  ┌────────────────────────────────────────────────────┐    │
│  │ 步骤 4: 计算每篇文档的 BM25 得分                   │    │
│  │                                                     │    │
│  │   对于 doc[0] "x100 pro 相机":                     │    │
│  │                                                     │    │
│  │   词频统计: {x100:1, pro:1, 相机:1}                │    │
│  │                                                     │    │
│  │   对查询词 "x100":                                  │    │
│  │     • TF (词频) = 1                                │    │
│  │     • DF (文档频率) = 2                            │    │
│  │     • IDF = log(1 + (3-2+0.5)/(2+0.5))            │    │
│  │           = log(1 + 0.6) ≈ 0.47                   │    │
│  │     • 长度归一化 = 1 + 1.5*(1-0.75+0.75*3/2.67)   │    │
│  │                  ≈ 2.59                            │    │
│  │     • 贡献 = 0.47 * 1 * 2.5 / 2.59 ≈ 0.45        │    │
│  │                                                     │    │
│  │   对查询词 "pro":                                   │    │
│  │     • TF = 1, DF = 1                               │    │
│  │     • IDF = log(1 + (3-1+0.5)/(1+0.5)) ≈ 1.25    │    │
│  │     • 贡献 ≈ 1.21                                  │    │
│  │                                                     │    │
│  │   总分 = 0.45 + 1.21 = 1.66                       │    │
│  │                                                     │    │
│  │   doc[1] 类似计算 → 得分 0.45 (只有x100)          │    │
│  │   doc[2] 类似计算 → 得分 0.0  (无匹配)            │    │
│  └────────────────────────────────────────────────────┘    │
│                        ↓                                     │
│  输出: [1.66, 0.45, 0.0]                                   │
│                                                              │
└─────────────────────────────────────────────────────────────┘

BM25 算法说明：
公式: score = Σ IDF(qi) * (f(qi,D) * (k1+1)) / (f(qi,D) + k1*(1-b+b*|D|/avgdl))

参数含义:
- qi: 查询中的第 i 个词
- f(qi,D): 词 qi 在文档 D 中的频率
- |D|: 文档 D 的长度
- avgdl: 所有文档的平均长度
- k1: 词频饱和参数（默认 1.5）
- b: 长度归一化参数（默认 0.75）
- IDF: 逆文档频率，衡量词的稀有性

特点:
✓ 考虑词频：高频词得分高
✓ 考虑稀有性：罕见词权重大（IDF）
✓ 长度归一化：避免长文档占优
✓ 饱和效应：词频再高也不会无限增长
*/
package knowledge

import (
	"math"
	"strings"
)

// ========== 核心函数 ==========

// BM25Scores 批量计算多篇文档对查询的 BM25 相关性得分
//
// 用途：为检索结果排序，得分越高表示越相关
//   - SQLite 测试环境：内存计算 BM25
//   - PostgreSQL 生产环境：使用 ts_rank（性能更好）
//
// BM25 算法特点：
//   1. 词频敏感：查询词在文档中出现越多，得分越高
//   2. 稀有性奖励：罕见词（IDF 高）贡献更多得分
//   3. 长度归一化：短文档和长文档公平竞争
//   4. 饱和效应：词频达到一定程度后增长变缓（避免堆砌）
//
// 参数：
//   queryTokens     - 查询词列表（可重复，重复代表更重要）
//                     示例: ["x100", "pro"]
//   documentsTokens - 文档检索词字符串数组（空格分隔）
//                     示例: ["x100 pro 相机", "x100 专业"]
//
// 返回：
//   每篇文档的得分数组，索引对应输入文档
//
// 示例：
//   查询: ["x100", "pro"]
//   文档: ["x100 pro 相机", "x100 专业", "无关内容"]
//   结果: [1.66, 0.45, 0.0]
func BM25Scores(queryTokens []string, documentsTokens []string) []float64 {
	// ===== BM25 超参数 =====
	// k1: 词频饱和参数（1.2-2.0，默认 1.5）
	//     - 越大：词频影响越大
	//     - 越小：词频饱和越快
	// b: 长度归一化参数（0-1，默认 0.75）
	//     - 1.0: 完全归一化（长文档惩罚大）
	//     - 0.0: 不归一化（长文档占优）
	const k1, b = 1.5, 0.75

	// ===== 初始化结果数组 =====
	scores := make([]float64, len(documentsTokens))

	// ===== 边界情况检查 =====
	// 查询为空 或 文档集为空 → 全部得分为 0
	if len(queryTokens) == 0 || len(documentsTokens) == 0 {
		return scores
	}

	// ===== 步骤 1: 预处理文档 - 切词并统计长度 =====
	// tokenized[i] = 第 i 篇文档的词元数组
	// lengths[i]   = 第 i 篇文档的长度（词数）
	tokenized := make([][]string, len(documentsTokens))
	lengths := make([]float64, len(documentsTokens))
	var totalLen float64

	for i, doc := range documentsTokens {
		// 按空格切分文档
		tokenized[i] = strings.Fields(doc)
		// 记录长度
		lengths[i] = float64(len(tokenized[i]))
		// 累加总长度
		totalLen += lengths[i]
	}

	// 计算平均文档长度（用于长度归一化）
	averageLength := totalLen / float64(len(documentsTokens))

	// ===== 步骤 2: 计算文档频率 (Document Frequency, DF) =====
	// docFrequency[term] = 包含该词的文档数量
	// 用于计算 IDF（逆文档频率）
	docFrequency := make(map[string]int)

	for _, tokens := range tokenized {
		// 对每篇文档，用 seen 去重（一个词在一篇文档中只算一次）
		seen := make(map[string]struct{}, len(tokens))
		for _, t := range tokens {
			if _, ok := seen[t]; !ok {
				seen[t] = struct{}{}
				docFrequency[t]++ // 文档频率 +1
			}
		}
	}

	// ===== 步骤 3: 统计查询词频 =====
	// queryCounts[term] = 该词在查询中出现的次数
	// 重复查询词 → 更重要（得分权重更高）
	queryCounts := make(map[string]int)
	for _, t := range queryTokens {
		queryCounts[t]++
	}

	// ===== 步骤 4: 计算每篇文档的 BM25 得分 =====
	total := float64(len(documentsTokens)) // 文档总数（用于 IDF 计算）

	for i, tokens := range tokenized {
		// 4.1 统计当前文档的词频
		// counts[term] = 该词在当前文档中出现的次数
		counts := make(map[string]int, len(tokens))
		for _, t := range tokens {
			counts[t]++
		}

		// 4.2 累加每个查询词的贡献
		score := 0.0

		for token, queryFrequency := range queryCounts {
			// 获取词在文档中的频率
			frequency := counts[token]

			// 如果词不在文档中 → 跳过（贡献为 0）
			if frequency == 0 {
				continue
			}

			// 计算 IDF (Inverse Document Frequency)
			// 公式: log(1 + (N - df + 0.5) / (df + 0.5))
			// 其中：N = 文档总数, df = 包含该词的文档数
			// 意义：罕见词（df 小）→ IDF 大 → 权重高
			documentCount := docFrequency[token]
			inverseFrequency := math.Log(1.0 + (total-float64(documentCount)+0.5)/(float64(documentCount)+0.5))

			// 计算长度归一化分母
			// 公式: f + k1 * (1 - b + b * |D| / avgdl)
			// 意义：文档越长（相对平均长度）→ 分母越大 → 得分越低
			denominator := float64(frequency) + k1*(1.0-b+b*lengths[i]/averageLength)

			// 计算当前词的得分贡献
			// 公式: IDF * (f * (k1 + 1)) / denominator * queryFrequency
			// queryFrequency: 查询中的词频（重复查询词权重更高）
			score += inverseFrequency * float64(frequency) * (k1 + 1.0) / denominator * float64(queryFrequency)
		}

		// 4.3 记录当前文档的总得分
		scores[i] = score
	}

	// ===== 步骤 5: 返回得分数组 =====
	return scores
}
