package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	config "github.com/meetmonth/dance-elite/internal/configs"
	"github.com/meetmonth/dance-elite/internal/store"
	"github.com/meetmonth/dance-elite/internal/utils"
)

// main 是 dev 测试数据生成命令的入口。
//
// 用法（在仓库根目录执行）：
//
//	go run ./cmd/devseed
//
// 命令读取 config.yaml / .env 中的 storage.db_path，先清空业务数据，
// 再以当前时间为基准生成覆盖全部赛事状态、报名进度、积分榜等内容。
// 仅允许 APP_ENV=dev，避免误清生产库。
func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("加载配置失败: %v", err)
	}
	if !cfg.IsDev() {
		log.Fatalf("devseed 仅允许在 APP_ENV=dev 下执行（当前 APP_ENV=%s）；请检查 .env 或环境变量", cfg.Env)
	}

	dbPath, err := filepath.Abs(cfg.Storage.DBPath)
	if err != nil {
		dbPath = cfg.Storage.DBPath
	}
	if dir := filepath.Dir(dbPath); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			log.Fatalf("创建数据库目录失败: %v", err)
		}
	}

	ctx := context.Background()
	db, err := store.Open(cfg.Storage.DBPath)
	if err != nil {
		log.Fatalf("打开数据库失败: %v", err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			log.Printf("关闭数据库失败: %v", err)
		}
	}()

	if err := store.Migrate(ctx, db.SQL()); err != nil {
		log.Fatalf("数据库迁移失败: %v", err)
	}

	fmt.Printf("数据库: %s\n", dbPath)
	fmt.Println("即将清空业务数据（保留 admins / users / settings / schema_migrations），并写入测试数据…")

	now := time.Now().In(utils.ChinaLoc)
	summary, err := runSeed(ctx, db, now)
	if err != nil {
		log.Fatalf("生成测试数据失败: %v", err)
	}

	// 初始超管仅在不存在时创建；已存在的管理员/密码不会被覆盖。
	if err := db.Seed(ctx, store.SeedOptions{
		AdminUsername: cfg.Admin.InitUsername,
		AdminPassword: cfg.Secrets.AdminInitPassword,
	}); err != nil {
		log.Fatalf("写入初始管理员失败: %v", err)
	}

	printSummary(summary)
}
