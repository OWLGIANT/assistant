/*
文件职责：parse.go - 文档解析与清洗
用途：将原始文本文件转换为规范的 Markdown 格式

流程图：
┌─────────────────────────────────────────────────────────────┐
│                   parse.go 核心流程                          │
├─────────────────────────────────────────────────────────────┤
│                                                              │
│  ParseDocument (文档解析主流程)                              │
│                                                              │
│  输入示例:                                                    │
│    title   = "产品手册.md"                                   │
│    content = []byte("# X100 Pro\r\n\r\n\r\n专业相机\r\n")   │
│                                                              │
│  ┌────────────────────────────────────────────────────┐    │
│  │ 步骤 1: 转换为字符串并标准化换行                    │    │
│  │   []byte → string                                   │    │
│  │   "\r\n" → "\n" (统一换行符)                       │    │
│  │   去除首尾空白                                       │    │
│  │   raw = "# X100 Pro\n\n\n专业相机\n"               │    │
│  └────────────────────────────────────────────────────┘    │
│                        ↓                                     │
│  ┌────────────────────────────────────────────────────┐    │
│  │ 步骤 2: 清洗 Markdown (cleanMarkdown)              │    │
│  │   清理多余空行:                                     │    │
│  │     3+ 连续换行 → 2 个换行                         │    │
│  │   "# X100 Pro\n\n\n专业相机"                       │    │
│  │     ↓                                               │    │
│  │   "# X100 Pro\n\n专业相机"                         │    │
│  │   cleaned = "# X100 Pro\n\n专业相机"               │    │
│  └────────────────────────────────────────────────────┘    │
│                        ↓                                     │
│  ┌────────────────────────────────────────────────────┐    │
│  │ 步骤 3: 提取标题 (extractMarkdownTitle)            │    │
│  │   查找第一个 "# " 开头的行:                        │    │
│  │     "# X100 Pro" → "X100 Pro"                     │    │
│  │   如果没找到 → 使用文件名                          │    │
│  │   docTitle = "X100 Pro"                            │    │
│  └────────────────────────────────────────────────────┘    │
│                        ↓                                     │
│  输出:                                                       │
│    docTitle = "X100 Pro"                                    │
│    raw      = "# X100 Pro\n\n\n专业相机\n"                 │
│    cleaned  = "# X100 Pro\n\n专业相机"                     │
│                                                              │
└─────────────────────────────────────────────────────────────┘

设计原则：
1. 保留原始内容：raw 保存未清洗的原文（审计/调试用）
2. 标准化格式：cleaned 用于后续切分和索引
3. 自动提取标题：优先使用文档内的 # 标题，回退到文件名
*/
package ingest

import (
	"regexp"
	"strings"
)

// ========== 核心函数 ==========

// ParseDocument 解析并清洗文本文件，提取标题和规范化内容
//
// 用途：入库前的第一步，将原始文件转换为可切分的 Markdown
//
// 处理流程：
//  1. 标准化换行符（Windows → Unix）
//  2. 清洗多余空行（3+ 连续空行 → 2 个空行）
//  3. 提取文档标题（优先使用 # 标题，否则用文件名）
//
// 参数：
//   title   - 文件名（不含扩展名），作为标题的回退值
//             示例: "产品手册"
//   content - 文件原始字节内容
//             示例: []byte("# X100\r\n\r\n内容")
//
// 返回：
//   docTitle - 文档标题（提取自内容或文件名）
//   raw      - 原始文本（标准化换行符后，未清洗）
//   cleaned  - 清洗后的文本（移除多余空行）
//
// 示例：
//   输入:
//     title   = "产品手册"
//     content = []byte("# X100 Pro\r\n\r\n\r\n专业相机")
//   输出:
//     docTitle = "X100 Pro"
//     raw      = "# X100 Pro\n\n\n专业相机"
//     cleaned  = "# X100 Pro\n\n专业相机"
func ParseDocument(title string, content []byte) (string, string, string) {
	// ===== 步骤 1: 转换字节数组并标准化换行符 =====
	// 1.1 转为字符串
	raw := string(content)

	// 1.2 统一换行符（Windows \r\n → Unix \n）
	raw = strings.ReplaceAll(raw, "\r\n", "\n")

	// 1.3 去除首尾空白
	raw = strings.TrimSpace(raw)

	// ===== 步骤 2: 清洗 Markdown =====
	// 移除过多的连续空行（保持文档结构清晰）
	cleaned := cleanMarkdown(raw)

	// ===== 步骤 3: 提取文档标题 =====
	// 优先使用文档内的一级标题（# 标题）
	docTitle := extractMarkdownTitle(cleaned)

	// 如果没有提取到标题 → 使用文件名作为标题
	if docTitle == "" {
		docTitle = title
	}

	// ===== 返回三个版本 =====
	return docTitle, raw, cleaned
}

// ========== 辅助函数 ==========

// multiBlankRe 匹配 3 个及以上连续换行符
// 用于清理过多的空行
var multiBlankRe = regexp.MustCompile(`\n{3,}`)

// cleanMarkdown 清洗 Markdown 文本，移除过多的空行
//
// 处理规则：
//  - 3 个及以上连续换行 → 保留 2 个换行（段落分隔）
//  - 去除首尾空白
//
// 示例：
//   输入: "段落1\n\n\n\n段落2"
//   输出: "段落1\n\n段落2"
func cleanMarkdown(text string) string {
	// 步骤 1: 压缩多余空行
	// "\n\n\n" → "\n\n"
	// "\n\n\n\n\n" → "\n\n"
	text = multiBlankRe.ReplaceAllString(text, "\n\n")

	// 步骤 2: 去除首尾空白
	return strings.TrimSpace(text)
}

// extractMarkdownTitle 从 Markdown 文本中提取一级标题
//
// 提取规则：
//  - 查找第一个 "# " 开头的行（一级标题）
//  - 如果第一个非空行不是标题 → 返回空字符串
//  - 如果找到标题 → 去除 "# " 前缀并返回
//
// 示例：
//   输入: "# X100 Pro\n\n内容"
//   输出: "X100 Pro"
//
//   输入: "内容\n# 标题"
//   输出: ""（第一个非空行不是标题）
func extractMarkdownTitle(text string) string {
	// 逐行扫描文档
	for _, line := range strings.Split(text, "\n") {
		// 去除行首尾空白
		trimmed := strings.TrimSpace(line)

		// 情况 1: 找到一级标题（"# " 开头）
		if strings.HasPrefix(trimmed, "# ") {
			// 移除 "# " 前缀并去除空白
			return strings.TrimSpace(strings.TrimPrefix(trimmed, "# "))
		}

		// 情况 2: 遇到非空、非标题行 → 停止查找
		// 设计意图：标题应该在文档开头，如果第一个内容不是标题，
		//          说明文档没有显式标题
		if trimmed != "" && !strings.HasPrefix(trimmed, "#") {
			return ""
		}

		// 情况 3: 空行或其他级别标题 → 继续查找
	}

	// 未找到一级标题
	return ""
}
