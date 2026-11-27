package wechat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestCode2SessionSuccess(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/sns/jscode2session" {
			t.Errorf("path = %s", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("appid") != "wx-app" || q.Get("secret") != "wx-secret" ||
			q.Get("js_code") != "code-1" || q.Get("grant_type") != "authorization_code" {
			t.Errorf("unexpected query: %v", q)
		}
		_, _ = w.Write([]byte(`{"openid":"openid-1","unionid":"unionid-1","session_key":"do-not-leak"}`))
	}))
	defer server.Close()

	c := NewClient("wx-app", "wx-secret", WithBaseURL(server.URL))
	got, err := c.Code2Session(context.Background(), "code-1")
	if err != nil {
		t.Fatalf("Code2Session: %v", err)
	}
	if got.OpenID != "openid-1" || got.UnionID != "unionid-1" {
		t.Fatalf("session = %+v", got)
	}
}

func TestCode2SessionInvalidCode(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"errcode":40029,"errmsg":"invalid code"}`))
	}))
	defer server.Close()

	c := NewClient("wx-app", "wx-secret", WithBaseURL(server.URL))
	_, err := c.Code2Session(context.Background(), "bad")
	if !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("error = %v, want ErrInvalidCode", err)
	}
}

func TestCode2SessionHTTPFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer server.Close()

	c := NewClient("wx-app", "wx-secret", WithBaseURL(server.URL))
	_, err := c.Code2Session(context.Background(), "code")
	if err == nil || errors.Is(err, ErrInvalidCode) {
		t.Fatalf("error = %v, want non-invalid-code error", err)
	}
}

func TestPhoneNumberCachesAccessToken(t *testing.T) {
	var tokenCalls, phoneCalls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/cgi-bin/stable_token":
			tokenCalls.Add(1)
			writeJSON(t, w, map[string]any{"access_token": "token-1", "expires_in": 7200})
		case "/wxa/business/getuserphonenumber":
			phoneCalls.Add(1)
			if got := r.URL.Query().Get("access_token"); got != "token-1" {
				t.Errorf("access_token = %q, want token-1", got)
			}
			writeJSON(t, w, map[string]any{
				"errcode": 0,
				"phone_info": map[string]string{
					"phoneNumber":     "+8613800138000",
					"purePhoneNumber": "13800138000",
				},
			})
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer server.Close()

	c := NewClient("wx-app", "wx-secret", WithBaseURL(server.URL))
	for i := 0; i < 2; i++ {
		phone, err := c.PhoneNumber(context.Background(), "phone-code")
		if err != nil {
			t.Fatalf("PhoneNumber: %v", err)
		}
		if phone != "13800138000" {
			t.Fatalf("phone = %q", phone)
		}
	}
	if tokenCalls.Load() != 1 {
		t.Fatalf("token endpoint called %d times, want 1 (cached)", tokenCalls.Load())
	}
	if phoneCalls.Load() != 2 {
		t.Fatalf("phone endpoint called %d times, want 2", phoneCalls.Load())
	}
}

func TestPhoneNumberRefreshesInvalidAccessToken(t *testing.T) {
	var tokenCalls, phoneCalls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/cgi-bin/stable_token":
			n := tokenCalls.Add(1)
			var req map[string]any
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Errorf("decode token request: %v", err)
			}
			if n > 1 && req["force_refresh"] != true {
				t.Errorf("retry force_refresh = %v, want true", req["force_refresh"])
			}
			writeJSON(t, w, map[string]any{"access_token": fmt.Sprintf("token-%d", n), "expires_in": 7200})
		case "/wxa/business/getuserphonenumber":
			if phoneCalls.Add(1) == 1 {
				writeJSON(t, w, map[string]any{"errcode": 40001, "errmsg": "invalid credential"})
				return
			}
			writeJSON(t, w, map[string]any{
				"errcode":    0,
				"phone_info": map[string]string{"purePhoneNumber": "13800138000"},
			})
		}
	}))
	defer server.Close()

	c := NewClient("wx-app", "wx-secret", WithBaseURL(server.URL))
	phone, err := c.PhoneNumber(context.Background(), "phone-code")
	if err != nil {
		t.Fatalf("PhoneNumber: %v", err)
	}
	if phone != "13800138000" {
		t.Fatalf("phone = %q", phone)
	}
	if tokenCalls.Load() != 2 || phoneCalls.Load() != 2 {
		t.Fatalf("token calls = %d, phone calls = %d, want 2/2", tokenCalls.Load(), phoneCalls.Load())
	}
}

func TestPhoneNumberInvalidCode(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/cgi-bin/stable_token":
			writeJSON(t, w, map[string]any{"access_token": "token-1", "expires_in": 7200})
		case "/wxa/business/getuserphonenumber":
			writeJSON(t, w, map[string]any{"errcode": 40029, "errmsg": "invalid code"})
		}
	}))
	defer server.Close()

	c := NewClient("wx-app", "wx-secret", WithBaseURL(server.URL))
	_, err := c.PhoneNumber(context.Background(), "bad")
	if !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("error = %v, want ErrInvalidCode", err)
	}
}

func TestOAuthAccessTokenSuccess(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/sns/oauth2/access_token" {
			t.Errorf("path = %s", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("appid") != "mp-app" || q.Get("secret") != "mp-secret" ||
			q.Get("code") != "code-1" || q.Get("grant_type") != "authorization_code" {
			t.Errorf("unexpected query: %v", q)
		}
		writeJSON(t, w, map[string]any{
			"access_token": "user-token", "expires_in": 7200, "refresh_token": "refresh",
			"openid": "openid-1", "scope": "snsapi_userinfo", "unionid": "unionid-1",
		})
	}))
	defer server.Close()

	c := NewClient("mp-app", "mp-secret", WithBaseURL(server.URL))
	got, err := c.OAuthAccessToken(context.Background(), "code-1")
	if err != nil {
		t.Fatalf("OAuthAccessToken: %v", err)
	}
	if got.OpenID != "openid-1" || got.UnionID != "unionid-1" ||
		got.Scope != "snsapi_userinfo" || got.AccessToken != "user-token" {
		t.Fatalf("oauth user = %+v", got)
	}
}

func TestOAuthUserInfoSuccess(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/sns/userinfo" {
			t.Errorf("path = %s", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("access_token") != "user-token" || q.Get("openid") != "openid-1" || q.Get("lang") != "zh_CN" {
			t.Errorf("unexpected query: %v", q)
		}
		writeJSON(t, w, map[string]any{
			"openid": "openid-1", "nickname": "微信用户",
			"headimgurl": "https://avatar.example/1.png", "unionid": "unionid-1",
		})
	}))
	defer server.Close()

	c := NewClient("mp-app", "mp-secret", WithBaseURL(server.URL))
	got, err := c.OAuthUserInfo(context.Background(), "user-token", "openid-1")
	if err != nil {
		t.Fatalf("OAuthUserInfo: %v", err)
	}
	if got.OpenID != "openid-1" || got.Nickname != "微信用户" ||
		got.AvatarURL != "https://avatar.example/1.png" || got.UnionID != "unionid-1" {
		t.Fatalf("user info = %+v", got)
	}
}

func TestOAuthAccessTokenInvalidCode(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, map[string]any{"errcode": 40163, "errmsg": "code been used"})
	}))
	defer server.Close()

	c := NewClient("mp-app", "mp-secret", WithBaseURL(server.URL))
	_, err := c.OAuthAccessToken(context.Background(), "used")
	if !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("error = %v, want ErrInvalidCode", err)
	}
}

func TestOAuthAccessTokenEmptyOpenID(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, map[string]any{"scope": "snsapi_base"})
	}))
	defer server.Close()

	c := NewClient("mp-app", "mp-secret", WithBaseURL(server.URL))
	if _, err := c.OAuthAccessToken(context.Background(), "code"); err == nil {
		t.Fatal("empty openid should fail")
	}
}

func TestJSApiSignature(t *testing.T) {
	// 固定向量：原文按微信 JS-SDK 规则拼接，期望值由独立 SHA1 工具核对。
	got := jsapiSignature(
		"sM4AOVdWfPE4DxkXGEs8VMCPGGVi4C3VM0P37wVUCFvkVAy_90u5h9nbSlYy3-Sl-HhTdfl2fzFy1AOcHKP7qg",
		"Wm3WZYTPz0wzccnW",
		"http://mp.weixin.qq.com?params=value",
		1414587457,
	)
	if want := "0f9de62fce790f9a083d5c99e95740ceb90c27ed"; got != want {
		t.Fatalf("signature = %q, want %q", got, want)
	}
}

func TestJSApiTicketCaches(t *testing.T) {
	var tokenCalls, ticketCalls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/cgi-bin/stable_token":
			tokenCalls.Add(1)
			writeJSON(t, w, map[string]any{"access_token": "token-1", "expires_in": 7200})
		case "/cgi-bin/ticket/getticket":
			ticketCalls.Add(1)
			if got := r.URL.Query().Get("access_token"); got != "token-1" {
				t.Errorf("access_token = %q, want token-1", got)
			}
			if got := r.URL.Query().Get("type"); got != "jsapi" {
				t.Errorf("type = %q, want jsapi", got)
			}
			writeJSON(t, w, map[string]any{"errcode": 0, "ticket": "ticket-1", "expires_in": 7200})
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer server.Close()

	c := NewClient("mp-app", "mp-secret", WithBaseURL(server.URL))
	for i := 0; i < 2; i++ {
		ticket, err := c.JSApiTicket(context.Background())
		if err != nil || ticket != "ticket-1" {
			t.Fatalf("JSApiTicket = %q, %v", ticket, err)
		}
	}
	if tokenCalls.Load() != 1 || ticketCalls.Load() != 1 {
		t.Fatalf("tokenCalls=%d ticketCalls=%d, want 1/1", tokenCalls.Load(), ticketCalls.Load())
	}
}

func TestJSSDKConfigSignsPageURL(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/cgi-bin/stable_token":
			writeJSON(t, w, map[string]any{"access_token": "token-1", "expires_in": 7200})
		case "/cgi-bin/ticket/getticket":
			writeJSON(t, w, map[string]any{"errcode": 0, "ticket": "ticket-1", "expires_in": 7200})
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer server.Close()

	c := NewClient("mp-app", "mp-secret", WithBaseURL(server.URL))
	pageURL := "https://elite.example.com/lottery/Token123"
	cfg, err := c.JSSDKConfig(context.Background(), pageURL)
	if err != nil {
		t.Fatalf("JSSDKConfig: %v", err)
	}
	if cfg.AppID != "mp-app" || cfg.Timestamp == 0 || cfg.NonceStr == "" {
		t.Fatalf("config = %+v", cfg)
	}
	if want := jsapiSignature("ticket-1", cfg.NonceStr, pageURL, cfg.Timestamp); cfg.Signature != want {
		t.Fatalf("signature = %q, want %q", cfg.Signature, want)
	}
}

func writeJSON(t *testing.T, w http.ResponseWriter, v any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		t.Fatalf("encode response: %v", err)
	}
}
