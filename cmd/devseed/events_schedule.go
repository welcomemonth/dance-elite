package main

import (
	"fmt"
	"time"

	"github.com/meetmonth/dance-elite/internal/utils"
)

// buildEventSpecs 以当前时刻为中心，每 2 小时生成一场赛事，前后覆盖
// 已结束、进行中、报名截止、报名中、未开始报名；再补草稿/未发布/已下架。
func buildEventSpecs(seasonID int64, now time.Time) []eventSpec {
	levels := []string{"grade_a", "super", "grade_a", "super", "grade_a", "final"}
	cities := []string{"上海", "北京", "广州", "深圳", "杭州", "成都"}

	var out []eventSpec
	id := int64(1)

	// 从当前时刻前 48 小时到后 52 小时，每 2 小时一场；
	// 保证任意执行时刻都有多场已结束赛事，以及进行中/待抽签/报名中/未开始赛事。
	for offset := -48; offset <= 52; offset += 2 {
		start := now.Add(time.Duration(offset) * time.Hour)
		spec := makeEventSpec(id, seasonID, start, levels, cities, now)
		spec.Name = fmt.Sprintf("[测试] %s %s", start.Format("01-02 15:04"), levelLabel(spec.Level))
		out = append(out, spec)
		id++
	}

	special := []struct {
		name   string
		status string
		offset int
	}{
		{"[测试] 草稿赛事", "draft", 72},
		{"[测试] 未发布赛事", "unpublished", 74},
		{"[测试] 已下架赛事", "offline", -48},
	}
	for _, s := range special {
		start := now.Add(time.Duration(s.offset) * time.Hour)
		spec := makeEventSpec(id, seasonID, start, levels, cities, now)
		spec.Name = s.name
		spec.Status = s.status
		for i := range spec.Groups {
			spec.Groups[i].Taken = 0
			spec.Groups[i].Enabled = true
		}
		out = append(out, spec)
		id++
	}
	return out
}

// makeEventSpec 按开始时间生成一场赛事的完整时间线与组别配置。
func makeEventSpec(id, seasonID int64, start time.Time, levels, cities []string,
	now time.Time) eventSpec {
	idx := int(id - 1)
	level := levels[idx%len(levels)]
	city := cities[idx%len(cities)]
	fee := int64(98000)
	if level == "super" {
		fee = 128000
	} else if level == "final" {
		fee = 0
	}

	eventDate := start.Format("2006-01-02")
	regStart := start.Add(-48 * time.Hour)
	regEnd := start.Add(-24 * time.Hour)
	lottery := start.Add(-12 * time.Hour)
	material := start.Add(-6 * time.Hour)
	status := deriveStoredStatus(now, start, regEnd)

	return eventSpec{
		ID: id, SeasonID: seasonID,
		Level: level, City: city, Venue: "测试场馆",
		EventDate: eventDate, Fee: fee,
		RegStartAt: utils.FormatISO(regStart),
		RegEndAt:   utils.FormatISO(regEnd),
		LotteryAt:  utils.FormatISO(lottery),
		MaterialAt: utils.FormatISO(material),
		StartAt:    utils.FormatISO(start),
		Status:     status,
		Groups:     buildGroups(status, idx),
	}
}

// deriveStoredStatus 与 service.dueEventStatus 的口径一致：
// 比赛日次日 00:00（+08:00）结束；否则按开始比赛、报名截止依次推导。
func deriveStoredStatus(now, start, regEnd time.Time) string {
	finishAt := chinaDay(start).AddDate(0, 0, 1)
	switch {
	case !now.Before(finishAt):
		return "finished"
	case !now.Before(start):
		return "ongoing"
	case !now.Before(regEnd):
		return "reg_closed"
	default:
		return "registering"
	}
}

// buildGroups 生成 U11/U13/U15 × 古典/民族 六个组别；按状态填充已占名额，
// 并让部分赛事出现“某组已满”与“组别关闭”的测试场景。
func buildGroups(status string, eventIdx int) []groupSpec {
	levels := []string{"U11", "U13", "U15"}
	dances := []string{"classical", "folk"}

	fullGroup := -1
	if status == "registering" && eventIdx%4 == 0 {
		fullGroup = eventIdx % 6
	}
	closedGroup := -1
	if eventIdx%7 == 0 && status != "finished" && status != "ongoing" {
		closedGroup = eventIdx % 6
	}

	out := make([]groupSpec, 0, 6)
	n := 0
	for _, level := range levels {
		for _, dance := range dances {
			quota := 20 + (n%3)*10 // 20 / 30 / 40
			taken := takenFor(status, quota, n)
			enabled := n != closedGroup
			if n == fullGroup && enabled {
				taken = quota
			}
			out = append(out, groupSpec{
				Level: level, DanceType: dance,
				Quota: quota, Taken: taken, Enabled: enabled,
			})
			n++
		}
	}
	return out
}

// takenFor 按赛事状态给出一个合理的已占名额数（仅用于展示测试）。
func takenFor(status string, quota, n int) int {
	switch status {
	case "finished":
		return quota * 80 / 100
	case "ongoing":
		return quota * 65 / 100
	case "reg_closed":
		return quota * 70 / 100
	case "registering":
		return quota * (20 + (n*5)%40) / 100
	default:
		return 0
	}
}

// levelLabel 返回赛事级别中文名（仅命令输出/赛事名使用）。
func levelLabel(level string) string {
	switch level {
	case "grade_a":
		return "甲级赛"
	case "super":
		return "超级赛"
	case "final":
		return "年度总决赛"
	default:
		return level
	}
}

// chinaDay 返回中国时区当天 00:00。
func chinaDay(t time.Time) time.Time {
	y, m, d := t.In(utils.ChinaLoc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, utils.ChinaLoc)
}
