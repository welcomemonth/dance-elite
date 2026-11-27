package router

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/meetmonth/dance-elite/internal/middleware"
	"github.com/meetmonth/dance-elite/internal/pkg/httpx"
	"github.com/meetmonth/dance-elite/internal/pkg/wechat"
	"github.com/meetmonth/dance-elite/internal/service"
)

func TestWechatShareRouteReturnsSignature(t *testing.T) {
	wxServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/cgi-bin/stable_token":
			writeWechatTestJSON(t, w, map[string]any{"access_token": "token-1", "expires_in": 7200})
		case "/cgi-bin/ticket/getticket":
			writeWechatTestJSON(t, w, map[string]any{"errcode": 0, "ticket": "ticket-1", "expires_in": 7200})
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer wxServer.Close()

	client := wechat.NewClient("mp-app", "mp-secret", wechat.WithBaseURL(wxServer.URL))
	svc, err := service.NewWechatShareService(client, "https://elite.example.com")
	if err != nil {
		t.Fatalf("NewWechatShareService: %v", err)
	}

	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(httpx.HandleErrors())
	registerWechatShareRoutes(engine.Group("/h5", middleware.WeChatOnly()), svc)

	pageURL := "https://elite.example.com/lottery/Token123"
	req := httptest.NewRequest(http.MethodGet,
		"/h5/wechat/js-sdk-config?url="+url.QueryEscape(pageURL), nil)
	req.Header.Set("User-Agent", "Mozilla/5.0 MicroMessenger/8.0")
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	body := w.Body.String()
	for _, want := range []string{`"app_id":"mp-app"`, `"nonce_str":"`, `"signature":"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %q: %s", want, body)
		}
	}
}

func writeWechatTestJSON(t *testing.T, w http.ResponseWriter, v any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		t.Fatalf("encode response: %v", err)
	}
}
