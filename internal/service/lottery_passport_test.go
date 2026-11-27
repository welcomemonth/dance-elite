package service

import (
	"context"
	"testing"

	"github.com/meetmonth/dance-elite/internal/model"
)

// TestLotteryDrawWithNonIDCardDocument 验证非身份证件号（护照）也能按字符串匹配抽签，
// 且大小写差异在规范化后视为同一号码。
func TestLotteryDrawWithNonIDCardDocument(t *testing.T) {
	stores := newLotteryTestStores(t)
	mustSeedLottery(t, stores, testLotterySeed{
		Token: testLotteryToken, EventName: "测试赛事抽签",
		Groups: []model.LotteryGroup{
			{Genre: "classical", AgeGroup: "U11", Letter: "A", Size: 1},
		},
		Players: []testLotteryPlayer{
			{Name: "张三", IDCard: "E12345678", Genre: "classical", AgeGroup: "U11"},
		},
	})
	lotterySvc := NewLotteryService(stores, testLotteryIDKey)

	// 输入小写，应在规范化后与种子数据的大写号码匹配。
	if _, err := lotterySvc.Draw(context.Background(), testLotteryToken,
		lotteryDrawReq("张三", "e12345678", "classical"), LotteryActor{OpenID: "o-passport"}); err != nil {
		t.Fatalf("Draw with passport number: %v", err)
	}
}
