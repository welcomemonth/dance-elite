package main

import (
	"context"
	"database/sql"
	"fmt"
)

// playerSeed 是一个待写入的测试选手；不创建 users 账号。
type playerSeed struct {
	ID          int64
	No          string
	Name        string
	IDCardHash  string
	Gender      string
	BirthDate   string
	Institution string
	Level       string
	DanceType   string
}

var devInstitutions = []string{
	"小天鹅舞蹈工作室",
	"星河艺术中心",
	"蒲公英舞蹈学校",
	"青禾舞蹈团",
	"炫舞艺术中心",
}

// seedPlayers 写入 60 名确定性测试选手：
// U11/U13/U15 各 20 名，其中古典舞 10 名、民族民间舞 10 名。
func seedPlayers(ctx context.Context, tx *sql.Tx, rules map[string]groupRule) ([]playerSeed, error) {
	players := make([]playerSeed, 0, 60)
	var id int64
	for _, level := range []string{"U11", "U13", "U15"} {
		rule, ok := rules[level]
		if !ok {
			return nil, fmt.Errorf("组别规则缺少 %s", level)
		}
		span := rule.BirthYearTo - rule.BirthYearFrom + 1
		if span <= 0 {
			return nil, fmt.Errorf("组别规则 %s 的出生年份范围非法", level)
		}
		for i := 0; i < 20; i++ {
			id++
			danceType := "classical"
			if i >= 10 {
				danceType = "folk"
			}
			year := rule.BirthYearFrom + i%span
			month := i%12 + 1
			day := i%28 + 1
			gender := "female"
			if i%2 == 1 {
				gender = "male"
			}
			p := playerSeed{
				ID:          id,
				No:          fmt.Sprintf("SEED%04d", id),
				Name:        fmt.Sprintf("测试选手%03d", id),
				IDCardHash:  fmt.Sprintf("devseed-hash-%04d", id),
				Gender:      gender,
				BirthDate:   fmt.Sprintf("%04d-%02d-%02d", year, month, day),
				Institution: devInstitutions[int(id-1)%len(devInstitutions)],
				Level:       level,
				DanceType:   danceType,
			}
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO players (id, player_no, name, id_card_hash, id_type, gender, birth_date)
				VALUES (?, ?, ?, ?, 'id_card', ?, ?)`,
				p.ID, p.No, p.Name, p.IDCardHash, p.Gender, p.BirthDate); err != nil {
				return nil, fmt.Errorf("写入选手 %s: %w", p.No, err)
			}
			players = append(players, p)
		}
	}
	return players, nil
}
