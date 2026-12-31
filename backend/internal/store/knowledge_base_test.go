package store

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/OWLGIANT/assistant/internal/config"
)

func TestKnowledgeBaseLegacyDomainColumn(t *testing.T) {
	s, err := NewStore(&config.Settings{DatabaseURL: "sqlite://" + filepath.Join(t.TempDir(), "legacy.db")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if err := s.InitDB(); err != nil {
		t.Fatal(err)
	}
	// 模拟历史数据库仍保留领域列，升级后不依赖该列。
	if err := s.db.Exec("ALTER TABLE knowledge_bases ADD COLUMN domain_type TEXT DEFAULT 'general'").Error; err != nil {
		t.Fatal(err)
	}
	kb, err := s.CreateKnowledgeBase("u", "混合资料", "", "private", true)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.db.Exec("UPDATE knowledge_bases SET domain_type = 'medical_health' WHERE id = ?", kb.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.InitDB(); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetKnowledgeBase(kb.ID, "u")
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "混合资料" || !got.IsOwner {
		t.Fatalf("历史库读取异常: %+v", got)
	}
	data, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "domain_type") {
		t.Fatalf("响应包含已删除字段: %s", data)
	}
	bases, err := s.ListVisibleKnowledgeBases("u")
	if err != nil || len(bases) != 1 {
		t.Fatalf("历史库列表异常: %v %+v", err, bases)
	}
}
