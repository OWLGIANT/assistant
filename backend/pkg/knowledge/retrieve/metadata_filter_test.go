package retrieve

import (
	"testing"

	"github.com/OWLGIANT/assistant/internal/store"
)

func TestMetadataFilter_IsEmpty(t *testing.T) {
	tests := []struct {
		name   string
		filter *MetadataFilter
		want   bool
	}{
		{
			name:   "nil过滤器",
			filter: nil,
			want:   true,
		},
		{
			name:   "空过滤器",
			filter: &MetadataFilter{},
			want:   true,
		},
		{
			name: "有GameVersion过滤",
			filter: &MetadataFilter{
				GameVersion: &StringFilter{Operator: "eq", Value: "1.5.0"},
			},
			want: false,
		},
		{
			name: "有时间过滤",
			filter: &MetadataFilter{
				PublishedAfter: ptrString("2024-01-01"),
			},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.filter.IsEmpty(); got != tt.want {
				t.Errorf("IsEmpty() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestToStoreMetadataFilter(t *testing.T) {
	tests := []struct {
		name   string
		filter *MetadataFilter
		want   *store.MetadataFilter
	}{
		{
			name:   "nil输入",
			filter: nil,
			want:   nil,
		},
		{
			name:   "空过滤器",
			filter: &MetadataFilter{},
			want:   nil,
		},
		{
			name: "完整过滤器",
			filter: &MetadataFilter{
				GameVersion:  &StringFilter{Operator: "eq", Value: "1.5.0"},
				GamePlatform: &StringFilter{Operator: "contains", Value: "PC"},
				PublishedAfter: ptrString("2024-01-01"),
			},
			want: &store.MetadataFilter{
				GameVersion:    &store.StringFilter{Operator: "eq", Value: "1.5.0"},
				GamePlatform:   &store.StringFilter{Operator: "contains", Value: "PC"},
				PublishedAfter: ptrString("2024-01-01"),
			},
		},
		{
			name: "只有字符串过滤",
			filter: &MetadataFilter{
				DomainType: &StringFilter{Operator: "ne", Value: "general"},
			},
			want: &store.MetadataFilter{
				DomainType: &store.StringFilter{Operator: "ne", Value: "general"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := toStoreMetadataFilter(tt.filter)
			if (got == nil) != (tt.want == nil) {
				t.Errorf("toStoreMetadataFilter() = %v, want %v", got, tt.want)
				return
			}
			if got == nil {
				return
			}
			// 检查字段是否正确转换
			if !stringFilterEqual(got.GameVersion, tt.want.GameVersion) {
				t.Errorf("GameVersion = %+v, want %+v", got.GameVersion, tt.want.GameVersion)
			}
			if !stringFilterEqual(got.GamePlatform, tt.want.GamePlatform) {
				t.Errorf("GamePlatform = %+v, want %+v", got.GamePlatform, tt.want.GamePlatform)
			}
		})
	}
}

// 辅助函数
func ptrString(s string) *string {
	return &s
}

func stringFilterEqual(a, b *store.StringFilter) bool {
	if (a == nil) != (b == nil) {
		return false
	}
	if a == nil {
		return true
	}
	return a.Operator == b.Operator && a.Value == b.Value
}
