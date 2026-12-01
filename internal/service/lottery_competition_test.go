package service

import (
	"bytes"
	"context"
	"testing"

	"github.com/meetmonth/dance-elite/internal/model"
)

// TestLotteryCompetitionInput 覆盖后台手填比赛信息的归一化与长度限制。
func TestLotteryCompetitionInput(t *testing.T) {
	timeText, venue, err := lotteryCompetitionInput(" 12月5日（周六） 古典舞专场 \r\n\r\n 12月6日（周日） 民族民间舞专场 ", " 上海美兰西湖蜂巢艺术中心 ")
	if err != nil {
		t.Fatalf("normalize: %v", err)
	}
	if timeText == nil || *timeText != "12月5日（周六） 古典舞专场\n12月6日（周日） 民族民间舞专场" {
		t.Fatalf("time = %v", timeText)
	}
	if venue == nil || *venue != "上海美兰西湖蜂巢艺术中心" {
		t.Fatalf("venue = %v", venue)
	}

	emptyTime, emptyVenue, err := lotteryCompetitionInput("   ", "  ")
	if err != nil || emptyTime != nil || emptyVenue != nil {
		t.Fatalf("empty input = %v, %v, %v", emptyTime, emptyVenue, err)
	}

	long := make([]rune, lotteryCompetitionTimeMaxRunes+1)
	for i := range long {
		long[i] = '赛'
	}
	if _, _, err := lotteryCompetitionInput(string(long), ""); err == nil {
		t.Fatal("want error for overlong competition time")
	}
}

// TestLotteryMetaCompetitionFromEvent 关联赛事时比赛信息直接读取赛事日期与场馆。
func TestLotteryMetaCompetitionFromEvent(t *testing.T) {
	env := newLotteryAdminEnv(t)
	created := env.importExcel(t, false)

	meta, err := NewLotteryService(env.stores, testLotteryIDKey).Meta(context.Background(), created.Token)
	if err != nil {
		t.Fatalf("meta: %v", err)
	}
	if meta.CompetitionTime != "2027年3月15日（周一） 09:00 开始" {
		t.Fatalf("competition time = %q", meta.CompetitionTime)
	}
	if meta.CompetitionVenue != "上海国际舞蹈中心" {
		t.Fatalf("competition venue = %q", meta.CompetitionVenue)
	}
}

// TestLotteryMetaCompetitionFromSettings 未关联赛事时使用后台填写并在设置中更新。
func TestLotteryMetaCompetitionFromSettings(t *testing.T) {
	env := newLotteryAdminEnv(t)
	created, err := env.svc.Import(context.Background(), env.adminID, AdminLotteryImportInput{
		Title: "春季汇报抽签", Source: model.LotterySourceExcel,
		Excel:            bytes.NewReader(lotteryTestExcel(t)),
		CompetitionTime:  "3月1日（周一） 古典舞专场",
		CompetitionVenue: "蜂巢艺术中心",
	})
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	lotterySvc := NewLotteryService(env.stores, testLotteryIDKey)
	meta, err := lotterySvc.Meta(context.Background(), created.Token)
	if err != nil {
		t.Fatalf("meta: %v", err)
	}
	if meta.CompetitionTime != "3月1日（周一） 古典舞专场" || meta.CompetitionVenue != "蜂巢艺术中心" {
		t.Fatalf("meta competition = %q / %q", meta.CompetitionTime, meta.CompetitionVenue)
	}

	if _, err := env.svc.UpdateSettings(context.Background(), env.adminID, created.Token,
		model.AdminLotterySettingsRequest{CompetitionVenue: "新场馆"}); err != nil {
		t.Fatalf("update settings: %v", err)
	}
	meta, err = lotterySvc.Meta(context.Background(), created.Token)
	if err != nil {
		t.Fatalf("meta after update: %v", err)
	}
	if meta.CompetitionTime != "" || meta.CompetitionVenue != "新场馆" {
		t.Fatalf("meta after update = %q / %q", meta.CompetitionTime, meta.CompetitionVenue)
	}
}
