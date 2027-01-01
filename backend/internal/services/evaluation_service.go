package services

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/OWLGIANT/assistant/internal/config"
	"github.com/OWLGIANT/assistant/internal/store"
	"github.com/OWLGIANT/assistant/pkg/knowledge/retrieve"
	"github.com/google/uuid"
)

// EvaluationService 测评业务：测评集上传、测评任务创建与执行、报告生成。
type EvaluationService struct {
	store            *store.Store
	cfg              *config.Settings
	knowledgeService *KnowledgeService
	// 取消控制：runID -> cancelFunc
	cancellations sync.Map
}

// NewEvaluationService 创建测评服务。
func NewEvaluationService(st *store.Store, cfg *config.Settings, knowledgeService *KnowledgeService) *EvaluationService {
	return &EvaluationService{
		store:            st,
		cfg:              cfg,
		knowledgeService: knowledgeService,
	}
}

// UploadDatasetRequest 上传测评集请求。
type UploadDatasetRequest struct {
	UserID          string
	Name            string
	Description     string
	FileName        string
	FilePath        string // 临时文件路径
	KnowledgeBaseID *int64
}

// UploadDatasetResponse 上传测评集响应。
type UploadDatasetResponse struct {
	Dataset  *store.EvaluationDataset `json:"dataset"`
	Warnings []string                 `json:"warnings,omitempty"`
}

// UploadDataset 上传测评数据集。
func (s *EvaluationService) UploadDataset(ctx context.Context, req *UploadDatasetRequest) (*UploadDatasetResponse, error) {
	// 1. 生成文件路径
	uuid := generateUUID()
	targetDir := "uploads/eval"
	targetPath := filepath.Join(targetDir, uuid+".jsonl")

	// 2. 创建目录
	if err := os.MkdirAll(targetDir, 0755); err != nil {
		return nil, fmt.Errorf("创建上传目录失败: %w", err)
	}

	// 3. 复制临时文件到目标位置
	srcFile, err := os.Open(req.FilePath)
	if err != nil {
		return nil, fmt.Errorf("打开临时文件失败: %w", err)
	}
	defer srcFile.Close()

	dstFile, err := os.Create(targetPath)
	if err != nil {
		return nil, fmt.Errorf("创建目标文件失败: %w", err)
	}
	defer dstFile.Close()

	if _, err := io.Copy(dstFile, srcFile); err != nil {
		return nil, fmt.Errorf("复制文件失败: %w", err)
	}

	// 4. 解析JSONL文件，验证格式并统计
	file, err := os.Open(targetPath)
	if err != nil {
		return nil, fmt.Errorf("打开JSONL文件失败: %w", err)
	}
	defer file.Close()

	cases, parseErr := retrieve.LoadEvaluationCasesJSONL(file)
	warnings := make([]string, 0)

	// 收集解析错误作为警告
	if parseErr != nil {
		warnings = append(warnings, fmt.Sprintf("解析错误: %v", parseErr))
		// 如果完全无法解析，删除文件并返回错误
		if len(cases) == 0 {
			os.Remove(targetPath)
			return nil, fmt.Errorf("JSONL文件格式错误: %w", parseErr)
		}
	}

	// 额外的验证和警告收集
	validCases := 0
	for i, c := range cases {
		if strings.TrimSpace(c.Query) == "" {
			warnings = append(warnings, fmt.Sprintf("第%d行: query字段为空", i+1))
			continue
		}
		// 至少要有一种标注（chunk keys、document ids、document keys或no_answer）
		hasLabel := len(c.Hops) > 0 || len(c.RelevantChunkKeys) > 0 ||
			len(c.RelevantDocumentIDs) > 0 ||
			len(c.RelevantDocumentKeys) > 0 ||
			c.ExpectedNoAnswer
		if !hasLabel {
			warnings = append(warnings, fmt.Sprintf("第%d行: 缺少相关性标注", i+1))
		}
		validCases++
	}

	if validCases == 0 {
		os.Remove(targetPath)
		return nil, fmt.Errorf("没有有效的测评样本")
	}

	// 5. 创建dataset记录
	dataset := &store.EvaluationDataset{
		UserID:          req.UserID,
		KnowledgeBaseID: req.KnowledgeBaseID,
		Name:            req.Name,
		Description:     req.Description,
		FileName:        req.FileName,
		FilePath:        targetPath,
		CaseCount:       validCases,
	}

	if err := s.store.CreateDataset(ctx, dataset); err != nil {
		// 创建记录失败，删除文件
		os.Remove(targetPath)
		return nil, fmt.Errorf("创建数据集记录失败: %w", err)
	}

	return &UploadDatasetResponse{
		Dataset:  dataset,
		Warnings: warnings,
	}, nil
}

// ListDatasetsRequest 列出测评集请求。
type ListDatasetsRequest struct {
	UserID          string
	KnowledgeBaseID *int64
	Limit           int
	Offset          int
}

// ListDatasetsResponse 列出测评集响应。
type ListDatasetsResponse struct {
	Items []*store.EvaluationDataset `json:"items"`
	Total int64                      `json:"total"`
}

// ListDatasets 列出测评数据集。
func (s *EvaluationService) ListDatasets(ctx context.Context, req *ListDatasetsRequest) (*ListDatasetsResponse, error) {
	// 构建filter
	filter := store.DatasetFilter{
		UserID:          req.UserID,
		KnowledgeBaseID: req.KnowledgeBaseID,
		Limit:           req.Limit,
		Offset:          req.Offset,
	}

	// 设置默认值
	if filter.Limit <= 0 {
		filter.Limit = 20
	}

	// 调用store层查询
	items, total, err := s.store.ListDatasets(ctx, filter)
	if err != nil {
		return nil, fmt.Errorf("查询测评集列表失败: %w", err)
	}

	return &ListDatasetsResponse{
		Items: items,
		Total: total,
	}, nil
}

// GetDataset 获取测评数据集详情。
func (s *EvaluationService) GetDataset(ctx context.Context, datasetID int64, userID string) (*store.EvaluationDataset, error) {
	dataset, err := s.store.GetDataset(ctx, datasetID)
	if err != nil {
		return nil, fmt.Errorf("获取测评集失败: %w", err)
	}

	// 验证权限
	if dataset.UserID != userID {
		return nil, fmt.Errorf("无权访问该测评集")
	}

	return dataset, nil
}

// DeleteDataset 删除测评数据集。
func (s *EvaluationService) DeleteDataset(ctx context.Context, datasetID int64, userID string) error {
	// 1. 获取dataset，验证权限
	dataset, err := s.store.GetDataset(ctx, datasetID)
	if err != nil {
		return fmt.Errorf("获取测评集失败: %w", err)
	}

	// 验证权限
	if dataset.UserID != userID {
		return fmt.Errorf("无权删除该测评集")
	}

	// 2. 删除文件
	if dataset.FilePath != "" {
		if err := os.Remove(dataset.FilePath); err != nil {
			// 文件不存在不算错误
			if !os.IsNotExist(err) {
				return fmt.Errorf("删除文件失败: %w", err)
			}
		}
	}

	// 3. 调用store.DeleteDataset（CASCADE删除关联的runs）
	if err := s.store.DeleteDataset(ctx, datasetID); err != nil {
		return fmt.Errorf("删除测评集记录失败: %w", err)
	}

	return nil
}

// DownloadDataset 下载测评集JSONL文件。
func (s *EvaluationService) DownloadDataset(ctx context.Context, datasetID int64, userID string) (string, error) {
	dataset, err := s.store.GetDataset(ctx, datasetID)
	if err != nil {
		return "", fmt.Errorf("获取测评集失败: %w", err)
	}

	// 验证权限
	if dataset.UserID != userID {
		return "", fmt.Errorf("无权访问该测评集")
	}

	return dataset.FilePath, nil
}

// CreateRunRequest 创建测评任务请求。
type CreateRunRequest struct {
	UserID          string
	DatasetID       int64
	KnowledgeBaseID int64
	ConfigOverride  map[string]interface{} // 可选的配置覆盖
}

// CreateRunResponse 创建测评任务响应。
type CreateRunResponse struct {
	Run *store.EvaluationRun `json:"run"`
}

// CreateRun 创建测评任务（异步执行）。
func (s *EvaluationService) CreateRun(ctx context.Context, req *CreateRunRequest) (*CreateRunResponse, error) {
	// 1. 验证dataset存在
	dataset, err := s.store.GetDataset(ctx, req.DatasetID)
	if err != nil {
		return nil, fmt.Errorf("获取测评集失败: %w", err)
	}
	if dataset.UserID != req.UserID {
		return nil, fmt.Errorf("无权访问该测评集")
	}

	if dataset.KnowledgeBaseID != nil && *dataset.KnowledgeBaseID != req.KnowledgeBaseID {
		return nil, fmt.Errorf("测评集与目标知识库不匹配")
	}
	kb, err := s.store.GetKnowledgeBase(req.KnowledgeBaseID, req.UserID)
	if err != nil || !kb.Enabled || (!kb.IsOwner && kb.Visibility != "public") {
		return nil, fmt.Errorf("知识库不可用")
	}
	// 2. 获取当前RAG配置
	ragSettings, err := s.knowledgeService.GetRAGSettings(req.UserID)
	if err != nil {
		return nil, fmt.Errorf("获取RAG配置失败: %w", err)
	}

	// 3. 应用config_override
	if req.ConfigOverride != nil {
		for k, v := range req.ConfigOverride {
			switch k {
			case "hybrid_enabled", "rerank_enabled", "graph_enabled", "parent_child_enabled", "adaptive_retrieval_enabled":
				if _, ok := v.(bool); !ok {
					return nil, fmt.Errorf("无效开关 %s", k)
				}
			case "top_k":
				n, ok := v.(float64)
				if !ok || n < 1 || n > 50 || n != float64(int(n)) {
					return nil, fmt.Errorf("top_k 应为 1 至 50 的整数")
				}
			default:
				return nil, fmt.Errorf("不支持覆盖 %s", k)
			}
			ragSettings[k] = v
		}
	}

	// 4. 序列化config_snapshot
	configSnapshot, err := json.Marshal(ragSettings)
	if err != nil {
		return nil, fmt.Errorf("序列化配置失败: %w", err)
	}

	// 5. 创建run记录
	run := &store.EvaluationRun{
		UserID:          req.UserID,
		DatasetID:       req.DatasetID,
		KnowledgeBaseID: &req.KnowledgeBaseID,
		Status:          "pending",
		ConfigSnapshot:  configSnapshot,
		TotalCases:      dataset.CaseCount,
		Progress:        0,
		CurrentCase:     0,
	}

	if err := s.store.CreateRun(ctx, run); err != nil {
		return nil, fmt.Errorf("创建测评任务失败: %w", err)
	}

	// 6. 启动goroutine异步执行测评
	job, cancel := context.WithCancel(context.Background())
	s.cancellations.Store(run.ID, cancel)
	go func() { defer cancel(); defer s.cancellations.Delete(run.ID); s.executeRun(job, run.ID) }()

	return &CreateRunResponse{Run: run}, nil
}

// executeRun 执行测评任务（后台goroutine）。
func (s *EvaluationService) executeRun(ctx context.Context, runID int64) {
	// 捕获 panic，避免后台任务崩溃
	defer func() {
		if r := recover(); r != nil {
			errorMsg := fmt.Sprintf("测评任务 panic: %v", r)
			log.Printf("[EvaluationService] Run %d panic: %v", runID, r)
			_ = s.store.UpdateRunError(ctx, runID, errorMsg)
		}
	}()

	// 1. 获取 run 信息
	run, err := s.store.GetRun(ctx, runID)
	if err != nil {
		log.Printf("[EvaluationService] 获取 run %d 失败: %v", runID, err)
		_ = s.store.UpdateRunError(ctx, runID, fmt.Sprintf("获取任务信息失败: %v", err))
		return
	}

	// 2. 更新状态为 running
	if err := s.store.UpdateRunStatus(ctx, runID, "running", 0, 0); err != nil {
		log.Printf("[EvaluationService] 更新 run %d 状态失败: %v", runID, err)
		return
	}

	// 3. 获取 dataset 信息
	dataset, err := s.store.GetDataset(ctx, run.DatasetID)
	if err != nil {
		_ = s.store.UpdateRunError(ctx, runID, fmt.Sprintf("获取测评集失败: %v", err))
		return
	}

	// 4. 读取 JSONL 文件，解析测试样本
	file, err := os.Open(dataset.FilePath)
	if err != nil {
		_ = s.store.UpdateRunError(ctx, runID, fmt.Sprintf("打开测评文件失败: %v", err))
		return
	}
	defer file.Close()

	cases, err := retrieve.LoadEvaluationCasesJSONL(file)
	if err != nil {
		_ = s.store.UpdateRunError(ctx, runID, fmt.Sprintf("解析测评文件失败: %v", err))
		return
	}

	if len(cases) == 0 {
		_ = s.store.UpdateRunError(ctx, runID, "测评文件为空")
		return
	}

	// 5. 创建 Retriever 实例（用于执行检索）
	retriever := retrieve.NewRetriever(s.store, s.cfg)
	settings := retrieve.EnvRAGSettings(s.cfg)
	if err := json.Unmarshal(run.ConfigSnapshot, &settings); err != nil {
		_ = s.store.UpdateRunError(ctx, runID, "测评快照解析失败")
		return
	}
	userID := run.UserID
	var knowledgeBaseIDs []int64
	if run.KnowledgeBaseID != nil {
		knowledgeBaseIDs = []int64{*run.KnowledgeBaseID}
	}

	// 创建一个包装的 SearchFunc，支持进度回调
	totalSearches := 0
	for _, tc := range cases {
		totalSearches += max(1, len(tc.Hops))
	}
	currentCase := 0
	lastReportedProgress := 0
	searchFunc := func(ctx context.Context, query string) (*retrieve.KnowledgeRetrieval, error) {
		// 调用 retriever 执行检索
		result := retriever.RetrieveKnowledgeWithOverrides(ctx, query, userID, knowledgeBaseIDs, retrieve.RetrievalOverrides{Settings: &settings})

		// 更新进度（每 10% 更新一次）
		currentCase++
		progress := currentCase * 100 / totalSearches
		if progress-lastReportedProgress >= 10 {
			_ = s.store.UpdateRunStatus(ctx, runID, "running", progress, progress*len(cases)/100)
			lastReportedProgress = progress
			log.Printf("[EvaluationService] Run %d 进度: %d%% (%d/%d)", runID, progress, currentCase, len(cases))
		}

		if result.Status == retrieve.StatusDisabled || result.Status == retrieve.StatusError {
			return nil, fmt.Errorf("检索不可用 (%s) %s", result.Status, result.ErrorMessage)
		}
		return result, nil
	}

	// 6. 执行测评
	log.Printf("[EvaluationService] Run %d 开始执行测评，共 %d 个样本", runID, len(cases))
	report := retrieve.RunRetrievalEvaluation(ctx, cases, searchFunc)

	if ctx.Err() != nil {
		return
	}
	// 7. 转换并保存报告
	dbReport := s.convertToDBReport(runID, &report)
	if err := s.store.SaveReport(ctx, dbReport); err != nil {
		_ = s.store.UpdateRunError(ctx, runID, fmt.Sprintf("保存报告失败: %v", err))
		return
	}

	// 8. 转换并批量保存结果
	dbResults := s.convertToDBResults(dbReport.ID, report.Results, cases)
	if err := s.store.CreateResults(ctx, dbReport.ID, dbResults); err != nil {
		_ = s.store.UpdateRunError(ctx, runID, fmt.Sprintf("保存测评结果失败: %v", err))
		return
	}

	// 9. 更新状态为 completed
	if err := s.store.UpdateRunStatus(ctx, runID, "completed", 100, len(cases)); err != nil {
		log.Printf("[EvaluationService] 更新 run %d 完成状态失败: %v", runID, err)
		return
	}

	log.Printf("[EvaluationService] Run %d 测评完成，成功 %d/%d 个样本",
		runID, report.SuccessfulCases, report.Cases)
}

// ListRunsRequest 列出测评任务请求。
type ListRunsRequest struct {
	UserID          string
	DatasetID       *int64
	KnowledgeBaseID *int64
	Status          string
	Limit           int
	Offset          int
}

// ListRunsResponse 列出测评任务响应。
type ListRunsResponse struct {
	Items []*store.RunWithReport `json:"items"`
	Total int64                  `json:"total"`
}

// ListRuns 列出测评任务。
func (s *EvaluationService) ListRuns(ctx context.Context, req *ListRunsRequest) (*ListRunsResponse, error) {
	filter := store.RunFilter{
		UserID:          req.UserID,
		DatasetID:       req.DatasetID,
		KnowledgeBaseID: req.KnowledgeBaseID,
		Status:          req.Status,
		Limit:           req.Limit,
		Offset:          req.Offset,
	}

	// 设置默认值
	if filter.Limit <= 0 {
		filter.Limit = 20
	}

	runs, total, err := s.store.ListRuns(ctx, filter)
	if err != nil {
		return nil, fmt.Errorf("列出测评任务失败: %w", err)
	}

	// 保留列表查询 JOIN 出的核心指标，前端历史记录直接展示 Recall/nDCG/文档命中率
	items := make([]*store.RunWithReport, len(runs))
	for i, r := range runs {
		items[i] = r
	}

	return &ListRunsResponse{
		Items: items,
		Total: total,
	}, nil
}

// GetRunResponse 获取测评任务响应（包含完整报告和原始标注）。
type GetRunResponse struct {
	Run     *store.EvaluationRun      `json:"run"`
	Report  *store.EvaluationReport   `json:"report,omitempty"`
	Results []*store.EvaluationResult `json:"results,omitempty"`
	Cases   []retrieve.EvaluationCase `json:"cases,omitempty"` // 原始标注
}

// GetRun 获取测评任务详情（包含完整报告和结果）。
func (s *EvaluationService) GetRun(ctx context.Context, runID int64, userID string) (*GetRunResponse, error) {
	// 1. 获取run
	runWithReport, err := s.store.GetRun(ctx, runID)
	if err != nil {
		return nil, fmt.Errorf("获取测评任务失败: %w", err)
	}

	// 2. 验证权限
	if runWithReport.UserID != userID {
		return nil, fmt.Errorf("无权访问该测评任务")
	}

	resp := &GetRunResponse{
		Run: &runWithReport.EvaluationRun,
	}

	// 3. 如果status='completed'，获取report、results和cases
	if runWithReport.Status == "completed" {
		report, err := s.store.GetReportByRunID(ctx, runID)
		if err != nil {
			return nil, fmt.Errorf("获取测评报告失败: %w", err)
		}
		resp.Report = report

		if report != nil {
			results, err := s.store.GetResultsByReportID(ctx, report.ID)
			if err != nil {
				return nil, fmt.Errorf("获取测评结果失败: %w", err)
			}
			resp.Results = results

			// 读取原始测评集文件，获取标注信息
			dataset, err := s.store.GetDataset(ctx, runWithReport.DatasetID)
			if err != nil {
				log.Printf("[EvaluationService] 获取测评集失败: %v", err)
			} else {
				file, err := os.Open(dataset.FilePath)
				if err != nil {
					log.Printf("[EvaluationService] 打开测评文件失败: %v", err)
				} else {
					defer file.Close()
					cases, err := retrieve.LoadEvaluationCasesJSONL(file)
					if err != nil {
						log.Printf("[EvaluationService] 解析测评文件失败: %v", err)
					} else {
						resp.Cases = cases
					}
				}
			}
		}
	}

	return resp, nil
}

// CancelRun 取消测评任务。
func (s *EvaluationService) CancelRun(ctx context.Context, runID int64, userID string) error {
	// 1. 获取run，验证权限
	run, err := s.store.GetRun(ctx, runID)
	if err != nil {
		return fmt.Errorf("获取测评任务失败: %w", err)
	}

	if run.UserID != userID {
		return fmt.Errorf("无权访问该测评任务")
	}

	// 2. 检查status是否为pending/running
	if run.Status != "pending" && run.Status != "running" {
		return fmt.Errorf("任务状态为%s，无法取消", run.Status)
	}

	// 3. 触发取消
	if cancel, ok := s.cancellations.Load(runID); ok {
		cancel.(context.CancelFunc)()
	}

	// 4. 更新status='failed'
	return s.store.UpdateRunError(ctx, runID, "用户取消")
}

// DeleteRun 删除测评任务。
func (s *EvaluationService) DeleteRun(ctx context.Context, runID int64, userID string) error {
	// 1. 获取run，验证权限
	run, err := s.store.GetRun(ctx, runID)
	if err != nil {
		return fmt.Errorf("获取测评任务失败: %w", err)
	}

	if run.UserID != userID {
		return fmt.Errorf("无权访问该测评任务")
	}

	// 2. 调用store.DeleteRun（CASCADE删除report和results）
	return s.store.DeleteRun(ctx, runID)
}

// generateUUID 生成UUID字符串（无连字符）。
func generateUUID() string {
	return uuid.New().String()
}

// convertToDBReport 将 retrieve.EvaluationReport 转换为 store.EvaluationReport。
func (s *EvaluationService) convertToDBReport(runID int64, report *retrieve.EvaluationReport) *store.EvaluationReport {
	dbReport := &store.EvaluationReport{
		RunID:                runID,
		Cases:                report.Cases,
		SuccessfulCases:      report.SuccessfulCases,
		ChunkLabeledCases:    report.ChunkLabeledCases,
		DocumentLabeledCases: report.DocumentLabeledCases,
		NoAnswerCases:        report.NoAnswerCases,
	}

	// 只要存在对应标注就保留零分，未标注项为空
	if report.ChunkLabeledCases > 0 {
		v := report.AvgRecallAt5
		dbReport.AvgRecallAt5 = &v
	}
	if report.ChunkLabeledCases > 0 {
		v := report.AvgRecallAt10
		dbReport.AvgRecallAt10 = &v
	}
	if report.ChunkLabeledCases > 0 {
		v := report.AvgRecallAt30
		dbReport.AvgRecallAt30 = &v
	}
	if report.ChunkLabeledCases > 0 {
		v := report.AvgPrecisionAt5
		dbReport.AvgPrecisionAt5 = &v
	}
	if report.ChunkLabeledCases > 0 {
		v := report.AvgMRRAt10
		dbReport.AvgMRRAt10 = &v
	}
	if report.ChunkLabeledCases > 0 {
		v := report.AvgNDCGAt10
		dbReport.AvgNDCGAt10 = &v
	}
	if report.DocumentLabeledCases > 0 {
		v := report.DocumentHitRate
		dbReport.DocumentHitRate = &v
	}
	if report.DocumentKeyLabeledCases > 0 {
		v := report.AvgDocumentRecallAt10
		dbReport.AvgDocumentRecallAt10 = &v
	}
	if report.DocumentKeyLabeledCases > 0 {
		v := report.AvgDocumentMRRAt10
		dbReport.AvgDocumentMRRAt10 = &v
	}
	if report.NoAnswerCases > 0 {
		v := report.NoAnswerAccuracy
		dbReport.NoAnswerAccuracy = &v
	}
	if report.IntentAccuracy > 0 {
		v := report.IntentAccuracy
		dbReport.IntentAccuracy = &v
	}

	return dbReport
}

// convertToDBResults 将 []retrieve.QueryEvaluationResult 转换为 []*store.EvaluationResult。
func (s *EvaluationService) convertToDBResults(reportID int64, results []retrieve.QueryEvaluationResult, cases []retrieve.EvaluationCase) []*store.EvaluationResult {
	dbResults := make([]*store.EvaluationResult, 0, len(results))

	for i, r := range results {
		tc := cases[i]
		dbResult := &store.EvaluationResult{
			ReportID:          reportID,
			Query:             r.Query,
			Intent:            r.Intent,
			RetrievedKeys:     r.RetrievedKeys,
			RetrievedDocIDs:   r.RetrievedDocIDs,
			DocumentHit:       r.DocumentHit,
			ExpectedNoAnswer:  r.ExpectedNoAnswer,
			NoAnswerCorrect:   r.NoAnswerCorrect,
			ExpectedIntentHit: r.ExpectedIntentHit,
			Error:             r.Error,
		}

		// 只要存在对应标注就保留零分，未标注项为空
		if r.Error == "" && len(tc.RelevantChunkKeys) > 0 {
			v := r.RecallAt5
			dbResult.RecallAt5 = &v
		}
		if r.Error == "" && len(tc.RelevantChunkKeys) > 0 {
			v := r.RecallAt10
			dbResult.RecallAt10 = &v
		}
		if r.Error == "" && len(tc.RelevantChunkKeys) > 0 {
			v := r.RecallAt30
			dbResult.RecallAt30 = &v
		}
		if r.Error == "" && len(tc.RelevantChunkKeys) > 0 {
			v := r.PrecisionAt5
			dbResult.PrecisionAt5 = &v
		}
		if r.Error == "" && len(tc.RelevantChunkKeys) > 0 {
			v := r.MRRAt10
			dbResult.MRRAt10 = &v
		}
		if r.Error == "" && len(tc.RelevantChunkKeys) > 0 {
			v := r.NDCGAt10
			dbResult.NDCGAt10 = &v
		}
		if r.Error == "" && len(tc.RelevantDocumentKeys) > 0 {
			v := r.DocumentRecallAt10
			dbResult.DocumentRecallAt10 = &v
		}
		if r.Error == "" && len(tc.RelevantDocumentKeys) > 0 {
			v := r.DocumentMRRAt10
			dbResult.DocumentMRRAt10 = &v
		}

		if len(r.HopHits) > 0 {
			dbResult.HopHits, _ = json.Marshal(r.HopHits)
		}
		dbResults = append(dbResults, dbResult)
	}

	return dbResults
}
