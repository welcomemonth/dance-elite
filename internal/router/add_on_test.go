package router

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/meetmonth/dance-elite/internal/pkg/httpx"
	"github.com/meetmonth/dance-elite/internal/pkg/token"
	"github.com/meetmonth/dance-elite/internal/service"
	"github.com/meetmonth/dance-elite/internal/store"
)

// newAddOnTestEngine 装配后台认证 + 增值服务路由的测试引擎。
func newAddOnTestEngine(t *testing.T) (*gin.Engine, *token.Signer) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := store.Migrate(context.Background(), db.SQL()); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if err := db.Seed(context.Background(), store.SeedOptions{
		AdminUsername: "admin", AdminPassword: "Init@12345",
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	stores := store.New(db)
	signer := token.NewSigner("test-secret", time.Hour)
	return New(Deps{
		Stores:    stores,
		AdminAuth: service.NewAdminAuthService(stores, signer),
		AddOns:    service.NewAddOnService(stores),
		Tokens:    signer,
	}), signer
}

func TestAddOnRoutes(t *testing.T) {
	engine, signer := newAddOnTestEngine(t)
	auth := map[string]string{"Authorization": "Bearer " + adminToken(t, engine)}

	// 初始为空。
	w := getJSON(t, engine, "/api/v1/add-ons", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("public empty list status = %d, body = %s", w.Code, w.Body)
	}

	// cs 写操作 → 40301；cs 读 → 200。
	csToken, err := signer.IssueAdmin(2, "cs")
	if err != nil {
		t.Fatalf("IssueAdmin: %v", err)
	}
	csAuth := map[string]string{"Authorization": "Bearer " + csToken}
	w = postJSON(t, engine, http.MethodPost, "/api/v1/admin/add-ons",
		`{"name":"摄影","price":29900}`, csAuth)
	if w.Code != http.StatusForbidden || decodeCode(t, w) != httpx.CodeForbidden {
		t.Fatalf("cs write = %d/%d, want 403/40301", w.Code, decodeCode(t, w))
	}
	w = postJSON(t, engine, http.MethodGet, "/api/v1/admin/add-ons", "", csAuth)
	if w.Code != http.StatusOK {
		t.Fatalf("cs list status = %d, body = %s", w.Code, w.Body)
	}

	// 创建启用项与停用项。
	w = postJSON(t, engine, http.MethodPost, "/api/v1/admin/add-ons",
		`{"name":"赛事摄影","price":29900,"summary":"全程跟拍","detail":"15 张以上"}`, auth)
	if w.Code != http.StatusOK {
		t.Fatalf("create status = %d, body = %s", w.Code, w.Body)
	}
	var created struct {
		Data struct {
			ID      int64  `json:"id"`
			Name    string `json:"name"`
			Enabled bool   `json:"enabled"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode created: %v", err)
	}
	if created.Data.ID == 0 || !created.Data.Enabled {
		t.Fatalf("created = %+v, want enabled item", created.Data)
	}
	id := created.Data.ID
	w = postJSON(t, engine, http.MethodPost, "/api/v1/admin/add-ons",
		`{"name":"花絮","price":100,"enabled":false}`, auth)
	if w.Code != http.StatusOK {
		t.Fatalf("create disabled status = %d, body = %s", w.Code, w.Body)
	}

	// 小程序只返回启用项；后台返回全部。
	w = getJSON(t, engine, "/api/v1/add-ons", nil)
	var public struct {
		Data struct {
			List []map[string]any `json:"list"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &public); err != nil {
		t.Fatalf("decode public: %v", err)
	}
	if len(public.Data.List) != 1 {
		t.Fatalf("public list = %+v, want 1 enabled item", public.Data.List)
	}
	assertSnakeCaseKeys(t, "add_on", public.Data.List[0])
	assertObjectKeys(t, "add_on", public.Data.List[0],
		"id", "name", "price", "summary", "detail", "enabled", "created_at")

	w = postJSON(t, engine, http.MethodGet, "/api/v1/admin/add-ons", "", auth)
	var admin struct {
		Data struct {
			List  []map[string]any `json:"list"`
			Total int              `json:"total"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &admin); err != nil {
		t.Fatalf("decode admin: %v", err)
	}
	if admin.Data.Total != 2 || len(admin.Data.List) != 2 {
		t.Fatalf("admin list = %+v, want 2 items", admin.Data)
	}

	// 编辑：未传 enabled 保持原值。
	w = postJSON(t, engine, http.MethodPut, "/api/v1/admin/add-ons/"+itoa(id),
		`{"name":"赛事摄影（精修）","price":39900}`, auth)
	if w.Code != http.StatusOK {
		t.Fatalf("update status = %d, body = %s", w.Code, w.Body)
	}
	var updated struct {
		Data struct {
			Name    string `json:"name"`
			Price   int    `json:"price"`
			Enabled bool   `json:"enabled"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &updated); err != nil {
		t.Fatalf("decode updated: %v", err)
	}
	if updated.Data.Name != "赛事摄影（精修）" || updated.Data.Price != 39900 || !updated.Data.Enabled {
		t.Fatalf("updated = %+v", updated.Data)
	}

	// 删除：成功后小程序列表为空；重复删除 → 40401。
	w = postJSON(t, engine, http.MethodDelete, "/api/v1/admin/add-ons/"+itoa(id), "", auth)
	if w.Code != http.StatusOK {
		t.Fatalf("delete status = %d, body = %s", w.Code, w.Body)
	}
	w = postJSON(t, engine, http.MethodDelete, "/api/v1/admin/add-ons/"+itoa(id), "", auth)
	if w.Code != http.StatusNotFound || decodeCode(t, w) != httpx.CodeNotFound {
		t.Fatalf("second delete = %d/%d, want 404/40401", w.Code, decodeCode(t, w))
	}
	w = getJSON(t, engine, "/api/v1/add-ons", nil)
	if err := json.Unmarshal(w.Body.Bytes(), &public); err != nil {
		t.Fatalf("decode public after delete: %v", err)
	}
	if len(public.Data.List) != 0 {
		t.Fatalf("public list after delete = %+v, want empty", public.Data.List)
	}
}

// decodeCode 从统一响应包装里取业务 code。
func decodeCode(t *testing.T, w *httptest.ResponseRecorder) int {
	t.Helper()
	var resp httpx.Response
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return resp.Code
}
