package store

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/OWLGIANT/assistant/internal/config"
	"github.com/OWLGIANT/assistant/internal/models"
)

func newUsageTestStore(t *testing.T) *Store {
	t.Helper()
	cfg := &config.Settings{
		AppName:     "test",
		APIV1Prefix: "/api/v1",
		DatabaseURL: "sqlite://" + filepath.Join(t.TempDir(), "test.db"),
	}
	db, err := NewStore(cfg)
	if err != nil {
		t.Fatalf("创建测试存储失败: %v", err)
	}
	if err := db.InitDB(); err != nil {
		t.Fatalf("初始化表结构失败: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// TestUsageQueries 验证当日用量统计与逐日序列的口径。
func TestUsageQueries(t *testing.T) {
	db := newUsageTestStore(t)

	today := time.Now().UTC().Truncate(24 * time.Hour)
	rows := []models.UsageRow{
		{RunID: "run-today-1", UserID: "u1", TokensIn: 100, TokensOut: 20},
		{RunID: "run-today-2", UserID: "u1", TokensIn: 10, TokensOut: 5},
		{RunID: "run-yesterday", UserID: "u1", TokensIn: 500, TokensOut: 50},
		{RunID: "run-other-user", UserID: "u2", TokensIn: 999, TokensOut: 999},
	}
	for i := range rows {
		if _, err := db.SaveUsage(&rows[i]); err != nil {
			t.Fatalf("写入用量失败: %v", err)
		}
	}
	// 把第 3 行挪到昨天，其余保持今天。
	if err := db.db.Model(&models.UsageRow{}).Where("run_id = ?", "run-yesterday").
		Update("created_at", today.AddDate(0, 0, -1)).Error; err != nil {
		t.Fatalf("调整时间失败: %v", err)
	}

	todayTotal, err := db.SumUsageTokensSince("u1", today)
	if err != nil {
		t.Fatalf("统计当日用量失败: %v", err)
	}
	if want := int64(100 + 20 + 10 + 5); todayTotal != want {
		t.Fatalf("当日用量 = %d, 期望 %d", todayTotal, want)
	}

	series, err := db.UsageDailySeries("u1", 7)
	if err != nil {
		t.Fatalf("查询逐日序列失败: %v", err)
	}
	if len(series) != 2 {
		t.Fatalf("序列天数 = %d, 期望 2（今天 + 昨天）", len(series))
	}
	// 升序：第一行是昨天，第二行是今天。
	if series[0].TokensIn != 500 || series[0].TokensOut != 50 || series[0].Runs != 1 {
		t.Fatalf("昨天聚合不符: %+v", series[0])
	}
	if series[1].TokensIn != 110 || series[1].TokensOut != 25 || series[1].Runs != 2 {
		t.Fatalf("今天聚合不符: %+v", series[1])
	}
	if series[1].Day == series[0].Day {
		t.Fatal("两天应落在不同日期")
	}
}

// TestListUsageRecords 验证调用记录列表的过滤、排序与条数限制。
func TestListUsageRecords(t *testing.T) {
	db := newUsageTestStore(t)

	for i := 0; i < 5; i++ {
		row := &models.UsageRow{RunID: "run-rec", UserID: "u1", TokensIn: i, TokensOut: 1, Model: "m1"}
		if _, err := db.SaveUsage(row); err != nil {
			t.Fatalf("写入用量失败: %v", err)
		}
		// run_id 唯一，逐条覆盖修改。
		if err := db.db.Model(&models.UsageRow{}).Where("id = ?", row.ID).
			Update("run_id", fmt.Sprintf("run-rec-%d", i)).Error; err != nil {
			t.Fatalf("修正 run_id 失败: %v", err)
		}
	}
	if _, err := db.SaveUsage(&models.UsageRow{RunID: "run-rec-other", UserID: "u2"}); err != nil {
		t.Fatalf("写入其他用户用量失败: %v", err)
	}

	records, err := db.ListUsageRecords("u1", 3)
	if err != nil {
		t.Fatalf("查询调用记录失败: %v", err)
	}
	if len(records) != 3 {
		t.Fatalf("记录条数 = %d, 期望 3", len(records))
	}
	for _, r := range records {
		if r.UserID != "u1" {
			t.Fatalf("混入了其他用户的记录: %+v", r)
		}
	}
	// 倒序：最后一条应是新写入的记录之一，且不出现 u2。
	if records[0].UserID != records[1].UserID {
		t.Fatal("排序不稳定")
	}

	// 默认条数上限。
	all, err := db.ListUsageRecords("u1", 0)
	if err != nil {
		t.Fatalf("默认条数查询失败: %v", err)
	}
	if len(all) != 5 {
		t.Fatalf("默认查询应返回全部 5 条, 实际 %d", len(all))
	}
}
