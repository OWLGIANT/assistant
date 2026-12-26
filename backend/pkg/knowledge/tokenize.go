/*
Package knowledge 提供知识库文本处理的核心功能

文件职责：tokenize.go - 文本分词与标准化
用途：将文本转换为可检索的词元（token），用于入库时的全文检索索引构建

流程图：
┌─────────────────────────────────────────────────────────────┐
│                    tokenize.go 核心流程                      │
├─────────────────────────────────────────────────────────────┤
│                                                              │
│  1. TokenizeKeywordText (入库分词)                           │
│     输入: "X100-PRO 专业相机 怎么样"                          │
│       ↓                                                      │
│     规范化:                                                   │
│       • 转小写: "x100-pro 专业相机 怎么样"                    │
│       • 连接符→下划线: "x100_pro 专业相机 怎么样"             │
│       • 移除疑问词: "x100_pro 专业相机"                       │
│       ↓                                                      │
│     提取 Latin 词元:                                          │
│       • 正则匹配: ["x100_pro"]                               │
│       ↓                                                      │
│     提取 CJK 双字词:                                          │
│       • "专业" "业相" "相机"                                  │
│       ↓                                                      │
│     输出: ["x100_pro", "专业", "业相", "相机"]               │
│                                                              │
│  2. NormalizeEntity (实体标准化)                             │
│     输入: " X100-PRO!! "                                     │
│       ↓                                                      │
│     处理:                                                     │
│       • 去空白、转小写: "x100-pro!!"                          │
│       • 连接符→下划线: "x100_pro!!"                           │
│       • 移除标点: "x100_pro"                                  │
│       • 长度截断(128字符)                                     │
│       ↓                                                      │
│     输出: "x100_pro"                                         │
│                                                              │
└─────────────────────────────────────────────────────────────┘

设计原则：
1. 机械规则：基于正则和固定规则，不依赖外部服务
2. 可重现性：同样的输入永远产生同样的输出
3. 保留重复：BM25 需要词频信息，不去重
4. 双字分词：中文采用 bigram（双字）切分，平衡覆盖率与精度
*/
package knowledge

import (
	"regexp"
	"strings"
)

// ========== 正则表达式定义 ==========

// latinTokenRe 匹配 Latin/数字词元（允许下划线）
// 示例：匹配 "x100", "x100_pro", "api_v2" 等
var latinTokenRe = regexp.MustCompile(`[a-z0-9][a-z0-9_]*`)

// cjkRunRe 匹配 CJK 统一表意文字区段（中日韩汉字）
// Unicode 范围：
//   U+3400..U+4DBF  CJK 扩展 A
//   U+4E00..U+9FFF  CJK 基本区
var cjkRunRe = regexp.MustCompile("[\u3400-\u4dbf\u4e00-\u9fff]+")

// connectorRe 匹配型号中的连接符
// 匹配：- . / : +（会被统一替换为下划线）
var connectorRe = regexp.MustCompile(`[-./:+]+`)

// entityCleanRe 匹配需要清除的标点和空白符号
// 包含中英文标点、括号、引号等
var entityCleanRe = regexp.MustCompile(`[\s，。；：、！？!?.,;:()（）\[\]【】《》"'""'']+`)

// queryFillerPhrases 高频疑问/礼貌用语停用词表
// 只移除这些明确的无意义词，避免误删业务术语
var queryFillerPhrases = []string{
	"请问一下", "请问", "怎么样", "为什么", "多少", "哪里", "如何", "怎么",
	"什么", "可以", "需要", "一下", "我们", "你们", "这个", "那个", "是否",
}

// ========== 核心函数 ==========

// TokenizeKeywordText 将文本分词为可检索的关键词列表
//
// 用途：生成写入全文检索索引的词元，用于 BM25 和覆盖率计算
// 特点：保留重复词（词频对 BM25 很重要）
//
// 处理流程：
//  1. 文本规范化（转小写、统一连接符、移除停用词）
//  2. 提取 Latin/数字词元（完整单词）
//  3. 提取 CJK 双字词（bigram）
//
// 示例：
//   输入: "X100-PRO 专业相机怎么样"
//   输出: ["x100_pro", "专业", "业相", "相机"]
func TokenizeKeywordText(text string) []string {
	// ===== 步骤 1: 文本规范化 =====
	// 1.1 转小写（统一大小写，避免重复）
	normalized := strings.ToLower(text)

	// 1.2 连接符统一为下划线
	// X100-PRO → x100_pro
	// API/v2   → api_v2
	normalized = connectorRe.ReplaceAllString(normalized, "_")

	// 1.3 移除高频疑问/礼貌用语
	// "怎么样" → " "（替换为空格，避免词粘连）
	for _, phrase := range queryFillerPhrases {
		normalized = strings.ReplaceAll(normalized, phrase, " ")
	}

	// ===== 步骤 2: 提取词元 =====
	var tokens []string

	// 2.1 提取 Latin/数字词元
	// 匹配模式：字母/数字开头，后跟字母/数字/下划线
	// 示例："x100_pro" "api" "v2"
	tokens = append(tokens, latinTokenRe.FindAllString(normalized, -1)...)

	// 2.2 提取 CJK（中文）词元
	// 策略：bigram（双字分词）
	for _, run := range cjkRunRe.FindAllString(normalized, -1) {
		runes := []rune(run) // 转为 rune 数组以正确处理多字节字符

		// 情况 A：恰好 2 个字 → 直接作为一个词
		// 示例："相机" → ["相机"]
		if len(runes) == 2 {
			tokens = append(tokens, run)
		} else if len(runes) > 2 {
			// 情况 B：3 个字及以上 → 滑动窗口切分
			// 示例："专业相机" → ["专业", "业相", "相机"]
			for i := 0; i < len(runes)-1; i++ {
				tokens = append(tokens, string(runes[i:i+2]))
			}
		}
		// 注意：单字被忽略（太短，噪音大）
	}

	// ===== 步骤 3: 返回结果 =====
	// 不去重：重复词承担 BM25 词频权重
	return tokens
}

// NormalizeEntity 统一实体字符串的格式
//
// 用途：标准化实体值（型号、标签等），用于精确匹配和去重
// 与 TokenizeKeywordText 的区别：
//   - TokenizeKeywordText: 分词，输出多个词元
//   - NormalizeEntity: 标准化，输出单个字符串
//
// 处理流程：
//  1. 去除首尾空白
//  2. 转小写
//  3. 连接符统一为下划线
//  4. 移除标点符号
//  5. 长度截断（防止超长字符串）
//
// 示例：
//   输入: " X100-PRO!! "
//   输出: "x100_pro"
func NormalizeEntity(value string) string {
	// ===== 步骤 1: 去空白并转小写 =====
	normalized := strings.ToLower(strings.TrimSpace(value))

	// ===== 步骤 2: 连接符统一为下划线 =====
	// X100-PRO → x100_pro
	normalized = connectorRe.ReplaceAllString(normalized, "_")

	// ===== 步骤 3: 移除标点和空白 =====
	// 清除中英文标点、括号、引号等
	normalized = entityCleanRe.ReplaceAllString(normalized, "")

	// ===== 步骤 4: 长度限制 =====
	// 防止超长字符串（数据库字段限制或性能考虑）
	runes := []rune(normalized)
	if len(runes) > 128 {
		normalized = string(runes[:128])
	}

	return normalized
}
