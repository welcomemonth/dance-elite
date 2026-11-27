package service

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/meetmonth/dance-elite/internal/model"
	"github.com/meetmonth/dance-elite/internal/pkg/httpx"
	"github.com/meetmonth/dance-elite/internal/pkg/wechat"
)

// WechatShareService 为公众号网页提供 JS-SDK 自定义分享所需的签名。
//
// 签名与页面 URL 绑定，因此只允许为本系统 public_base_url 下的地址签名，
// 避免被外部页面复用（消耗公众号调用额度）。
type WechatShareService struct {
	client *wechat.Client
	base   *url.URL
}

// NewWechatShareService 构造分享签名服务；publicBaseURL 必须是非空合法地址。
func NewWechatShareService(client *wechat.Client, publicBaseURL string) (*WechatShareService, error) {
	if client == nil {
		return nil, fmt.Errorf("wechat share: nil client")
	}
	base, err := url.Parse(strings.TrimSpace(publicBaseURL))
	if err != nil {
		return nil, fmt.Errorf("wechat share: parse public_base_url: %w", err)
	}
	if base.Scheme == "" || base.Host == "" {
		return nil, fmt.Errorf("wechat share: invalid public_base_url %q", publicBaseURL)
	}
	return &WechatShareService{client: client, base: base}, nil
}

// JSSDKConfig 返回指定页面 URL 的 wx.config 参数。
func (s *WechatShareService) JSSDKConfig(ctx context.Context, pageURL string) (*model.WechatJSSDKConfig, error) {
	page, err := url.Parse(strings.TrimSpace(pageURL))
	if err != nil || page.Scheme == "" || page.Host == "" {
		return nil, httpx.ErrBadRequest("分享地址不合法")
	}
	if !strings.EqualFold(page.Scheme, s.base.Scheme) || !strings.EqualFold(page.Host, s.base.Host) {
		return nil, httpx.ErrBadRequest("分享地址不合法")
	}
	page.Fragment = ""

	cfg, err := s.client.JSSDKConfig(ctx, page.String())
	if err != nil {
		return nil, httpx.ErrInternal(err, "获取微信分享签名失败，请稍后重试")
	}
	return &model.WechatJSSDKConfig{
		AppID:     cfg.AppID,
		Timestamp: cfg.Timestamp,
		NonceStr:  cfg.NonceStr,
		Signature: cfg.Signature,
	}, nil
}
