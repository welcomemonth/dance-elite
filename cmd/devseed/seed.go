package main

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/meetmonth/dance-elite/internal/store"
)

// seedSummary 是本次生成结果的摘要（命令输出用）。
type seedSummary struct {
	Seasons           int
	EventsByStatus    map[string]int
	Groups            int
	Players           int
	Results           int
	PlayerPoints      int
	InstitutionPoints int
	Qualifications    int
	Prizes            int
	AddOns            int
	AdminLogs         int
}

// preservedTables 是重建成测试数据时保留的表：登录账号、系统配置与迁移记录。
// 其余表在每次执行时清空后重建。
var preservedTables = map[string]bool{
	"admins":            true,
	"users":             true,
	"settings":          true,
	"schema_migrations": true,
}

// runSeed 在单个事务内清空业务数据并写入全量测试数据。
//
// 外键处理：先关闭连接级 foreign_keys（事务内设置无效），清空 + 重建完成后
// 在事务内执行 foreign_key_check；有违规即回滚，提交后恢复外键校验。
func runSeed(ctx context.Context, db *store.DB, now time.Time) (*seedSummary, error) {
	if _, err := db.SQL().ExecContext(ctx, `PRAGMA foreign_keys = OFF`); err != nil {
		return nil, fmt.Errorf("关闭外键校验: %w", err)
	}
	defer func() {
		if _, err := db.SQL().ExecContext(context.Background(), `PRAGMA foreign_keys = ON`); err != nil {
			fmt.Printf("警告：恢复外键校验失败: %v\n", err)
		}
	}()

	var summary *seedSummary
	if err := db.WithTx(ctx, func(tx *sql.Tx) error {
		if err := clearBusinessData(ctx, tx); err != nil {
			return err
		}
		s, err := seedAll(ctx, tx, now)
		if err != nil {
			return err
		}
		if err := checkForeignKeys(ctx, tx); err != nil {
			return err
		}
		summary = s
		return nil
	}); err != nil {
		return nil, err
	}
	return summary, nil
}

// clearBusinessData 动态枚举 sqlite_master 中的业务表并清空，
// 保留管理员、用户、系统配置与迁移记录。动态枚举避免以后新增迁移表漏清。
func clearBusinessData(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx,
		`SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%'`)
	if err != nil {
		return fmt.Errorf("枚举业务表: %w", err)
	}
	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			return fmt.Errorf("读取表名: %w", err)
		}
		if !preservedTables[name] {
			tables = append(tables, name)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return fmt.Errorf("枚举业务表: %w", err)
	}
	rows.Close()

	for _, name := range tables {
		// 表名来自 sqlite_master，仅包含内部表标识；用双引号包裹避免关键字冲突。
		if _, err := tx.ExecContext(ctx, `DELETE FROM "`+name+`"`); err != nil {
			return fmt.Errorf("清空表 %s: %w", name, err)
		}
	}
	return nil
}

// checkForeignKeys 在事务内校验外键，返回第一条违规即可。
func checkForeignKeys(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, `PRAGMA foreign_key_check`)
	if err != nil {
		return fmt.Errorf("外键校验: %w", err)
	}
	defer rows.Close()
	if rows.Next() {
		var table, parent string
		var rowid int64
		var fkid int
		if err := rows.Scan(&table, &rowid, &parent, &fkid); err != nil {
			return fmt.Errorf("读取外键校验结果: %w", err)
		}
		return fmt.Errorf("外键校验失败: table=%s rowid=%d parent=%s fkid=%d", table, rowid, parent, fkid)
	}
	return rows.Err()
}

// seedAll 按依赖顺序写入全部种子数据。
func seedAll(ctx context.Context, tx *sql.Tx, now time.Time) (*seedSummary, error) {
	groupRulesRaw, rules, err := loadGroupRules(ctx, tx)
	if err != nil {
		return nil, err
	}

	activeSeasonID, seasonCount, err := seedSeasons(ctx, tx, groupRulesRaw, now)
	if err != nil {
		return nil, err
	}

	events, eventsByStatus, groupCount, err := seedEvents(ctx, tx, activeSeasonID, rules, now)
	if err != nil {
		return nil, err
	}

	players, err := seedPlayers(ctx, tx, rules)
	if err != nil {
		return nil, err
	}

	boards, err := seedBoards(ctx, tx, activeSeasonID, now)
	if err != nil {
		return nil, err
	}

	ranking, err := seedRankings(ctx, tx, activeSeasonID, boards, players, events, now)
	if err != nil {
		return nil, err
	}

	if err := seedContent(ctx, tx); err != nil {
		return nil, err
	}

	addOnCount, err := seedAddOnServices(ctx, tx)
	if err != nil {
		return nil, err
	}

	adminLogCount, err := seedAdminLogs(ctx, tx, events)
	if err != nil {
		return nil, err
	}

	return &seedSummary{
		Seasons:           seasonCount,
		EventsByStatus:    eventsByStatus,
		Groups:            groupCount,
		Players:           len(players),
		Results:           ranking.Results,
		PlayerPoints:      ranking.PlayerPoints,
		InstitutionPoints: ranking.InstitutionPoints,
		Qualifications:    ranking.Qualifications,
		Prizes:            ranking.Prizes,
		AddOns:            addOnCount,
		AdminLogs:         adminLogCount,
	}, nil
}

// printSummary 输出本次生成的数据规模与使用提示。
func printSummary(s *seedSummary) {
	fmt.Println("测试数据生成完成")
	fmt.Printf("  赛季: %d\n", s.Seasons)
	for _, status := range []string{
		"draft", "unpublished", "registering", "reg_closed", "ongoing", "finished", "offline",
	} {
		fmt.Printf("  赛事[%-11s]: %d\n", status, s.EventsByStatus[status])
	}
	fmt.Printf("  组别: %d\n", s.Groups)
	fmt.Printf("  选手: %d\n", s.Players)
	fmt.Printf("  成绩: %d\n", s.Results)
	fmt.Printf("  选手积分快照: %d\n", s.PlayerPoints)
	fmt.Printf("  机构积分快照: %d\n", s.InstitutionPoints)
	fmt.Printf("  总决赛资格: %d\n", s.Qualifications)
	fmt.Printf("  奖金明细: %d\n", s.Prizes)
	fmt.Printf("  增值服务: %d\n", s.AddOns)
	fmt.Printf("  操作日志: %d\n", s.AdminLogs)
	fmt.Println()
	fmt.Println("提示：报名进度是直接写入 event_groups.taken 的模拟占位，未创建报名单/订单；")
	fmt.Println("      后台「报名名单」与看板报名笔数/营收为 0，请用自己的小程序账号报名产生真实数据。")
	fmt.Println("      小程序端赛事列表、详情、榜单、机构榜、总决赛资格、奖金页现在都有数据。")
}
