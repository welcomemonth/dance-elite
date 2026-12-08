package router

import (
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/meetmonth/dance-elite/internal/middleware"
	"github.com/meetmonth/dance-elite/internal/model"
	"github.com/meetmonth/dance-elite/internal/pkg/httpx"
	"github.com/meetmonth/dance-elite/internal/service"
)

// adminAudioReviewHandler 承载后台「音频核对」批次接口（独立于赛事报名审核）。
type adminAudioReviewHandler struct {
	svc *service.AudioReviewSessionService
}

// registerAdminAudioReviewSessionRoutes 注册
// /api/v1/admin/audio-review/sessions 下的批次与条目接口。
// admin / cs 均可读写（与赛事音频审核链接生成一致）。
func registerAdminAudioReviewSessionRoutes(group *gin.RouterGroup, svc *service.AudioReviewSessionService) {
	h := &adminAudioReviewHandler{svc: svc}
	sessions := group.Group("/audio-review/sessions",
		middleware.RequireRole(model.RoleSuperAdmin, model.RoleAdmin, model.RoleCS))
	sessions.GET("", h.list)
	sessions.POST("", h.create)
	sessions.GET("/:id", h.get)
	sessions.POST("/:id/cover", h.uploadCover)
	sessions.POST("/:id/items", h.uploadItem)
	sessions.POST("/:id/items/batch-delete", h.deleteItems)
	sessions.PATCH("/:id/items/:item_id", h.updateItem)
	sessions.DELETE("/:id/items/:item_id", h.deleteItem)
	sessions.POST("/:id/token", h.regenerateToken)
	sessions.DELETE("/:id", h.deleteSession)
}

// list 返回全部音频核对批次。
func (h *adminAudioReviewHandler) list(c *gin.Context) {
	resp, err := h.svc.List(c.Request.Context())
	if err != nil {
		httpx.AbortError(c, err)
		return
	}
	httpx.OK(c, gin.H{"list": resp})
}

// create 新建批次（JSON：title / 可选 event_id）。
func (h *adminAudioReviewHandler) create(c *gin.Context) {
	adminID, ok := adminIDOrAbort(c)
	if !ok {
		return
	}
	var req model.AdminAudioReviewSessionCreateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.AbortError(c, httpx.ErrBadRequest("请求参数错误：需提供批次名称").WithCause(err))
		return
	}
	resp, err := h.svc.Create(c.Request.Context(), adminID, req)
	if err != nil {
		httpx.AbortError(c, err)
		return
	}
	httpx.OK(c, resp)
}

// get 返回批次详情（含全部条目）。
func (h *adminAudioReviewHandler) get(c *gin.Context) {
	id, ok := audioReviewSessionIDParam(c)
	if !ok {
		return
	}
	resp, err := h.svc.Get(c.Request.Context(), id)
	if err != nil {
		httpx.AbortError(c, err)
		return
	}
	httpx.OK(c, resp)
}

// uploadCover 上传批次封面图（multipart，字段名 image）。
func (h *adminAudioReviewHandler) uploadCover(c *gin.Context) {
	adminID, ok := adminIDOrAbort(c)
	if !ok {
		return
	}
	id, ok := audioReviewSessionIDParam(c)
	if !ok {
		return
	}
	file, closeFn, ok := readUploadedFile(c, "image", "图片",
		"图片不能超过 2MB", service.MaxAudioReviewCoverRequestBytes)
	if !ok {
		return
	}
	defer closeFn()

	resp, err := h.svc.UploadCover(c.Request.Context(), adminID, id, &service.AudioReviewCoverFile{
		Filename: file.Filename,
		Size:     file.Size,
		Content:  file.Content,
	})
	if err != nil {
		httpx.AbortError(c, err)
		return
	}
	httpx.OK(c, resp)
}

// uploadItem 上传单条音频（multipart，字段名 audio）。
func (h *adminAudioReviewHandler) uploadItem(c *gin.Context) {
	adminID, ok := adminIDOrAbort(c)
	if !ok {
		return
	}
	id, ok := audioReviewSessionIDParam(c)
	if !ok {
		return
	}
	file, closeFn, ok := readUploadedFile(c, "audio", "音频",
		"音频不能超过 100MB", service.MaxAudioRequestBytes)
	if !ok {
		return
	}
	defer closeFn()

	resp, err := h.svc.UploadItem(c.Request.Context(), adminID, id, file)
	if err != nil {
		httpx.AbortError(c, err)
		return
	}
	httpx.OK(c, resp)
}

// updateItem 修改条目字段（JSON，nil 表示不修改）。
func (h *adminAudioReviewHandler) updateItem(c *gin.Context) {
	adminID, ok := adminIDOrAbort(c)
	if !ok {
		return
	}
	sessionID, itemID, ok := audioReviewItemIDParams(c)
	if !ok {
		return
	}
	var req model.AdminAudioReviewItemUpdateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.AbortError(c, httpx.ErrBadRequest("请求参数错误").WithCause(err))
		return
	}
	resp, err := h.svc.UpdateItem(c.Request.Context(), adminID, sessionID, itemID, req)
	if err != nil {
		httpx.AbortError(c, err)
		return
	}
	httpx.OK(c, resp)
}

// deleteItems 批量删除条目（JSON：ids）。
func (h *adminAudioReviewHandler) deleteItems(c *gin.Context) {
	adminID, ok := adminIDOrAbort(c)
	if !ok {
		return
	}
	id, ok := audioReviewSessionIDParam(c)
	if !ok {
		return
	}
	var req struct {
		IDs []int64 `json:"ids"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.AbortError(c, httpx.ErrBadRequest("请求参数错误：需提供 ids 数组").WithCause(err))
		return
	}
	deleted, err := h.svc.DeleteItems(c.Request.Context(), adminID, id, req.IDs)
	if err != nil {
		httpx.AbortError(c, err)
		return
	}
	httpx.OK(c, gin.H{"deleted": deleted})
}

// deleteItem 删除条目。
func (h *adminAudioReviewHandler) deleteItem(c *gin.Context) {
	adminID, ok := adminIDOrAbort(c)
	if !ok {
		return
	}
	sessionID, itemID, ok := audioReviewItemIDParams(c)
	if !ok {
		return
	}
	if err := h.svc.DeleteItem(c.Request.Context(), adminID, sessionID, itemID); err != nil {
		httpx.AbortError(c, err)
		return
	}
	httpx.OK(c, gin.H{})
}

// regenerateToken 重新生成免登录 token（旧链接失效）。
func (h *adminAudioReviewHandler) regenerateToken(c *gin.Context) {
	adminID, ok := adminIDOrAbort(c)
	if !ok {
		return
	}
	id, ok := audioReviewSessionIDParam(c)
	if !ok {
		return
	}
	resp, err := h.svc.RegenerateToken(c.Request.Context(), adminID, id)
	if err != nil {
		httpx.AbortError(c, err)
		return
	}
	httpx.OK(c, resp)
}

// deleteSession 删除批次及其全部音频。
func (h *adminAudioReviewHandler) deleteSession(c *gin.Context) {
	adminID, ok := adminIDOrAbort(c)
	if !ok {
		return
	}
	id, ok := audioReviewSessionIDParam(c)
	if !ok {
		return
	}
	if err := h.svc.Delete(c.Request.Context(), adminID, id); err != nil {
		httpx.AbortError(c, err)
		return
	}
	httpx.OK(c, gin.H{})
}

// adminIDOrAbort 读取登录管理员 ID；未登录时写 401。
func adminIDOrAbort(c *gin.Context) (int64, bool) {
	adminID, ok := middleware.GetAdminID(c)
	if !ok {
		httpx.AbortError(c, httpx.ErrUnauthorized("未登录或登录已过期"))
		return 0, false
	}
	return adminID, true
}

// audioReviewSessionIDParam 解析路径参数 id。
func audioReviewSessionIDParam(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		httpx.AbortError(c, httpx.ErrBadRequest("批次 ID 不合法"))
		return 0, false
	}
	return id, true
}

// audioReviewItemIDParams 解析路径参数 id 与 item_id。
func audioReviewItemIDParams(c *gin.Context) (sessionID, itemID int64, ok bool) {
	sessionID, ok = audioReviewSessionIDParam(c)
	if !ok {
		return 0, 0, false
	}
	itemID, err := strconv.ParseInt(c.Param("item_id"), 10, 64)
	if err != nil || itemID <= 0 {
		httpx.AbortError(c, httpx.ErrBadRequest("音频条目 ID 不合法"))
		return 0, 0, false
	}
	return sessionID, itemID, true
}
