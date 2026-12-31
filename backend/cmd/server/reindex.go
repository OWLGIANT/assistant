package main

import (
	"context"
	"flag"
	"fmt"
	"time"

	"github.com/OWLGIANT/assistant/internal/config"
	"github.com/OWLGIANT/assistant/internal/models"
	"github.com/OWLGIANT/assistant/internal/services"
	"github.com/OWLGIANT/assistant/internal/store"
)

// reindexPending 供容器管理员逐篇恢复待索引文档，不重载原稿或重建已就绪文档。
// 用法：./assistant reindex-pending --limit 1 或 --document-id 123。
func reindexPending(cfg *config.Settings, args []string) error {
	flags := flag.NewFlagSet("reindex-pending", flag.ContinueOnError)
	limit := flags.Int("limit", 1, "最多处理文档数（1-1000）")
	id := flags.Int64("document-id", 0, "仅处理此文档")
	includeOutdated := flags.Bool("include-outdated", false, "同时迁移使用旧向量模型的已就绪文档")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *limit < 1 || *limit > 1000 || *id < 0 {
		return fmt.Errorf("无效的文档数量或 ID")
	}
	db, err := store.NewStore(cfg)
	if err != nil {
		return fmt.Errorf("无法连接索引数据库")
	}
	defer db.Close()
	var docs []models.KnowledgeDocument
	condition := "status IN ?"
	values := []interface{}{[]string{store.DocStatusFailed, store.DocStatusQueued}}
	if *includeOutdated {
		condition += " OR (status = ? AND (embedding_model IS NULL OR embedding_model <> ?))"
		values = append(values, store.DocStatusReady, cfg.EmbeddingModel)
	}
	query := db.DB().Select("id").Where("("+condition+")", values...)
	if *id > 0 {
		query = query.Where("id = ?", *id)
	}
	if err := query.Order("CASE WHEN status = 'failed' THEN 0 ELSE 1 END, id ASC").Limit(*limit).Find(&docs).Error; err != nil {
		return fmt.Errorf("读取待索引文档失败")
	}
	svc := services.NewKnowledgeService(db, cfg)
	fmt.Printf("selected=%d\n", len(docs))
	for _, doc := range docs {
		queued := db.DB().Model(&models.KnowledgeDocument{}).
			Where("id = ?", doc.ID).Where("("+condition+")", values...).
			Updates(map[string]interface{}{"status": store.DocStatusQueued, "error_message": "", "updated_at": time.Now().UTC()})
		if queued.Error != nil {
			return fmt.Errorf("document=%d enqueue_failed", doc.ID)
		}
		if queued.RowsAffected == 0 {
			fmt.Printf("document=%d skipped\n", doc.ID)
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		err = svc.IndexDocument(ctx, doc.ID)
		cancel()
		if err != nil {
			return fmt.Errorf("document=%d indexing_failed; see document status", doc.ID)
		}
		result, err := db.GetKnowledgeDocument(doc.ID)
		if err != nil || result.Status != store.DocStatusReady {
			return fmt.Errorf("document=%d not_ready", doc.ID)
		}
		fmt.Printf("document=%d status=ready chunks=%d\n", doc.ID, result.ChunkCount)
	}
	return nil
}
