// Package wechat 封装小程序服务端调用的微信开放接口：
//   - code2session：wx.login 的 code 换 openid/unionid（无需 access_token）；
//   - stable_token + getuserphonenumber：getPhoneNumber 的 code 换手机号（需 access_token）。
//
// access_token 在进程内缓存并提前 5 分钟刷新；遇到 token 失效错误时强制刷新一次。
package wechat

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const defaultBaseURL = "https://api.weixin.qq.com"

// maxResponseBytes 限制微信响应体大小，防止异常响应占满内存。
const maxResponseBytes = 1 << 20

var (
	// ErrInvalidCode 表示 code 无效、已使用或已过期（对外映射为参数错误）。
	ErrInvalidCode = errors.New("wechat: invalid code")
	// errAccessTokenInvalid 是内部错误：access_token 失效，需要强制刷新后重试。
	errAccessTokenInvalid = errors.New("wechat: access token invalid")
)

// Session 是 code2session 的登录态信息。session_key 不落库、不返回、不记录日志。
type Session struct {
	OpenID  string
	UnionID string
}

// OAuthUser 是公众号网页授权（snsapi_userinfo）换取的微信身份。
// AccessToken 是本次授权的用户凭据，仅供紧接着调用 OAuthUserInfo 使用，不缓存。
type OAuthUser struct {
	OpenID      string
	UnionID     string
	Scope       string
	AccessToken string
}

// OAuthUserInfo 是 snsapi_userinfo 授权后可读取的用户资料。
type OAuthUserInfo struct {
	OpenID    string
	Nickname  string
	AvatarURL string
	UnionID   string
}

// JSSDKConfig 是 wx.config 所需的公众号 JS-SDK 签名参数。
type JSSDKConfig struct {
	AppID     string
	Timestamp int64
	NonceStr  string
	Signature string
}

// AppID 返回客户端使用的微信 appid（拼授权跳转地址用）。
func (c *Client) AppID() string { return c.appID }

// Option 定制 Client（测试用）。
type Option func(*Client)

// WithHTTPClient 替换默认 HTTP 客户端。
func WithHTTPClient(h *http.Client) Option {
	return func(c *Client) {
		if h != nil {
			c.http = h
		}
	}
}

// WithBaseURL 替换微信 API 根地址（测试指向 httptest 服务）。
func WithBaseURL(baseURL string) Option {
	return func(c *Client) {
		if baseURL != "" {
			c.baseURL = strings.TrimRight(baseURL, "/")
		}
	}
}

// Client 是微信接口客户端，并发安全。
type Client struct {
	appID   string
	secret  string
	baseURL string
	http    *http.Client

	mu          sync.Mutex
	token       string
	tokenExpiry time.Time

	// jsapi_ticket 与 access_token 分开缓存；两者各自持有独立互斥锁，
	// 刷新 ticket 时会调用 accessToken（另一把锁），避免互相等待。
	ticketMu     sync.Mutex
	ticket       string
	ticketExpiry time.Time
}

// NewClient 构造微信客户端；HTTP 超时 10 秒。
func NewClient(appID, secret string, opts ...Option) *Client {
	c := &Client{
		appID:   appID,
		secret:  secret,
		baseURL: defaultBaseURL,
		http:    &http.Client{Timeout: 10 * time.Second},
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// Code2Session 调用 jscode2session 换取 openid/unionid。
//
// code 无效/已使用时返回 ErrInvalidCode；网络或微信侧异常返回其余错误。
func (c *Client) Code2Session(ctx context.Context, code string) (Session, error) {
	if strings.TrimSpace(code) == "" {
		return Session{}, fmt.Errorf("%w: empty code", ErrInvalidCode)
	}

	q := url.Values{}
	q.Set("appid", c.appID)
	q.Set("secret", c.secret)
	q.Set("js_code", code)
	q.Set("grant_type", "authorization_code")

	var resp struct {
		OpenID     string `json:"openid"`
		UnionID    string `json:"unionid"`
		SessionKey string `json:"session_key"`
		ErrCode    int    `json:"errcode"`
		ErrMsg     string `json:"errmsg"`
	}
	if err := c.getJSON(ctx, "/sns/jscode2session?"+q.Encode(), &resp); err != nil {
		return Session{}, fmt.Errorf("wechat code2session: %w", err)
	}

	switch resp.ErrCode {
	case 0:
	case 40029, 40163: // invalid code / code been used
		return Session{}, fmt.Errorf("%w: errcode=%d %s", ErrInvalidCode, resp.ErrCode, resp.ErrMsg)
	default:
		return Session{}, fmt.Errorf("wechat code2session: errcode=%d %s", resp.ErrCode, resp.ErrMsg)
	}
	if resp.OpenID == "" {
		return Session{}, errors.New("wechat code2session: empty openid")
	}
	return Session{OpenID: resp.OpenID, UnionID: resp.UnionID}, nil
}

// OAuthAccessToken 用公众号网页授权的 code 换取 openid/unionid/access_token。
//
// 与小程序 code2session 不同：这里走 sns/oauth2/access_token，使用公众号
// appid/secret。返回的 access_token 是该用户的网页授权凭据（2 小时有效），
// 仅用于随后拉取用户资料，不缓存。code 5 分钟内一次性有效，无效/已使用时
// 返回 ErrInvalidCode。
func (c *Client) OAuthAccessToken(ctx context.Context, code string) (OAuthUser, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return OAuthUser{}, fmt.Errorf("%w: empty oauth code", ErrInvalidCode)
	}

	q := url.Values{}
	q.Set("appid", c.appID)
	q.Set("secret", c.secret)
	q.Set("code", code)
	q.Set("grant_type", "authorization_code")

	var resp struct {
		AccessToken  string `json:"access_token"`
		ExpiresIn    int    `json:"expires_in"`
		RefreshToken string `json:"refresh_token"`
		OpenID       string `json:"openid"`
		Scope        string `json:"scope"`
		UnionID      string `json:"unionid"`
		ErrCode      int    `json:"errcode"`
		ErrMsg       string `json:"errmsg"`
	}
	if err := c.getJSON(ctx, "/sns/oauth2/access_token?"+q.Encode(), &resp); err != nil {
		return OAuthUser{}, fmt.Errorf("wechat oauth access token: %w", err)
	}
	switch resp.ErrCode {
	case 0:
	case 40029, 40163: // invalid code / code been used
		return OAuthUser{}, fmt.Errorf("%w: errcode=%d %s", ErrInvalidCode, resp.ErrCode, resp.ErrMsg)
	default:
		return OAuthUser{}, fmt.Errorf("wechat oauth access token: errcode=%d %s", resp.ErrCode, resp.ErrMsg)
	}
	if resp.OpenID == "" {
		return OAuthUser{}, errors.New("wechat oauth access token: empty openid")
	}
	return OAuthUser{
		OpenID:      resp.OpenID,
		UnionID:     resp.UnionID,
		Scope:       resp.Scope,
		AccessToken: resp.AccessToken,
	}, nil
}

// OAuthUserInfo 用网页授权的 access_token 拉取昵称与头像。
//
// 仅在 scope=snsapi_userinfo 时有效；access_token 来自同一次 OAuthAccessToken，
// 2 小时内有效。昵称/头像用于后台识别操作抽签的微信，不作为唯一标识。
func (c *Client) OAuthUserInfo(ctx context.Context, accessToken, openid string) (OAuthUserInfo, error) {
	accessToken = strings.TrimSpace(accessToken)
	openid = strings.TrimSpace(openid)
	if accessToken == "" || openid == "" {
		return OAuthUserInfo{}, errors.New("wechat oauth userinfo: empty access_token or openid")
	}

	q := url.Values{}
	q.Set("access_token", accessToken)
	q.Set("openid", openid)
	q.Set("lang", "zh_CN")

	var resp struct {
		OpenID     string `json:"openid"`
		Nickname   string `json:"nickname"`
		HeadImgURL string `json:"headimgurl"`
		UnionID    string `json:"unionid"`
		ErrCode    int    `json:"errcode"`
		ErrMsg     string `json:"errmsg"`
	}
	if err := c.getJSON(ctx, "/sns/userinfo?"+q.Encode(), &resp); err != nil {
		return OAuthUserInfo{}, fmt.Errorf("wechat oauth userinfo: %w", err)
	}
	if resp.ErrCode != 0 {
		return OAuthUserInfo{}, fmt.Errorf("wechat oauth userinfo: errcode=%d %s", resp.ErrCode, resp.ErrMsg)
	}
	if resp.OpenID == "" {
		resp.OpenID = openid
	}
	return OAuthUserInfo{
		OpenID:    resp.OpenID,
		Nickname:  resp.Nickname,
		AvatarURL: resp.HeadImgURL,
		UnionID:   resp.UnionID,
	}, nil
}

// JSApiTicket 获取公众号 JS-SDK 的 jsapi_ticket，并在进程内缓存。
//
// ticket 有效期 7200 秒，提前 5 分钟刷新；access_token 失效（40001/40014/42001）
// 时强制刷新后重试一次。并发调用串行化（本系统分享请求量小，可接受）。
func (c *Client) JSApiTicket(ctx context.Context) (string, error) {
	c.ticketMu.Lock()
	defer c.ticketMu.Unlock()

	if c.ticket != "" && time.Now().Before(c.ticketExpiry) {
		return c.ticket, nil
	}

	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		accessToken, err := c.accessToken(ctx, attempt > 0)
		if err != nil {
			return "", err
		}
		ticket, expiresIn, err := c.requestJSApiTicket(ctx, accessToken)
		if err == nil {
			ttl := time.Duration(expiresIn)*time.Second - 5*time.Minute
			if ttl < time.Minute {
				ttl = time.Minute
			}
			c.ticket = ticket
			c.ticketExpiry = time.Now().Add(ttl)
			return ticket, nil
		}
		lastErr = err
		if !errors.Is(err, errAccessTokenInvalid) {
			return "", err
		}
	}
	return "", lastErr
}

func (c *Client) requestJSApiTicket(ctx context.Context, accessToken string) (string, int, error) {
	q := url.Values{}
	q.Set("access_token", accessToken)
	q.Set("type", "jsapi")

	var resp struct {
		ErrCode   int    `json:"errcode"`
		ErrMsg    string `json:"errmsg"`
		Ticket    string `json:"ticket"`
		ExpiresIn int    `json:"expires_in"`
	}
	if err := c.getJSON(ctx, "/cgi-bin/ticket/getticket?"+q.Encode(), &resp); err != nil {
		return "", 0, fmt.Errorf("wechat jsapi ticket: %w", err)
	}

	switch resp.ErrCode {
	case 0:
	case 40001, 40014, 42001: // invalid / expired access token
		return "", 0, fmt.Errorf("%w: errcode=%d %s", errAccessTokenInvalid, resp.ErrCode, resp.ErrMsg)
	default:
		return "", 0, fmt.Errorf("wechat jsapi ticket: errcode=%d %s", resp.ErrCode, resp.ErrMsg)
	}
	if resp.Ticket == "" {
		return "", 0, errors.New("wechat jsapi ticket: empty ticket")
	}
	return resp.Ticket, resp.ExpiresIn, nil
}

// JSSDKConfig 生成指定页面 URL 的 wx.config 签名参数。
//
// pageURL 必须是浏览器地址栏的完整 URL（含 query、不含 #），
// 与前端 wx.config 时的页面地址完全一致。
func (c *Client) JSSDKConfig(ctx context.Context, pageURL string) (JSSDKConfig, error) {
	ticket, err := c.JSApiTicket(ctx)
	if err != nil {
		return JSSDKConfig{}, err
	}
	nonce, err := randomHex(16)
	if err != nil {
		return JSSDKConfig{}, fmt.Errorf("generate jsapi nonce: %w", err)
	}
	timestamp := time.Now().Unix()
	return JSSDKConfig{
		AppID:     c.appID,
		Timestamp: timestamp,
		NonceStr:  nonce,
		Signature: jsapiSignature(ticket, nonce, pageURL, timestamp),
	}, nil
}

// jsapiSignature 按微信 JS-SDK 规则计算 SHA1 签名（原文不 URL 编码）。
func jsapiSignature(ticket, nonce, pageURL string, timestamp int64) string {
	raw := fmt.Sprintf("jsapi_ticket=%s&noncestr=%s&timestamp=%d&url=%s", ticket, nonce, timestamp, pageURL)
	sum := sha1.Sum([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// randomHex 生成 n 字节随机数的十六进制字符串。
func randomHex(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// PhoneNumber 调用 getuserphonenumber 用手机号授权 code 换取手机号。
//
// code 无效/已使用时返回 ErrInvalidCode；access_token 失效时自动强制刷新并重试一次。
func (c *Client) PhoneNumber(ctx context.Context, code string) (string, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return "", fmt.Errorf("%w: empty phone code", ErrInvalidCode)
	}

	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		accessToken, err := c.accessToken(ctx, attempt > 0)
		if err != nil {
			return "", err
		}

		phone, err := c.requestPhone(ctx, accessToken, code)
		if err == nil {
			return phone, nil
		}
		lastErr = err
		if !errors.Is(err, errAccessTokenInvalid) {
			return "", err
		}
	}
	return "", lastErr
}

func (c *Client) requestPhone(ctx context.Context, accessToken, code string) (string, error) {
	body, err := json.Marshal(map[string]string{"code": code})
	if err != nil {
		return "", fmt.Errorf("encode phone request: %w", err)
	}

	var resp struct {
		ErrCode   int    `json:"errcode"`
		ErrMsg    string `json:"errmsg"`
		PhoneInfo struct {
			PhoneNumber     string `json:"phoneNumber"`
			PurePhoneNumber string `json:"purePhoneNumber"`
		} `json:"phone_info"`
	}
	endpoint := "/wxa/business/getuserphonenumber?access_token=" + url.QueryEscape(accessToken)
	if err := c.postJSON(ctx, endpoint, body, &resp); err != nil {
		return "", fmt.Errorf("wechat getuserphonenumber: %w", err)
	}

	switch resp.ErrCode {
	case 0:
	case 40001, 40014, 42001: // invalid / expired access token
		return "", fmt.Errorf("%w: errcode=%d %s", errAccessTokenInvalid, resp.ErrCode, resp.ErrMsg)
	case 40029, 40163:
		return "", fmt.Errorf("%w: errcode=%d %s", ErrInvalidCode, resp.ErrCode, resp.ErrMsg)
	default:
		return "", fmt.Errorf("wechat getuserphonenumber: errcode=%d %s", resp.ErrCode, resp.ErrMsg)
	}

	if resp.PhoneInfo.PurePhoneNumber != "" {
		return resp.PhoneInfo.PurePhoneNumber, nil
	}
	if resp.PhoneInfo.PhoneNumber != "" {
		return resp.PhoneInfo.PhoneNumber, nil
	}
	return "", errors.New("wechat getuserphonenumber: empty phone number")
}

// accessToken 返回缓存的 access_token，过期或 force 时重新获取。
// 持锁期间完成 HTTP 调用，避免并发刷新风暴（本系统请求量小，可接受）。
func (c *Client) accessToken(ctx context.Context, force bool) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !force && c.token != "" && time.Now().Before(c.tokenExpiry) {
		return c.token, nil
	}

	body, err := json.Marshal(map[string]any{
		"grant_type":    "client_credential",
		"appid":         c.appID,
		"secret":        c.secret,
		"force_refresh": force,
	})
	if err != nil {
		return "", fmt.Errorf("encode stable_token request: %w", err)
	}

	var resp struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
		ErrCode     int    `json:"errcode"`
		ErrMsg      string `json:"errmsg"`
	}
	if err := c.postJSON(ctx, "/cgi-bin/stable_token", body, &resp); err != nil {
		return "", fmt.Errorf("wechat stable_token: %w", err)
	}
	if resp.ErrCode != 0 {
		return "", fmt.Errorf("wechat stable_token: errcode=%d %s", resp.ErrCode, resp.ErrMsg)
	}
	if resp.AccessToken == "" {
		return "", errors.New("wechat stable_token: empty access_token")
	}

	ttl := time.Duration(resp.ExpiresIn)*time.Second - 5*time.Minute
	if ttl < time.Minute {
		ttl = time.Minute
	}
	c.token = resp.AccessToken
	c.tokenExpiry = time.Now().Add(ttl)
	return c.token, nil
}

func (c *Client) getJSON(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	return c.do(req, out)
}

func (c *Client) postJSON(ctx context.Context, path string, body []byte, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	return c.do(req, out)
}

func (c *Client) do(req *http.Request, out any) error {
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("request %s: %w", req.URL.Path, err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("http %d from %s", resp.StatusCode, req.URL.Path)
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	return nil
}
