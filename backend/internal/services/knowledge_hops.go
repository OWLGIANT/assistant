package services

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"time"

	"github.com/OWLGIANT/assistant/pkg/knowledge/ingest"
	"github.com/OWLGIANT/assistant/pkg/knowledge/retrieve"
	"github.com/OWLGIANT/assistant/pkg/tool"
)

type researchState struct {
	Facts                  map[string]evidenceValue
	IDs                    []int64
	Filter                 *retrieve.MetadataFilter
	Queries                map[string]bool
	Evidence               map[string]bool
	Remaining, Limit, Hops int
	Missed                 bool
}

func normalizeQuery(q string) string { return strings.ToLower(strings.Join(strings.Fields(q), "")) }

func (s *ChatService) startSearch(p *tool.Policy, user string, ids []int64, question string, first *retrieve.KnowledgeRetrieval, remaining, limit int, filter *retrieve.MetadataFilter) {
	seen := map[string]bool{normalizeQuery(question): true}
	for _, q := range first.Pipeline.AdaptiveQueries {
		seen[normalizeQuery(q)] = true
	}
	facts := map[string]evidenceValue{}
	keys := map[string]bool{}
	for _, c := range first.Chunks {
		keys[retrieve.ChunkKey(c.DocumentID, c.ChunkIndex)] = true
		checkConflicts(facts, c)
	}
	hops := 1
	missed := len(first.Chunks) == 0
	s.attachSearch(p, user, researchState{Facts: facts, IDs: ids, Filter: filter, Queries: seen, Evidence: keys, Remaining: remaining, Limit: limit, Hops: hops, Missed: missed})
}

func (s *ChatService) attachSearch(p *tool.Policy, user string, state researchState) {
	p.ResearchDepth = state.Limit
	p.SaveResearch = func() json.RawMessage { data, _ := json.Marshal(state); return data }
	p.KnowledgeSearch = func(ctx context.Context, args map[string]any) (string, []map[string]any, bool) {
		q, _ := args["query"].(string)
		q = strings.TrimSpace(q)
		mode, _ := args["mode"].(string)
		if mode == "" {
			mode = "search"
		}
		scope := retrieve.MetadataFilter{}
		if state.Filter != nil {
			scope = *state.Filter
		}
		if scope.AsOf == "" {
			scope.AsOf = time.Now().Format("2006-01-02")
		}
		if n, ok := args["document_id"].(float64); ok && n > 0 {
			scope.DocumentID = int64(n)
		}
		key := normalizeQuery(q)
		if mode != "search" {
			data, _ := json.Marshal(args)
			key = string(data)
		} else if scope.DocumentID > 0 {
			key = fmt.Sprintf("%d:%s", scope.DocumentID, key)
		}
		if ctx.Err() != nil || state.Hops >= state.Limit || state.Remaining <= 0 {
			return tool.JSONError("检索已停止"), nil, true
		}
		if key == "" || len([]rune(q)) > 256 || state.Queries[key] {
			return tool.JSONError("查询为空、过长或重复，停止补查"), nil, true
		}
		state.Queries[key] = true
		state.Hops++
		switch mode {
		case "catalog", "overview", "sum", "count":
			data, refs, err := s.research(ctx, user, state.IDs, &scope, mode, q, args)
			if err != nil {
				return tool.JSONError(err.Error()), nil, state.Hops >= state.Limit
			}
			cost := retrieve.EstimateTextTokens(data)
			if cost > state.Remaining {
				return "已到达上下文预算，停止检索", nil, true
			}
			state.Remaining -= cost
			return data, refs, state.Hops >= state.Limit || state.Remaining <= 0
		case "search":
			if q == "" {
				return tool.JSONError("缺少查询"), nil, state.Hops >= state.Limit
			}
		default:
			return tool.JSONError("未知检索方式"), nil, true
		}
		result := s.retriever.RetrieveKnowledgeWithOverrides(ctx, q, user, state.IDs, retrieve.RetrievalOverrides{TopK: 5, MetadataFilter: &scope})
		if result.Status == retrieve.StatusError || result.Status == retrieve.StatusDisabled {
			return tool.JSONError("知识库不可用"), nil, true
		}
		var text strings.Builder
		var refs []map[string]interface{}
		all := knowledgeRefs(result)
		for i, c := range result.Chunks {
			k := retrieve.ChunkKey(c.DocumentID, c.ChunkIndex)
			if state.Evidence[k] {
				continue
			}
			block := fmt.Sprintf("【第%d跳 · %s · %s #%d】\n%s\n", state.Hops, c.Source, c.DocumentPath, c.ChunkIndex, c.Content)
			cost := retrieve.EstimateTextTokens(block)
			if cost > state.Remaining {
				continue
			}
			if state.Facts == nil {
				state.Facts = map[string]evidenceValue{}
			}
			if conflict := checkConflicts(state.Facts, c); conflict != "" {
				n := retrieve.EstimateTextTokens(conflict)
				if n+cost <= state.Remaining {
					block += conflict
					cost += n
				}
			}
			state.Remaining -= cost
			state.Evidence[k] = true
			text.WriteString(block)
			all[i]["hop"] = state.Hops
			refs = append(refs, all[i])
		}
		if len(refs) == 0 {
			if !state.Missed && len(result.Chunks) == 0 && state.Hops < state.Limit {
				state.Missed = true
				return "未命中，可改写一次。", nil, false
			}
			return "没有新增可用证据，请根据已有资料回答并明确缺失信息。", nil, true
		}
		return text.String(), refs, state.Hops >= state.Limit || state.Remaining <= 0
	}
}

// tableValue 只计算指定原件的行数和精确十进制和，禁止公式执行。
func tableValue(path string, source []byte, mode, column, where, value string) (string, error) {
	rows, err := ingest.TableRows(path, source)
	if err != nil {
		return "", err
	}
	col, match := -1, -1
	for j, h := range rows[0] {
		if h == column {
			col = j
		}
		if h == where {
			match = j
		}
	}
	if (mode == "sum" && col < 0) || (where != "" && match < 0) {
		return "", fmt.Errorf("列不存在，可用列：%s", strings.Join(rows[0], "、"))
	}
	var total big.Rat
	count, scale := 0, 0
	for i, row := range rows[1:] {
		if match >= 0 && row[match] != value {
			continue
		}
		count++
		if mode == "sum" {
			raw := strings.TrimSpace(row[col])
			if len(raw) > 80 || !decimalValue.MatchString(raw) {
				return "", fmt.Errorf("第 %d 行金额为空或不是十进制数，无法完整求和", i+2)
			}
			if idx := strings.IndexByte(raw, '.'); idx >= 0 {
				scale = max(scale, len(raw)-idx-1)
			}
			v, ok := new(big.Rat).SetString(raw)
			if !ok {
				return "", fmt.Errorf("第 %d 行数值无效", i+2)
			}
			total.Add(&total, v)
		}
	}
	out := fmt.Sprintf("原表 %s（首张工作表），符合条件 %d / %d 行", path, count, len(rows)-1)
	if mode == "sum" {
		out += fmt.Sprintf("，%s 合计 %s", column, total.FloatString(scale))
	}
	return out, nil
}

var decimalValue = regexp.MustCompile(`^[+-]?[0-9]+(\.[0-9]+)?$`)

func (s *ChatService) research(ctx context.Context, user string, ids []int64, filter *retrieve.MetadataFilter, mode, q string, args map[string]any) (string, []map[string]any, error) {
	page := 1
	if n, ok := args["page"].(float64); ok && n >= 1 && n <= 100000 {
		page = int(n)
	}
	if mode == "sum" || mode == "count" {
		if filter.DocumentID <= 0 {
			return "", nil, fmt.Errorf("先用 catalog 定位表格")
		}
		page = 1
	}
	docs, total, err := s.store.ResearchDocuments(ctx, user, ids, retrieve.StoreFilter(filter), mode, q, page)
	if err != nil {
		return "", nil, fmt.Errorf("文档范围查询失败")
	}
	if len(docs) == 0 {
		return "此范围没有更多文档", nil, nil
	}
	var b strings.Builder
	var refs []map[string]any
	fmt.Fprintf(&b, "第 %d 页，每页 8 份，本页 %d / 总计 %d 份。概览仅为抽样，不能据此统计。\n", page, len(docs), total)
	for _, d := range docs {
		fmt.Fprintf(&b, "文档 ID=%d %s %s 属性=%s 有效期=%s 至 %s\n", d.ID, d.Path, d.Title, d.Attributes, d.ValidFrom, d.ValidUntil)
		if mode == "catalog" {
			continue
		}
		if mode == "overview" {
			excerpt := []rune(strings.TrimSpace(d.CleanedText))
			b.WriteString(string(excerpt[:min(240, len(excerpt))]) + "\n")
		} else {
			column, _ := args["column"].(string)
			where, _ := args["where_column"].(string)
			value, _ := args["where_value"].(string)
			data, err := tableValue(d.Path, d.SourceContent, mode, column, where, value)
			if err != nil {
				return "", nil, err
			}
			b.WriteString(data)
		}
		refs = append(refs, map[string]any{"document_id": d.ID, "knowledge_base_id": d.KnowledgeBaseID, "document_path": d.Path, "document_title": d.Title, "source": d.Title, "match_type": mode})
	}
	return b.String(), refs, nil
}

// 同一字段在不同库中出现多个值时保留双方依据，交给回答层核对主体及版本。
type evidenceValue struct {
	Base          int64
	Source, Value string
}

var attributeLine = regexp.MustCompile(`(?m)^\s*([^\n:=：]{2,48})[:=：][ \t]*([^\n]{1,100})$`)

func checkConflicts(values map[string]evidenceValue, c retrieve.RetrievedChunk) string {
	var b strings.Builder
	for _, m := range attributeLine.FindAllStringSubmatch(c.Content, 12) {
		k := strings.TrimSpace(m[1])
		v := strings.TrimSpace(m[2])
		if k == "" || v == "" {
			continue
		}
		if old, ok := values[k]; ok && old.Base != c.KnowledgeBaseID && old.Value != v {
			fmt.Fprintf(&b, "可能冲突，请核对主体与有效期：%s，在 %s 为 %s，在 %s 为 %s。\n", k, old.Source, old.Value, c.Source, v)
		} else if !ok {
			values[k] = evidenceValue{c.KnowledgeBaseID, c.Source, v}
		}
	}
	return b.String()
}
