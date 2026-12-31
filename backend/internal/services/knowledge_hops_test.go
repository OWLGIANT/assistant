package services

import (
	"context"
	"github.com/OWLGIANT/assistant/pkg/knowledge/retrieve"
	"github.com/OWLGIANT/assistant/pkg/tool"
	"strings"
	"testing"
)

func TestConflictingEvidence(t *testing.T) {
	facts := map[string]evidenceValue{}
	a := retrieve.RetrievedChunk{KnowledgeBaseID: 1, Content: "年假天数：10", Source: "旧版"}
	b := retrieve.RetrievedChunk{KnowledgeBaseID: 2, Content: "年假天数：12", Source: "新版"}
	if checkConflicts(facts, a) != "" || !strings.Contains(checkConflicts(facts, b), "旧版") {
		t.Fatal("未保留跨库冲突来源")
	}
}
func TestTableValue(t *testing.T) {
	data := []byte("部门,金额\nA,0.1\nB,5\nA,0.2\n")
	result, err := tableValue("test.csv", data, "sum", "金额", "部门", "A")
	if err != nil || !strings.Contains(result, "0.3") {
		t.Fatal(result, err)
	}
	if _, err = tableValue("test.csv", data, "sum", "未知", "", ""); err == nil {
		t.Fatal("不存在的列")
	}
}
func TestFollowupGuards(t *testing.T) {
	s := &ChatService{}
	for _, test := range []struct {
		query  string
		budget int
	}{{"重 复", 100}, {"新问题", 0}} {
		p := tool.NewPolicy()
		s.startSearch(p, "user", nil, "重复", &retrieve.KnowledgeRetrieval{}, test.budget, 3, nil)
		if _, refs, stop := p.KnowledgeSearch(context.Background(), map[string]any{"query": test.query}); !stop || len(refs) != 0 {
			t.Fatal(test)
		}
	}
}
func TestZeroScores(t *testing.T) {
	s := &EvaluationService{}
	report := s.convertToDBReport(1, &retrieve.EvaluationReport{ChunkLabeledCases: 1})
	if report.AvgRecallAt10 == nil || *report.AvgRecallAt10 != 0 || report.DocumentHitRate != nil {
		t.Fatal(report)
	}
}
