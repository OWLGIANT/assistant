// Package migrations 保存 PostgreSQL 测评模块的幂等迁移。
package migrations

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
)

//go:embed 20261227_create_evaluation_tables.sql
var evaluationTables string

//go:embed 20261229_knowledge_research.sql
var knowledgeResearch string

// ApplyPostgres 在基础知识库表就绪后执行测评迁移，失败时回滚整个事务。
func ApplyPostgres(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin evaluation migration: %w", err)
	}
	defer tx.Rollback()
	// 多个实例同时启动时，串行执行 CREATE IF NOT EXISTS 和 ALTER TABLE。
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(728614903)"); err != nil {
		return fmt.Errorf("lock evaluation migration: %w", err)
	}
	for _, step := range []struct{ name, sql string }{
		{"20261227_create_evaluation_tables", evaluationTables},
		{"20261229_knowledge_research", knowledgeResearch},
	} {
		if _, err := tx.ExecContext(ctx, step.sql); err != nil {
			return fmt.Errorf("apply %s: %w", step.name, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit evaluation migration: %w", err)
	}
	return nil
}
