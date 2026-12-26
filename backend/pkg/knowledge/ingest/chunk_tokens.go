/*
文件职责：chunk_tokens.go - 检索词生成（入库契约）
用途：为文档片段生成检索词，这是所有入库数据的统一分词入口

流程图：
┌─────────────────────────────────────────────────────────────┐
│               chunk_tokens.go 核心流程                       │
├─────────────────────────────────────────────────────────────┤
│                                                              │
│  BuildSearchTokens (检索词生成 - 薄封装)                     │
│                                                              │
│  输入示例:                                                    │
│    title   = "X100 Pro"                                     │
│    section = "产品规格"                                      │
│    content = "专业相机"                                      │
│                                                              │
│  ┌────────────────────────────────────────────────────┐    │
│  │ 直接委托给 knowledge.BuildSearchTokenString         │    │
│  │   这是入库侧的薄封装，确保：                        │    │
│  │   1. 入库调用统一走这个函数                         │    │
│  │   2. 实际词法规则在 knowledge 包定义                │    │
│  │   3. 入库与存量回填共用同一份定义                   │    │
│  └────────────────────────────────────────────────────┘    │
│                        ↓                                     │
│  调用 knowledge.BuildSearchTokenString:                     │
│    1. 合并文本: "X100 Pro 产品规格 专业相机"                │
│    2. 分词: TokenizeKeywordText()                           │
│    3. 展开复合词: ExpandCompoundTokens()                    │
│    4. 空格连接                                               │
│                        ↓                                     │
│  输出:                                                       │
│    "x100_pro x100 pro 产品 品规 规格 专业 业相 相机"        │
│                                                              │
└─────────────────────────────────────────────────────────────┘

设计意图：
问题：为什么需要这层封装？
回答：
1. 包隔离：ingest 包不应该让外部直接调用 knowledge 包的内部函数
2. 语义清晰：BuildSearchTokens 表明"这是入库用的"，而不是通用工具
3. 易于追踪：所有入库调用都经过这里，便于审计和修改
4. 统一契约：保证全库的分词规则一致

契约保证：
✓ 新数据入库时调用此函数
✓ 存量数据回填时也调用此函数
✓ 不允许其他地方自行分词
✓ 修改分词逻辑时，只需改 knowledge.BuildSearchTokenString
*/
package ingest

import "github.com/OWLGIANT/assistant/pkg/knowledge"

// ========== 核心函数 ==========

// BuildSearchTokens 为文档片段生成检索词字符串（入库契约函数）
//
// 用途：这是入库侧的唯一分词入口
//   - 新数据入库时调用
//   - 存量数据回填时调用
//   - 保证全库的分词规则一致
//
// 实现：
//   这是对 knowledge.BuildSearchTokenString 的薄封装
//   实际的词法契约在 knowledge 包中定义：
//     标题 + 章节 + 正文 → 分词 → 复合词展开 → 空格连接
//
// 参数：
//   title   - 文档标题
//             示例: "X100 Pro 用户手册"
//   section - 章节路径（由 SplitMarkdown 生成）
//             示例: "产品规格 > 相机参数"
//   content - 片段内容
//             示例: "专业微单相机，支持 4K 录像"
//
// 返回：
//   检索词字符串（空格分隔的词元列表）
//
// 示例：
//   输入:
//     title   = "X100 Pro"
//     section = "产品规格"
//     content = "专业相机"
//   输出:
//     "x100_pro x100 pro 产品 品规 规格 专业 业相 相机"
//
// 分词逻辑（由 knowledge.BuildSearchTokenString 实现）：
//   1. 合并所有文本（标题 + 章节 + 内容）
//   2. 转小写、统一连接符、移除停用词
//   3. 提取 Latin/数字词元和 CJK 双字词
//   4. 展开含下划线的复合词（x100_pro → x100, pro）
//   5. 空格连接成字符串
//
// 注意：
//   - 此函数是入库契约，不要绕过它自行分词
//   - 修改分词规则时，需回填历史数据以保持一致性
//   - 检索时也应使用相同的分词逻辑（理想情况）
func BuildSearchTokens(title, section, content string) string {
	// ===== 委托给 knowledge 包的核心实现 =====
	// 实际的分词、展开、连接逻辑都在那里
	// 这里只是入库侧的统一入口
	return knowledge.BuildSearchTokenString(title, section, content)
}
