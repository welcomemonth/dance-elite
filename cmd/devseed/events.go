package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// groupRule 是赛季组别规则中的一项（出生年份范围）。
type groupRule struct {
	Level         string `json:"level"`
	BirthYearFrom int    `json:"birth_year_from"`
	BirthYearTo   int    `json:"birth_year_to"`
}

const defaultGroupRulesJSON = `{"age_cutoff":"2027-01-01","levels":[` +
	`{"level":"U11","birth_year_from":2016,"birth_year_to":2018},` +
	`{"level":"U13","birth_year_from":2014,"birth_year_to":2015},` +
	`{"level":"U15","birth_year_from":2012,"birth_year_to":2013}]}`

var defaultGroupRules = []groupRule{
	{Level: "U11", BirthYearFrom: 2016, BirthYearTo: 2018},
	{Level: "U13", BirthYearFrom: 2014, BirthYearTo: 2015},
	{Level: "U15", BirthYearFrom: 2012, BirthYearTo: 2013},
}

const defaultRefundPolicy = "抽签前可无偿退赛，报名费全额退回；抽签结束后个人原因退赛扣除 50% 报名费；" +
	"伤病凭医院诊断证明可顺延赛事、不扣费。报名截止后不再受理退款申请。"

// groupSpec 是一个待写入的组别×舞种配置。
type groupSpec struct {
	Level     string
	DanceType string
	Quota     int
	Taken     int
	Enabled   bool
}

// eventSpec 是一个待写入的赛事及其组别。
type eventSpec struct {
	ID         int64
	SeasonID   int64
	Name       string
	Level      string
	City       string
	Venue      string
	EventDate  string
	Fee        int64
	RegStartAt string
	RegEndAt   string
	LotteryAt  string
	MaterialAt string
	StartAt    string
	Status     string
	Groups     []groupSpec
}

// loadGroupRules 读取 settings.group_rules；缺失或非法时回退默认规则。
func loadGroupRules(ctx context.Context, tx *sql.Tx) (string, map[string]groupRule, error) {
	var raw string
	err := tx.QueryRowContext(ctx, `SELECT value FROM settings WHERE "key" = 'group_rules'`).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		raw = defaultGroupRulesJSON
	} else if err != nil {
		return "", nil, fmt.Errorf("读取 group_rules: %w", err)
	}

	var doc struct {
		Levels []groupRule `json:"levels"`
	}
	if err := json.Unmarshal([]byte(raw), &doc); err != nil || len(doc.Levels) == 0 {
		raw = defaultGroupRulesJSON
		doc.Levels = defaultGroupRules
	}
	rules := make(map[string]groupRule, len(doc.Levels))
	for _, r := range doc.Levels {
		rules[r.Level] = r
	}
	return raw, rules, nil
}

// seedSeasons 写入 3 个赛季：上一年 archived、当年 active、下一年 upcoming。
func seedSeasons(ctx context.Context, tx *sql.Tx, groupRulesRaw string, now time.Time) (int64, int, error) {
	year := now.Year()
	archivedAt := fmt.Sprintf("%d-01-05T00:00:00+08:00", year)
	seasons := []struct {
		id         int64
		name       string
		start      string
		end        string
		status     string
		archivedAt *string
	}{
		{1, fmt.Sprintf("%d 年度赛季", year-1), fmt.Sprintf("%d-01-01", year-1), fmt.Sprintf("%d-12-31", year-1), "archived", &archivedAt},
		{2, fmt.Sprintf("%d 年度赛季", year), fmt.Sprintf("%d-01-01", year), fmt.Sprintf("%d-12-31", year), "active", nil},
		{3, fmt.Sprintf("%d 年度赛季", year+1), fmt.Sprintf("%d-01-01", year+1), fmt.Sprintf("%d-12-31", year+1), "upcoming", nil},
	}
	for _, s := range seasons {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO seasons (id, name, start_date, end_date, status, group_rules, archived_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`,
			s.id, s.name, s.start, s.end, s.status, groupRulesRaw, s.archivedAt); err != nil {
			return 0, 0, fmt.Errorf("写入赛季 %s: %w", s.name, err)
		}
	}
	return 2, len(seasons), nil
}

// seedEvents 写入赛事与组别，返回全部赛事、按状态计数、组别总数。
func seedEvents(ctx context.Context, tx *sql.Tx, seasonID int64, rules map[string]groupRule, now time.Time) ([]eventSpec, map[string]int, int, error) {
	events := buildEventSpecs(seasonID, now)
	byStatus := make(map[string]int, 8)
	groupCount := 0

	for _, e := range events {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO events (id, season_id, name, level, city, venue, event_date, fee,
				reg_start_at, reg_end_at, lottery_at, material_check_at, start_at, status,
				refund_policy, work_duration_limit, process_desc, honor_desc, exclude_from_prize)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0)`,
			e.ID, e.SeasonID, e.Name, e.Level, e.City, e.Venue, e.EventDate, e.Fee,
			e.RegStartAt, e.RegEndAt, e.LotteryAt, e.MaterialAt, e.StartAt, e.Status,
			defaultRefundPolicy, "作品时长 ≤3 分钟", "常规赛 → 前 20% 晋级决赛 → 决赛 → 当天颁奖",
			"冠军直通年度总决赛；各奖项按奖金规则发放。"); err != nil {
			return nil, nil, 0, fmt.Errorf("写入赛事 %s: %w", e.Name, err)
		}
		byStatus[e.Status]++

		for _, g := range e.Groups {
			rule, ok := rules[g.Level]
			if !ok {
				return nil, nil, 0, fmt.Errorf("组别规则缺少 %s", g.Level)
			}
			enabled := 1
			if !g.Enabled {
				enabled = 0
			}
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO event_groups (event_id, level, dance_type, birth_year_from, birth_year_to, quota, taken, enabled)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
				e.ID, g.Level, g.DanceType, rule.BirthYearFrom, rule.BirthYearTo,
				g.Quota, g.Taken, enabled); err != nil {
				return nil, nil, 0, fmt.Errorf("写入赛事 %s 组别 %s/%s: %w", e.Name, g.Level, g.DanceType, err)
			}
			groupCount++
		}
	}
	return events, byStatus, groupCount, nil
}
