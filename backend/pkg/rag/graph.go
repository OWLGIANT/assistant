// Package rag 轻量知识图谱：LLM 实体关系抽取、共现兜底与查询实体链接。
// 对齐 Python app/rag/graph.py。
package rag

import (
	"encoding/json"
	"strings"

	"github.com/OWLGIANT/assistant/pkg/knowledge"
)

// GraphRelation 一条可追溯到片段的实体关系；relation 为共现关系时表示兜底边。
type GraphRelation struct {
	Source     string // 源实体名称（关系的起点）
	Target     string // 目标实体名称（关系的终点）
	Relation   string // 关系类型（如"相关"、"共现"、"属于"等）
	ChunkIndex int    // 该关系所在的文档片段索引，用于追溯来源
}

// NormalizeEntity 统一实体大小写、空白和标点。
func NormalizeEntity(value string) string { return knowledge.NormalizeEntity(value) }

// ChunkForGraph 图谱抽取所需的片段最小信息。
type ChunkForGraph struct {
	ChunkIndex int    // 片段在文档中的索引位置
	Section    string // 片段所属的章节标题或分类
	Content    string // 片段的文本内容
}

// CooccurrenceRelations 从每个片段的高频关键词构造共现边。
func CooccurrenceRelations(chunks []ChunkForGraph, maxEntitiesPerChunk int) []GraphRelation {
	if maxEntitiesPerChunk <= 0 {
		maxEntitiesPerChunk = 12
	}
	var relations []GraphRelation
	for _, chunk := range chunks {
		tokens := knowledge.TokenizeKeywordText(chunk.Section + " " + chunk.Content)
		counts := make(map[string]int)
		for _, token := range tokens {
			if len([]rune(token)) < 2 {
				continue
			}
			counts[token]++
		}
		// 保留首次出现顺序中的业务词。
		seen := make(map[string]struct{})
		var entities []string
		for _, token := range tokens {
			if _, ok := counts[token]; !ok {
				continue
			}
			if _, dup := seen[token]; dup {
				continue
			}
			seen[token] = struct{}{}
			entities = append(entities, token)
			if len(entities) >= maxEntitiesPerChunk {
				break
			}
		}
		if len(entities) < 2 {
			continue
		}
		anchor := entities[0]
		for _, target := range entities[1:] {
			if anchor != target {
				relations = append(relations, GraphRelation{
					Source: anchor, Target: target, Relation: "共现", ChunkIndex: chunk.ChunkIndex,
				})
			}
		}
	}
	return relations
}

// extractJSONArray 解析模型返回的关系数组，兼容 Markdown 代码块和前后说明。
func extractJSONArray(text string) []map[string]interface{} {
	cleaned := strings.TrimSpace(text)
	start := strings.Index(cleaned, "[")
	end := strings.LastIndex(cleaned, "]")
	if start < 0 || end <= start {
		return nil
	}
	var payload []interface{}
	if err := json.Unmarshal([]byte(cleaned[start:end+1]), &payload); err != nil {
		return nil
	}
	var out []map[string]interface{}
	for _, item := range payload {
		if m, ok := item.(map[string]interface{}); ok {
			out = append(out, m)
		}
	}
	return out
}

// ExtractRelationsWithLLM 让主模型按领域 Schema 抽取三元组；单批失败不影响其他批次。
// llmClient 为 nil 或未配置时返回空。invoke(text) 返回模型回复文本。
func ExtractRelationsWithLLM(
	chunks []ChunkForGraph,
	invoke func(prompt string) (string, error),
	batchChars int,
	domainType string,
) []GraphRelation {
	if invoke == nil {
		return nil
	}
	if batchChars <= 0 {
		batchChars = 12000
	}
	var relations []GraphRelation

	flush := func(batch []ChunkForGraph) {
		if len(batch) == 0 {
			return
		}
		var sb strings.Builder
		for _, chunk := range batch {
			sb.WriteString("[片段 ")
			sb.WriteString(itoa(chunk.ChunkIndex))
			sb.WriteString("]\n")
			sb.WriteString(chunk.Content)
			sb.WriteString("\n\n")
		}
		prompt := "从下面的资料中抽取明确的实体关系。" + DomainExtractionSchema(domainType) +
			"\n只依据原文，不推测；关系简短明确，每条关系必须能由所在片段支持。" +
			"只输出 JSON 数组，格式：[{\"source\":\"实体A\",\"relation\":\"关系\",\"target\":\"实体B\",\"chunk_index\":0}]。不要输出 Markdown。\n\n" +
			sb.String()
		text, err := invoke(prompt)
		if err != nil {
			return
		}
		validIndexes := make(map[int]struct{}, len(batch))
		for _, chunk := range batch {
			validIndexes[chunk.ChunkIndex] = struct{}{}
		}
		for _, item := range extractJSONArray(text) {
			source := NormalizeEntity(strVal(item["source"]))
			target := NormalizeEntity(strVal(item["target"]))
			relation := NormalizeEntity(strVal(item["relation"]))
			if relation == "" {
				relation = "相关"
			}
			rawIndex := item["chunk_index"]
			if rawIndex == nil && len(batch) == 1 {
				rawIndex = float64(batch[0].ChunkIndex)
			}
			idx, ok := rawIndex.(float64)
			if !ok {
				continue
			}
			chunkIndex := int(idx)
			if source == "" || target == "" {
				continue
			}
			if _, valid := validIndexes[chunkIndex]; !valid {
				continue
			}
			if len([]rune(relation)) > 64 {
				relation = string([]rune(relation)[:64])
			}
			relations = append(relations, GraphRelation{Source: source, Target: target, Relation: relation, ChunkIndex: chunkIndex})
		}
	}

	var batch []ChunkForGraph
	batchSize := 0
	for _, chunk := range chunks {
		length := len([]rune(chunk.Content))
		if len(batch) > 0 && batchSize+length > batchChars {
			flush(batch)
			batch = nil
			batchSize = 0
		}
		batch = append(batch, chunk)
		batchSize += length
	}
	flush(batch)
	return relations
}

// MergeRelations 合并模型关系和共现边；同片段同两端关系去重，保留明确关系。
func MergeRelations(llmRelations, fallbackRelations []GraphRelation) []GraphRelation {
	type key struct{ source, target string; chunkIndex int }
	merged := make(map[key]GraphRelation)
	for _, relation := range append(append([]GraphRelation{}, fallbackRelations...), llmRelations...) {
		source := NormalizeEntity(relation.Source)
		target := NormalizeEntity(relation.Target)
		if source == "" || target == "" || source == target {
			continue
		}
		if source > target {
			source, target = target, source
		}
		k := key{source, target, relation.ChunkIndex}
		current, ok := merged[k]
		if !ok || current.Relation == "共现" {
			merged[k] = GraphRelation{Source: source, Target: target, Relation: relation.Relation, ChunkIndex: relation.ChunkIndex}
		}
	}
	out := make([]GraphRelation, 0, len(merged))
	for _, v := range merged {
		out = append(out, v)
	}
	return out
}

func strVal(v interface{}) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
