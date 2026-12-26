package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/OWLGIANT/assistant/internal/config"
	"github.com/OWLGIANT/assistant/internal/store"
	"github.com/OWLGIANT/assistant/pkg/knowledge/retrieve"
)

func main() {
	filePath := flag.String("file", "docs/knowledge_eval.jsonl", "JSONL 评测集路径")
	userID := flag.String("user", "local", "检索使用的用户 ID；仅评估该用户可访问的知识库")
	knowledgeBaseIDsRaw := flag.String("kb-ids", "", "可选，逗号分隔的知识库 ID；留空表示全部可访问知识库")
	limit := flag.Int("limit", 0, "只执行前 N 条，0 表示全部")
	reportPath := flag.String("report", "", "可选，将完整 JSON 报告写入该路径")
	flag.Parse()

	cases, err := loadCases(*filePath, *limit)
	if err != nil {
		fmt.Fprintln(os.Stderr, "加载评测集失败:", err)
		os.Exit(1)
	}

	cfg := config.LoadSettings()
	db, err := store.NewStore(cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, "连接数据库失败:", err)
		os.Exit(1)
	}
	defer db.Close()

	retriever := retrieve.NewRetriever(db, cfg)
	kbIDs := parseInt64List(*knowledgeBaseIDsRaw)
	search := func(ctx context.Context, query string) (*retrieve.KnowledgeRetrieval, error) {
		return retriever.RetrieveKnowledge(ctx, query, *userID, kbIDs), nil
	}

	report := retrieve.RunRetrievalEvaluation(context.Background(), cases, search)
	printSummary(report)

	if *reportPath != "" {
		payload, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			fmt.Fprintln(os.Stderr, "序列化报告失败:", err)
			os.Exit(1)
		}
		if err := os.WriteFile(*reportPath, payload, 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "写入报告失败:", err)
			os.Exit(1)
		}
		fmt.Printf("\n完整报告已写入: %s\n", *reportPath)
	}
}

func loadCases(path string, limit int) ([]retrieve.EvaluationCase, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	cases, err := retrieve.LoadEvaluationCasesJSONL(file)
	if err != nil {
		return nil, err
	}
	if limit > 0 && limit < len(cases) {
		cases = cases[:limit]
	}
	if len(cases) == 0 {
		return nil, fmt.Errorf("评测集为空: %s", path)
	}
	return cases, nil
}

func parseInt64List(raw string) []int64 {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	ids := make([]int64, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		var id int64
		if _, err := fmt.Sscanf(part, "%d", &id); err == nil {
			ids = append(ids, id)
		}
	}
	return ids
}

func printSummary(report retrieve.EvaluationReport) {
	fmt.Printf("检索评测完成：%d 条，成功 %d 条\n", report.Cases, report.SuccessfulCases)
	fmt.Printf("文档命中率：%.3f（文档标注 %d，slug 标注 %d）\n", report.DocumentHitRate, report.DocumentLabeledCases, report.DocumentKeyLabeledCases)
	if report.DocumentKeyLabeledCases > 0 {
		fmt.Printf("文档 Recall@10：%.3f，文档 MRR@10：%.3f\n", report.AvgDocumentRecallAt10, report.AvgDocumentMRRAt10)
	}
	if report.ChunkLabeledCases > 0 {
		fmt.Printf("Chunk Recall@5/10/30：%.3f / %.3f / %.3f\n", report.AvgRecallAt5, report.AvgRecallAt10, report.AvgRecallAt30)
		fmt.Printf("Chunk Precision@5：%.3f，MRR@10：%.3f，nDCG@10：%.3f\n", report.AvgPrecisionAt5, report.AvgMRRAt10, report.AvgNDCGAt10)
	}
	if report.NoAnswerCases > 0 {
		fmt.Printf("无答案拒绝正确率：%.3f（%d 条）\n", report.NoAnswerAccuracy, report.NoAnswerCases)
	}
	if report.IntentAccuracy > 0 {
		fmt.Printf("查询意图识别准确率：%.3f\n", report.IntentAccuracy)
	}
	failed := 0
	for _, result := range report.Results {
		if result.Error != "" {
			failed++
		}
	}
	if failed > 0 {
		fmt.Printf("检索错误：%d 条，详见 JSON 报告\n", failed)
	}
}
