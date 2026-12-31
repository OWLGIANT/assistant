// Package store 提供数据库访问层，与 Python 端 store 层方法一一对应。
//
// Store 门面通过嵌入各 mixin 组装全部表操作；连接同时支持 PostgreSQL(生产) 与
// SQLite(本地开发)，生产库启用 pgvector 扩展以支持向量相似度检索。
package store

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/OWLGIANT/assistant/internal/config"
	"github.com/OWLGIANT/assistant/internal/models"
	"github.com/OWLGIANT/assistant/migrations"
	"gorm.io/driver/postgres"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Store 数据库存储门面，嵌入各表 mixin，共享同一个 *gorm.DB。
type Store struct {
	db *gorm.DB
	UserStoreMixin
	SessionStoreMixin
	ConversationStoreMixin
	KnowledgeBaseStoreMixin
	KnowledgeStoreMixin
	UserMemoryStoreMixin
	ToolConfigStoreMixin
	TraceStoreMixin
	UsageStoreMixin
	QuestionRunStoreMixin
	KnowledgeAuditStoreMixin
	ExecutionStoreMixin
	BudgetStoreMixin
	EvaluationStoreMixin
}

// IsPostgres 判断当前是否为 PostgreSQL（向量检索走 <=> 运算符）。
func (s *Store) IsPostgres() bool {
	return s.db.Dialector.Name() == "postgres"
}

// NewStore 创建 Store 并建立数据库连接。
func NewStore(cfg *config.Settings) (*Store, error) {
	db, err := initDB(cfg)
	if err != nil {
		return nil, err
	}
	return &Store{db: db}, nil
}

func initDB(cfg *config.Settings) (*gorm.DB, error) {
	var dialector gorm.Dialector
	dbURL := cfg.DatabaseURL

	switch {
	case strings.HasPrefix(dbURL, "sqlite://"):
		dbPath := strings.TrimPrefix(dbURL, "sqlite://")
		dialector = sqlite.Open(dbPath)
		log.Printf("Using SQLite database: %s", dbPath)
	case strings.HasPrefix(dbURL, "postgres://"), strings.HasPrefix(dbURL, "postgresql://"):
		dialector = postgres.Open(dbURL)
		log.Printf("Using PostgreSQL database")
	default:
		return nil, fmt.Errorf("unsupported database URL scheme: %s", dbURL)
	}

	logLevel := logger.Info
	if !cfg.Debug {
		logLevel = logger.Warn
	}

	db, err := gorm.Open(dialector, &gorm.Config{
		Logger: logger.Default.LogMode(logLevel),
		NowFunc: func() time.Time {
			return time.Now().UTC()
		},
	})
	if err != nil {
		return nil, fmt.Errorf("failed to connect to database: %w", err)
	}

	// 生产库启用 pgvector 扩展（幂等）。
	if dialector.Name() == "postgres" {
		if err := db.Exec("CREATE EXTENSION IF NOT EXISTS vector").Error; err != nil {
			return nil, fmt.Errorf("failed to enable pgvector extension: %w", err)
		}
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("failed to get database instance: %w", err)
	}
	// 内存 SQLite 需要保持连接，避免换连接丢表和共享缓存表锁冲突。
	if dialector.Name() == "sqlite" && (strings.Contains(dbURL, ":memory:") || strings.Contains(dbURL, "mode=memory")) {
		sqlDB.SetMaxOpenConns(1)
		return db, nil
	}
	sqlDB.SetMaxIdleConns(10)
	sqlDB.SetMaxOpenConns(100)
	sqlDB.SetConnMaxLifetime(time.Hour)

	return db, nil
}

// InitDB 创建所有表（已存在则跳过），表名与 Python 端完全一致。
// 生产库 schema 由 Python 端管理，个别表的索引/约束命名差异不阻塞启动：
// 逐表迁移，失败仅记录警告（该表已存在时可正常读写）。
func (s *Store) InitDB() error {
	log.Println("Initializing database tables...")
	targets := []interface{}{
		&models.User{},
		&models.Notification{},
		&models.EmailVerification{},
		&models.ChatSession{},
		&models.ChatMessage{},
		&models.QueuedPrompt{},
		&models.SessionMemory{},
		&models.MessageAnalysis{},
		&models.KnowledgeBase{},
		&models.ChatSessionKnowledgeBase{},
		&models.AgentKnowledgeBase{},
		&models.KnowledgeDocument{},
		&models.KnowledgeIngestDefaults{},
		&models.KnowledgeUserIngestDefaults{},
		&models.KnowledgeChunk{},
		&models.KnowledgeGraphEdge{},
		&models.KnowledgeAuditLog{},
		&models.UserMemory{},
		&models.UserProfile{},
		&models.UserToolConfig{},
		&models.AgentTrace{},
		&models.UsageRow{},
		&models.QuestionRun{},
		&models.AuthSession{},
		&models.UserLLMKey{},
		&models.ModelProvider{},
		&models.ModelConfig{},
		&models.ExecutionRecord{},
		&models.BudgetReservation{},
		&models.ExecutionAttempt{},
		&models.BackgroundTask{},
	}
	// PostgreSQL 在基础表就绪后执行内嵌 SQL 迁移，本地 SQLite 直接建表。
	if !s.IsPostgres() {
		targets = append(targets, &EvaluationDataset{}, &EvaluationRun{}, &EvaluationReport{}, &EvaluationResult{})
	}
	var failures []string
	for _, target := range targets {
		// 生产 PostgreSQL 中以下 3 张表的唯一约束由 Python/SQLAlchemy 以
		// <table>_<column>_key 命名，与 GORM 的 uni_* 命名不一致。
		// 仅在表已存在时跳过迁移（避免约束冲突警告），表不存在时正常创建。
		if s.IsPostgres() && isPythonManagedTable(target) {
			tableName := getTableName(target)
			var exists bool
			s.db.Raw("SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema = 'public' AND table_name = ?)", tableName).Scan(&exists)
			if exists {
				continue
			}
		}
		if err := s.db.AutoMigrate(target); err != nil {
			name := fmt.Sprintf("%T", target)
			failures = append(failures, name)
			log.Printf("Warning: AutoMigrate failed for %s: %v", name, err)
		}
	}
	if s.IsPostgres() {
		sqlDB, err := s.db.DB()
		if err != nil {
			return fmt.Errorf("get database for evaluation migration: %w", err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		if err := migrations.ApplyPostgres(ctx, sqlDB); err != nil {
			return err
		}
	}
	log.Printf("Database tables initialized (%d migrated, %d skipped)",
		len(targets)-len(failures), len(failures))
	return nil
}

// isPythonManagedTable 判断是否为生产库中由 Python 端管理 schema 的既有表。
func isPythonManagedTable(target interface{}) bool {
	switch target.(type) {
	case *models.AgentTrace, *models.UsageRow, *models.QuestionRun:
		return true
	}
	return false
}

// getTableName 获取模型对应的表名。
func getTableName(target interface{}) string {
	switch v := target.(type) {
	case *models.AgentTrace:
		return v.TableName()
	case *models.UsageRow:
		return v.TableName()
	case *models.QuestionRun:
		return v.TableName()
	default:
		return ""
	}
}

// Close 关闭数据库连接。
func (s *Store) Close() error {
	sqlDB, err := s.db.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}

// DB 返回底层 *gorm.DB，供高级查询使用。
func (s *Store) DB() *gorm.DB {
	return s.db
}
