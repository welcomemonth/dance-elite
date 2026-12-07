package service

import (
	"context"
	"strings"
	"testing"

	"github.com/meetmonth/dance-elite/internal/model"
	"github.com/meetmonth/dance-elite/internal/pkg/httpx"
	"github.com/meetmonth/dance-elite/internal/store"
)

// newAddOnFixture 打开内存库、跑迁移并返回增值服务。
func newAddOnFixture(t *testing.T) (*AddOnService, *store.Store) {
	t.Helper()
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := store.Migrate(context.Background(), db.SQL()); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if err := db.Seed(context.Background(), store.SeedOptions{
		AdminUsername: "admin", AdminPassword: "Init@12345",
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	stores := store.New(db)
	return NewAddOnService(stores), stores
}

func boolPtr(v bool) *bool { return &v }

func TestAddOnCRUD(t *testing.T) {
	svc, _ := newAddOnFixture(t)
	ctx := context.Background()

	created, err := svc.Create(ctx, 1, model.AddOnRequest{
		Name: "  赛事摄影  ", Price: 29900, Summary: "全程跟拍", Detail: "15 张以上高清照片",
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if created.Name != "赛事摄影" || created.Price != 29900 || !created.Enabled {
		t.Fatalf("unexpected created item: %+v", created)
	}

	// 停用项不应出现在小程序列表，但后台可见。
	disabled, err := svc.Create(ctx, 1, model.AddOnRequest{
		Name: "花絮", Price: 100, Enabled: boolPtr(false),
	})
	if err != nil {
		t.Fatalf("Create disabled: %v", err)
	}
	public, err := svc.ListPublic(ctx)
	if err != nil {
		t.Fatalf("ListPublic: %v", err)
	}
	if public.Total != 1 || len(public.List) != 1 || public.List[0].ID != created.ID {
		t.Fatalf("public list = %+v, want only enabled item", public)
	}
	admin, err := svc.ListAdmin(ctx)
	if err != nil {
		t.Fatalf("ListAdmin: %v", err)
	}
	if admin.Total != 2 || len(admin.List) != 2 {
		t.Fatalf("admin list = %+v, want 2 items", admin)
	}

	// 未传 enabled 时编辑保持原值；显式传 false 则停用。
	updated, err := svc.Update(ctx, 1, created.ID, model.AddOnRequest{
		Name: "赛事摄影（精修）", Price: 39900,
	})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if !updated.Enabled || updated.Price != 39900 || updated.Name != "赛事摄影（精修）" {
		t.Fatalf("unexpected updated item: %+v", updated)
	}
	updated, err = svc.Update(ctx, 1, created.ID, model.AddOnRequest{
		Name: "赛事摄影（精修）", Price: 39900, Enabled: boolPtr(false),
	})
	if err != nil {
		t.Fatalf("Update disable: %v", err)
	}
	if updated.Enabled {
		t.Fatalf("expected item disabled, got %+v", updated)
	}

	if err := svc.Delete(ctx, 1, disabled.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := svc.Update(ctx, 1, disabled.ID, model.AddOnRequest{Name: "x"}); err == nil {
		t.Fatal("expected update of deleted item to fail")
	} else if bizCode(t, err) != httpx.CodeNotFound {
		t.Fatalf("update deleted item code = %d, want 40401", bizCode(t, err))
	}
	if err := svc.Delete(ctx, 1, disabled.ID); err == nil || bizCode(t, err) != httpx.CodeNotFound {
		t.Fatalf("second delete = %v, want 40401", err)
	}
}

func TestAddOnValidation(t *testing.T) {
	svc, _ := newAddOnFixture(t)
	ctx := context.Background()

	cases := []struct {
		name string
		req  model.AddOnRequest
	}{
		{name: "empty name", req: model.AddOnRequest{Name: "   "}},
		{name: "negative price", req: model.AddOnRequest{Name: "摄影", Price: -1}},
		{name: "name too long", req: model.AddOnRequest{Name: strings.Repeat("名", addOnNameMaxLen+1)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.Create(ctx, 1, tc.req)
			if err == nil || bizCode(t, err) != httpx.CodeBadRequest {
				t.Fatalf("Create(%s) = %v, want 40001", tc.name, err)
			}
		})
	}
}
