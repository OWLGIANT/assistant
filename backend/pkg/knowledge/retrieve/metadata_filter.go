// Package retrieve 提供知识库检索能力。
package retrieve

import "github.com/OWLGIANT/assistant/internal/store"

// MetadataFilter 文档元数据过滤条件（预过滤：在检索前缩小文档范围）。
//
// 设计参考：
//   - Dify 支持字符串、数字、时间三种类型
//   - 过滤必须对三路召回（向量、关键词、图谱）同时生效
//   - 权限相关过滤由系统强制添加，不依赖大模型推断
type MetadataFilter struct {
	Attributes map[string]string `json:"attributes,omitempty"`
	AsOf       string            `json:"as_of,omitempty"`
	DocumentID int64             `json:"document_id,omitempty"`
	// 字符串类型过滤（支持 Dify 的 8 种操作符）
	GameVersion   *StringFilter `json:"game_version,omitempty"`
	GamePlatform  *StringFilter `json:"game_platform,omitempty"`
	MedicalSource *StringFilter `json:"medical_source,omitempty"`

	// 时间类型过滤（ISO 8601 日期字符串：YYYY-MM-DD）
	PublishedAfter  *string `json:"published_after,omitempty"`  // 大于等于此日期
	PublishedBefore *string `json:"published_before,omitempty"` // 小于等于此日期

	MedicalReviewedAfter  *string `json:"medical_reviewed_after,omitempty"`
	MedicalReviewedBefore *string `json:"medical_reviewed_before,omitempty"`
}

// StringFilter 字符串类型字段的过滤条件。
//
// 操作符说明（参考 Dify）：
//   - eq: 等于
//   - ne: 不等于
//   - contains: 包含指定文本
//   - not_contains: 不包含指定文本
//   - starts_with: 以指定文本开头
//   - ends_with: 以指定文本结尾
//   - is_empty: 字段为空（Value 忽略）
//   - is_not_empty: 字段不为空（Value 忽略）
type StringFilter struct {
	Operator string `json:"operator"` // 操作符
	Value    string `json:"value"`    // 比较值（is_empty 和 is_not_empty 操作符不需要）
}

// IsEmpty 判断元数据过滤器是否为空。
func (f *MetadataFilter) IsEmpty() bool {
	if f == nil {
		return true
	}
	return len(f.Attributes) == 0 && f.AsOf == "" && f.DocumentID == 0 && f.GameVersion == nil &&
		f.GamePlatform == nil &&
		f.MedicalSource == nil &&
		f.PublishedAfter == nil &&
		f.PublishedBefore == nil &&
		f.MedicalReviewedAfter == nil &&
		f.MedicalReviewedBefore == nil
}

// StoreFilter 转换为 store 层的元数据过滤类型（避免循环依赖）。
func StoreFilter(f *MetadataFilter) *store.MetadataFilter {
	if f == nil || f.IsEmpty() {
		return nil
	}

	storeFilter := &store.MetadataFilter{Attributes: f.Attributes, AsOf: f.AsOf, DocumentID: f.DocumentID,
		PublishedAfter:        f.PublishedAfter,
		PublishedBefore:       f.PublishedBefore,
		MedicalReviewedAfter:  f.MedicalReviewedAfter,
		MedicalReviewedBefore: f.MedicalReviewedBefore,
	}

	if f.GameVersion != nil {
		storeFilter.GameVersion = &store.StringFilter{
			Operator: f.GameVersion.Operator,
			Value:    f.GameVersion.Value,
		}
	}
	if f.GamePlatform != nil {
		storeFilter.GamePlatform = &store.StringFilter{
			Operator: f.GamePlatform.Operator,
			Value:    f.GamePlatform.Value,
		}
	}
	if f.MedicalSource != nil {
		storeFilter.MedicalSource = &store.StringFilter{
			Operator: f.MedicalSource.Operator,
			Value:    f.MedicalSource.Value,
		}
	}

	return storeFilter
}
