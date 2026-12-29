package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/lib/pq"
)

// EvaluationStoreMixin 测评数据访问层：测评集、任务、报告、结果的CRUD操作。
type EvaluationStoreMixin struct{}

// EvaluationDataset 测评数据集模型（映射 evaluation_datasets 表）。
type EvaluationDataset struct {
	ID              int64      `gorm:"primaryKey;autoIncrement"`
	UserID          string     `gorm:"column:user_id;not null;index"`
	KnowledgeBaseID *int64     `gorm:"column:knowledge_base_id;index"`
	Name            string     `gorm:"column:name;not null"`
	Description     string     `gorm:"column:description"`
	FileName        string     `gorm:"column:file_name;not null"`
	FilePath        string     `gorm:"column:file_path;not null"`
	CaseCount       int        `gorm:"column:case_count;not null;default:0"`
	CreatedAt       time.Time  `gorm:"column:created_at;not null;default:NOW()"`
	UpdatedAt       time.Time  `gorm:"column:updated_at;not null;default:NOW()"`
}

func (EvaluationDataset) TableName() string {
	return "evaluation_datasets"
}

// EvaluationRun 测评任务模型（映射 evaluation_runs 表）。
type EvaluationRun struct {
	ID              int64      `gorm:"primaryKey;autoIncrement"`
	UserID          string     `gorm:"column:user_id;not null;index"`
	DatasetID       int64      `gorm:"column:dataset_id;not null;index"`
	KnowledgeBaseID *int64     `gorm:"column:knowledge_base_id;index"`
	Status          string     `gorm:"column:status;not null;default:'pending';index"` // pending/running/completed/failed
	ConfigSnapshot  []byte     `gorm:"column:config_snapshot;type:jsonb;not null"`     // JSONB格式
	Progress        int        `gorm:"column:progress;not null;default:0"`
	CurrentCase     int        `gorm:"column:current_case;not null;default:0"`
	TotalCases      int        `gorm:"column:total_cases;not null;default:0"`
	StartedAt       *time.Time `gorm:"column:started_at"`
	CompletedAt     *time.Time `gorm:"column:completed_at"`
	ErrorMessage    string     `gorm:"column:error_message"`
	CreatedAt       time.Time  `gorm:"column:created_at;not null;default:NOW()"`
	UpdatedAt       time.Time  `gorm:"column:updated_at;not null;default:NOW()"`
}

func (EvaluationRun) TableName() string {
	return "evaluation_runs"
}

// EvaluationReport 测评报告模型（映射 evaluation_reports 表）。
type EvaluationReport struct {
	ID                       int64      `gorm:"primaryKey;autoIncrement"`
	RunID                    int64      `gorm:"column:run_id;not null;uniqueIndex"`
	Cases                    int        `gorm:"column:cases;not null;default:0"`
	SuccessfulCases          int        `gorm:"column:successful_cases;not null;default:0"`
	ChunkLabeledCases        int        `gorm:"column:chunk_labeled_cases;not null;default:0"`
	DocumentLabeledCases     int        `gorm:"column:document_labeled_cases;not null;default:0"`
	NoAnswerCases            int        `gorm:"column:no_answer_cases;not null;default:0"`
	AvgRecallAt5             *float64   `gorm:"column:avg_recall_at_5;type:numeric(10,4)"`
	AvgRecallAt10            *float64   `gorm:"column:avg_recall_at_10;type:numeric(10,4)"`
	AvgRecallAt30            *float64   `gorm:"column:avg_recall_at_30;type:numeric(10,4)"`
	AvgPrecisionAt5          *float64   `gorm:"column:avg_precision_at_5;type:numeric(10,4)"`
	AvgMRRAt10               *float64   `gorm:"column:avg_mrr_at_10;type:numeric(10,4)"`
	AvgNDCGAt10              *float64   `gorm:"column:avg_ndcg_at_10;type:numeric(10,4)"`
	DocumentHitRate          *float64   `gorm:"column:document_hit_rate;type:numeric(10,4)"`
	AvgDocumentRecallAt10    *float64   `gorm:"column:avg_document_recall_at_10;type:numeric(10,4)"`
	AvgDocumentMRRAt10       *float64   `gorm:"column:avg_document_mrr_at_10;type:numeric(10,4)"`
	NoAnswerAccuracy         *float64   `gorm:"column:no_answer_accuracy;type:numeric(10,4)"`
	IntentAccuracy           *float64   `gorm:"column:intent_accuracy;type:numeric(10,4)"`
	CreatedAt                time.Time  `gorm:"column:created_at;not null;default:NOW()"`
}

func (EvaluationReport) TableName() string {
	return "evaluation_reports"
}

// EvaluationResult 测评详细结果模型（映射 evaluation_results 表）。
type EvaluationResult struct {
	ID                   int64      `gorm:"primaryKey;autoIncrement"`
	ReportID             int64      `gorm:"column:report_id;not null;index"`
	Query                string     `gorm:"column:query;not null"`
	Intent               string     `gorm:"column:intent"`
	RetrievedKeys        []string   `gorm:"column:retrieved_keys;type:text[]"`
	RetrievedDocIDs      []int      `gorm:"column:retrieved_doc_ids;type:integer[]"`
	RecallAt5            *float64   `gorm:"column:recall_at_5;type:numeric(10,4)"`
	RecallAt10           *float64   `gorm:"column:recall_at_10;type:numeric(10,4);index"`
	RecallAt30           *float64   `gorm:"column:recall_at_30;type:numeric(10,4)"`
	PrecisionAt5         *float64   `gorm:"column:precision_at_5;type:numeric(10,4)"`
	MRRAt10              *float64   `gorm:"column:mrr_at_10;type:numeric(10,4)"`
	NDCGAt10             *float64   `gorm:"column:ndcg_at_10;type:numeric(10,4)"`
	DocumentHit          bool       `gorm:"column:document_hit;default:false"`
	DocumentRecallAt10   *float64   `gorm:"column:document_recall_at_10;type:numeric(10,4)"`
	DocumentMRRAt10      *float64   `gorm:"column:document_mrr_at_10;type:numeric(10,4)"`
	ExpectedNoAnswer     bool       `gorm:"column:expected_no_answer;default:false"`
	NoAnswerCorrect      bool       `gorm:"column:no_answer_correct;default:false"`
	ExpectedIntentHit    bool       `gorm:"column:expected_intent_hit;default:false"`
	Error                string     `gorm:"column:error"`
	CreatedAt            time.Time  `gorm:"column:created_at;not null;default:NOW()"`
}

func (EvaluationResult) TableName() string {
	return "evaluation_results"
}

// DatasetFilter 测评集查询过滤器。
type DatasetFilter struct {
	UserID          string
	KnowledgeBaseID *int64
	Limit           int
	Offset          int
}

// RunFilter 测评任务查询过滤器。
type RunFilter struct {
	UserID          string
	DatasetID       *int64
	KnowledgeBaseID *int64
	Status          string
	Limit           int
	Offset          int
}

// ==================== Dataset CRUD ====================

// CreateDataset 创建测评数据集。
func (s *Store) CreateDataset(ctx context.Context, dataset *EvaluationDataset) error {
	return s.db.WithContext(ctx).Create(dataset).Error
}

// ListDatasets 列出测评数据集。
func (s *Store) ListDatasets(ctx context.Context, filter DatasetFilter) ([]*EvaluationDataset, int64, error) {
	query := s.db.WithContext(ctx).Model(&EvaluationDataset{})

	// 应用筛选条件
	if filter.UserID != "" {
		query = query.Where("user_id = ?", filter.UserID)
	}
	if filter.KnowledgeBaseID != nil {
		query = query.Where("knowledge_base_id = ?", *filter.KnowledgeBaseID)
	}

	// 统计总数
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// 排序和分页
	query = query.Order("created_at DESC")
	if filter.Limit > 0 {
		query = query.Limit(filter.Limit)
	}
	if filter.Offset > 0 {
		query = query.Offset(filter.Offset)
	}

	// 查询列表
	var datasets []*EvaluationDataset
	if err := query.Find(&datasets).Error; err != nil {
		return nil, 0, err
	}

	return datasets, total, nil
}

// GetDataset 获取测评数据集详情。
func (s *Store) GetDataset(ctx context.Context, id int64) (*EvaluationDataset, error) {
	var dataset EvaluationDataset
	err := s.db.WithContext(ctx).Where("id = ?", id).First(&dataset).Error
	if err != nil {
		return nil, err
	}
	return &dataset, nil
}

// DeleteDataset 删除测评数据集（CASCADE删除关联的runs）。
func (s *Store) DeleteDataset(ctx context.Context, id int64) error {
	return s.db.WithContext(ctx).Delete(&EvaluationDataset{}, id).Error
}

// ==================== Run CRUD ====================

// RunWithReport 测评任务及关联报告的组合结构。
type RunWithReport struct {
	EvaluationRun
	// 报告字段（可能为NULL）
	AvgRecallAt10      *float64 `gorm:"column:avg_recall_at_10"`
	AvgNDCGAt10        *float64 `gorm:"column:avg_ndcg_at_10"`
	DocumentHitRate    *float64 `gorm:"column:document_hit_rate"`
}

// CreateRun 创建测评任务。
func (s *Store) CreateRun(ctx context.Context, run *EvaluationRun) error {
	return s.db.WithContext(ctx).Create(run).Error
}

// ListRuns 列出测评任务（LEFT JOIN报告表获取核心指标）。
func (s *Store) ListRuns(ctx context.Context, filter RunFilter) ([]*RunWithReport, int64, error) {
	query := s.db.WithContext(ctx).Model(&EvaluationRun{})

	// 应用筛选条件
	if filter.UserID != "" {
		query = query.Where("evaluation_runs.user_id = ?", filter.UserID)
	}
	if filter.DatasetID != nil {
		query = query.Where("evaluation_runs.dataset_id = ?", *filter.DatasetID)
	}
	if filter.KnowledgeBaseID != nil {
		query = query.Where("evaluation_runs.knowledge_base_id = ?", *filter.KnowledgeBaseID)
	}
	if filter.Status != "" {
		query = query.Where("evaluation_runs.status = ?", filter.Status)
	}

	// 统计总数
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// LEFT JOIN evaluation_reports 获取核心指标
	query = query.Select(`
		evaluation_runs.*,
		COALESCE(evaluation_reports.avg_recall_at_10, 0) as avg_recall_at_10,
		COALESCE(evaluation_reports.avg_ndcg_at_10, 0) as avg_ndcg_at_10,
		COALESCE(evaluation_reports.document_hit_rate, 0) as document_hit_rate
	`).Joins("LEFT JOIN evaluation_reports ON evaluation_reports.run_id = evaluation_runs.id")

	// 排序和分页
	query = query.Order("evaluation_runs.created_at DESC")
	if filter.Limit > 0 {
		query = query.Limit(filter.Limit)
	}
	if filter.Offset > 0 {
		query = query.Offset(filter.Offset)
	}

	// 查询列表
	var runs []*RunWithReport
	if err := query.Find(&runs).Error; err != nil {
		return nil, 0, err
	}

	return runs, total, nil
}

// GetRun 获取测评任务详情（LEFT JOIN报告表获取核心指标）。
func (s *Store) GetRun(ctx context.Context, id int64) (*RunWithReport, error) {
	var run RunWithReport
	err := s.db.WithContext(ctx).
		Model(&EvaluationRun{}).
		Select(`
			evaluation_runs.*,
			COALESCE(evaluation_reports.avg_recall_at_10, 0) as avg_recall_at_10,
			COALESCE(evaluation_reports.avg_ndcg_at_10, 0) as avg_ndcg_at_10,
			COALESCE(evaluation_reports.document_hit_rate, 0) as document_hit_rate
		`).
		Joins("LEFT JOIN evaluation_reports ON evaluation_reports.run_id = evaluation_runs.id").
		Where("evaluation_runs.id = ?", id).
		First(&run).Error
	if err != nil {
		return nil, err
	}
	return &run, nil
}

// UpdateRunStatus 更新测评任务状态和进度。
func (s *Store) UpdateRunStatus(ctx context.Context, id int64, status string, progress int, currentCase int) error {
	updates := map[string]interface{}{
		"status":       status,
		"progress":     progress,
		"current_case": currentCase,
	}

	// 根据状态更新时间戳
	now := time.Now()
	switch status {
	case "running":
		updates["started_at"] = now
	case "completed", "failed":
		updates["completed_at"] = now
	}

	return s.db.WithContext(ctx).
		Model(&EvaluationRun{}).
		Where("id = ?", id).
		Updates(updates).Error
}

// UpdateRunError 更新测评任务错误信息。
func (s *Store) UpdateRunError(ctx context.Context, id int64, errorMessage string) error {
	now := time.Now()
	updates := map[string]interface{}{
		"status":        "failed",
		"error_message": errorMessage,
		"completed_at":  now,
	}

	return s.db.WithContext(ctx).
		Model(&EvaluationRun{}).
		Where("id = ?", id).
		Updates(updates).Error
}

// DeleteRun 删除测评任务（CASCADE删除关联的report和results）。
func (s *Store) DeleteRun(ctx context.Context, id int64) error {
	return s.db.WithContext(ctx).Delete(&EvaluationRun{}, id).Error
}

// ==================== Report ====================

// SaveReport 保存测评报告（UPSERT：run_id冲突时更新所有指标）。
func (s *Store) SaveReport(ctx context.Context, report *EvaluationReport) error {
	sqlDB, err := s.db.DB()
	if err != nil {
		return fmt.Errorf("获取数据库连接失败: %w", err)
	}

	query := `
		INSERT INTO evaluation_reports (
			run_id, cases, successful_cases, chunk_labeled_cases,
			document_labeled_cases, no_answer_cases,
			avg_recall_at_5, avg_recall_at_10, avg_recall_at_30,
			avg_precision_at_5, avg_mrr_at_10, avg_ndcg_at_10,
			document_hit_rate, avg_document_recall_at_10, avg_document_mrr_at_10,
			no_answer_accuracy, intent_accuracy
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17
		)
		ON CONFLICT (run_id) DO UPDATE SET
			cases = EXCLUDED.cases,
			successful_cases = EXCLUDED.successful_cases,
			chunk_labeled_cases = EXCLUDED.chunk_labeled_cases,
			document_labeled_cases = EXCLUDED.document_labeled_cases,
			no_answer_cases = EXCLUDED.no_answer_cases,
			avg_recall_at_5 = EXCLUDED.avg_recall_at_5,
			avg_recall_at_10 = EXCLUDED.avg_recall_at_10,
			avg_recall_at_30 = EXCLUDED.avg_recall_at_30,
			avg_precision_at_5 = EXCLUDED.avg_precision_at_5,
			avg_mrr_at_10 = EXCLUDED.avg_mrr_at_10,
			avg_ndcg_at_10 = EXCLUDED.avg_ndcg_at_10,
			document_hit_rate = EXCLUDED.document_hit_rate,
			avg_document_recall_at_10 = EXCLUDED.avg_document_recall_at_10,
			avg_document_mrr_at_10 = EXCLUDED.avg_document_mrr_at_10,
			no_answer_accuracy = EXCLUDED.no_answer_accuracy,
			intent_accuracy = EXCLUDED.intent_accuracy
		RETURNING id, created_at
	`

	return sqlDB.QueryRowContext(ctx, query,
		report.RunID,
		report.Cases,
		report.SuccessfulCases,
		report.ChunkLabeledCases,
		report.DocumentLabeledCases,
		report.NoAnswerCases,
		report.AvgRecallAt5,
		report.AvgRecallAt10,
		report.AvgRecallAt30,
		report.AvgPrecisionAt5,
		report.AvgMRRAt10,
		report.AvgNDCGAt10,
		report.DocumentHitRate,
		report.AvgDocumentRecallAt10,
		report.AvgDocumentMRRAt10,
		report.NoAnswerAccuracy,
		report.IntentAccuracy,
	).Scan(&report.ID, &report.CreatedAt)
}

// GetReportByRunID 根据run_id获取测评报告。
func (s *Store) GetReportByRunID(ctx context.Context, runID int64) (*EvaluationReport, error) {
	sqlDB, err := s.db.DB()
	if err != nil {
		return nil, fmt.Errorf("获取数据库连接失败: %w", err)
	}

	query := `
		SELECT id, run_id, cases, successful_cases, chunk_labeled_cases,
			   document_labeled_cases, no_answer_cases,
			   avg_recall_at_5, avg_recall_at_10, avg_recall_at_30,
			   avg_precision_at_5, avg_mrr_at_10, avg_ndcg_at_10,
			   document_hit_rate, avg_document_recall_at_10, avg_document_mrr_at_10,
			   no_answer_accuracy, intent_accuracy, created_at
		FROM evaluation_reports
		WHERE run_id = $1
	`

	var report EvaluationReport
	err = sqlDB.QueryRowContext(ctx, query, runID).Scan(
		&report.ID,
		&report.RunID,
		&report.Cases,
		&report.SuccessfulCases,
		&report.ChunkLabeledCases,
		&report.DocumentLabeledCases,
		&report.NoAnswerCases,
		&report.AvgRecallAt5,
		&report.AvgRecallAt10,
		&report.AvgRecallAt30,
		&report.AvgPrecisionAt5,
		&report.AvgMRRAt10,
		&report.AvgNDCGAt10,
		&report.DocumentHitRate,
		&report.AvgDocumentRecallAt10,
		&report.AvgDocumentMRRAt10,
		&report.NoAnswerAccuracy,
		&report.IntentAccuracy,
		&report.CreatedAt,
	)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil // 未找到报告返回 nil 而不是错误
		}
		return nil, fmt.Errorf("查询测评报告失败: %w", err)
	}

	return &report, nil
}

// ==================== Results ====================

// CreateResults 批量插入测评详细结果（性能关键：每100条一批）。
func (s *Store) CreateResults(ctx context.Context, reportID int64, results []*EvaluationResult) error {
	if len(results) == 0 {
		return nil
	}

	// 获取原生 sql.DB 连接
	sqlDB, err := s.db.DB()
	if err != nil {
		return fmt.Errorf("获取数据库连接失败: %w", err)
	}

	const batchSize = 100
	for i := 0; i < len(results); i += batchSize {
		end := i + batchSize
		if end > len(results) {
			end = len(results)
		}
		batch := results[i:end]

		// 构造批量 INSERT 语句的占位符和参数
		valueStrings := make([]string, 0, len(batch))
		valueArgs := make([]interface{}, 0, len(batch)*18)

		for j, r := range batch {
			// 每个结果18个字段（不含自增ID和created_at）
			placeholderStart := j*18 + 1
			placeholders := make([]string, 18)
			for k := 0; k < 18; k++ {
				placeholders[k] = fmt.Sprintf("$%d", placeholderStart+k)
			}
			valueStrings = append(valueStrings, fmt.Sprintf("(%s)", strings.Join(placeholders, ",")))

			// 按顺序添加参数
			valueArgs = append(valueArgs,
				reportID,
				r.Query,
				r.Intent,
				pq.Array(r.RetrievedKeys),      // text[]
				pq.Array(r.RetrievedDocIDs),    // integer[]
				r.RecallAt5,
				r.RecallAt10,
				r.RecallAt30,
				r.PrecisionAt5,
				r.MRRAt10,
				r.NDCGAt10,
				r.DocumentHit,
				r.DocumentRecallAt10,
				r.DocumentMRRAt10,
				r.ExpectedNoAnswer,
				r.NoAnswerCorrect,
				r.ExpectedIntentHit,
				r.Error,
			)
		}

		query := fmt.Sprintf(`
			INSERT INTO evaluation_results (
				report_id, query, intent, retrieved_keys, retrieved_doc_ids,
				recall_at_5, recall_at_10, recall_at_30, precision_at_5,
				mrr_at_10, ndcg_at_10, document_hit, document_recall_at_10,
				document_mrr_at_10, expected_no_answer, no_answer_correct,
				expected_intent_hit, error
			) VALUES %s
		`, strings.Join(valueStrings, ","))

		// 使用 PrepareContext + ExecContext
		stmt, err := sqlDB.PrepareContext(ctx, query)
		if err != nil {
			return fmt.Errorf("准备批量插入语句失败（批次 %d-%d）: %w", i, end, err)
		}

		_, err = stmt.ExecContext(ctx, valueArgs...)
		stmt.Close()
		if err != nil {
			return fmt.Errorf("执行批量插入失败（批次 %d-%d）: %w", i, end, err)
		}
	}

	return nil
}

// GetResultsByReportID 获取某个报告的所有测评结果（失败的排前面）。
func (s *Store) GetResultsByReportID(ctx context.Context, reportID int64) ([]*EvaluationResult, error) {
	var results []*EvaluationResult

	// 按 recall_at_10 升序排序（失败的排前面，NULL 值视为失败）
	err := s.db.WithContext(ctx).
		Where("report_id = ?", reportID).
		Order("recall_at_10 ASC NULLS FIRST").
		Find(&results).Error

	if err != nil {
		return nil, fmt.Errorf("查询测评结果失败: %w", err)
	}

	return results, nil
}

// GetFailedResults 只查询失败的测评结果（recall_at_10 < 0.5 或 error 不为空）。
func (s *Store) GetFailedResults(ctx context.Context, reportID int64) ([]*EvaluationResult, error) {
	var results []*EvaluationResult

	// 查询条件：recall_at_10 < 0.5 或 error 不为空
	err := s.db.WithContext(ctx).
		Where("report_id = ?", reportID).
		Where("recall_at_10 < 0.5 OR (error IS NOT NULL AND error != '')").
		Order("recall_at_10 ASC NULLS FIRST").
		Find(&results).Error

	if err != nil {
		return nil, fmt.Errorf("查询失败结果失败: %w", err)
	}

	return results, nil
}
