package router

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/OWLGIANT/assistant/internal/auth"
	"github.com/OWLGIANT/assistant/internal/config"
	"github.com/OWLGIANT/assistant/internal/models"
	"github.com/OWLGIANT/assistant/internal/store"
	"github.com/gin-gonic/gin"
	"gorm.io/datatypes"
)

// newTestServer 启动一个使用临时 SQLite 的完整路由，供接口级测试使用。
func newTestServer(t *testing.T) (*gin.Engine, *store.Store) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	cfg := &config.Settings{
		AppName: "test", APIV1Prefix: "/api/v1", DatabaseURL: "sqlite://" + filepath.Join(t.TempDir(), "test.db"),
		SessionTTLHours: 1, CORSOrigins: []string{"*"},
	}
	db, err := store.NewStore(cfg)
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.InitDB(); err != nil {
		t.Fatalf("初始化表失败: %v", err)
	}
	return Setup(cfg, db), db
}

// registerAndLogin 注册一个用户并返回登录令牌。
func registerAndLogin(t *testing.T, r *gin.Engine, email string) string {
	t.Helper()
	status, _ := doJSON(r, http.MethodPost, "/api/v1/user/register", "", map[string]string{
		"email": email, "password": "password-123", "lang": "zh",
	})
	if status != http.StatusOK {
		t.Fatalf("注册 %s 失败，状态码 %d", email, status)
	}
	status, body := doJSON(r, http.MethodPost, "/api/v1/user/login", "", map[string]string{
		"email": email, "password": "password-123",
	})
	if status != http.StatusOK {
		t.Fatalf("登录 %s 失败，状态码 %d", email, status)
	}
	token, _ := body["token"].(string)
	if token == "" {
		t.Fatal("登录响应中没有 token")
	}
	return token
}

func doJSON(r *gin.Engine, method, path, token string, payload interface{}) (int, map[string]interface{}) {
	var reader *bytes.Reader
	if payload != nil {
		raw, _ := json.Marshal(payload)
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	body := map[string]interface{}{}
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	return w.Code, body
}

func TestProtectedRoutesRequireLogin(t *testing.T) {
	r, _ := newTestServer(t)

	for _, path := range []string{
		"/api/v1/chat/sessions?user_id=victim",
		"/api/v1/knowledge/bases?user_id=victim",
		"/api/v1/tools?user_id=victim",
		"/api/v1/traces?user_id=victim",
		"/api/v1/user/me",
	} {
		if code, _ := doJSON(r, http.MethodGet, path, "", nil); code != http.StatusUnauthorized {
			t.Errorf("未登录访问 %s 应返回 401，实际 %d", path, code)
		}
	}

	if code, _ := doJSON(r, http.MethodGet, "/api/v1/tools", "not-a-real-token", nil); code != http.StatusUnauthorized {
		t.Errorf("无效令牌应返回 401，实际 %d", code)
	}
}

func TestLoginGrantsAccessToOwnData(t *testing.T) {
	r, _ := newTestServer(t)
	token := registerAndLogin(t, r, "alice@example.com")

	code, body := doJSON(r, http.MethodGet, "/api/v1/user/me", token, nil)
	if code != http.StatusOK || body["email"] != "alice@example.com" {
		t.Fatalf("GET /user/me 应返回当前用户，实际 %d %v", code, body)
	}
	if _, leaked := body["password"]; leaked {
		t.Error("用户信息不应包含密码字段")
	}
}

// 请求里的 user_id 参数不能再决定身份：带上他人的 user_id 也只能操作自己的数据。
func TestQueryUserIDCannotImpersonateOthers(t *testing.T) {
	r, db := newTestServer(t)
	alice := registerAndLogin(t, r, "alice@example.com")
	bob := registerAndLogin(t, r, "bob@example.com")

	// Alice 创建一个私有知识库。
	if code, body := doJSON(r, http.MethodPost, "/api/v1/knowledge/bases", alice, map[string]string{
		"name": "alice-private", "description": "", "visibility": "private",
	}); code != http.StatusCreated {
		t.Fatalf("创建知识库失败: %d %v", code, body)
	}

	// Bob 冒充 Alice 列表，看不到 Alice 的私有库。
	code, body := doJSON(r, http.MethodGet, "/api/v1/knowledge/bases?user_id="+userIDOf(t, db, alice), bob, nil)
	if code != http.StatusOK {
		t.Fatalf("列表知识库失败: %d", code)
	}
	items, _ := body["items"].([]interface{})
	for _, raw := range items {
		item, _ := raw.(map[string]interface{})
		if item["name"] == "alice-private" {
			t.Error("Bob 不应看到 Alice 的私有知识库")
		}
	}

	// Alice 给 Bob 的轨迹 ID 也读不到内容。
	now := time.Now().UTC()
	if _, err := db.SaveAgentTrace(&models.AgentTrace{
		RunID: "run-bob", UserID: userIDOf(t, db, bob), SessionID: "s1", Question: "bob 的提问",
		Status: "ok", Steps: datatypes.JSON("[]"), Tools: datatypes.JSON("[]"),
		KnowledgeCitations: datatypes.JSON("[]"), CreatedAt: now,
	}); err != nil {
		t.Fatalf("写入轨迹失败: %v", err)
	}
	if code, _ := doJSON(r, http.MethodGet, "/api/v1/traces/run-bob", alice, nil); code != http.StatusNotFound {
		t.Errorf("Alice 读取 Bob 的轨迹应返回 404，实际 %d", code)
	}
	if code, _ := doJSON(r, http.MethodGet, "/api/v1/traces/run-bob", bob, nil); code != http.StatusOK {
		t.Errorf("Bob 读取自己的轨迹应返回 200，实际 %d", code)
	}
}

func TestLogoutAndExpiryInvalidateToken(t *testing.T) {
	r, db := newTestServer(t)
	token := registerAndLogin(t, r, "carol@example.com")

	if code, _ := doJSON(r, http.MethodPost, "/api/v1/user/logout", token, nil); code != http.StatusOK {
		t.Fatalf("登出失败: %d", code)
	}
	if code, _ := doJSON(r, http.MethodGet, "/api/v1/user/me", token, nil); code != http.StatusUnauthorized {
		t.Errorf("登出后令牌应失效，实际 %d", code)
	}

	// 过期的会话即使还在表里也不能再用。
	userID := userIDOf(t, db, registerAndLogin(t, r, "dave@example.com"))
	if err := db.CreateAuthSession(auth.HashToken("expired-token"), userID, time.Now().UTC().Add(-time.Minute)); err != nil {
		t.Fatalf("写入过期会话失败: %v", err)
	}
	if code, _ := doJSON(r, http.MethodGet, "/api/v1/user/me", "expired-token", nil); code != http.StatusUnauthorized {
		t.Errorf("过期令牌应返回 401，实际 %d", code)
	}
}

// userIDOf 返回令牌对应的用户 ID，用于在测试中构造「冒充他人」的请求。
func userIDOf(t *testing.T, db *store.Store, token string) string {
	t.Helper()
	userID, ok := db.UserIDBySessionToken(auth.HashToken(token), time.Now().UTC())
	if !ok {
		t.Fatal("令牌未对应的用户不存在")
	}
	return userID
}
