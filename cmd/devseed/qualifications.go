package main

import (
	"context"
	"database/sql"
	"fmt"
)

// seedQualifications 生成总决赛资格：甲级赛冠军 / 超级赛前两名直通 + 各榜单积分前 20。
func seedQualifications(ctx context.Context, tx *sql.Tx, seasonID int64,
	boards map[string]int64, records []resultRecord, boardRanked map[string][]rankedPlayer) (int, error) {

	direct := make(map[string]map[int64]string, 6)
	markDirect := func(boardKey string, playerID int64, reason string) {
		if direct[boardKey] == nil {
			direct[boardKey] = make(map[int64]string)
		}
		direct[boardKey][playerID] = reason
	}
	for _, r := range records {
		rank := devAwardRank(r.Award)
		if rank == 0 {
			continue
		}
		switch {
		case r.EventLevel == "grade_a" && rank == 1:
			markDirect(r.BoardKey, r.Player.ID, "甲级赛第一名直通")
		case r.EventLevel == "super" && rank <= 2:
			markDirect(r.BoardKey, r.Player.ID, "超级赛前两名直通")
		}
	}

	count := 0
	for _, level := range []string{"U11", "U13", "U15"} {
		for _, dance := range []string{"classical", "folk"} {
			key := level + "/" + dance
			boardID := boards[key]

			for playerID, reason := range direct[key] {
				if _, err := tx.ExecContext(ctx, `
					INSERT INTO final_qualifications (season_id, board_id, player_id, source, reason, status)
					VALUES (?, ?, ?, 'auto_direct', ?, 'valid')`,
					seasonID, boardID, playerID, reason); err != nil {
					return 0, fmt.Errorf("写入直通资格 board=%s player=%d: %w", key, playerID, err)
				}
				count++
			}

			added := 0
			for _, rp := range boardRanked[key] {
				if added >= 20 {
					break
				}
				if _, ok := direct[key][rp.player.ID]; ok {
					continue
				}
				if _, err := tx.ExecContext(ctx, `
					INSERT INTO final_qualifications (season_id, board_id, player_id, source, reason, status)
					VALUES (?, ?, ?, 'points', '积分榜前 20 晋级', 'valid')`,
					seasonID, boardID, rp.player.ID); err != nil {
					return 0, fmt.Errorf("写入积分资格 board=%s player=%s: %w", key, rp.player.No, err)
				}
				count++
				added++
			}
		}
	}
	return count, nil
}

// seedPrizes 写入 pending 奖金：成绩中 prize_amount > 0 的奖项 + 机构榜第一名。
func seedPrizes(ctx context.Context, tx *sql.Tx, seasonID int64, boards map[string]int64,
	records []resultRecord, instRows []institutionRow) (int, error) {

	count := 0
	for _, r := range records {
		if r.Prize <= 0 {
			continue
		}
		boardID := boards[r.BoardKey]
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO prizes (season_id, event_id, board_id, player_id, institution_name,
				award, amount, status)
			VALUES (?, ?, ?, ?, ?, ?, ?, 'pending')`,
			seasonID, r.EventID, boardID, r.Player.ID, r.Player.Institution,
			r.Award, r.Prize); err != nil {
			return 0, fmt.Errorf("写入奖金 player=%s award=%s: %w", r.Player.No, r.Award, err)
		}
		count++
	}
	if len(instRows) > 0 {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO prizes (season_id, institution_name, award, amount, status)
			VALUES (?, ?, 'institution_top3', 1000000, 'pending')`,
			seasonID, instRows[0].name); err != nil {
			return 0, fmt.Errorf("写入机构奖金 %s: %w", instRows[0].name, err)
		}
		count++
	}
	return count, nil
}
