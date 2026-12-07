package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"github.com/meetmonth/dance-elite/internal/utils"
)

// seedResults 为最近两场已结束赛事写入成绩（每个榜单 10 名选手，奖项按顺序分配）。
func seedResults(ctx context.Context, tx *sql.Tx, boards map[string]int64,
	players []playerSeed, finished []eventSpec) ([]resultRecord, error) {

	byBoard := make(map[string][]playerSeed, 6)
	for _, p := range players {
		key := p.Level + "/" + p.DanceType
		byBoard[key] = append(byBoard[key], p)
	}

	awards := []string{
		"champion", "runner_up", "third", "elite_dancer", "special_gold",
		"gold", "gold", "silver", "silver", "silver",
	}

	var records []resultRecord
	for eventIdx, e := range finished {
		order := awards
		if eventIdx%2 == 1 {
			order = rotateAwards(awards, 5)
		}
		for _, level := range []string{"U11", "U13", "U15"} {
			for _, dance := range []string{"classical", "folk"} {
				key := level + "/" + dance
				boardID := boards[key]
				ps := byBoard[key]
				for i, p := range ps {
					if i >= len(order) {
						break
					}
					award := order[i]
					points := computeDevPoints(award, e.Level)
					prize := computeDevPrize(award, e.Level)
					scoreA := 9.9 - float64(i)*0.1
					scoreB := 9.7 - float64(i)*0.08
					scoreC := 9.5 - float64(i)*0.06
					total := scoreA + scoreB + scoreC
					advanced := 0
					if devAwardRank(award) > 0 {
						advanced = 1
					}
					if _, err := tx.ExecContext(ctx, `
						INSERT INTO results (event_id, board_id, player_id, institution, award,
							score_a, score_b, score_c, score_total, points, prize_amount,
							advanced_to_final, status, import_batch)
						VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'published', 'devseed')`,
						e.ID, boardID, p.ID, p.Institution, award,
						scoreA, scoreB, scoreC, total, points, prize, advanced); err != nil {
						return nil, fmt.Errorf("写入成绩 event=%d board=%s player=%s: %w",
							e.ID, key, p.No, err)
					}
					records = append(records, resultRecord{
						EventID: e.ID, EventLevel: e.Level, BoardKey: key,
						Player: p, Award: award, Points: points, Prize: prize,
					})
				}
			}
		}
	}
	return records, nil
}

// seedPlayerPoints 按榜单聚合成绩，取每名选手最高 3 场之和并排名，
// 同时返回每名选手的赛季最高积分（供机构榜使用）。
func seedPlayerPoints(ctx context.Context, tx *sql.Tx, seasonID int64, boards map[string]int64,
	players []playerSeed, records []resultRecord, now time.Time) (
	map[string][]rankedPlayer, map[int64]int, int, error) {

	byBoard := make(map[string][]playerSeed, 6)
	for _, p := range players {
		key := p.Level + "/" + p.DanceType
		byBoard[key] = append(byBoard[key], p)
	}

	boardRanked := make(map[string][]rankedPlayer, 6)
	playerBest := make(map[int64]int, len(players))
	count := 0

	for _, level := range []string{"U11", "U13", "U15"} {
		for _, dance := range []string{"classical", "folk"} {
			key := level + "/" + dance
			boardID := boards[key]

			perPlayer := make(map[int64]map[int64]int, 10)
			for _, r := range records {
				if r.BoardKey != key {
					continue
				}
				if perPlayer[r.Player.ID] == nil {
					perPlayer[r.Player.ID] = make(map[int64]int, 2)
				}
				perPlayer[r.Player.ID][r.EventID] = r.Points
			}

			var ranked []rankedPlayer
			for _, p := range byBoard[key] {
				perEvent := perPlayer[p.ID]
				if len(perEvent) == 0 {
					continue
				}
				type eventPoint struct {
					id     int64
					points int
				}
				list := make([]eventPoint, 0, len(perEvent))
				for id, pt := range perEvent {
					list = append(list, eventPoint{id, pt})
				}
				sort.Slice(list, func(i, j int) bool {
					if list[i].points != list[j].points {
						return list[i].points > list[j].points
					}
					return list[i].id < list[j].id
				})
				total := 0
				var used []int64
				for i, ep := range list {
					if i >= 3 {
						break
					}
					total += ep.points
					used = append(used, ep.id)
				}
				sort.Slice(used, func(i, j int) bool { return used[i] < used[j] })
				ranked = append(ranked, rankedPlayer{player: p, total: total, events: used})
			}

			sort.Slice(ranked, func(i, j int) bool {
				if ranked[i].total != ranked[j].total {
					return ranked[i].total > ranked[j].total
				}
				return ranked[i].player.ID < ranked[j].player.ID
			})
			boardRanked[key] = ranked

			for i, rp := range ranked {
				usedJSON, err := json.Marshal(rp.events)
				if err != nil {
					return nil, nil, 0, fmt.Errorf("序列化 used_event_ids: %w", err)
				}
				if _, err := tx.ExecContext(ctx, `
					INSERT INTO player_points (season_id, board_id, player_id, total_points,
						used_event_ids, "rank", computed_at)
					VALUES (?, ?, ?, ?, ?, ?, ?)`,
					seasonID, boardID, rp.player.ID, rp.total, string(usedJSON),
					i+1, utils.FormatISO(now)); err != nil {
					return nil, nil, 0, fmt.Errorf("写入选手积分 board=%s player=%s: %w", key, rp.player.No, err)
				}
				count++
				if rp.total > playerBest[rp.player.ID] {
					playerBest[rp.player.ID] = rp.total
				}
			}
		}
	}
	return boardRanked, playerBest, count, nil
}

// seedInstitutionPoints 每名选手取各榜单最高积分，按机构汇总并排名。
func seedInstitutionPoints(ctx context.Context, tx *sql.Tx, seasonID int64,
	players []playerSeed, playerBest map[int64]int, now time.Time) ([]institutionRow, int, error) {

	type instAgg struct {
		total   int
		players int
	}
	byInstitution := make(map[string]*instAgg, 8)
	for _, p := range players {
		total, ok := playerBest[p.ID]
		if !ok {
			continue
		}
		a := byInstitution[p.Institution]
		if a == nil {
			a = &instAgg{}
			byInstitution[p.Institution] = a
		}
		a.total += total
		a.players++
	}

	rows := make([]institutionRow, 0, len(byInstitution))
	for name, a := range byInstitution {
		rows = append(rows, institutionRow{name: name, total: a.total, players: a.players})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].total != rows[j].total {
			return rows[i].total > rows[j].total
		}
		return rows[i].name < rows[j].name
	})
	for i, r := range rows {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO institution_points (season_id, institution_name, total_points, player_count,
				"rank", computed_at)
			VALUES (?, ?, ?, ?, ?, ?)`,
			seasonID, r.name, r.total, r.players, i+1, utils.FormatISO(now)); err != nil {
			return nil, 0, fmt.Errorf("写入机构积分 %s: %w", r.name, err)
		}
	}
	return rows, len(rows), nil
}
