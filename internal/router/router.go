package router

import (
	"io/fs"
	"path/filepath"

	"github.com/gin-gonic/gin"
	"github.com/meetmonth/dance-elite/internal/middleware"
	"github.com/meetmonth/dance-elite/internal/pkg/httpx"
	"github.com/meetmonth/dance-elite/internal/pkg/token"
	"github.com/meetmonth/dance-elite/internal/service"
	"github.com/meetmonth/dance-elite/internal/store"
)

// Deps 是路由层所需的全部外部依赖，由组合根（main）一次性注入。
// 业务模块（T2+）落地后在此追加 service 字段，例如：
//
//	Events        *service.EventService
//	Registrations *service.RegistrationService
//
// 测试时构造 Deps 的 fake 实现即可用 httptest 对接口做测试。
type Deps struct {
	Stores              *store.Store
	Auth                *service.AuthService
	AdminAuth           *service.AdminAuthService
	Seasons             *service.SeasonService
	Events              *service.EventService
	PublicEvents        *service.PublicEventService
	Registrations       *service.RegistrationService
	RegistrationQueries *service.RegistrationQueryService
	Materials           *service.MaterialService
	Orders              *service.OrderService
	Payments            *service.PaymentService
	Refunds             *service.RefundService
	AdminRefunds        *service.AdminRefundQueryService
	Waitlists           *service.WaitlistService
	CSTickets           *service.CSTicketService
	ManualRegs          *service.ManualRegistrationService
	Players             *service.PlayerService
	AdminOrders         *service.AdminOrderQueryService
	AdminRegs           *service.AdminRegistrationQueryService
	AdminRegActions     *service.AdminRegistrationActionService
	MaterialMissing     *service.MaterialCollectionService
	MaterialArchive     *service.MaterialArchiveService
	Dashboard           *service.DashboardService
	Accounts            *service.AdminAccountService
	AdminLogs           *service.AdminLogQueryService
	UserContents        *service.AdminUserQueryService
	Contents            *service.ContentService
	AudioReview         *service.AudioReviewService
	AudioReviewSessions *service.AudioReviewSessionService
	Lottery             *service.LotteryService
	LotteryAdmin        *service.AdminLotteryService
	LotteryAuth         *service.LotteryAuthService
	WechatShare         *service.WechatShareService
	Scores              *service.ScoreService
	Rankings            *service.RankingAdminService
	Prizes              *service.PrizeService
	PublicRanking       *service.PublicRankingService
	AddOns              *service.AddOnService
	Tokens              *token.Signer

	// UploadDir 是上传文件物理根目录（配置 storage.upload_dir）。非空时把
	// /static/materials、/static/avatars 映射到磁盘对应目录（T13）。
	UploadDir string

	// SlowRequestMS 是慢请求阈值（毫秒），超过时访问日志升为 WARN；0 用默认值。
	SlowRequestMS int

	// WebAssets 是内嵌的前端构建产物根目录（internal/web）。非空时在根路径
	// 托管后台管理端与音频审核 H5，并对页面导航回退 index.html。
	WebAssets fs.FS
}

// New 构建并返回一个已注册全局中间件的 gin.Engine。
//
// 业务路由（小程序 /api/v1、后台 /api/v1/admin、H5 /h5）将在 T2+ 按模块注册，
// 各模块 handler 只接收自己依赖的 service（依赖从 Deps 中取出后按组传参，
// 如 registerAdminRoutes(api.Group("/admin"), deps.Events, deps.Auth)）。
//
// 返回 engine 而非空值，是为了让测试能用 httptest.NewRecorder
// 直接对路由做接口级测试（无需启动真实端口）。
func New(deps Deps) *gin.Engine {
	engine := gin.New()

	// 全局中间件：Recovery -> RequestID -> AccessLog -> 统一错误渲染
	engine.Use(middleware.Recovery(), middleware.RequestID(),
		middleware.AccessLog(middleware.AccessLogOptions{SlowRequestMS: deps.SlowRequestMS}),
		httpx.HandleErrors())

	api := engine.Group("/api/v1")

	// 小程序端认证（T4）
	registerAuthRoutes(api, deps.Auth, deps.Tokens)

	// 小程序端赛事查询（T7）：可选登录（携带有效 token 返回"已报名"角标）。
	if deps.Tokens != nil && deps.PublicEvents != nil {
		registerEventQueryRoutes(api.Group("", middleware.OptionalUserAuth(deps.Tokens)), deps.PublicEvents)
	}

	// 小程序端报名下单（T9）：需登录，按用户限流 1 次/5 秒。
	if deps.Tokens != nil && deps.Registrations != nil {
		registerRegistrationRoutes(api, deps.Registrations, deps.Tokens)
	}

	// 小程序端「我的报名」列表/详情（T35）：需登录，仅本人可见。
	if deps.Tokens != nil && deps.RegistrationQueries != nil {
		registerRegistrationQueryRoutes(api, deps.RegistrationQueries, deps.Tokens)
	}

	// 小程序端参赛资料上传（T13）：需登录，仅本人有效报名可修改。
	if deps.Tokens != nil && deps.Materials != nil {
		registerMaterialRoutes(api, deps.Materials, deps.Tokens)
	}

	// 上传文件静态访问（T13、S5-5）：/static/materials → storage.upload_dir，
	// /static/avatars → storage.upload_dir/avatars，/static/content → storage.upload_dir/content；
	// 关闭目录列表。
	if deps.UploadDir != "" {
		engine.StaticFS("/static/materials", gin.Dir(deps.UploadDir, false))
		engine.StaticFS("/static/avatars", gin.Dir(filepath.Join(deps.UploadDir, "avatars"), false))
		engine.StaticFS("/static/content", gin.Dir(filepath.Join(deps.UploadDir, "content"), false))
	}

	// 小程序端订单支付（T10）：需登录，预下单按用户限流 10 次/分钟。
	if deps.Tokens != nil && deps.Orders != nil {
		registerOrderRoutes(api, deps.Orders, deps.Tokens)
	}

	// 支付回调与订单状态查询（T11）：回调按微信验签鉴权，状态查询需登录。
	if deps.Tokens != nil && deps.Payments != nil {
		registerPaymentRoutes(api, deps.Payments, deps.Tokens)
	}

	// 微信退款结果回调（T15）：公共接口，按验签鉴权。
	if deps.Refunds != nil {
		registerRefundNotifyRoute(api, deps.Refunds)
	}

	// 小程序端候补队列（T14）：需登录，仅本人可查看/取消。
	if deps.Tokens != nil && deps.Waitlists != nil {
		registerWaitlistRoutes(api, deps.Waitlists, deps.Tokens)
	}

	// 小程序榜单只读（T29，免鉴权）。
	if deps.PublicRanking != nil {
		registerPublicRankingRoutes(api, deps.PublicRanking)
	}

	// 小程序公开内容读取（S5-4，免鉴权）：规则说明/FAQ/公众号/公告。
	if deps.Contents != nil {
		registerPublicContentRoutes(api, deps.Contents)
	}

	// 小程序增值服务（免鉴权）：全站统一目录，只返回启用项。
	if deps.AddOns != nil {
		registerPublicAddOnRoutes(api, deps.AddOns)
	}

	// 后台端认证（T5）
	registerAdminAuthRoutes(api, deps.AdminAuth, deps.Tokens)

	// 后台端业务（T6+）：/api/v1/admin 下全部需要 admin token。
	if deps.Tokens != nil {
		admin := api.Group("/admin", middleware.AdminAuth(deps.Tokens))
		if deps.Seasons != nil && deps.Events != nil {
			registerAdminSeasonRoutes(admin, deps.Seasons)
			registerAdminEventRoutes(admin, deps.Events)
		}
		// 后台候补管理（T14）：列表 cs 可读，写操作仅 admin / super_admin。
		if deps.Waitlists != nil {
			registerAdminWaitlistRoutes(admin, deps.Waitlists)
		}
		// 后台退款工单（T15）：登记 cs/admin 均可，处理仅 admin / super_admin。
		if deps.Refunds != nil {
			registerAdminRefundRoutes(admin, deps.Refunds, deps.AdminRefunds)
		}
		// 后台客服工单（T16）：登记/列表 cs/admin 均可，流转仅 admin / super_admin。
		if deps.CSTickets != nil {
			registerAdminCSTicketRoutes(admin, deps.CSTickets)
		}
		// 后台人工报名（T16）：仅 admin / super_admin。
		if deps.ManualRegs != nil {
			registerAdminManualRegistrationRoutes(admin, deps.ManualRegs)
		}
		// 后台选手档案合并（T16）：仅 admin / super_admin。
		if deps.Players != nil {
			registerAdminPlayerRoutes(admin, deps.Players)
		}
		// 后台订单/报名查询（T17）：只读，cs 与 admin 均可。
		if deps.AdminOrders != nil {
			registerAdminOrderRoutes(admin, deps.AdminOrders)
		}
		if deps.AdminRegs != nil {
			registerAdminRegistrationRoutes(admin, deps.AdminRegs, deps.AdminRegActions)
		}
		// 后台资料催收（T17）：名单与标记已联系 cs/admin 均可。
		if deps.MaterialMissing != nil {
			registerAdminMaterialRoutes(admin, deps.MaterialMissing)
		}
		// 后台媒体资源归档导出（S5-1/S5-2）：仅 admin / super_admin。
		if deps.MaterialArchive != nil {
			registerAdminMaterialArchiveRoutes(admin, deps.MaterialArchive)
		}
		if deps.Dashboard != nil {
			registerAdminDashboardRoutes(admin, deps.Dashboard)
		}
		if deps.Accounts != nil && deps.AdminLogs != nil {
			registerAdminSystemRoutes(admin, deps.Accounts, deps.AdminLogs)
		}
		if deps.UserContents != nil && deps.Contents != nil {
			registerAdminUserContentRoutes(admin, deps.UserContents, deps.Contents)
		}
		if deps.AudioReview != nil {
			registerAdminAudioReviewRoutes(admin, deps.AudioReview)
		}
		// 后台独立音频核对批次（线下批量上传 mp3，生成免登录试听链接）。
		if deps.AudioReviewSessions != nil {
			registerAdminAudioReviewSessionRoutes(admin, deps.AudioReviewSessions)
		}
		// 后台赛事抽签（API 文档 7.3）：导入 Excel、维护链接与导出结果。
		if deps.LotteryAdmin != nil {
			registerAdminLotteryRoutes(admin, deps.LotteryAdmin)
		}
		// 后台榜单中心（T28/T29/T31）。
		if deps.Scores != nil && deps.Rankings != nil && deps.Prizes != nil {
			registerAdminRankingRoutes(admin, deps.Scores, deps.Rankings, deps.Prizes)
		}
		// 后台增值服务目录（全站统一，不关联赛事）。
		if deps.AddOns != nil {
			registerAdminAddOnRoutes(admin, deps.AddOns)
		}
	}

	// 音频审核 H5（免登录，URL token 鉴权，API 文档 7.1）。
	if deps.AudioReview != nil {
		registerAudioReviewH5Routes(engine.Group("/h5"), deps.AudioReview)
	}

	// 抽签 H5（免登录，URL token 鉴权 + 公众号网页授权，API 文档 7.2）。
	if deps.Lottery != nil {
		registerLotteryH5Routes(engine.Group("/h5"), deps.Lottery, deps.LotteryAuth, deps.Tokens)
	}

	// 公众号 JS-SDK 自定义分享签名（仅微信浏览器）：供抽签等 H5 复用。
	if deps.WechatShare != nil {
		registerWechatShareRoutes(engine.Group("/h5", middleware.WeChatOnly()), deps.WechatShare)
	}

	// 前端单页应用托管（T32）：后台管理端与音频审核 H5 同源，
	// /api、/h5、/static 未命中时仍返回统一 JSON 404。
	if deps.WebAssets != nil {
		registerWebAssets(engine, deps.WebAssets)
	}

	// 健康检查
	api.GET("/ping", func(c *gin.Context) {
		httpx.OK(c, gin.H{"message": "pong"})
	})

	return engine
}
