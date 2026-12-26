/*
文件职责：compound.go - 复合词展开
用途：将带下划线的复合词拆分为子词，提升检索召回率

流程图：
┌─────────────────────────────────────────────────────────────┐
│                  compound.go 核心流程                        │
├─────────────────────────────────────────────────────────────┤
│                                                              │
│  1. ExpandCompoundTokens (复合词展开)                        │
│     输入: ["x100_pro", "相机", "x100_pro"]                  │
│       ↓                                                      │
│     遍历每个词元:                                             │
│       词 1: "x100_pro"                                       │
│         • 保留原词: ["x100_pro"]                             │
│         • 检测下划线: 是 ✓                                   │
│         • 拆分: ["x100", "pro"]                              │
│         • 追加子词: ["x100_pro", "x100", "pro"]              │
│       词 2: "相机"                                           │
│         • 保留原词: [..., "相机"]                            │
│         • 检测下划线: 否 ✗                                   │
│         • 跳过拆分                                            │
│       词 3: "x100_pro"                                       │
│         • 保留原词: [..., "x100_pro"]                        │
│         • 再次拆分: ["x100", "pro"]                          │
│       ↓                                                      │
│     输出: ["x100_pro", "x100", "pro", "相机",               │
│            "x100_pro", "x100", "pro"]                       │
│                                                              │
│  2. BuildSearchTokenString (入库契约函数)                    │
│     输入:                                                     │
│       title   = "X100 Pro"                                  │
│       section = "产品规格"                                   │
│       content = "专业相机"                                   │
│       ↓                                                      │
│     步骤 1: 合并文本                                          │
│       "X100 Pro 产品规格 专业相机"                           │
│       ↓                                                      │
│     步骤 2: 基础分词 (TokenizeKeywordText)                   │
│       ["x100_pro", "产品", "品规", "规格", "专业", "业相", "相机"]
│       ↓                                                      │
│     步骤 3: 复合词展开 (ExpandCompoundTokens)                │
│       ["x100_pro", "x100", "pro", "产品", ...]              │
│       ↓                                                      │
│     步骤 4: 空格连接                                          │
│       "x100_pro x100 pro 产品 品规 规格 专业 业相 相机"      │
│       ↓                                                      │
│     输出: 存入 knowledge_chunks.search_tokens 字段           │
│                                                              │
└─────────────────────────────────────────────────────────────┘

设计意图：
问题：用户搜 "X100" 无法匹配存储的 "x100_pro"
原因：BM25/Coverage 按空格切词，把 "x100_pro" 当作整词
解决：拆分成 ["x100_pro", "x100", "pro"]，兼顾完整匹配和部分匹配

权衡：
✓ 保留原词：精确匹配仍然有效
✓ 保留重复：词频信息用于 BM25 加权
✓ 机械拆分：性能好，但无语义理解
✗ 噪音问题：可能拆出无意义子词（如 "non" from "non_linear"）
*/
package knowledge

import "strings"

// ========== 核心函数 ==========

// ExpandCompoundTokens 将含下划线的复合词拆分为子词，提升检索召回率
//
// 用途：解决部分匹配问题
//   问题场景：数据库存的是 "x100_pro"，用户搜 "X100" 无法命中
//   解决方案：拆分成 ["x100_pro", "x100", "pro"]，让两种搜索都能命中
//
// 处理规则：
//  1. 保留所有原始词元（包括重复）
//  2. 对含下划线的词，按下划线拆分
//  3. 在原词后立即追加子词（保持局部性）
//  4. 不做全局去重（重复次数 = BM25 词频权重）
//
// 示例：
//   输入: ["x100_pro", "相机", "x100_pro"]
//   输出: ["x100_pro", "x100", "pro", "相机", "x100_pro", "x100", "pro"]
//
// 注意：
//   - 这是机械规则，无法理解语义
//   - 可能产生噪音（如 "state_of_the_art" → "of", "the" 无意义）
//   - 长期应考虑用大模型做语义识别
func ExpandCompoundTokens(tokens []string) []string {
	// ===== 预分配空间 =====
	// 假设每个词可能拆成 2 个，避免频繁扩容
	out := make([]string, 0, len(tokens)*2)

	// ===== 遍历每个词元 =====
	for _, tok := range tokens {
		// 步骤 1: 先保留原词
		// 无论是否拆分，原词都要保留（用于精确匹配）
		out = append(out, tok)

		// 步骤 2: 检查是否含下划线
		// 不含下划线 → 跳过拆分（如 "相机" "api" 等单一词）
		if !strings.Contains(tok, "_") {
			continue
		}

		// 步骤 3: 拆分复合词
		// "x100_pro" → ["x100", "pro"]
		// "api_v2_beta" → ["api", "v2", "beta"]
		for _, part := range strings.Split(tok, "_") {
			// 步骤 4: 过滤空串
			// 防止 "word_" 拆出空串（Split 会产生空元素）
			if part != "" {
				out = append(out, part)
			}
		}
	}

	// ===== 返回结果 =====
	// 结果顺序：[原词1, 原词1的子词..., 原词2, 原词2的子词..., ...]
	return out
}

// BuildSearchTokenString 构建写入数据库的检索词字符串（入库契约函数）
//
// 用途：这是写入 knowledge_chunks.search_tokens 字段的唯一入口
//   - 新数据入库时调用
//   - 存量数据回填时调用
//   - 保证全库的分词规则一致
//
// 处理流程：
//   标题 + 章节 + 正文 → 基础分词 → 复合词展开 → 空格连接
//
// 契约保证：
//   - "什么算一个词" 只有这一份定义
//   - 所有入库数据必须经过此函数
//   - 修改分词逻辑时，需回填历史数据
//
// 示例：
//   输入:
//     title   = "X100 Pro"
//     section = "产品规格"
//     content = "专业相机"
//   输出:
//     "x100_pro x100 pro 产品 品规 规格 专业 业相 相机"
//
// 注意：
//   - 返回的是空格分隔的字符串，不是数组
//   - 由 BM25/Coverage 函数按空格切分使用
func BuildSearchTokenString(title, section, content string) string {
	// ===== 步骤 1: 合并所有文本 =====
	// 标题 + 章节 + 正文，空格分隔
	fullText := title + " " + section + " " + content

	// ===== 步骤 2: 基础分词 =====
	// 调用 tokenize.go 的 TokenizeKeywordText
	// 处理：转小写、统一连接符、提取 Latin 词和 CJK 双字词
	tokens := TokenizeKeywordText(fullText)

	// ===== 步骤 3: 复合词展开 =====
	// 拆分带下划线的词，提升部分匹配召回率
	expandedTokens := ExpandCompoundTokens(tokens)

	// ===== 步骤 4: 空格连接 =====
	// 生成最终的检索词字符串
	// 示例：["x100_pro", "x100", "pro"] → "x100_pro x100 pro"
	return strings.Join(expandedTokens, " ")
}
