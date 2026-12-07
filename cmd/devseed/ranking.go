package main

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"time"

	"github.com/meetmonth/dance-elite/internal/utils"
)

// seedBoards 幂等写入当前赛季的 6 个榜单（U11/U13/U15 × 古典/民族），返回 board key → id。
func seedBoards(ctx context.Context, tx *sql.Tx, seasonID int64, now time.Time) (map[string]int64, error) {
	levels := []string{"U11", "U13", "U15"}
	dances := []string{"classical", "folk"}
	boards := make(map[string]int64, 6)
	for _, level := range levels {
		for _, dance := range dances {
			key := level + "/" + dance
			if _, err := tx.ExecContext(ctx, `
				INSERT OR IGNORE INTO boards (season_id, level, dance_type, status, published_at)
				VALUES (?, ?, ?, 'active', ?)`,
				seasonID, level, dance, utils.FormatISO(now)); err != nil {
				return nil, fmt.Errorf("写入榜单 %s: %w", key, err)
			}
			var boardID int64
			if err := tx.QueryRowContext(ctx,
				`SELECT id FROM boards WHERE season_id = ? AND level = ? AND dance_type = ?`,
				seasonID, level, dance).Scan(&boardID); err != nil {
				return nil, fmt.Errorf("查询榜单 %s: %w", key, err)
			}
			boards[key] = boardID
		}
	}
	return boards, nil
}

// rankingSummary 是榜单域生成数量。
type rankingSummary struct {
	Results           int
	PlayerPoints      int
	InstitutionPoints int
	Qualifications    int
	Prizes            int
}

// resultRecord 是一条已写入的成绩（资格/奖金计算用）。
type resultRecord struct {
	EventID    int64
	EventLevel string
	BoardKey   string
	Player     playerSeed
	Award      string
	Points     int
	Prize      int
}

// rankedPlayer 是某榜单的选手积分快照。
type rankedPlayer struct {
	player playerSeed
	total  int
	events []int64
}

// institutionRow 是机构榜的一行。
type institutionRow struct {
	name    string
	total   int
	players int
}

// devAwardRank 返回奖项名义名次；非前三返回 0。
func devAwardRank(award string) int {
	switch award {
	case "champion":
		return 1
	case "runner_up":
		return 2
	case "third":
		return 3
	default:
		return 0
	}
}

// devAwardBase 是默认积分规则中的名次基础分。
func devAwardBase(award string) int {
	switch award {
	case "champion":
		return 100
	case "runner_up":
		return 85
	case "third":
		return 75
	case "elite_dancer":
		return 65
	case "special_gold":
		return 55
	case "gold":
		return 45
	case "silver":
		return 30
	default:
		return 0
	}
}

// devLevelWeight 是默认积分规则中的级别权重。
func devLevelWeight(level string) float64 {
	switch level {
	case "super":
		return 1.2
	case "final":
		return 1.5
	default:
		return 1.0
	}
}

// computeDevPoints 按「基础分 × 级别权重 × 人数系数」计算单场积分；
// 每个榜单 10 人，对应最低人数档系数 0.8。
func computeDevPoints(award, level string) int {
	return int(math.Round(float64(devAwardBase(award)) * devLevelWeight(level) * 0.8))
}

// computeDevPrize 按默认奖金规则计算单个奖项金额（分）；10 人参赛低于 40 人档。
func computeDevPrize(award, level string) int {
	rank := devAwardRank(award)
	if rank == 0 {
		return 0
	}
	switch level {
	case "grade_a":
		if rank == 1 {
			return 100000
		}
	case "super":
		switch rank {
		case 1:
			return 200000
		case 2:
			return 100000
		}
	case "final":
		amounts := []int{1000000, 300000, 200000, 100000, 100000, 100000, 100000, 100000}
		if rank <= len(amounts) {
			return amounts[rank-1]
		}
	}
	return 0
}

// rotateAwards 把奖项顺序循环左移 n 位，让不同赛事的名次分布不同。
func rotateAwards(awards []string, n int) []string {
	out := make([]string, 0, len(awards))
	out = append(out, awards[n:]...)
	out = append(out, awards[:n]...)
	return out
}

// seedRankings 为已结束赛事写入成绩，并重算选手积分、机构积分、总决赛资格与奖金。
func seedRankings(ctx context.Context, tx *sql.Tx, seasonID int64, boards map[string]int64,
	players []playerSeed, events []eventSpec, now time.Time) (*rankingSummary, error) {

	finished := make([]eventSpec, 0, 8)
	for _, e := range events {
		if e.Status == "finished" {
			finished = append(finished, e)
		}
	}
	// 只取最近两场已结束赛事写成绩，避免数据量过大。
	if len(finished) > 2 {
		finished = finished[len(finished)-2:]
	}

	records, err := seedResults(ctx, tx, boards, players, finished)
	if err != nil {
		return nil, err
	}
	boardRanked, playerBest, playerPointCount, err :=
		seedPlayerPoints(ctx, tx, seasonID, boards, players, records, now)
	if err != nil {
		return nil, err
	}
	instRows, instPointCount, err :=
		seedInstitutionPoints(ctx, tx, seasonID, players, playerBest, now)
	if err != nil {
		return nil, err
	}
	qualCount, err := seedQualifications(ctx, tx, seasonID, boards, records, boardRanked)
	if err != nil {
		return nil, err
	}
	prizeCount, err := seedPrizes(ctx, tx, seasonID, boards, records, instRows)
	if err != nil {
		return nil, err
	}

	return &rankingSummary{
		Results:           len(records),
		PlayerPoints:      playerPointCount,
		InstitutionPoints: instPointCount,
		Qualifications:    qualCount,
		Prizes:            prizeCount,
	}, nil
}
