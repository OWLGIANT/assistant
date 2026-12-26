package queryplan

import (
	"errors"
	"reflect"
	"testing"

	"github.com/OWLGIANT/assistant/pkg/knowledge/retrieve"
)

func TestParseResponse(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    RawPlan
		wantErr bool
	}{
		{
			name:    "纯 JSON",
			content: `{"intent":"fact","rewritten_query":"X100 续航","subqueries":["X100 电池"]}`,
			want:    RawPlan{Intent: "fact", RewrittenQuery: "X100 续航", Subqueries: []string{"X100 电池"}},
		},
		{
			name:    "Markdown 代码块包裹",
			content: "```json\n{\"intent\":\"compare\",\"subqueries\":[\"A 参数\"]}\n```",
			want:    RawPlan{Intent: "compare", Subqueries: []string{"A 参数"}},
		},
		{
			name:    "JSON 前后有解释文本",
			content: "好的，计划如下：{\"intent\":\"fact\"} 以上。",
			want:    RawPlan{Intent: "fact"},
		},
		{name: "缺少 JSON", content: "抱歉我不会", wantErr: true},
		{name: "非法 JSON", content: "{\"intent\":}", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseResponse(tt.content)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ParseResponse() err = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("ParseResponse() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestSanitize(t *testing.T) {
	t.Run("正常字段清洗与去重", func(t *testing.T) {
		got := Sanitize(RawPlan{
			RewrittenQuery:     "  X100   续航  ",
			HypotheticalAnswer: "X100 电池容量为 5000mAh，支持 120W 快充。",
			Entities:           []string{"X100", "x100", "X300", "", "X500"},
			Subqueries:         []string{"X100 电池", "X100 电池", "X300 续航"},
		})
		if got.RewrittenQuery != "X100 续航" {
			t.Fatalf("RewrittenQuery = %q", got.RewrittenQuery)
		}
		if !reflect.DeepEqual(got.Entities, []string{"X100", "X300", "X500"}) {
			t.Fatalf("Entities = %v", got.Entities)
		}
		if !reflect.DeepEqual(got.Subqueries, []string{"X100 电池", "X300 续航"}) {
			t.Fatalf("Subqueries = %v", got.Subqueries)
		}
		if len(got.Warnings) != 0 {
			t.Fatalf("Warnings = %v", got.Warnings)
		}
	})
	t.Run("子查询缺失时用重写查询兜底", func(t *testing.T) {
		got := Sanitize(RawPlan{RewrittenQuery: "X100 续航"})
		if !reflect.DeepEqual(got.Subqueries, []string{"X100 续航"}) {
			t.Fatalf("Subqueries = %v", got.Subqueries)
		}
		if len(got.Warnings) != 1 {
			t.Fatalf("Warnings = %v", got.Warnings)
		}
	})
	t.Run("全部为空时不产生子查询", func(t *testing.T) {
		got := Sanitize(RawPlan{})
		if len(got.Subqueries) != 0 {
			t.Fatalf("Subqueries = %v", got.Subqueries)
		}
	})
}

func TestExpand(t *testing.T) {
	retrieveFor := func(status retrieve.RetrievalStatus, n int) *retrieve.KnowledgeRetrieval {
		return &retrieve.KnowledgeRetrieval{Status: status, Chunks: make([]retrieve.RetrievedChunk, n)}
	}
	plan := NewResult()
	plan.ApplyPlan("compare", "分析", Sanitized{
		RewrittenQuery:     "X100 和 X300 的区别",
		HypotheticalAnswer: "X100 与 X300 在续航、屏幕与价格上的差异。",
		Subqueries:         []string{"X100 参数", "X100 和 X300 的区别", "X300 参数"},
	})
	plan.Queries = append(plan.Queries, NewQueryResult(RoleOriginal, "X100 和 X300 的区别", retrieveFor(retrieve.StatusHits, 2)))
	calls := 0
	Expand(plan, "X100 和 X300 的区别", func(query string) *retrieve.KnowledgeRetrieval {
		calls++
		switch query {
		case "X100 参数":
			return retrieveFor(retrieve.StatusHits, 3)
		default:
			return retrieveFor(retrieve.StatusHits, 1)
		}
	})
	if calls != 3 { // hyde + X100 参数 + X300 参数；重写查询与原查询相同被跳过
		t.Fatalf("expander 调用次数 = %d, want 3", calls)
	}
	if len(plan.Queries) != 4 { // original + 3 条扩展
		t.Fatalf("Queries = %d 条, want 4", len(plan.Queries))
	}
	roles := make([]string, 0, len(plan.Queries))
	for _, q := range plan.Queries {
		roles = append(roles, q.Role)
	}
	// original 由调用方在 Expand 之前追加，扩展顺序为 rewritten（跳过）、hyde、subqueries。
	if !reflect.DeepEqual(roles, []string{RoleOriginal, RoleHyDE, RoleSubquery, RoleSubquery}) {
		t.Fatalf("roles = %v", roles)
	}
}

func TestExpandNotApplied(t *testing.T) {
	plan := NewResult() // 未 ApplyPlan，Applied=false
	calls := 0
	Expand(plan, "原查询", func(string) *retrieve.KnowledgeRetrieval {
		calls++
		return nil
	})
	if calls != 0 {
		t.Fatalf("未生效的计划不应触发检索，调用 %d 次", calls)
	}
}

func TestMergeChunks(t *testing.T) {
	chunk := func(docID int64, index int) retrieve.RetrievedChunk {
		return retrieve.RetrievedChunk{DocumentID: docID, ChunkIndex: index}
	}
	queries := []QueryResult{
		{retrieval: &retrieve.KnowledgeRetrieval{Chunks: []retrieve.RetrievedChunk{chunk(1, 0), chunk(1, 1)}}},
		{retrieval: &retrieve.KnowledgeRetrieval{Chunks: []retrieve.RetrievedChunk{chunk(2, 0), chunk(1, 0)}}},
		{retrieval: nil},
	}
	got := MergeChunks(queries, 10)
	// 交错顺序：1:0, 2:0, 1:1（1:0 第二路重复被跳过）
	want := []retrieve.RetrievedChunk{chunk(1, 0), chunk(2, 0), chunk(1, 1)}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("MergeChunks = %v, want %v", got, want)
	}
	if limited := MergeChunks(queries, 2); len(limited) != 2 {
		t.Fatalf("limit 未生效: %v", limited)
	}
}

func TestAggregatePipeline(t *testing.T) {
	got := AggregatePipeline([]QueryResult{
		{Pipeline: retrieve.PipelineStats{VectorCandidates: 10, RerankApplied: true, RerankModel: "bge", RerankError: "超时", AdaptiveQueries: []string{"q1", ""}}},
		{Pipeline: retrieve.PipelineStats{KeywordCandidates: 5, RerankApplied: false, RerankError: "超时", AdaptiveQueries: []string{"q2"}}},
	})
	if got.VectorCandidates != 10 || got.KeywordCandidates != 5 {
		t.Fatalf("候选数累加错误: %+v", got)
	}
	if !got.RerankApplied || got.RerankModel != "bge" {
		t.Fatalf("重排状态错误: %+v", got)
	}
	if got.RerankError != "超时" {
		t.Fatalf("重复错误应去重: %q", got.RerankError)
	}
	if !reflect.DeepEqual(got.AdaptiveQueries, []string{"q1", "q2"}) {
		t.Fatalf("AdaptiveQueries = %v", got.AdaptiveQueries)
	}
}

func TestTruncateError(t *testing.T) {
	if TruncateError(nil) != "" {
		t.Fatal("nil 错误应返回空串")
	}
	long := errors.New(string(make([]rune, 300)))
	if got := TruncateError(long); len([]rune(got)) != 221 { // 220 + 省略号
		t.Fatalf("截断长度 = %d", len([]rune(got)))
	}
}
