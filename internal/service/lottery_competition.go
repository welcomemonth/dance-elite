package service

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/meetmonth/dance-elite/internal/model"
	"github.com/meetmonth/dance-elite/internal/utils"
)

// 抽签 H5 的比赛信息：Excel 未关联赛事时由后台手填，关联赛事时直接读赛事。
const (
	lotteryCompetitionTimeMaxRunes  = 300
	lotteryCompetitionVenueMaxRunes = 100
)

var lotteryWeekdays = [...]string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}

// lotteryCompetitionInput 归一化后台填写的比赛时间与地点：
// 时间按行拆分、去空行，地点去首尾空白；空值返回 nil 表示不展示。
func lotteryCompetitionInput(timeText, venue string) (*string, *string, error) {
	lines := make([]string, 0, 4)
	for _, line := range strings.Split(strings.ReplaceAll(timeText, "\r\n", "\n"), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	timeValue := strings.Join(lines, "\n")
	if utf8.RuneCountInString(timeValue) > lotteryCompetitionTimeMaxRunes {
		return nil, nil, fmt.Errorf("比赛时间不能超过 %d 个字", lotteryCompetitionTimeMaxRunes)
	}
	venue = strings.TrimSpace(venue)
	if utf8.RuneCountInString(venue) > lotteryCompetitionVenueMaxRunes {
		return nil, nil, fmt.Errorf("比赛地点不能超过 %d 个字", lotteryCompetitionVenueMaxRunes)
	}
	return trimmedPtr(timeValue), trimmedPtr(venue), nil
}

// lotteryCompetitionFromEvent 把赛事信息转成 H5 展示文案：
// 时间取赛事日期（含星期）与开赛时间，地点取赛事场馆（为空时用城市）。
func lotteryCompetitionFromEvent(event *model.Event) (string, string) {
	if event == nil {
		return "", ""
	}
	return lotteryEventTimeText(event), lotteryEventVenueText(event)
}

func lotteryEventTimeText(event *model.Event) string {
	dateText := ""
	if event.EventDate != nil {
		raw := strings.TrimSpace(*event.EventDate)
		if t, err := time.ParseInLocation("2006-01-02", raw, utils.ChinaLoc); err == nil {
			dateText = formatLotteryChineseDate(t)
		} else if raw != "" {
			dateText = raw
		}
	}
	clockText := ""
	if event.StartAt != nil {
		if t, err := utils.ParseISO(strings.TrimSpace(*event.StartAt)); err == nil {
			if dateText == "" {
				dateText = formatLotteryChineseDate(t)
			}
			clockText = t.Format("15:04") + " 开始"
		}
	}
	return strings.TrimSpace(dateText + " " + clockText)
}

func lotteryEventVenueText(event *model.Event) string {
	if event.Venue != nil && strings.TrimSpace(*event.Venue) != "" {
		return strings.TrimSpace(*event.Venue)
	}
	if event.City != nil {
		return strings.TrimSpace(*event.City)
	}
	return ""
}

func formatLotteryChineseDate(t time.Time) string {
	return fmt.Sprintf("%d年%d月%d日（%s）", t.Year(), int(t.Month()), t.Day(), lotteryWeekdays[t.Weekday()])
}
