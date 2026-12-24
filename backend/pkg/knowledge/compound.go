package knowledge

import "strings"

// ExpandCompoundTokens 在原始词元之外，把含下划线的 Latin/数字复合词拆出独立子词。
// 型号里的连接符（- . / : +）在分词阶段已统一成下划线，例如 X100-PRO → x100_pro；
// 只按空格切词的 coverage、BM25 等内存通道原本把它当成一个整词，搜 X100 无法命中。
//
// 原始词元（含重复与顺序）原样保留，重复仍承担 BM25 词频加权；
// 这里只在每个复合词之后机械追加其非空子词，不做全局去重。
func ExpandCompoundTokens(tokens []string) []string {
	out := make([]string, 0, len(tokens)*2)
	for _, tok := range tokens {
		out = append(out, tok)
		if !strings.Contains(tok, "_") {
			continue
		}
		for _, part := range strings.Split(tok, "_") {
			if part != "" {
				out = append(out, part)
			}
		}
	}
	return out
}

// BuildSearchTokenString 是写入 knowledge_chunks.search_tokens 的唯一词法契约：
// 标题 + 章节 + 正文 → 基础分词 → 复合词展开 → 空格连接。
// 新数据入库（ingest）与存量回填都必须走这里，保证数据库里“什么算一个词”只有一份定义。
func BuildSearchTokenString(title, section, content string) string {
	tokens := TokenizeKeywordText(title + " " + section + " " + content)
	return strings.Join(ExpandCompoundTokens(tokens), " ")
}
