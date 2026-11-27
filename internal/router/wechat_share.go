package router

import (
	"time"

	"github.com/gin-gonic/gin"
	"github.com/meetmonth/dance-elite/internal/middleware"
	"github.com/meetmonth/dance-elite/internal/pkg/httpx"
	"github.com/meetmonth/dance-elite/internal/service"
)

// wechatShareHandler 提供公众号 JS-SDK 自定义分享的签名参数。
type wechatShareHandler struct {
	svc *service.WechatShareService
}

// registerWechatShareRoutes 注册 /h5/wechat/js-sdk-config（仅微信浏览器）。
func registerWechatShareRoutes(group *gin.RouterGroup, svc *service.WechatShareService) {
	h := &wechatShareHandler{svc: svc}
	group.GET("/wechat/js-sdk-config", middleware.RateLimit(120, time.Minute), h.jsSDKConfig)
}

// jsSDKConfig 按页面 URL 返回 wx.config 所需参数。
func (h *wechatShareHandler) jsSDKConfig(c *gin.Context) {
	cfg, err := h.svc.JSSDKConfig(c.Request.Context(), c.Query("url"))
	if err != nil {
		httpx.AbortError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	httpx.OK(c, cfg)
}
