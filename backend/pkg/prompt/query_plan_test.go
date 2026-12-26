package prompt

import (
	"encoding/json"
	"testing"
)

func TestBuildQueryPlanPrompt(t *testing.T) {
	tests := []struct {
		name string
		req  QueryPlanRequest
		want string // 检查是否包含关键内容
	}{
		{
			name: "简单查询",
			req: QueryPlanRequest{
				Query: "X100 Pro 电池能用几天",
			},
			want: "X100 Pro 电池能用几天",
		},
		{
			name: "带对话历史",
			req: QueryPlanRequest{
				Query:   "那 X300 呢",
				History: []string{"用户: X100 Pro 电池能用几天", "助手: X100 Pro 电池续航约 2-3 天"},
			},
			want: "对话历史",
		},
		{
			name: "带上下文",
			req: QueryPlanRequest{
				Query:   "会员多少钱",
				Context: "用户正在查看会员页面",
			},
			want: "上下文",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := BuildQueryPlanPrompt(tt.req)
			if got == "" {
				t.Errorf("BuildQueryPlanPrompt() = empty")
			}
			// 检查是否包含用户问题
			if !contains(got, tt.req.Query) {
				t.Errorf("Prompt 未包含用户问题: %s", tt.req.Query)
			}
		})
	}
}

func TestParseQueryPlanResponse(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{
			name: "标准 JSON",
			input: `{
				"intent": "fact",
				"analysis": "查询产品续航信息",
				"rewritten_query": "X100 Pro 电池续航时间",
				"hypothetical_answer": "X100 Pro 配备 5000mAh 电池，正常使用下续航约 2-3 天。",
				"entities": ["X100 Pro"],
				"aliases": ["X100Pro"],
				"subqueries": ["X100 Pro 电池容量", "X100 Pro 续航"]
			}`,
			wantErr: false,
		},
		{
			name: "带 Markdown 代码块",
			input: "```json\n" + `{
				"intent": "fact",
				"analysis": "测试",
				"rewritten_query": "测试查询",
				"hypothetical_answer": "测试答案",
				"entities": [],
				"aliases": [],
				"subqueries": []
			}` + "\n```",
			wantErr: false,
		},
		{
			name:    "无效 JSON",
			input:   `{invalid json}`,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseQueryPlanResponse(tt.input)
			if (err != nil) != tt.wantErr {
				t.Errorf("ParseQueryPlanResponse() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr && got == nil {
				t.Errorf("ParseQueryPlanResponse() = nil")
			}
		})
	}
}

func TestValidateQueryPlanResponse(t *testing.T) {
	tests := []struct {
		name    string
		resp    QueryPlanResponse
		wantErr bool
	}{
		{
			name: "有效响应",
			resp: QueryPlanResponse{
				Intent:             "fact",
				Analysis:           "查询产品信息",
				RewrittenQuery:     "X100 Pro 电池续航",
				HypotheticalAnswer: "X100 Pro 续航约 2-3 天",
				Entities:           []string{"X100 Pro"},
				Aliases:            []string{"X100Pro"},
				Subqueries:         []string{"X100 Pro 电池"},
			},
			wantErr: false,
		},
		{
			name: "rewritten_query 为空",
			resp: QueryPlanResponse{
				Intent:         "fact",
				RewrittenQuery: "",
			},
			wantErr: true,
		},
		{
			name: "rewritten_query 超长",
			resp: QueryPlanResponse{
				Intent:         "fact",
				RewrittenQuery: string(make([]byte, 200)),
			},
			wantErr: true,
		},
		{
			name: "无效 intent",
			resp: QueryPlanResponse{
				Intent:         "invalid",
				RewrittenQuery: "测试",
			},
			wantErr: true,
		},
		{
			name: "subqueries 过多",
			resp: QueryPlanResponse{
				Intent:         "fact",
				RewrittenQuery: "测试",
				Subqueries:     []string{"1", "2", "3", "4", "5"},
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.resp.Validate()
			if (err != nil) != tt.wantErr {
				t.Errorf("Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestQueryPlanResponseJSON(t *testing.T) {
	// 测试 JSON 序列化和反序列化
	original := QueryPlanResponse{
		Intent:             "compare",
		Analysis:           "对比两个产品",
		RewrittenQuery:     "X100 和 X300 的区别",
		HypotheticalAnswer: "X100 和 X300 在性能、价格等方面有所不同",
		Entities:           []string{"X100", "X300"},
		Aliases:            []string{"X100Pro", "X300Ultra"},
		Subqueries:         []string{"X100 规格", "X300 规格"},
	}

	// 序列化
	data, err := json.Marshal(original)
	if err != nil {
		t.Fatalf("JSON 序列化失败: %v", err)
	}

	// 反序列化
	var decoded QueryPlanResponse
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("JSON 反序列化失败: %v", err)
	}

	// 验证
	if decoded.Intent != original.Intent {
		t.Errorf("Intent = %s, want %s", decoded.Intent, original.Intent)
	}
	if decoded.RewrittenQuery != original.RewrittenQuery {
		t.Errorf("RewrittenQuery = %s, want %s", decoded.RewrittenQuery, original.RewrittenQuery)
	}
}

// 辅助函数
func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > len(substr) && findSubstring(s, substr))
}

func findSubstring(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
