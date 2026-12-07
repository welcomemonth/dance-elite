package model

// AddOnService 是增值服务目录项（add_on_services 表）。
// 全站统一维护，不关联赛事；price 单位为分，按每位展演选手计。
type AddOnService struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Price     int    `json:"price"`
	Summary   string `json:"summary"`
	Detail    string `json:"detail"`
	Enabled   bool   `json:"enabled"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

// AddOnListResponse 是增值服务列表响应（小程序与后台共用分页包装）。
type AddOnListResponse struct {
	List     []AddOnService `json:"list"`
	Total    int            `json:"total"`
	Page     int            `json:"page"`
	PageSize int            `json:"page_size"`
}

// AddOnRequest 是创建/编辑增值服务的请求体（POST/PUT /api/v1/admin/add-ons）。
// Enabled 为空时：创建默认启用，编辑保持原值。
type AddOnRequest struct {
	Name    string `json:"name" binding:"required"`
	Price   int    `json:"price" binding:"min=0"`
	Summary string `json:"summary"`
	Detail  string `json:"detail"`
	Enabled *bool  `json:"enabled"`
}
