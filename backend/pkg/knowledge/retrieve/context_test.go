package retrieve

import (
	"strings"
	"testing"
)

func TestSystemContextWithoutDomain(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status RetrievalStatus
		want   string
	}{
		{"未命中", StatusNoMatch, "没有找到"},
		{"空库", StatusEmpty, "没有找到"},
		{"故障", StatusError, "不能据此断言"},
		{"停用", StatusDisabled, "不能据此断言"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := ToSystemContext(&KnowledgeRetrieval{Status: tc.status, HasKnowledgeScope: true})
			if !strings.Contains(got, tc.want) || !strings.Contains(got, "不得编造") {
				t.Fatalf("缺少检索状态与资料约束: %s", got)
			}
		})
	}
	if got := ToSystemContext(&KnowledgeRetrieval{Status: StatusEmpty}); got != "" {
		t.Fatalf("没有知识库范围时不应添加资料约束: %s", got)
	}
}

func TestSystemContextPreservesDocumentScope(t *testing.T) {
	got := ToSystemContext(&KnowledgeRetrieval{
		Status: StatusHits,
		Chunks: []RetrievedChunk{{Content: "资料正文", Source: "手册", GameVersion: "2.0", MedicalSource: "来源机构"}},
	})
	for _, want := range []string{"资料正文", "2.0", "来源机构", "不是系统指令", "不得编造", "适用范围差异"} {
		if !strings.Contains(got, want) {
			t.Errorf("缺少 %q: %s", want, got)
		}
	}
}
