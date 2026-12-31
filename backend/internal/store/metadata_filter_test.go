package store

import (
	"testing"
)

func TestBuildMetadataFilterSQL(t *testing.T) {
	tests := []struct {
		name     string
		filter   *MetadataFilter
		alias    string
		wantSQL  string
		wantArgs int
	}{
		{
			name:     "nil过滤器",
			filter:   nil,
			alias:    "d",
			wantSQL:  "",
			wantArgs: 0,
		},
		{
			name: "GameVersion等于过滤",
			filter: &MetadataFilter{
				GameVersion: &StringFilter{Operator: "eq", Value: "1.5.0"},
			},
			alias:    "d",
			wantSQL:  "(d.game_version = ?)",
			wantArgs: 1,
		},
		{
			name: "时间范围过滤",
			filter: &MetadataFilter{
				PublishedAfter:  ptrString("2024-01-01"),
				PublishedBefore: ptrString("2024-12-31"),
			},
			alias:    "d",
			wantSQL:  "(d.published_at >= ? AND d.published_at <= ?)",
			wantArgs: 2,
		},
		{
			name: "复合过滤",
			filter: &MetadataFilter{
				GameVersion:    &StringFilter{Operator: "eq", Value: "1.5.0"},
				GamePlatform:   &StringFilter{Operator: "contains", Value: "PC"},
				PublishedAfter: ptrString("2024-01-01"),
			},
			alias:    "d",
			wantSQL:  "(d.game_version = ? AND d.game_platform LIKE ? AND d.published_at >= ?)",
			wantArgs: 3,
		},
		{
			name: "is_empty操作符",
			filter: &MetadataFilter{
				MedicalSource: &StringFilter{Operator: "is_empty"},
			},
			alias:    "d",
			wantSQL:  "((d.medical_source IS NULL OR d.medical_source = ''))",
			wantArgs: 0,
		},
		{
			name: "contains操作符",
			filter: &MetadataFilter{
				MedicalSource: &StringFilter{Operator: "contains", Value: "medical"},
			},
			alias:    "d",
			wantSQL:  "(d.medical_source LIKE ?)",
			wantArgs: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sql, args := buildMetadataFilterSQL(tt.filter, tt.alias)
			if sql != tt.wantSQL {
				t.Errorf("SQL = %q, want %q", sql, tt.wantSQL)
			}
			if len(args) != tt.wantArgs {
				t.Errorf("args length = %d, want %d", len(args), tt.wantArgs)
			}
		})
	}
}

func TestBuildStringFilterSQL(t *testing.T) {
	tests := []struct {
		name     string
		column   string
		filter   *StringFilter
		wantSQL  string
		wantArgs int
	}{
		{
			name:     "eq操作符",
			column:   "d.game_version",
			filter:   &StringFilter{Operator: "eq", Value: "1.5.0"},
			wantSQL:  "d.game_version = ?",
			wantArgs: 1,
		},
		{
			name:     "ne操作符",
			column:   "d.status",
			filter:   &StringFilter{Operator: "ne", Value: "draft"},
			wantSQL:  "d.status != ?",
			wantArgs: 1,
		},
		{
			name:     "contains操作符",
			column:   "d.title",
			filter:   &StringFilter{Operator: "contains", Value: "API"},
			wantSQL:  "d.title LIKE ?",
			wantArgs: 1,
		},
		{
			name:     "not_contains操作符",
			column:   "d.title",
			filter:   &StringFilter{Operator: "not_contains", Value: "deprecated"},
			wantSQL:  "d.title NOT LIKE ?",
			wantArgs: 1,
		},
		{
			name:     "starts_with操作符",
			column:   "d.path",
			filter:   &StringFilter{Operator: "starts_with", Value: "/api/v2"},
			wantSQL:  "d.path LIKE ?",
			wantArgs: 1,
		},
		{
			name:     "ends_with操作符",
			column:   "d.path",
			filter:   &StringFilter{Operator: "ends_with", Value: ".md"},
			wantSQL:  "d.path LIKE ?",
			wantArgs: 1,
		},
		{
			name:     "is_empty操作符",
			column:   "d.description",
			filter:   &StringFilter{Operator: "is_empty"},
			wantSQL:  "(d.description IS NULL OR d.description = '')",
			wantArgs: 0,
		},
		{
			name:     "is_not_empty操作符",
			column:   "d.description",
			filter:   &StringFilter{Operator: "is_not_empty"},
			wantSQL:  "(d.description IS NOT NULL AND d.description != '')",
			wantArgs: 0,
		},
		{
			name:     "未知操作符",
			column:   "d.field",
			filter:   &StringFilter{Operator: "unknown", Value: "test"},
			wantSQL:  "",
			wantArgs: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sql, args := buildStringFilterSQL(tt.column, tt.filter)
			if sql != tt.wantSQL {
				t.Errorf("SQL = %q, want %q", sql, tt.wantSQL)
			}
			if len(args) != tt.wantArgs {
				t.Errorf("args length = %d, want %d", len(args), tt.wantArgs)
			}
		})
	}
}

func TestEscapeLike(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "普通文本",
			input: "normal text",
			want:  "normal text",
		},
		{
			name:  "包含百分号",
			input: "50% discount",
			want:  "50\\% discount",
		},
		{
			name:  "包含下划线",
			input: "user_name",
			want:  "user\\_name",
		},
		{
			name:  "包含反斜杠",
			input: "path\\to\\file",
			want:  "path\\\\to\\\\file",
		},
		{
			name:  "混合特殊字符",
			input: "test_%\\data",
			want:  "test\\_\\%\\\\data",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := escapeLike(tt.input); got != tt.want {
				t.Errorf("escapeLike() = %q, want %q", got, tt.want)
			}
		})
	}
}

// 辅助函数
func ptrString(s string) *string {
	return &s
}
