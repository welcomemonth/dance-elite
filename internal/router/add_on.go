package router

import (
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/meetmonth/dance-elite/internal/middleware"
	"github.com/meetmonth/dance-elite/internal/model"
	"github.com/meetmonth/dance-elite/internal/pkg/httpx"
	"github.com/meetmonth/dance-elite/internal/service"
)

// addOnHandler 承载增值服务接口：小程序端只读启用项，后台管理端 CRUD。
type addOnHandler struct {
	svc *service.AddOnService
}

// registerPublicAddOnRoutes 注册 GET /api/v1/add-ons（免鉴权，仅返回启用项）。
func registerPublicAddOnRoutes(group *gin.RouterGroup, svc *service.AddOnService) {
	h := &addOnHandler{svc: svc}
	group.GET("/add-ons", h.listPublic)
}

// registerAdminAddOnRoutes 注册 /api/v1/admin/add-ons。
// 读：全部 admin 角色；写：admin / super_admin（cs 只读 → 40301）。
func registerAdminAddOnRoutes(group *gin.RouterGroup, svc *service.AddOnService) {
	h := &addOnHandler{svc: svc}
	addOns := group.Group("/add-ons")
	addOns.GET("", h.listAdmin)
	write := addOns.Group("", middleware.RequireRole(model.RoleSuperAdmin, model.RoleAdmin))
	write.POST("", h.create)
	write.PUT("/:id", h.update)
	write.DELETE("/:id", h.delete)
}

// listPublic 小程序端增值服务列表（启用中）。
func (h *addOnHandler) listPublic(c *gin.Context) {
	resp, err := h.svc.ListPublic(c.Request.Context())
	if err != nil {
		httpx.AbortError(c, err)
		return
	}
	httpx.OK(c, resp)
}

// listAdmin 后台增值服务列表（含停用项）。
func (h *addOnHandler) listAdmin(c *gin.Context) {
	resp, err := h.svc.ListAdmin(c.Request.Context())
	if err != nil {
		httpx.AbortError(c, err)
		return
	}
	httpx.OK(c, resp)
}

// create 创建增值服务。
func (h *addOnHandler) create(c *gin.Context) {
	adminID, ok := middleware.GetAdminID(c)
	if !ok {
		httpx.AbortError(c, httpx.ErrUnauthorized("未登录或登录已过期"))
		return
	}
	var req model.AddOnRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.AbortError(c, httpx.ErrBadRequest("请求参数错误：name 必填，price 不能为负").WithCause(err))
		return
	}
	item, err := h.svc.Create(c.Request.Context(), adminID, req)
	if err != nil {
		httpx.AbortError(c, err)
		return
	}
	httpx.OK(c, item)
}

// update 编辑增值服务。
func (h *addOnHandler) update(c *gin.Context) {
	adminID, ok := middleware.GetAdminID(c)
	if !ok {
		httpx.AbortError(c, httpx.ErrUnauthorized("未登录或登录已过期"))
		return
	}
	id, ok := addOnIDParam(c)
	if !ok {
		return
	}
	var req model.AddOnRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.AbortError(c, httpx.ErrBadRequest("请求参数错误：name 必填，price 不能为负").WithCause(err))
		return
	}
	item, err := h.svc.Update(c.Request.Context(), adminID, id, req)
	if err != nil {
		httpx.AbortError(c, err)
		return
	}
	httpx.OK(c, item)
}

// delete 删除增值服务。
func (h *addOnHandler) delete(c *gin.Context) {
	adminID, ok := middleware.GetAdminID(c)
	if !ok {
		httpx.AbortError(c, httpx.ErrUnauthorized("未登录或登录已过期"))
		return
	}
	id, ok := addOnIDParam(c)
	if !ok {
		return
	}
	if err := h.svc.Delete(c.Request.Context(), adminID, id); err != nil {
		httpx.AbortError(c, err)
		return
	}
	httpx.OK(c, gin.H{"id": id})
}

// addOnIDParam 解析路径参数 :id（正整数）。
func addOnIDParam(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		httpx.AbortError(c, httpx.ErrBadRequest("增值服务 ID 不合法"))
		return 0, false
	}
	return id, true
}
