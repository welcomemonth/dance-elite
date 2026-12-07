package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/meetmonth/dance-elite/internal/model"
	"github.com/meetmonth/dance-elite/internal/pkg/httpx"
	"github.com/meetmonth/dance-elite/internal/store"
)

// 增值服务审计日志 action（admin_logs.action）。
const (
	adminActionAddOnCreate = "admin.add_on.create"
	adminActionAddOnUpdate = "admin.add_on.update"
	adminActionAddOnDelete = "admin.add_on.delete"
)

const (
	addOnNameMaxLen    = 40
	addOnSummaryMaxLen = 100
	addOnDetailMaxLen  = 1000
)

// AddOnService 负责增值服务目录管理。
//
// 目录全站统一，不关联赛事：后台可增删改查，小程序只读取启用中的项目。
// 购买快照（名称/单价）由后续订单流程保存，本服务不涉及订单金额。
type AddOnService struct {
	stores *store.Store
}

// NewAddOnService 构造增值服务。
func NewAddOnService(stores *store.Store) *AddOnService {
	return &AddOnService{stores: stores}
}

// ListPublic 返回启用中的增值服务（小程序端，免鉴权）。
func (s *AddOnService) ListPublic(ctx context.Context) (*model.AddOnListResponse, error) {
	list, err := s.stores.AddOns.ListEnabled(ctx)
	if err != nil {
		return nil, httpx.ErrInternal(err, "加载增值服务失败，请稍后重试")
	}
	return addOnListResponse(list), nil
}

// ListAdmin 返回全部增值服务（含已停用，后台管理端）。
func (s *AddOnService) ListAdmin(ctx context.Context) (*model.AddOnListResponse, error) {
	list, err := s.stores.AddOns.List(ctx)
	if err != nil {
		return nil, httpx.ErrInternal(err, "加载增值服务失败，请稍后重试")
	}
	return addOnListResponse(list), nil
}

// Create 创建增值服务（Enabled 缺省为启用）。
func (s *AddOnService) Create(ctx context.Context, adminID int64, req model.AddOnRequest) (*model.AddOnService, error) {
	params, err := validateAddOn(req)
	if err != nil {
		return nil, err
	}
	params.Enabled = req.Enabled == nil || *req.Enabled

	var id int64
	if err := s.stores.WithTx(ctx, func(tx *sql.Tx) error {
		var err error
		id, err = s.stores.AddOns.Insert(ctx, tx, params)
		if err != nil {
			return err
		}
		targetType := "add_on"
		return adminLog(ctx, s.stores, tx, &adminID, adminActionAddOnCreate,
			&targetType, &id, map[string]any{
				"name": params.Name, "price": params.Price, "enabled": params.Enabled,
			})
	}); err != nil {
		return nil, httpx.ErrInternal(err, "创建增值服务失败，请稍后重试")
	}

	item, err := s.stores.AddOns.Get(ctx, id)
	if err != nil {
		return nil, httpx.ErrInternal(err, "创建增值服务失败，请稍后重试")
	}
	return item, nil
}

// Update 编辑增值服务（Enabled 缺省保持原值）。
func (s *AddOnService) Update(ctx context.Context, adminID, id int64, req model.AddOnRequest) (*model.AddOnService, error) {
	current, err := s.stores.AddOns.Get(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return nil, httpx.ErrNotFound("增值服务不存在")
	}
	if err != nil {
		return nil, httpx.ErrInternal(err, "编辑增值服务失败，请稍后重试")
	}

	params, err := validateAddOn(req)
	if err != nil {
		return nil, err
	}
	params.Enabled = current.Enabled
	if req.Enabled != nil {
		params.Enabled = *req.Enabled
	}

	if err := s.stores.WithTx(ctx, func(tx *sql.Tx) error {
		if err := s.stores.AddOns.Update(ctx, tx, id, params); err != nil {
			return err
		}
		targetType := "add_on"
		return adminLog(ctx, s.stores, tx, &adminID, adminActionAddOnUpdate,
			&targetType, &id, map[string]any{
				"from": map[string]any{
					"name": current.Name, "price": current.Price, "enabled": current.Enabled,
				},
				"to": map[string]any{
					"name": params.Name, "price": params.Price, "enabled": params.Enabled,
				},
			})
	}); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, httpx.ErrNotFound("增值服务不存在")
		}
		return nil, httpx.ErrInternal(err, "编辑增值服务失败，请稍后重试")
	}

	item, err := s.stores.AddOns.Get(ctx, id)
	if err != nil {
		return nil, httpx.ErrInternal(err, "编辑增值服务失败，请稍后重试")
	}
	return item, nil
}

// Delete 删除增值服务（仅移除目录项；历史购买快照不受影响）。
func (s *AddOnService) Delete(ctx context.Context, adminID, id int64) error {
	// 单连接池下不能在事务内用 db.sql 再查（会自死锁），存在性检查在事务外完成。
	item, err := s.stores.AddOns.Get(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return httpx.ErrNotFound("增值服务不存在")
	}
	if err != nil {
		return httpx.ErrInternal(err, "删除增值服务失败，请稍后重试")
	}
	return s.stores.WithTx(ctx, func(tx *sql.Tx) error {
		if err := s.stores.AddOns.Delete(ctx, tx, id); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return httpx.ErrNotFound("增值服务不存在")
			}
			return err
		}
		targetType := "add_on"
		return adminLog(ctx, s.stores, tx, &adminID, adminActionAddOnDelete,
			&targetType, &id, map[string]any{
				"name": item.Name, "price": item.Price,
			})
	})
}

// validateAddOn 校验并归一化增值服务字段（Enabled 由调用方决定）。
func validateAddOn(req model.AddOnRequest) (store.AddOnParams, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return store.AddOnParams{}, httpx.ErrBadRequest("增值服务名称不能为空")
	}
	if utf8.RuneCountInString(name) > addOnNameMaxLen {
		return store.AddOnParams{}, httpx.ErrBadRequest(fmt.Sprintf("增值服务名称不能超过 %d 个字符", addOnNameMaxLen))
	}
	if req.Price < 0 {
		return store.AddOnParams{}, httpx.ErrBadRequest("单价不能为负数")
	}
	summary := strings.TrimSpace(req.Summary)
	if utf8.RuneCountInString(summary) > addOnSummaryMaxLen {
		return store.AddOnParams{}, httpx.ErrBadRequest(fmt.Sprintf("摘要不能超过 %d 个字符", addOnSummaryMaxLen))
	}
	detail := strings.TrimSpace(req.Detail)
	if utf8.RuneCountInString(detail) > addOnDetailMaxLen {
		return store.AddOnParams{}, httpx.ErrBadRequest(fmt.Sprintf("详细说明不能超过 %d 个字符", addOnDetailMaxLen))
	}
	return store.AddOnParams{
		Name: name, Price: req.Price, Summary: summary, Detail: detail,
	}, nil
}

func addOnListResponse(list []model.AddOnService) *model.AddOnListResponse {
	if list == nil {
		list = make([]model.AddOnService, 0)
	}
	pageSize := len(list)
	if pageSize == 0 {
		pageSize = 1
	}
	return &model.AddOnListResponse{List: list, Total: len(list), Page: 1, PageSize: pageSize}
}
