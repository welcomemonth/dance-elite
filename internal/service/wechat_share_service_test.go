package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/meetmonth/dance-elite/internal/pkg/httpx"
	"github.com/meetmonth/dance-elite/internal/pkg/wechat"
)

func TestWechatShareServiceReturnsConfig(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/cgi-bin/stable_token":
			writeWechatJSON(t, w, map[string]any{"access_token": "token-1", "expires_in": 7200})
		case "/cgi-bin/ticket/getticket":
			writeWechatJSON(t, w, map[string]any{"errcode": 0, "ticket": "ticket-1", "expires_in": 7200})
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer server.Close()

	client := wechat.NewClient("mp-app", "mp-secret", wechat.WithBaseURL(server.URL))
	svc, err := NewWechatShareService(client, "https://elite.example.com")
	if err != nil {
		t.Fatalf("NewWechatShareService: %v", err)
	}
	cfg, err := svc.JSSDKConfig(context.Background(),
		"https://elite.example.com/lottery/Token123#fragment")
	if err != nil {
		t.Fatalf("JSSDKConfig: %v", err)
	}
	if cfg.AppID != "mp-app" || cfg.NonceStr == "" || cfg.Signature == "" {
		t.Fatalf("config = %+v", cfg)
	}
}

func TestWechatShareServiceRejectsForeignHost(t *testing.T) {
	client := wechat.NewClient("mp-app", "mp-secret")
	svc, err := NewWechatShareService(client, "https://elite.example.com")
	if err != nil {
		t.Fatalf("NewWechatShareService: %v", err)
	}

	cases := []string{
		"https://evil.example.com/lottery/Token123",
		"http://elite.example.com/lottery/Token123",
		"not-a-url",
	}
	for _, pageURL := range cases {
		_, err := svc.JSSDKConfig(context.Background(), pageURL)
		var biz *httpx.BizError
		if !errors.As(err, &biz) || biz.Code != httpx.CodeBadRequest {
			t.Fatalf("url %q error = %v, want 40001", pageURL, err)
		}
	}
}

func writeWechatJSON(t *testing.T, w http.ResponseWriter, v any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		t.Fatalf("encode response: %v", err)
	}
}
