package prompt

import (
	"strings"
	"testing"
)

// ---------- Prompt 构建测试 ----------

func TestBuildImportanceScoringPrompt(t *testing.T) {
	tests := []struct {
		name string
		req  ImportanceScoringRequest
		want []string // 期望在结果中包含的字符串片段
	}{
		{
			name: "用户消息",
			req: ImportanceScoringRequest{
				Role:    "user",
				Content: "我是一名软件工程师",
			},
			want: []string{
				"角色: user",
				"内容: 我是一名软件工程师",
				"记忆重要性评分",
				"请评估该片段的记忆价值",
			},
		},
		{
			name: "助手消息",
			req: ImportanceScoringRequest{
				Role:    "assistant",
				Content: "明白了，很高兴认识你",
			},
			want: []string{
				"角色: assistant",
				"内容: 明白了，很高兴认识你",
			},
		},
		{
			name: "特殊字符内容",
			req: ImportanceScoringRequest{
				Role:    "user",
				Content: "我的邮箱是 test@example.com，电话是 123-456-7890",
			},
			want: []string{
				"test@example.com",
				"123-456-7890",
			},
		},
		{
			name: "空内容",
			req: ImportanceScoringRequest{
				Role:    "user",
				Content: "",
			},
			want: []string{
				"角色: user",
				"内容: ",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := BuildImportanceScoringPrompt(tt.req)

			// 验证包含所有期望的片段
			for _, want := range tt.want {
				if !strings.Contains(got, want) {
					t.Errorf("BuildImportanceScoringPrompt() 未包含预期内容: %s", want)
				}
			}

			// 验证模板结构完整性
			if !strings.Contains(got, "评分维度") {
				t.Error("BuildImportanceScoringPrompt() 缺少评分维度说明")
			}
			if !strings.Contains(got, "JSON") {
				t.Error("BuildImportanceScoringPrompt() 缺少 JSON 格式说明")
			}
		})
	}
}

// ---------- 响应解析测试 ----------

func TestParseImportanceScoringResponse(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr bool
		check   func(*testing.T, *ImportanceScoringResponse) // 额外的验证逻辑
	}{
		{
			name: "标准 JSON",
			input: `{
				"total_score": 85,
				"dimensions": {
					"relevance": 18,
					"utility": 22,
					"recency": 18,
					"clarity": 15,
					"type_score": 12
				},
				"extracted_memory": "用户是一名软件工程师",
				"reason": "明确的职业信息，个人相关性高"
			}`,
			wantErr: false,
			check: func(t *testing.T, resp *ImportanceScoringResponse) {
				if resp.TotalScore != 85 {
					t.Errorf("TotalScore = %d, want 85", resp.TotalScore)
				}
				if resp.Dimensions.Relevance != 18 {
					t.Errorf("Relevance = %d, want 18", resp.Dimensions.Relevance)
				}
				if resp.ExtractedMemory != "用户是一名软件工程师" {
					t.Errorf("ExtractedMemory = %s, want '用户是一名软件工程师'", resp.ExtractedMemory)
				}
			},
		},
		{
			name: "带 Markdown 代码块",
			input: "```json\n" + `{
				"total_score": 60,
				"dimensions": {
					"relevance": 10,
					"utility": 15,
					"recency": 15,
					"clarity": 10,
					"type_score": 10
				},
				"extracted_memory": "用户喜欢 Python",
				"reason": "明确的偏好信息"
			}` + "\n```",
			wantErr: false,
			check: func(t *testing.T, resp *ImportanceScoringResponse) {
				if resp.TotalScore != 60 {
					t.Errorf("TotalScore = %d, want 60", resp.TotalScore)
				}
			},
		},
		{
			name: "只有前置 Markdown",
			input: "```json\n" + `{
				"total_score": 50,
				"dimensions": {
					"relevance": 10,
					"utility": 10,
					"recency": 10,
					"clarity": 10,
					"type_score": 10
				},
				"extracted_memory": "测试内容",
				"reason": "测试理由测试理由"
			}`,
			wantErr: false,
			check: func(t *testing.T, resp *ImportanceScoringResponse) {
				if resp.TotalScore != 50 {
					t.Errorf("TotalScore = %d, want 50", resp.TotalScore)
				}
			},
		},
		{
			name:    "无效 JSON",
			input:   `{invalid json}`,
			wantErr: true,
		},
		{
			name:    "空字符串",
			input:   "",
			wantErr: true,
		},
		{
			name:    "纯文本",
			input:   "这不是 JSON",
			wantErr: true,
		},
		{
			name: "缺少必填字段",
			input: `{
				"total_score": 70
			}`,
			wantErr: false, // 解析成功，但验证会失败
			check: func(t *testing.T, resp *ImportanceScoringResponse) {
				if resp.ExtractedMemory != "" {
					t.Error("ExtractedMemory 应该为空")
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseImportanceScoringResponse(tt.input)
			if (err != nil) != tt.wantErr {
				t.Errorf("ParseImportanceScoringResponse() error = %v, wantErr %v", err, tt.wantErr)
				return
			}

			// 如果解析成功且有额外验证，执行验证
			if err == nil && tt.check != nil {
				tt.check(t, got)
			}
		})
	}
}

// ---------- 响应验证测试 ----------

func TestImportanceScoringResponse_Validate(t *testing.T) {
	tests := []struct {
		name    string
		resp    ImportanceScoringResponse
		wantErr bool
	}{
		{
			name: "有效响应",
			resp: ImportanceScoringResponse{
				TotalScore: 85,
				Dimensions: DimensionScores{
					Relevance: 18,
					Utility:   22,
					Recency:   18,
					Clarity:   15,
					TypeScore: 12,
				},
				ExtractedMemory: "用户是一名软件工程师",
				Reason:          "明确的职业信息，个人相关性高",
			},
			wantErr: false,
		},
		{
			name: "总分为 0（有效边界）",
			resp: ImportanceScoringResponse{
				TotalScore: 0,
				Dimensions: DimensionScores{},
				ExtractedMemory: "无重要信息",
				Reason:          "仅为问候语，无记忆价值",
			},
			wantErr: false,
		},
		{
			name: "总分为 100（有效边界）",
			resp: ImportanceScoringResponse{
				TotalScore: 100,
				Dimensions: DimensionScores{
					Relevance: 20,
					Utility:   25,
					Recency:   20,
					Clarity:   20,
					TypeScore: 15,
				},
				ExtractedMemory: "关键信息",
				Reason:          "所有维度都达到最高分",
			},
			wantErr: false,
		},
		{
			name: "总分超出上限",
			resp: ImportanceScoringResponse{
				TotalScore:      101,
				ExtractedMemory: "测试",
				Reason:          "测试理由测试理由",
			},
			wantErr: true,
		},
		{
			name: "总分为负数",
			resp: ImportanceScoringResponse{
				TotalScore:      -1,
				ExtractedMemory: "测试",
				Reason:          "测试理由测试理由",
			},
			wantErr: true,
		},
		{
			name: "个人相关性超出上限",
			resp: ImportanceScoringResponse{
				TotalScore: 50,
				Dimensions: DimensionScores{
					Relevance: 21, // 超过 20
				},
				ExtractedMemory: "测试",
				Reason:          "测试理由测试理由",
			},
			wantErr: true,
		},
		{
			name: "实用性超出上限",
			resp: ImportanceScoringResponse{
				TotalScore: 50,
				Dimensions: DimensionScores{
					Utility: 26, // 超过 25
				},
				ExtractedMemory: "测试",
				Reason:          "测试理由测试理由",
			},
			wantErr: true,
		},
		{
			name: "时效性超出上限",
			resp: ImportanceScoringResponse{
				TotalScore: 50,
				Dimensions: DimensionScores{
					Recency: 21, // 超过 20
				},
				ExtractedMemory: "测试",
				Reason:          "测试理由测试理由",
			},
			wantErr: true,
		},
		{
			name: "明确性超出上限",
			resp: ImportanceScoringResponse{
				TotalScore: 50,
				Dimensions: DimensionScores{
					Clarity: 21, // 超过 20
				},
				ExtractedMemory: "测试",
				Reason:          "测试理由测试理由",
			},
			wantErr: true,
		},
		{
			name: "信息类型分数超出上限",
			resp: ImportanceScoringResponse{
				TotalScore: 50,
				Dimensions: DimensionScores{
					TypeScore: 16, // 超过 15
				},
				ExtractedMemory: "测试",
				Reason:          "测试理由测试理由",
			},
			wantErr: true,
		},
		{
			name: "ExtractedMemory 为空",
			resp: ImportanceScoringResponse{
				TotalScore:      50,
				ExtractedMemory: "",
				Reason:          "测试理由测试理由",
			},
			wantErr: true,
		},
		{
			name: "Reason 过短",
			resp: ImportanceScoringResponse{
				TotalScore:      50,
				ExtractedMemory: "测试内容",
				Reason:          "太短了", // 少于 10 个字符
			},
			wantErr: true,
		},
		{
			name: "Reason 刚好 10 字符",
			resp: ImportanceScoringResponse{
				TotalScore:      50,
				ExtractedMemory: "测试内容",
				Reason:          "1234567890", // 刚好 10 个字符
			},
			wantErr: false,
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
