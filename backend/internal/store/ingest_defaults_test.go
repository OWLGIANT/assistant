package store

import (
	"sync"
	"testing"

	"github.com/OWLGIANT/assistant/internal/config"
)

// TestGetUserIngestDefaults_Concurrent 测试并发调用时不会出现重复键冲突。
func TestGetUserIngestDefaults_Concurrent(t *testing.T) {
	cfg := &config.Settings{
		DatabaseURL: "sqlite://file::memory:?cache=shared",
	}
	store, err := NewStore(cfg)
	if err != nil {
		t.Fatalf("Failed to create test store: %v", err)
	}
	defer store.Close()

	if err := store.InitDB(); err != nil {
		t.Fatalf("Failed to init DB: %v", err)
	}

	userID := "test-user-concurrent"
	concurrency := 10

	var wg sync.WaitGroup
	errors := make(chan error, concurrency)
	start := make(chan struct{})

	// 启动所有 goroutine，但等待信号再开始执行
	for i := 0; i < concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start // 等待开始信号
			_, err := store.GetUserIngestDefaults(userID)
			if err != nil {
				errors <- err
			}
		}()
	}

	// 确保所有 goroutine 都已启动，然后同时开始
	close(start)

	wg.Wait()
	close(errors)

	// 检查是否有错误
	for err := range errors {
		t.Errorf("Concurrent call failed: %v", err)
	}

	// 验证只创建了一条记录
	result, err := store.GetUserIngestDefaults(userID)
	if err != nil {
		t.Fatalf("Failed to get defaults: %v", err)
	}

	if result.UserID != userID {
		t.Errorf("Expected userID %s, got %s", userID, result.UserID)
	}

	if result.ChunkSize != 700 {
		t.Errorf("Expected ChunkSize 700, got %d", result.ChunkSize)
	}
}

// TestGetUserIngestDefaults_Basic 测试基本功能。
func TestGetUserIngestDefaults_Basic(t *testing.T) {
	cfg := &config.Settings{
		DatabaseURL: "sqlite://file::memory:?cache=shared",
	}
	store, err := NewStore(cfg)
	if err != nil {
		t.Fatalf("Failed to create test store: %v", err)
	}
	defer store.Close()

	if err := store.InitDB(); err != nil {
		t.Fatalf("Failed to init DB: %v", err)
	}

	userID := "test-user-basic"

	// 第一次调用应该创建记录
	result1, err := store.GetUserIngestDefaults(userID)
	if err != nil {
		t.Fatalf("First call failed: %v", err)
	}

	if result1.UserID != userID {
		t.Errorf("Expected userID %s, got %s", userID, result1.UserID)
	}

	// 第二次调用应该返回同一条记录
	result2, err := store.GetUserIngestDefaults(userID)
	if err != nil {
		t.Fatalf("Second call failed: %v", err)
	}

	if result2.UserID != result1.UserID {
		t.Errorf("Expected same record")
	}

	if result2.ChunkSize != result1.ChunkSize {
		t.Errorf("Expected same ChunkSize")
	}
}

// TestSaveUserIngestDefaults 测试更新功能。
func TestSaveUserIngestDefaults(t *testing.T) {
	cfg := &config.Settings{
		DatabaseURL: "sqlite://file::memory:?cache=shared",
	}
	store, err := NewStore(cfg)
	if err != nil {
		t.Fatalf("Failed to create test store: %v", err)
	}
	defer store.Close()

	if err := store.InitDB(); err != nil {
		t.Fatalf("Failed to init DB: %v", err)
	}

	userID := "test-user-save"

	// 先创建
	_, err = store.GetUserIngestDefaults(userID)
	if err != nil {
		t.Fatalf("Failed to create defaults: %v", err)
	}

	// 更新 ChunkSize
	updates := map[string]interface{}{
		"chunk_size": 1000,
	}

	result, err := store.SaveUserIngestDefaults(userID, updates)
	if err != nil {
		t.Fatalf("Failed to save: %v", err)
	}

	if result.ChunkSize != 1000 {
		t.Errorf("Expected ChunkSize 1000, got %d", result.ChunkSize)
	}

	// 验证更新已保存
	result2, err := store.SaveUserIngestDefaults(userID, map[string]interface{}{
		"rrf_k": 45, "chunk_overlap": 0, "graph_llm_enabled": false, "max_upload_mb": 20,
	})
	if err != nil {
		t.Fatalf("Failed to save retrieval settings: %v", err)
	}
	if result2.RRFK == nil || *result2.RRFK != 45 || result2.ChunkOverlap != 0 || result2.GraphLLMEnabled == nil || *result2.GraphLLMEnabled {
		t.Fatalf("Unexpected retrieval settings: %+v", result2)
	}
	result2, err = store.GetUserIngestDefaults(userID)
	if err != nil {
		t.Fatalf("Failed to get after save: %v", err)
	}

	if result2.ChunkSize != 1000 {
		t.Errorf("Expected ChunkSize 1000 after reload, got %d", result2.ChunkSize)
	}
}
