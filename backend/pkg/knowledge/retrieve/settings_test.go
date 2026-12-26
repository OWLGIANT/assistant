package retrieve

import (
	"reflect"
	"testing"

	"github.com/OWLGIANT/assistant/internal/models"
)

// TestRagSettingFieldsCoverModel 防止新增设置字段后忘记登记到字段表：
// 模型中所有指针类型设置字段（除主键与时间戳）都必须在 ragSettingFields 有对应键。
func TestRagSettingFieldsCoverModel(t *testing.T) {
	typ := reflect.TypeOf(models.KnowledgeUserIngestDefaults{})
	registered := map[string]bool{}
	for _, f := range ragSettingFields() {
		registered[f.key()] = true
	}

	for i := 0; i < typ.NumField(); i++ {
		field := typ.Field(i)
		if field.Type.Kind() != reflect.Ptr {
			continue
		}
		if field.Name == "UserID" || field.Name == "UpdatedAt" {
			continue
		}
		jsonTag := field.Tag.Get("json")
		if jsonTag == "" {
			t.Fatalf("字段 %s 缺少 json 标签", field.Name)
		}
		key := jsonTag
		if idx := len(jsonTag); len(jsonTag) > 0 {
			for j, c := range jsonTag {
				if c == ',' {
					idx = j
					break
				}
			}
			key = jsonTag[:idx]
		}
		if !registered[key] {
			t.Errorf("模型字段 %s (json: %s) 未登记到 ragSettingFields，读取与保存将不一致", field.Name, key)
		}
	}
}

// TestApplyUserSettings 用户已保存值应覆盖环境默认值；未保存字段保持默认。
func TestApplyUserSettings(t *testing.T) {
	env := UserRAGSettings{TopK: 5, KnowledgeEnabled: true, RerankModel: "env-rerank"}
	topK := 8
	knowledgeEnabled := false
	rerankModel := "user-rerank"
	row := &models.KnowledgeUserIngestDefaults{TopK: &topK, KnowledgeEnabled: &knowledgeEnabled, RerankModel: &rerankModel}

	got := ApplyUserSettings(env, row)
	if got.TopK != 8 {
		t.Errorf("TopK = %d, 期望 8（用户覆盖）", got.TopK)
	}
	if got.KnowledgeEnabled != false {
		t.Errorf("KnowledgeEnabled = %v, 期望 false（用户覆盖）", got.KnowledgeEnabled)
	}
	if got.RerankModel != "user-rerank" {
		t.Errorf("RerankModel = %q, 期望 user-rerank", got.RerankModel)
	}
	if got.CandidateK != env.CandidateK {
		t.Errorf("未覆盖字段 CandidateK 应保持默认 %d", env.CandidateK)
	}
}

// TestSettingsSnapshot 快照 = 环境默认值 + 用户覆盖，且键与字段表一致。
func TestSettingsSnapshot(t *testing.T) {
	env := UserRAGSettings{TopK: 5}
	topK := 8
	row := &models.KnowledgeUserIngestDefaults{TopK: &topK}

	snapshot := SettingsSnapshot(env, row)
	if snapshot["top_k"] != 8 {
		t.Errorf("top_k = %v, 期望 8", snapshot["top_k"])
	}
	if snapshot["knowledge_enabled"] != false {
		t.Errorf("knowledge_enabled 默认应为 false（零值布尔）")
	}
	if got, want := len(snapshot), len(ragSettingFields()); got != want {
		t.Errorf("快照键数量 = %d, 期望 %d", got, want)
	}
}

// TestSettingKeys 保存白名单与字段表键完全一致。
func TestSettingKeys(t *testing.T) {
	if len(SettingKeys()) != len(ragSettingFields()) {
		t.Fatal("SettingKeys 与字段表数量不一致")
	}
}
