package service

import (
	"context"
	"testing"
	"time"

	"github.com/meetmonth/dance-elite/internal/model"
	"github.com/meetmonth/dance-elite/internal/pkg/httpx"
	"github.com/meetmonth/dance-elite/internal/utils"
)

func TestLotteryDisableAndDelete(t *testing.T) {
	env := newLotteryAdminEnv(t)
	ctx := context.Background()
	mustSeedLottery(t, env.stores, lotteryWindowSeed(time.Time{}, time.Time{}))
	token := windowTestToken
	h5 := NewLotteryService(env.stores, testLotteryIDKey)

	meta, err := h5.Meta(ctx, token)
	if err != nil {
		t.Fatalf("meta: %v", err)
	}
	if meta.Disabled {
		t.Fatalf("new session unexpectedly disabled")
	}

	// 停用：H5 元信息仍可读取（用于展示停用页），但查询/抽签被拒绝。
	summary, err := env.svc.SetDisabled(ctx, env.adminID, token, true)
	if err != nil {
		t.Fatalf("disable: %v", err)
	}
	if !summary.Disabled {
		t.Fatalf("summary disabled = false")
	}
	if meta, err = h5.Meta(ctx, token); err != nil || !meta.Disabled {
		t.Fatalf("meta after disable = %+v, err=%v", meta, err)
	}
	_, err = h5.Lookup(ctx, token, model.LotteryLookupRequest{IDCard: "310101201501011234"})
	assertLotteryBizCode(t, err, httpx.CodeConflict)
	_, err = h5.Draw(ctx, token, lotteryDrawReq("张三", "310101201501011234", "classical"), LotteryActor{})
	assertLotteryBizCode(t, err, httpx.CodeConflict)

	// 重新启用后恢复可用。
	if summary, err = env.svc.SetDisabled(ctx, env.adminID, token, false); err != nil || summary.Disabled {
		t.Fatalf("enable = %+v, err=%v", summary, err)
	}
	if _, err := h5.Lookup(ctx, token, model.LotteryLookupRequest{IDCard: "310101201501011234"}); err != nil {
		t.Fatalf("lookup after enable: %v", err)
	}

	// 删除：链接失效、数据不可再读。
	if err := env.svc.Delete(ctx, env.adminID, token); err != nil {
		t.Fatalf("delete: %v", err)
	}
	_, err = h5.Meta(ctx, token)
	assertLotteryBizCode(t, err, httpx.CodeNotFound)
}

func TestLotterySweeperSkipsDisabled(t *testing.T) {
	env := newLotteryAdminEnv(t)
	ctx := context.Background()
	now := time.Date(2026, 11, 25, 10, 0, 0, 0, utils.ChinaLoc)
	seed := lotteryWindowSeed(now.Add(-2*time.Hour), now.Add(-time.Hour))
	mustSeedLottery(t, env.stores, seed)

	if _, err := env.svc.SetDisabled(ctx, env.adminID, seed.Token, true); err != nil {
		t.Fatalf("disable: %v", err)
	}
	sweeper := NewLotterySweeper(env.stores, nil, "")
	sweeper.now = func() time.Time { return now }
	if err := sweeper.RunOnce(ctx); err != nil {
		t.Fatalf("sweeper: %v", err)
	}
	_, _, players, err := env.stores.Lottery.GetByToken(ctx, seed.Token)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	for _, player := range players {
		if player.SlotNo != nil {
			t.Fatalf("disabled session auto-drawn player %s", player.Name)
		}
	}
}
