// Command retrieve-check 用一条真实查询跑通检索主流程，并打印各阶段候选数量。
//
// 用法：
//
//	go run ./cmd/retrieve-check [查询词] [用户ID]
//
// 默认查询词为「X100」，默认用户 ID 为「local」。
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/OWLGIANT/assistant/internal/config"
	"github.com/OWLGIANT/assistant/internal/store"
	"github.com/OWLGIANT/assistant/pkg/knowledge/retrieve"
)

func main() {
	// 加载配置
	cfg := config.LoadSettings()
	fmt.Printf("配置加载完成\n")
	fmt.Printf("  Embedding Model: %s\n", cfg.EmbeddingModel)
	fmt.Printf("  Embedding BaseURL: %s\n", cfg.EmbeddingBaseURL)
	fmt.Printf("  Knowledge Enabled: %v\n", cfg.KnowledgeEnabled)

	// 连接数据库
	db, err := store.NewStore(cfg)
	if err != nil {
		log.Fatal("数据库连接失败:", err)
	}
	defer db.Close()
	fmt.Printf("\n数据库连接成功\n")

	// 创建 Retriever
	retriever := retrieve.NewRetriever(db, cfg)
	fmt.Printf("Retriever 创建成功\n")

	// 测试检索
	query, userID := "X100", "local"
	if len(os.Args) > 1 {
		query = os.Args[1]
	}
	if len(os.Args) > 2 {
		userID = os.Args[2]
	}

	fmt.Printf("\n开始检索测试...\n")
	fmt.Printf("  查询: %s\n", query)
	fmt.Printf("  用户: %s\n", userID)

	result := retriever.RetrieveKnowledge(context.Background(), query, userID, nil)

	fmt.Printf("\n检索结果:\n")
	fmt.Printf("  状态: %s\n", result.Status)
	fmt.Printf("  片段数: %d\n", len(result.Chunks))
	fmt.Printf("  向量候选: %d\n", result.Pipeline.VectorCandidates)
	fmt.Printf("  关键词候选: %d\n", result.Pipeline.KeywordCandidates)
	fmt.Printf("  图谱候选: %d\n", result.Pipeline.GraphCandidates)
	fmt.Printf("  融合候选: %d\n", result.Pipeline.FusedCandidates)

	if result.Status == "error" {
		fmt.Printf("\n❌ 检索失败，状态为 error\n")
	} else if len(result.Chunks) == 0 {
		fmt.Printf("\n⚠️  检索成功但无结果\n")
	} else {
		fmt.Printf("\n✅ 检索成功，返回 %d 个片段\n", len(result.Chunks))
		for i, chunk := range result.Chunks {
			fmt.Printf("\n片段 %d:\n", i+1)
			fmt.Printf("  内容: %s\n", chunk.Content[:min(len(chunk.Content), 100)])
			fmt.Printf("  分数: %.4f\n", chunk.Score)
			fmt.Printf("  文档: %s\n", chunk.DocumentTitle)
		}
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
