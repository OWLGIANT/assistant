// Command check-docs 打印知识库各表的行数与最近的文档，用于排查入库问题。
//
// 用法：
//
//	go run ./cmd/check-docs            # 连接 DATABASE_URL 指向的数据库
//	go run ./cmd/check-docs 关键词      # 额外统计包含该关键词的片段数
//
// 数据库连接串只从环境变量 DATABASE_URL 读取，禁止写死在代码里。
package main

import (
	"database/sql"
	"fmt"
	"log"
	"os"
	"strings"

	_ "github.com/lib/pq"
)

func main() {
	dsn := os.Getenv("DATABASE_URL")
	if !strings.HasPrefix(dsn, "postgres://") && !strings.HasPrefix(dsn, "postgresql://") {
		log.Fatal("DATABASE_URL 必须是 postgres:// 或 postgresql:// 开头的连接串")
	}

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	printCounts(db)
	if keyword := strings.Join(os.Args[1:], " "); keyword != "" {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM knowledge_chunks WHERE content LIKE '%' || $1 || '%'`, keyword).Scan(&n); err != nil {
			log.Fatal(err)
		}
		fmt.Printf("包含「%s」的片段: %d\n", keyword, n)
	}
	printRecentDocuments(db)
}

// printCounts 输出文档、知识库、片段的总体数量。
func printCounts(db *sql.DB) {
	var total, ready, failed int
	err := db.QueryRow(`
		SELECT COUNT(*),
		       COUNT(CASE WHEN status = 'ready' THEN 1 END),
		       COUNT(CASE WHEN status = 'failed' THEN 1 END)
		FROM knowledge_documents
	`).Scan(&total, &ready, &failed)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("文档统计: 总数 %d, 就绪 %d, 失败 %d\n", total, ready, failed)

	fmt.Printf("知识库数量: %d\n", mustCount(db, `SELECT COUNT(*) FROM knowledge_bases`))
	fmt.Printf("知识片段数量: %d\n", mustCount(db, `SELECT COUNT(*) FROM knowledge_chunks`))
	fmt.Printf("有向量的片段: %d\n", mustCount(db, `SELECT COUNT(*) FROM knowledge_chunks WHERE embedding IS NOT NULL`))
}

// mustCount 执行单值计数查询，出错即退出。
func mustCount(db *sql.DB, query string) int {
	var n int
	if err := db.QueryRow(query).Scan(&n); err != nil {
		log.Fatal(err)
	}
	return n
}

// printRecentDocuments 输出最近入库的 5 个文档。
func printRecentDocuments(db *sql.DB) {
	fmt.Printf("\n最近的文档:\n")
	rows, err := db.Query(`
		SELECT id, title, status, chunk_count, created_at
		FROM knowledge_documents
		ORDER BY created_at DESC
		LIMIT 5
	`)
	if err != nil {
		log.Fatal(err)
	}
	defer rows.Close()

	for rows.Next() {
		var id int64
		var title, status string
		var chunkCount int
		var createdAt string
		if err := rows.Scan(&id, &title, &status, &chunkCount, &createdAt); err != nil {
			log.Fatal(err)
		}
		fmt.Printf("  [%d] %s - 状态:%s, 片段:%d, 创建:%s\n", id, title, status, chunkCount, createdAt)
	}
}
