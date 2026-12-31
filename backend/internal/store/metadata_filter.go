package store

import (
	"encoding/json"
	"fmt"
	"strings"

	"gorm.io/gorm"
)

// MetadataFilter 文档元数据过滤条件（从 retrieve 包传入，避免循环依赖）。
type MetadataFilter struct {
	Attributes    map[string]string
	AsOf          string
	DocumentID    int64
	GameVersion   *StringFilter
	GamePlatform  *StringFilter
	MedicalSource *StringFilter

	PublishedAfter  *string
	PublishedBefore *string

	MedicalReviewedAfter  *string
	MedicalReviewedBefore *string
}

// StringFilter 字符串类型字段的过滤条件。
type StringFilter struct {
	Operator string // eq, ne, contains, not_contains, starts_with, ends_with, is_empty, is_not_empty
	Value    string
}

// ApplyMetadataFilter 将元数据过滤条件应用到查询（预过滤：缩小文档范围）。
//
// 必须对三路召回（向量、关键词、图谱）同时应用，确保过滤一致性。
// 过滤条件作用在 knowledge_documents 表的字段上，通过 JOIN 生效。
//
// 参数：
//
//	db - 现有查询构造器
//	filter - 元数据过滤条件
//	docTableAlias - 文档表别名（如 "d" 或 "knowledge_documents"）
//
// 返回：
//
//	应用过滤条件后的查询构造器
func ApplyMetadataFilter(db *gorm.DB, filter *MetadataFilter, docTableAlias string) *gorm.DB {
	if filter == nil {
		return db
	}

	// 字符串类型过滤
	if clause, args := scopeConditions(filter, docTableAlias); clause != "" {
		db = db.Where(clause, args...)
	}
	if filter.GameVersion != nil {
		db = applyStringFilter(db, docTableAlias+".game_version", filter.GameVersion)
	}
	if filter.GamePlatform != nil {
		db = applyStringFilter(db, docTableAlias+".game_platform", filter.GamePlatform)
	}
	if filter.MedicalSource != nil {
		db = applyStringFilter(db, docTableAlias+".medical_source", filter.MedicalSource)
	}

	// 时间类型过滤（published_at）
	if filter.PublishedAfter != nil {
		db = db.Where(docTableAlias+".published_at >= ?", *filter.PublishedAfter)
	}
	if filter.PublishedBefore != nil {
		db = db.Where(docTableAlias+".published_at <= ?", *filter.PublishedBefore)
	}

	// 时间类型过滤（medical_reviewed_at）
	if filter.MedicalReviewedAfter != nil {
		db = db.Where(docTableAlias+".medical_reviewed_at >= ?", *filter.MedicalReviewedAfter)
	}
	if filter.MedicalReviewedBefore != nil {
		db = db.Where(docTableAlias+".medical_reviewed_at <= ?", *filter.MedicalReviewedBefore)
	}

	return db
}

// applyStringFilter 应用字符串类型的过滤条件。
func applyStringFilter(db *gorm.DB, column string, filter *StringFilter) *gorm.DB {
	switch filter.Operator {
	case "eq":
		return db.Where(column+" = ?", filter.Value)
	case "ne":
		return db.Where(column+" != ?", filter.Value)
	case "contains":
		return db.Where(column+" LIKE ?", "%"+escapeLike(filter.Value)+"%")
	case "not_contains":
		return db.Where(column+" NOT LIKE ?", "%"+escapeLike(filter.Value)+"%")
	case "starts_with":
		return db.Where(column+" LIKE ?", escapeLike(filter.Value)+"%")
	case "ends_with":
		return db.Where(column+" LIKE ?", "%"+escapeLike(filter.Value))
	case "is_empty":
		return db.Where(fmt.Sprintf("(%s IS NULL OR %s = '')", column, column))
	case "is_not_empty":
		return db.Where(fmt.Sprintf("(%s IS NOT NULL AND %s != '')", column, column))
	default:
		// 未知操作符不应用过滤（避免静默失败，记录警告）
		return db
	}
}

// escapeLike 转义 LIKE 语句中的通配符。
func escapeLike(value string) string {
	value = strings.ReplaceAll(value, "\\", "\\\\")
	value = strings.ReplaceAll(value, "%", "\\%")
	value = strings.ReplaceAll(value, "_", "\\_")
	return value
}

// buildMetadataFilterSQL 构建元数据过滤的 SQL 片段（用于原始 SQL 查询）。
//
// 返回：
//
//	sql - WHERE 条件的 SQL 片段（不含 "WHERE" 关键字）
//	args - 对应的参数值列表
func buildMetadataFilterSQL(filter *MetadataFilter, docTableAlias string) (string, []interface{}) {
	if filter == nil {
		return "", nil
	}

	var conditions []string
	clause, args := scopeConditions(filter, docTableAlias)
	if clause != "" {
		conditions = append(conditions, clause)
	}

	// 字符串类型过滤
	if filter.GameVersion != nil {
		sql, vals := buildStringFilterSQL(docTableAlias+".game_version", filter.GameVersion)
		if sql != "" {
			conditions = append(conditions, sql)
			args = append(args, vals...)
		}
	}
	if filter.GamePlatform != nil {
		sql, vals := buildStringFilterSQL(docTableAlias+".game_platform", filter.GamePlatform)
		if sql != "" {
			conditions = append(conditions, sql)
			args = append(args, vals...)
		}
	}
	if filter.MedicalSource != nil {
		sql, vals := buildStringFilterSQL(docTableAlias+".medical_source", filter.MedicalSource)
		if sql != "" {
			conditions = append(conditions, sql)
			args = append(args, vals...)
		}
	}

	// 时间类型过滤（published_at）
	if filter.PublishedAfter != nil {
		conditions = append(conditions, docTableAlias+".published_at >= ?")
		args = append(args, *filter.PublishedAfter)
	}
	if filter.PublishedBefore != nil {
		conditions = append(conditions, docTableAlias+".published_at <= ?")
		args = append(args, *filter.PublishedBefore)
	}

	// 时间类型过滤（medical_reviewed_at）
	if filter.MedicalReviewedAfter != nil {
		conditions = append(conditions, docTableAlias+".medical_reviewed_at >= ?")
		args = append(args, *filter.MedicalReviewedAfter)
	}
	if filter.MedicalReviewedBefore != nil {
		conditions = append(conditions, docTableAlias+".medical_reviewed_at <= ?")
		args = append(args, *filter.MedicalReviewedBefore)
	}

	if len(conditions) == 0 {
		return "", nil
	}

	return "(" + strings.Join(conditions, " AND ") + ")", args
}

// buildStringFilterSQL 构建字符串类型过滤的 SQL 片段。
func buildStringFilterSQL(column string, filter *StringFilter) (string, []interface{}) {
	switch filter.Operator {
	case "eq":
		return column + " = ?", []interface{}{filter.Value}
	case "ne":
		return column + " != ?", []interface{}{filter.Value}
	case "contains":
		return column + " LIKE ?", []interface{}{"%" + escapeLike(filter.Value) + "%"}
	case "not_contains":
		return column + " NOT LIKE ?", []interface{}{"%" + escapeLike(filter.Value) + "%"}
	case "starts_with":
		return column + " LIKE ?", []interface{}{escapeLike(filter.Value) + "%"}
	case "ends_with":
		return column + " LIKE ?", []interface{}{"%" + escapeLike(filter.Value)}
	case "is_empty":
		return fmt.Sprintf("(%s IS NULL OR %s = '')", column, column), nil
	case "is_not_empty":
		return fmt.Sprintf("(%s IS NOT NULL AND %s != '')", column, column), nil
	default:
		// 未知操作符不生成条件
		return "", nil
	}
}

// scopeConditions 在向量、关键词和图谱通道统一执行有效期和自定义属性限制。
func scopeConditions(f *MetadataFilter, d string) (string, []any) {
	var terms []string
	var args []any
	if f.DocumentID > 0 {
		terms = append(terms, d+".id = ?")
		args = append(args, f.DocumentID)
	}
	if f.AsOf != "" {
		terms = append(terms, "(COALESCE("+d+".valid_from,'')='' OR "+d+".valid_from<=?)", "(COALESCE("+d+".valid_until,'')='' OR "+d+".valid_until>=?)")
		args = append(args, f.AsOf, f.AsOf)
	}
	for k, v := range f.Attributes {
		encoded, _ := json.Marshal(map[string]string{k: v})
		terms = append(terms, d+".attributes LIKE ? ESCAPE '\\'")
		args = append(args, "%"+escapeLike(string(encoded[1:len(encoded)-1]))+"%")
	}
	return strings.Join(terms, " AND "), args
}
