package main

import (
	"context"
	"testing"
	"time"

	"github.com/meetmonth/dance-elite/internal/store"
	"github.com/meetmonth/dance-elite/internal/utils"
)

// TestRunSeed 断言：关键状态覆盖、数据规模稳定、可重复清空重建、外键干净、
// 保留表（settings）不被清空。
func TestRunSeed(t *testing.T) {
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	ctx := context.Background()
	if err := store.Migrate(ctx, db.SQL()); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	now := time.Date(2026, 12, 7, 14, 30, 0, 0, utils.ChinaLoc)
	summary, err := runSeed(ctx, db, now)
	if err != nil {
		t.Fatalf("runSeed: %v", err)
	}

	for _, status := range []string{"registering", "reg_closed", "ongoing", "finished"} {
		if summary.EventsByStatus[status] == 0 {
			t.Errorf("status %s count = 0, want > 0 (all=%+v)", status, summary.EventsByStatus)
		}
	}
	for _, status := range []string{"draft", "unpublished", "offline"} {
		if summary.EventsByStatus[status] == 0 {
			t.Errorf("special status %s missing (all=%+v)", status, summary.EventsByStatus)
		}
	}
	if summary.Groups == 0 || summary.Players != 60 {
		t.Errorf("unexpected counts: groups=%d players=%d", summary.Groups, summary.Players)
	}
	for name, got := range map[string]int{
		"results":            summary.Results,
		"player_points":      summary.PlayerPoints,
		"institution_points": summary.InstitutionPoints,
		"qualifications":     summary.Qualifications,
		"prizes":             summary.Prizes,
		"add_ons":            summary.AddOns,
	} {
		if got == 0 {
			t.Errorf("%s count = 0, want > 0", name)
		}
	}

	// 重复执行：清空重建，不报错，赛事/组别/选手规模稳定。
	summary2, err := runSeed(ctx, db, now.Add(10*time.Minute))
	if err != nil {
		t.Fatalf("second runSeed: %v", err)
	}
	if summary2.Groups != summary.Groups || summary2.Players != summary.Players {
		t.Errorf("second run counts = %d groups / %d players, want stable %d / %d",
			summary2.Groups, summary2.Players, summary.Groups, summary.Players)
	}

	rows, err := db.SQL().QueryContext(ctx, `PRAGMA foreign_key_check`)
	if err != nil {
		t.Fatalf("foreign_key_check: %v", err)
	}
	defer rows.Close()
	if rows.Next() {
		t.Fatal("foreign key violation after seed")
	}

	var settingCount int
	if err := db.SQL().QueryRowContext(ctx,
		`SELECT COUNT(*) FROM settings WHERE "key" = 'group_rules'`).Scan(&settingCount); err != nil {
		t.Fatalf("query group_rules: %v", err)
	}
	if settingCount != 1 {
		t.Fatalf("group_rules setting count = %d, want 1（保留 settings）", settingCount)
	}
}
