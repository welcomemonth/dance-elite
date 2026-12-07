package main

import (
	"context"
	"database/sql"
	"fmt"
)

// seedContent 只更新小程序展示用的 4 个内容 key，不覆盖积分/奖金模板与退费政策。
func seedContent(ctx context.Context, tx *sql.Tx) error {
	values := map[string]string{
		"announcement":      `{"text":"【测试环境】欢迎使用优舞盟赛事系统。当前数据由 cmd/devseed 生成，可随时重新执行清空重建。"}`,
		"points_rules_desc": `{"text":"积分 = 名次基础分 × 级别权重 × 人数系数；每名选手取本年度最高 3 场积分之和。"}`,
		"event_faq":         `{"text":"Q：如何报名？ A：在小程序赛事详情页填写选手证件信息并支付。Q：名额满了怎么办？ A：可提交候补，名额释放后工作人员按顺序联系。"}`,
		"official_account":  `{"text":"https://example.com/devseed/official-account.png"}`,
	}
	for key, value := range values {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO settings ("key", value) VALUES (?, ?)
			ON CONFLICT ("key") DO UPDATE SET value = excluded.value`,
			key, value); err != nil {
			return fmt.Errorf("写入内容配置 %s: %w", key, err)
		}
	}
	return nil
}

// seedAdminLogs 写入几条操作日志，让后台日志页有内容。
func seedAdminLogs(ctx context.Context, tx *sql.Tx, events []eventSpec) (int, error) {
	if len(events) == 0 {
		return 0, nil
	}

	var adminID sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM admins ORDER BY id LIMIT 1`).Scan(&adminID); err != nil {
		if err != sql.ErrNoRows {
			return 0, fmt.Errorf("查询管理员: %w", err)
		}
		adminID = sql.NullInt64{}
	}

	firstEventID := events[0].ID
	lastEventID := events[len(events)-1].ID
	logs := []struct {
		action     string
		targetType string
		targetID   int64
		detail     string
	}{
		{"admin.event.create", "event", firstEventID, `{"name":"devseed","publish":true}`},
		{"admin.event_group.quota", "event_group", firstEventID, `{"event_id":1,"quota_from":20,"quota_to":30}`},
		{"admin.ranking.publish", "event", lastEventID, `{"source":"devseed"}`},
	}
	for _, l := range logs {
		var handler any
		if adminID.Valid {
			handler = adminID.Int64
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO admin_logs (admin_id, action, target_type, target_id, detail)
			VALUES (?, ?, ?, ?, ?)`,
			handler, l.action, l.targetType, l.targetID, l.detail); err != nil {
			return 0, fmt.Errorf("写入操作日志 %s: %w", l.action, err)
		}
	}
	return len(logs), nil
}
