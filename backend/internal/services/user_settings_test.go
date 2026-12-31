package services

import (
	"path/filepath"
	"testing"

	"github.com/OWLGIANT/assistant/internal/config"
	"github.com/OWLGIANT/assistant/internal/store"
)

func TestContentSafetyPreferencePersists(t *testing.T) {
	st, err := store.NewStore(&config.Settings{
		AppName: "test", APIV1Prefix: "/api/v1",
		DatabaseURL: "sqlite://" + filepath.Join(t.TempDir(), "user-settings.db"),
	})
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	if err := st.InitDB(); err != nil {
		t.Fatalf("InitDB() error = %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	user, err := st.CreateUser("safety@example.com", "test-hash", "zh")
	if err != nil {
		t.Fatalf("CreateUser() error = %v", err)
	}
	if !user.ContentSafetyEnabled {
		t.Fatal("new users should have content safety enabled by default")
	}

	disabled := false
	updated, err := NewUserService(st, &config.Settings{}).Update(user.ID, UserUpdate{
		ContentSafetyEnabled: &disabled,
	}, "")
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if updated.ContentSafetyEnabled {
		t.Fatal("content safety preference was not persisted as disabled")
	}

	loaded, err := st.GetUserByID(user.ID)
	if err != nil {
		t.Fatalf("GetUserByID() error = %v", err)
	}
	if loaded.ContentSafetyEnabled {
		t.Fatal("persisted content safety preference did not survive reload")
	}
}
