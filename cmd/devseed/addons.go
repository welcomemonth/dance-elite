package main

import (
	"context"
	"database/sql"
	"fmt"
)

// seedAddOnServices 写入增值服务目录（全站统一，不关联赛事）。
// 其中包含一条停用项，用于后台列表展示"启用/停用"状态。
func seedAddOnServices(ctx context.Context, tx *sql.Tx) (int, error) {
	items := []struct {
		name    string
		price   int
		summary string
		detail  string
		enabled bool
	}{
		{
			name: "赛事摄影", price: 29900,
			summary: "专业摄影师全程跟拍",
			detail:  "包含舞台高清照片不少于 15 张，赛事结束后 7 个工作日内发送电子版。",
			enabled: true,
		},
		{
			name: "舞台化妆", price: 39900,
			summary: "赛前专业舞台妆造",
			detail:  "包含基础舞台妆、发型整理与赛前补妆，请提前 90 分钟到达指定化妆区。",
			enabled: true,
		},
		{
			name: "单机位演出视频", price: 19900,
			summary: "完整记录本次展演",
			detail:  "提供单机位横屏高清成片，保留完整上下场画面，赛事结束后 7 个工作日内交付。",
			enabled: true,
		},
		{
			name: "精修彩排花絮", price: 49900,
			summary: "彩排 + 后台花絮精剪",
			detail:  "含彩排片段与后台花絮精剪短片，本季度暂停售卖，后续开放。",
			enabled: false,
		},
	}
	for _, item := range items {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO add_on_services (name, price, summary, detail, enabled)
			VALUES (?, ?, ?, ?, ?)`,
			item.name, item.price, item.summary, item.detail, item.enabled); err != nil {
			return 0, fmt.Errorf("写入增值服务 %s: %w", item.name, err)
		}
	}
	return len(items), nil
}
