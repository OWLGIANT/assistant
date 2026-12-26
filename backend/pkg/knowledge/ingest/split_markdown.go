/*
文件职责：split_markdown.go - Markdown 文档智能切分
用途：将长文档按标题层级和长度切分为适合向量化的片段

流程图：
┌─────────────────────────────────────────────────────────────┐
│              split_markdown.go 核心流程                      │
├─────────────────────────────────────────────────────────────┤
│                                                              │
│  SplitMarkdown (文档切分主流程)                              │
│                                                              │
│  输入示例:                                                    │
│    text = "# 产品\n## 规格\n专业相机\n\n## 功能\n4K录像"    │
│    headingLevel  = 2    (按二级标题分节)                    │
│    chunkSize     = 700  (目标片段大小)                       │
│    chunkOverlap  = 100  (相邻片段重叠)                       │
│    minChunkChars = 80   (最小片段字数)                       │
│                                                              │
│  ┌────────────────────────────────────────────────────┐    │
│  │ 阶段 1: 按标题层级分节                              │    │
│  │                                                     │    │
│  │   逐行扫描文档:                                     │    │
│  │     "# 产品" (level=1 ≤ 2) → 新章节                │    │
│  │       path = ["产品"]                              │    │
│  │       section = "产品"                             │    │
│  │                                                     │    │
│  │     "## 规格" (level=2 ≤ 2) → 新章节               │    │
│  │       path = ["产品", "规格"]                      │    │
│  │       section = "产品 > 规格"                      │    │
│  │                                                     │    │
│  │     "专业相机" → 累积到当前章节                    │    │
│  │                                                     │    │
│  │     "## 功能" (level=2 ≤ 2) → 新章节               │    │
│  │       path = ["产品", "功能"]                      │    │
│  │       section = "产品 > 功能"                      │    │
│  │                                                     │    │
│  │   结果:                                             │    │
│  │     sections = [                                   │    │
│  │       {Section: "产品 > 规格", Content: "专业相机"},│    │
│  │       {Section: "产品 > 功能", Content: "4K录像"}, │    │
│  │     ]                                               │    │
│  └────────────────────────────────────────────────────┘    │
│                        ↓                                     │
│  ┌────────────────────────────────────────────────────┐    │
│  │ 阶段 2: 每节内部按长度聚合段落                      │    │
│  │                                                     │    │
│  │   对于 "产品 > 规格" 节:                           │    │
│  │     按 "\n\n" 切分段落: ["专业相机"]              │    │
│  │                                                     │    │
│  │     聚合策略:                                       │    │
│  │       buf = []                                     │    │
│  │       对于每个段落:                                 │    │
│  │         如果 段落长度 > chunkSize (700):          │    │
│  │           调用 splitLongParagraph 按句子切         │    │
│  │         否则:                                       │    │
│  │           如果 buf长度 + 段落长度 > 700:          │    │
│  │             输出当前 buf 为一个 chunk              │    │
│  │             清空 buf                               │    │
│  │           buf.append(段落)                        │    │
│  │                                                     │    │
│  │     处理太短的片段 (< 80 字符):                    │    │
│  │       合并到上一个片段                              │    │
│  └────────────────────────────────────────────────────┘    │
│                        ↓                                     │
│  ┌────────────────────────────────────────────────────┐    │
│  │ 阶段 3: 相邻片段添加重叠                            │    │
│  │                                                     │    │
│  │   对于每个片段 i (i > 0):                          │    │
│  │     取上一片段末尾 100 字符                         │    │
│  │     如果当前片段不以此开头:                         │    │
│  │       在当前片段开头插入重叠内容                    │    │
│  │                                                     │    │
│  │   目的: 避免重要信息在片段边界被截断                │    │
│  └────────────────────────────────────────────────────┘    │
│                        ↓                                     │
│  输出: []MarkdownSection (章节路径 + 切分内容)             │
│                                                              │
└─────────────────────────────────────────────────────────────┘

切分策略：
1. 保持语义完整：按标题分节，不破坏章节结构
2. 控制片段长度：聚合段落到目标大小（700 字符）
3. 处理长段落：按句子切分（避免单段过长）
4. 相邻重叠：片段间重叠 100 字符（避免边界信息丢失）
5. 过滤短片段：合并过短片段（< 80 字符）到上一个

参数默认值：
- headingLevel  = 6   (处理所有级别标题)
- chunkSize     = 700 (适合大多数向量模型)
- chunkOverlap  = 100 (15% 重叠率)
- minChunkChars = 80  (避免碎片化)
*/
package ingest

import (
	"regexp"
	"strings"
)

// ========== 数据结构 ==========

// MarkdownSection 一个带章节路径的文档片段
//
// 字段说明：
//   Section - 章节路径（用 " > " 连接的层级标题）
//             示例: "产品介绍 > 技术规格 > 相机参数"
//   Content - 片段内容（已聚合的段落文本）
//             示例: "专业微单相机，支持4K录像..."
type MarkdownSection struct {
	Section string // 章节路径
	Content string // 片段内容
}

// ========== 核心函数 ==========

// SplitMarkdown 将 Markdown 文档按标题层级和长度智能切分为片段
//
// 用途：为向量化和检索准备合适大小的文本片段
//
// 切分策略：
//  1. 按标题层级分节（保持语义完整性）
//  2. 每节内部按段落聚合到目标长度（控制向量粒度）
//  3. 长段落按句子切分（避免单段过长）
//  4. 相邻片段添加重叠（避免边界信息丢失）
//  5. 过滤或合并过短片段（避免碎片化）
//
// 参数：
//   text          - Markdown 文本内容
//   headingLevel  - 分节的最大标题级别（1-6，≤此级别的标题触发分节）
//                   示例: 2 表示 # 和 ## 触发分节，### 及以下不触发
//                   默认: 6（所有标题都触发）
//   chunkSize     - 目标片段大小（字符数）
//                   默认: 700（适合大多数向量模型的上下文窗口）
//   chunkOverlap  - 相邻片段重叠字符数
//                   默认: 100（约 15% 重叠，避免边界信息丢失）
//   minChunkChars - 最小片段字符数（小于此值的片段会被合并）
//                   默认: 80（避免过度碎片化）
//
// 返回：
//   切分后的片段列表，每个片段包含章节路径和内容
//
// 示例：
//   输入:
//     text = "# 产品\n## 规格\n专业相机\n\n高性能传感器"
//     headingLevel = 2, chunkSize = 700, chunkOverlap = 100, minChunkChars = 80
//
//   输出:
//     [
//       {Section: "产品 > 规格", Content: "专业相机\n\n高性能传感器"},
//     ]
func SplitMarkdown(text string, headingLevel, chunkSize, chunkOverlap, minChunkChars int) []MarkdownSection {
	// ===== 参数默认值处理 =====

	// headingLevel: 分节的最大标题级别
	if headingLevel <= 0 {
		headingLevel = 6 // 默认处理所有标题
	}

	// chunkSize: 目标片段大小
	if chunkSize <= 0 {
		chunkSize = 700 // 默认 700 字符（适合向量模型）
	}

	// chunkOverlap: 相邻片段重叠
	if chunkOverlap < 0 {
		chunkOverlap = 100 // 默认 100 字符重叠
	}

	// minChunkChars: 最小片段大小
	if minChunkChars < 0 {
		minChunkChars = 80 // 默认最小 80 字符
	}

	// ═════════════════════════════════════════════════════════
	// 阶段 1: 按标题层级分节
	// ═════════════════════════════════════════════════════════

	var sections []MarkdownSection // 分节结果
	var path []string              // 当前标题路径（面包屑导航）
	var current []string           // 当前章节累积的文本行
	currentHeading := ""           // 当前章节的完整路径

	// flushSection 将累积的内容输出为一个章节
	flushSection := func() {
		content := strings.TrimSpace(strings.Join(current, "\n"))
		if content != "" {
			sections = append(sections, MarkdownSection{
				Section: currentHeading,
				Content: content,
			})
		}
		current = nil // 清空缓冲
	}

	// 逐行扫描文档
	for _, line := range strings.Split(text, "\n") {
		// 检查是否是标题行（# 开头）
		// 正则: ^(#{1,6})\s+(.*)$
		// 匹配: "## 标题" → ["## 标题", "##", "标题"]
		if headingMatch := regexp.MustCompile(`^(#{1,6})\s+(.*)$`).FindStringSubmatch(line); headingMatch != nil {
			level := len(headingMatch[1]) // 标题级别（# 的个数）

			// 只处理 ≤ headingLevel 的标题
			if level <= headingLevel {
				// 步骤 1: 输出上一章节
				flushSection()

				// 步骤 2: 更新章节路径
				title := strings.TrimSpace(headingMatch[2])
				depth := level - 1 // 路径深度（从 0 开始）

				// 裁剪路径到当前深度
				// 示例: path=["A","B","C"], depth=1 → path=["A"]
				if depth < len(path) {
					path = path[:depth]
				}

				// 添加当前标题到路径
				path = append(path, title)

				// 步骤 3: 生成章节路径字符串
				// 示例: ["产品", "规格"] → "产品 > 规格"
				currentHeading = strings.Join(path, " > ")

				continue // 标题行不加入内容
			}
		}

		// 非标题行：累积到当前章节
		current = append(current, line)
	}

	// 输出最后一个章节
	flushSection()

	// 边界情况：整个文档没有标题
	if len(sections) == 0 {
		sections = append(sections, MarkdownSection{
			Content: strings.TrimSpace(text),
		})
	}

	// ═════════════════════════════════════════════════════════
	// 阶段 2: 每节内部按段落聚合到目标长度
	// ═════════════════════════════════════════════════════════

	var out []MarkdownSection // 最终输出

	for _, section := range sections {
		// 按空行（\n\n）切分段落
		paragraphs := strings.Split(section.Content, "\n\n")

		var buf []string // 段落缓冲（聚合到目标大小）
		bufLen := 0      // 当前缓冲的总字符数

		// appendChunk 将缓冲输出为一个片段
		appendChunk := func() {
			content := strings.TrimSpace(strings.Join(buf, "\n\n"))

			// 检查片段长度
			if len([]rune(content)) >= minChunkChars {
				// 足够长：直接输出
				out = append(out, MarkdownSection{
					Section: section.Section,
					Content: content,
				})
			} else if content != "" && len(out) > 0 {
				// 太短且有上一片段：合并到上一片段
				out[len(out)-1].Content += "\n\n" + content
			} else if content != "" {
				// 太短但没有上一片段：仍然输出（避免丢失）
				out = append(out, MarkdownSection{
					Section: section.Section,
					Content: content,
				})
			}

			buf = nil    // 清空缓冲
			bufLen = 0
		}

		// 遍历每个段落
		for _, para := range paragraphs {
			paraLen := len([]rune(para)) // 段落长度（Unicode 字符数）

			// 情况 1: 段落本身超过目标大小 → 按句子切分
			if paraLen > chunkSize {
				for _, piece := range splitLongParagraph(para, chunkSize) {
					// 如果加入此片段会超过目标大小 → 先输出当前缓冲
					if bufLen+len([]rune(piece)) > chunkSize && bufLen > 0 {
						appendChunk()
					}
					buf = append(buf, piece)
					bufLen += len([]rune(piece))
				}
				continue
			}

			// 情况 2: 加入此段落会超过目标大小 → 先输出当前缓冲
			if bufLen+paraLen > chunkSize && bufLen > 0 {
				appendChunk()
			}

			// 情况 3: 累积此段落
			buf = append(buf, para)
			bufLen += paraLen
		}

		// 输出剩余缓冲
		if len(buf) > 0 {
			appendChunk()
		}
	}

	// ═════════════════════════════════════════════════════════
	// 阶段 3: 相邻片段添加重叠
	// ═════════════════════════════════════════════════════════

	if chunkOverlap > 0 && len(out) > 1 {
		for i := 1; i < len(out); i++ {
			// 仅同章节相邻片段保留重叠：跨章节重叠会把上一章节尾部整段带入下一章节
			// 片段开头，既让章节归属错位，也会在检索同时命中相邻片段时重复注入同一段内容。
			if out[i-1].Section != out[i].Section {
				continue
			}
			overlap := trailingLineOverlap(out[i-1].Content, out[i].Content, chunkOverlap)
			if overlap != "" {
				out[i].Content = overlap + "\n\n" + out[i].Content
			}
		}
	}

	return out
}

// trailingLineOverlap 取上一片段末尾的完整行作为重叠内容。
// 重叠按整行回溯，长度不超过 maxRunes；放不下任何整行时返回空串，
// 避免从行中间截断产生半句残片和额外的重复文本。
func trailingLineOverlap(prevContent, curContent string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	lines := strings.Split(prevContent, "\n")
	taken := make([]string, 0, 4)
	used := 0
	for i := len(lines) - 1; i >= 0; i-- {
		line := lines[i]
		if strings.TrimSpace(line) == "" {
			continue
		}
		lineLen := len([]rune(line))
		if used+lineLen > maxRunes {
			break
		}
		taken = append(taken, line)
		used += lineLen + 1
	}
	if len(taken) == 0 {
		return ""
	}
	for i, j := 0, len(taken)-1; i < j; i, j = i+1, j-1 {
		taken[i], taken[j] = taken[j], taken[i]
	}
	// 当前片段已经以尾部若干行开头时，这些行不再重复前置，避免同一段内容出现两次。
	for len(taken) > 0 {
		if strings.HasPrefix(curContent, strings.Join(taken, "\n")) {
			return ""
		}
		if strings.HasPrefix(curContent, taken[len(taken)-1]) {
			taken = taken[:len(taken)-1]
			continue
		}
		break
	}
	if len(taken) == 0 {
		return ""
	}
	return strings.Join(taken, "\n")
}

// ========== 辅助函数 ==========

// splitLongParagraph 将超长段落按句子切分为多个片段
//
// 用途：处理单个段落超过 chunkSize 的情况
//
// 策略：
//  1. 按句子结尾符号（。！？.!?）切分
//  2. 聚合句子到目标大小
//  3. 避免单个句子过长导致的超标
//
// 参数：
//   para      - 段落文本
//   chunkSize - 目标片段大小
//
// 返回：
//   切分后的片段列表
//
// 示例：
//   输入: "这是第一句。这是第二句。这是第三句。", chunkSize=20
//   输出: ["这是第一句。", "这是第二句。", "这是第三句。"]
func splitLongParagraph(para string, chunkSize int) []string {
	// 句子切分正则：匹配到句子结尾符号（包括符号本身）
	// 示例: "文本。" → 匹配 "文本。"
	sentenceRe := regexp.MustCompile(`[^。！？.!?]*[。！？.!?]?`)
	matches := sentenceRe.FindAllString(para, -1)

	var out []string          // 输出片段
	var buf strings.Builder   // 句子缓冲
	bufLen := 0               // 当前缓冲长度

	for _, sentence := range matches {
		sentence = strings.TrimSpace(sentence)

		// 跳过空句子
		if sentence == "" {
			continue
		}

		sentenceLen := len([]rune(sentence))

		// 如果加入此句子会超过目标大小 → 先输出当前缓冲
		if bufLen+sentenceLen > chunkSize && bufLen > 0 {
			out = append(out, strings.TrimSpace(buf.String()))
			buf.Reset()
			bufLen = 0
		}

		// 累积此句子
		buf.WriteString(sentence)
		bufLen += sentenceLen
	}

	// 输出剩余缓冲
	if buf.Len() > 0 {
		out = append(out, strings.TrimSpace(buf.String()))
	}

	return out
}
