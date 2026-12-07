package main

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"time"

	config "github.com/meetmonth/dance-elite/internal/configs"
	"github.com/meetmonth/dance-elite/internal/pkg/logger"
	"github.com/meetmonth/dance-elite/internal/pkg/sms"
	"github.com/meetmonth/dance-elite/internal/pkg/storage"
	"github.com/meetmonth/dance-elite/internal/pkg/token"
	"github.com/meetmonth/dance-elite/internal/pkg/wechat"
	"github.com/meetmonth/dance-elite/internal/router"
	"github.com/meetmonth/dance-elite/internal/server"
	"github.com/meetmonth/dance-elite/internal/service"
	"github.com/meetmonth/dance-elite/internal/store"
	"github.com/meetmonth/dance-elite/internal/web"
)

// run 是组合根：在这里装配数据库、种子、路由与 HTTP 服务，并随 ctx 优雅退出。
// 返回错误由 main 统一记录，业务装配过程不 panic。
func run(ctx context.Context, cfg *config.Config) error {
	if dir := filepath.Dir(cfg.Storage.DBPath); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("创建数据库目录: %w", err)
		}
	}

	db, err := store.Open(cfg.Storage.DBPath)
	if err != nil {
		return fmt.Errorf("打开数据库: %w", err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			logger.Log.Errorf("关闭数据库失败: %v", err)
		}
	}()

	if err := store.Migrate(ctx, db.SQL()); err != nil {
		return fmt.Errorf("数据库迁移: %w", err)
	}
	if err := db.Seed(ctx, store.SeedOptions{
		AdminUsername: cfg.Admin.InitUsername,
		AdminPassword: cfg.Secrets.AdminInitPassword,
	}); err != nil {
		return fmt.Errorf("写入种子数据: %w", err)
	}

	stores := store.New(db)
	tokens := token.NewSigner(cfg.Secrets.JWTSecret, time.Duration(cfg.Auth.JWTExpireSeconds)*time.Second)
	wxClient := wechat.NewClient(cfg.Wechat.AppID, cfg.Secrets.WechatSecret)
	// 公众号（服务号）客户端：只用于抽签 H5 网页授权，与小程序 appid 不同。
	mpWxClient := wechat.NewClient(cfg.Wechat.MPAppID, cfg.Secrets.WechatMPSecret)
	authService := service.NewAuthService(stores, wxClient, tokens)
	adminAuthService := service.NewAdminAuthService(stores, tokens)
	seasonService := service.NewSeasonService(stores)
	eventService := service.NewEventService(stores)
	publicEventService := service.NewPublicEventService(stores)
	playerService := service.NewPlayerService(stores, cfg.Secrets.IDCardHMACKey)
	registrationService := service.NewRegistrationService(stores, playerService, cfg.Scheduler.OrderExpireMinutes)
	registrationQueryService := service.NewRegistrationQueryService(stores)
	waitlistService := service.NewWaitlistService(stores, playerService)
	fileStore, err := storage.New(cfg.Storage.UploadDir)
	if err != nil {
		return fmt.Errorf("初始化上传目录: %w", err)
	}
	materialService := service.NewMaterialService(stores, fileStore)
	// 支付模式在 config.Load 时推导：APP_ENV=dev 且支付材料缺失/不可读时走
	// mock；APP_ENV=prod 时材料缺失即启动失败，不会静默使用假支付。
	payGateway, err := newPayGateway(cfg)
	if err != nil {
		return err
	}
	paymentService := service.NewPaymentService(stores, payGateway, payGateway)
	refundService := service.NewRefundService(stores, payGateway, payGateway)
	orderService := service.NewOrderService(stores, payGateway, paymentService, cfg.Scheduler.OrderExpireMinutes)
	adminRefundQueryService := service.NewAdminRefundQueryService(stores)
	csTicketService := service.NewCSTicketService(stores)
	manualRegService := service.NewManualRegistrationService(stores, playerService)
	adminOrderQueryService := service.NewAdminOrderQueryService(stores)
	adminRegistrationQueryService := service.NewAdminRegistrationQueryService(stores)
	adminRegistrationActionService := service.NewAdminRegistrationActionService(stores)
	scoreService := service.NewScoreService(stores, playerService)
	rankingAdminService := service.NewRankingAdminService(stores)
	prizeService := service.NewPrizeService(stores)
	publicRankingService := service.NewPublicRankingService(stores)
	addOnService := service.NewAddOnService(stores)
	materialCollectionService := service.NewMaterialCollectionService(stores)
	materialArchiveService := service.NewMaterialArchiveService(stores, fileStore)
	dashboardService := service.NewDashboardService(stores)
	accountService := service.NewAdminAccountService(stores, tokens)
	adminLogQueryService := service.NewAdminLogQueryService(stores)
	userContentQueryService := service.NewAdminUserQueryService(stores)
	contentService := service.NewContentService(stores, fileStore)
	audioReviewService := service.NewAudioReviewService(stores, cfg.Server.PublicBaseURL)
	audioReviewSessionService := service.NewAudioReviewSessionService(stores, fileStore, cfg.Server.PublicBaseURL)
	// 抽签 H5：数据存 lottery_* 表；短信未配置时为 nil，提醒/通知自动跳过。
	smsClient, err := sms.New(sms.Config{
		AccessKeyID:     cfg.Secrets.SMSAccessKeyID,
		AccessKeySecret: cfg.Secrets.SMSAccessKeySecret,
		SignName:        cfg.Secrets.SMSSignName,
		Mock:            cfg.SMS.Mock,
	})
	if err != nil {
		return fmt.Errorf("初始化短信客户端: %w", err)
	}
	if smsClient == nil {
		logger.Log.Warn("短信通道未配置，抽签提醒与结果通知不会发送")
	}
	lotteryService := service.NewLotteryService(stores, cfg.Secrets.IDCardHMACKey)
	lotteryAdminService := service.NewAdminLotteryService(stores, cfg.Server.PublicBaseURL, cfg.Secrets.IDCardHMACKey)
	lotteryAuthService := service.NewLotteryAuthService(stores, mpWxClient, tokens,
		cfg.Server.PublicBaseURL, cfg.Lottery.AuthMode)
	// 公众号 JS-SDK 自定义分享：缺少公众号凭据或 public_base_url 时不注册该接口，
	// 前端分享工具会静默跳过（不影响页面主流程）。
	var wechatShareService *service.WechatShareService
	if cfg.Wechat.MPAppID != "" && cfg.Secrets.WechatMPSecret != "" && cfg.Server.PublicBaseURL != "" {
		wechatShareService, err = service.NewWechatShareService(mpWxClient, cfg.Server.PublicBaseURL)
		if err != nil {
			return fmt.Errorf("初始化微信分享服务: %w", err)
		}
	}
	if cfg.Lottery.AuthMode == config.LotteryAuthModeOpen {
		logger.Log.Warn("抽签 H5 未开启微信网页授权（仅限本地调试）", "reason", cfg.Lottery.AuthModeReason)
	}
	lotterySweeper := service.NewLotterySweeper(stores, smsClient, cfg.Server.PublicBaseURL)

	// 前端构建产物在编译期嵌入；未构建时（只有 .gitkeep）跳过页面托管，
	// 本地开发请使用 dance-admin 的 pnpm dev（代理到本服务）。
	webAssets, err := web.Dist()
	if err != nil {
		return fmt.Errorf("读取内嵌前端资源: %w", err)
	}
	if _, err := fs.Stat(webAssets, "index.html"); err != nil {
		logger.Log.Warn("前端构建产物未嵌入，后台页面不可用；发布前请在 dance-admin 执行 pnpm build")
		webAssets = nil
	}

	engine := router.New(router.Deps{
		Stores:              stores,
		Auth:                authService,
		AdminAuth:           adminAuthService,
		Seasons:             seasonService,
		Events:              eventService,
		PublicEvents:        publicEventService,
		Registrations:       registrationService,
		RegistrationQueries: registrationQueryService,
		Materials:           materialService,
		Orders:              orderService,
		Payments:            paymentService,
		Refunds:             refundService,
		AdminRefunds:        adminRefundQueryService,
		Waitlists:           waitlistService,
		CSTickets:           csTicketService,
		ManualRegs:          manualRegService,
		Players:             playerService,
		AdminOrders:         adminOrderQueryService,
		AdminRegs:           adminRegistrationQueryService,
		AdminRegActions:     adminRegistrationActionService,
		Scores:              scoreService,
		Rankings:            rankingAdminService,
		Prizes:              prizeService,
		PublicRanking:       publicRankingService,
		AddOns:              addOnService,
		MaterialMissing:     materialCollectionService,
		MaterialArchive:     materialArchiveService,
		Dashboard:           dashboardService,
		Accounts:            accountService,
		AdminLogs:           adminLogQueryService,
		UserContents:        userContentQueryService,
		Contents:            contentService,
		AudioReview:         audioReviewService,
		AudioReviewSessions: audioReviewSessionService,
		Lottery:             lotteryService,
		LotteryAdmin:        lotteryAdminService,
		LotteryAuth:         lotteryAuthService,
		WechatShare:         wechatShareService,
		Tokens:              tokens,
		UploadDir:           cfg.Storage.UploadDir,
		SlowRequestMS:       cfg.Server.SlowRequestMS,
		WebAssets:           webAssets,
	})
	// 定时任务（T34）：应用级单调度器串行执行，ctx 取消后随 HTTP 服务一起退出。
	scheduler := service.NewStatusScheduler(
		time.Duration(cfg.Scheduler.StatusTickSeconds)*time.Second,
		service.NewEventStatusAdvancer(stores),
		service.NewOrderExpirySweeper(stores, paymentService, cfg.Scheduler.OrderExpireMinutes),
		service.NewRefundWatchdog(stores, refundService, payGateway, cfg.Scheduler.RefundWatchdogMinutes, isMockGateway(payGateway)),
		service.NewMaterialCleanupJob(stores, fileStore, cfg.Scheduler.MaterialCleanupDelayHours),
		lotterySweeper,
	)
	schedulerCtx, stopScheduler := context.WithCancel(ctx)
	schedulerDone := make(chan struct{})
	go func() {
		defer close(schedulerDone)
		scheduler.Run(schedulerCtx)
	}()

	srv := server.NewServer(":"+strconv.Itoa(cfg.Server.Port), engine)
	runErr := srv.Run(ctx)
	// 等在途一轮定时任务结束（最多 5 秒），避免退出瞬间留下半轮写入。
	stopScheduler()
	select {
	case <-schedulerDone:
	case <-time.After(5 * time.Second):
		logger.Log.Warn("定时任务未在 5 秒内退出，进程即将结束")
	}
	if runErr != nil {
		return fmt.Errorf("HTTP 服务: %w", runErr)
	}
	return nil
}
