# CLAUDE.md

This file provides guidance to Claude Code when working with code in this repository.

## Project

**优舞盟（dance-elite）** — 少儿中国舞赛事系统：微信小程序端（报名/支付/资料上传/榜单）、PC 后台管理端、免登录音频审核 H5。

配套设计文档（在 `docs/` 下，改动涉及业务规则时必须先读）：
- `docs/优舞盟报名功能/API接口设计.md` — 接口规范、错误码、三类端（小程序 `/api/v1`、后台 `/api/v1/admin`、H5 `/h5`）
- `docs/优舞盟报名功能/数据库表结构设计.md` — ER 关系与设计决策（先读第 0 节）
- `docs/优舞盟报名功能/优舞盟报名功能.md` — 报名流程与状态机、已确认的关键业务决策
- `docs/文档与实现差异清单.md` — 文档与代码的差异、待决策项
- `docs/后续开发计划.md` — 后续开发顺序与验收标准
- `docs/日志规范.md` — 日志字段字典、错误分级、业务事件与脱敏规则（新增日志前必读）
- `docs/小程序页面/优舞盟小程序页面与功能设计.md`、`docs/后台管理/优舞盟后台管理页面与功能设计.md`

## Tech Stack

| Layer | Technology | Version |
|-------|------------|---------|
| Language | Go | 1.26.x |
| HTTP | Gin | v1.12 |
| Data access | `database/sql` + 手写 SQL（`modernc.org/sqlite`） | — |
| Database | SQLite | 单机部署，数据量小 |
| Frontend（后台/H5） | React + TypeScript + Umi Max | 19.x / 5.x |
| Config | godotenv + 环境变量 | — |
| Auth | golang-jwt/jwt v5 | — |
| Excel | excelize/v2 | — |
| Image | disintegration/imaging | — |
| Log | go.uber.org/zap | — |

Do not upgrade major versions or add new major dependencies without explicit approval.

## Commands

```bash
# Run (dev)
go run ./cmd/dance-elite

# Build frontend (pnpm build 自动同步到 internal/web/dist；本地开发用 pnpm dev 可跳过)
cd dance-admin && pnpm build

# Build & test
go build ./...
go test ./...
go vet ./...
gofmt -w .

# Docker 部署（Aliyun）
bash scripts/build.sh && bash scripts/push-aliyun.sh
# 生产需先准备 config.yaml（模板 scripts/config.prod.example.yaml）并显式指定
ELITE_CONFIG_FILE=/etc/dance-elite/config.yaml docker compose -f scripts/docker-compose.yml up -d   # 宿主机 18080 → 容器 8090
```

配置分两处，互不混用（无命令行参数）：

- **非敏感运行参数**：viper 读取 `config.yaml`（`CONFIG_FILE` 可指定路径，默认仓库根文件）。字段：`server.port` / `server.public_base_url` / `server.slow_request_ms`、`storage.db_path` / `storage.upload_dir`、`log.level` / `log.format`、`auth.jwt_expire_seconds`、`admin.init_username`、`scheduler.status_tick_seconds` / `order_expire_minutes` / `refund_watchdog_minutes` / `material_cleanup_delay_hours`、`sms.mock`、`lottery.auth_mode`。生产挂载独立 `config.yaml`（镜像不内置）。
- **密钥与微信账户**：只来自环境变量；本地由 godotenv 读取 `.env`（已存在的环境变量优先），生产由容器注入。始终必需 `JWT_SECRET`、`ID_CARD_HMAC_KEY`、`WECHAT_APPID`、`WECHAT_SECRET`、`ADMIN_INIT_PASSWORD`。微信支付固定公钥验签模式：另需 `WECHAT_MCHID`、`WECHAT_MCH_SERIAL_NO`、`WECHAT_PAY_PUBLIC_KEY_ID`、`WECHAT_PAY_API_V3_KEY`（32 字节）、`WECHAT_PAY_PRIVATE_KEY_FILE`、`WECHAT_PAY_PUBLIC_KEY_FILE`（PEM 只接受文件路径，不接受内联文本）。抽签 H5 公众号网页授权：另需 `WECHAT_MP_APPID`、`WECHAT_MP_SECRET`（公众号，非小程序），生产 `lottery.auth_mode=wechat` 时缺失即启动失败。抽签短信（可选，阿里云）：`SMS_ACCESS_KEY_ID` + `SMS_ACCESS_KEY_SECRET` + `SMS_SIGN_NAME` 三项齐全才启用，`sms.mock=true` 时只打脱敏日志。
- **`APP_ENV=dev|prod`**（默认 prod）：dev 下支付材料缺失/不可读时自动回退 mock；prod 下同类问题启动即 fail-fast。无 `DEBUG` / `PAY_MOCK` 开关；`log.level=debug` 时 Gin 使用 debug 模式。
- **派生**：微信支付回调地址 = `server.public_base_url` + `/api/v1/payments/wechat/notify`（退款为 `/refund-notify`），不再单独配置；音频审核与抽签外链同源。`public_base_url` 在 prod 必填，短信里的抽签链接也用它拼接。
- 抽签数据存 SQLite（`lottery_sessions` / `lottery_groups` / `lottery_players`，迁移 0017），每个赛事一个 session、一个免登录 token；支持「上传 Excel」与「使用已截止赛事的有效报名」两种生成方式。H5 强制公众号网页授权（`snsapi_base` 静默授权，迁移 0021 记录 `drawn_openid` / `drawn_unionid`）：未授权查询/抽签返回 40101，`lottery.auth_mode=open` 仅 dev 可用；需配置公众号网页授权域名与 `MP_verify_*.txt` 根路径校验文件。短信模板 CODE 按赛事在后台「赛事抽签 → 设置」填写（每个赛事单独提审，见 API 文档 7.2.7）；配了 `end_at` 却缺模板或 `public_base_url` 时，抽签定时任务每小时打一条 `lottery.sms_config_missing` 告警。
- 复制 `.env.example` 为 `.env` 用于本地开发（`.env` 不入库）；`APP_ENV=dev` 配合缺省支付材料即可走 mock。

## Directory Structure

```
/
├── .env.example            # 密钥/微信账户环境变量模板（.env 不入库）
├── config.yaml             # 非敏感运行配置（viper 读取；生产挂载独立文件）
├── cmd/
│   ├── dance-elite/        # 服务入口：main.go 配置与日志，run.go 依赖装配（composition root）
├── internal/
│   ├── router/             # Gin 路由注册 + handler（可 httptest 直接测）
│   ├── service/            # 业务逻辑层（依赖注入 store，可注入 fake 测试）
│   ├── store/              # 数据访问层（SQLite：db.go 连接池 / migrate.go 迁移 / tx.go 事务）
│   ├── model/              # 数据模型与 DTO（request / response）
│   ├── web/                # 前端构建产物 embed（dist/ 由 dance-admin 的 pnpm build 自动同步，不入库）
│   ├── configs/            # 配置加载（config.yaml + .env/环境变量，派生与启动自检）
│   ├── lotteryimport/      # 抽签 Excel 导入（表头定位、组别/舞种解析、分组）
│   ├── middleware/         # Gin 中间件（RequestID / AccessLog / Recovery）
│   ├── pkg/httpx/          # 统一响应包装 + 全局错误码 + HandleErrors
│   ├── pkg/logger/         # zap 日志封装
│   └── server/             # http.Server 封装（context 驱动优雅关闭，与框架解耦）
├── dance-admin/            # 后台管理端 + 音频审核 / 抽签 H5 前端（Ant Design Pro / React，独立前端工程）
├── miniprogram-ts/         # 小程序工程模板（Annil + TypeScript + MobX，独立 pnpm 工程，无 tabBar）
├── scripts/                # Dockerfile、build/push 脚本
└── data/                   # SQLite 数据文件与抽签 JSON（不入库）
```

依赖方向：`cmd → router → service → store → model`。`internal/` 包之间只允许上层依赖下层，禁止反向。

## API Conventions（以 docs/API接口设计.md 为准）

- 基础路径：小程序端 `/api/v1`；后台 `/api/v1/admin`（含 `/api/v1/admin/lottery/sessions` 赛事抽签管理）；音频审核 / 抽签 H5 `/h5`
- 字段命名 **snake_case**；时间 ISO 8601 本地时间（`2027-01-01T10:00:00+08:00`）；金额单位**分**（整数）
- 枚举值一律英文小写蛇形（`classical`/`folk`），中文仅管理端展示层转换
- 统一响应包装：`{"code": 0, "message": "success", "data": {}}`
- 错误码：0 成功；40001 参数错；40101 未登录；40102 账号不存在（后台登录）；40103 密码错误（后台登录）；40104 账号已锁定（后台登录）；40301 无权限；40302 账号已停用（后台登录）；40401 不存在；40901 业务冲突；42901 限流；50001 服务器错误；报名域 41001–41015（证件号格式、年龄、重复报名、名额已满、非报名期、资料截止/状态只读、候补重复/不可取消/状态不允许、退款接口失败/不满足退款条件等）
- 分页：query `page`（默认 1）/ `page_size`（默认 20，最大 100）；响应 `{"list": [], "total": 0, "page": 1, "page_size": 20}`
- 认证：小程序端与后台均为 `Authorization: Bearer <JWT>`；音频审核 / 抽签 H5 用 URL 内不可枚举 token（重新生成后旧链接立即失效）
- 后台 JWT payload 含 `admin_id`、`role`（super_admin / admin / cs）

## Data & Domain Rules（以 docs/ 为准，改动前先读）

- **选手唯一标识是系统生成的 `player_no`**（8 位字母数字），证件号不是主键
- **证件号不可逆哈希存储**（HMAC-SHA256 + 服务端密钥，不存明文），比对时重算哈希
- 手机号明文存储
- 积分/奖金规则挂在**赛事（events）**上，不挂赛季
- 机构归属**报名单（registrations）**，选手不同场次可代表不同机构
- 组别配置粒度 = 赛事 × 组别 × 舞种（`event_groups`），名额按此粒度
- **榜单用预计算快照表**（`player_points` / `institution_points`），成绩发布/纠错时重算，小程序端只读快照
- 资料字段直接挂在报名单上（证件照 png/jpg ≤10MB、音频 mp3 ≤100MB ≤4 分钟、节目名等），无审核流程
- 音频审核页：每赛事一个免登录 H5，按 `audio_review_token` 访问
- 舞种仅古典舞（`classical`）和民族民间舞（`folk`）；年龄组 U11/U13/U15 按出生年自动判定
- 支付：提交报名即创建订单并拉起微信支付；关闭/返回则订单取消消失但留档；小程序端无自助退款，需客服登记 + 管理员后台人工退款
- 赛事状态按时间线自动流转（进程内单调度器，`scheduler.status_tick_seconds` 默认每 60s，启动先跑一轮）：`reg_end_at` → reg_closed、`start_at` → ongoing、比赛日期（event_date）与 start_at 中较晚一天的次日 00:00 → finished；只前进不回退，未发布赛事不自动发布；待支付订单 `scheduler.order_expire_minutes`（默认 15 分钟）超时（先查单补结账，确认未支付才取消，`cancel_reason=system`）；退款工单 `processing`/`approved` 超过 `scheduler.refund_watchdog_minutes`（默认 10 分钟）无回调时由看门狗查微信退款单（mock 网关下跳过）；赛事 `finished` 超过 `scheduler.material_cleanup_delay_hours`（默认 72h）后由清理任务删除 `uploads/{event_id}/`、媒体路径置 NULL（保留文本与头像），并写 `events.materials_cleaned_at` 保证幂等
- 一人同一赛事限报 1 个组别、可报多个舞种；不支持批量代报

## Backend Rules (Go)

- Handler 保持 thin：参数校验（binding + validator）→ 调用 service → 返回统一响应包装。
- 业务逻辑放 `internal/service/`，数据访问放 `internal/store/`；router/service/store 全部通过构造函数注入依赖，便于 httptest 与 fake 测试（参考 `internal/pkg/httpx/httpx_test.go`、`internal/store/migrate_test.go` 模式）。
- 所有需要取消/超时控制的工作必须接受 `context.Context`；`server.Run` 用 ctx 驱动优雅关闭。
- 错误用 `fmt.Errorf("...: %w", err)` 包装；用户可见错误信息清晰，细节用 zap 记录。业务代码不 panic。
- 日志遵循 `docs/日志规范.md`：一次请求一行（`http.access`），错误经 `httpx.HandleErrors` 注入请求字段随访问日志输出；业务状态变更用 `logger.Event`（事务提交后），异常用 `WarnEvent`/`ErrorEvent`；请求内优先 `logger.Add` 注入字段，不逐函数打日志。
- 使用 `gofmt`；代码注释与标识符用英文，用户可见文案可用中文。

## Development Mode（文件拆分与提交）

新增功能时按"单一职责、小文件"落地，避免一个文件同时承担流程、校验、映射与解析：

- 一个文件只做一件事。流程编排（`xxx_service.go`）、输入校验（`xxx_validation.go`）、对外快照映射（`xxx_snapshot.go`）、HTTP 表单解析（`xxx_form.go`）分文件存放。
- 文件保持简短（经验值 ≤250 行）；超出时按职责拆分，而不是继续堆函数。包内共享的小工具（如路径映射、图片编码）单独成文件。
- Handler 只做：解析参数 → 调 service → 返回统一响应；multipart/query 等解析细节抽到独立文件。
- 测试同样拆分：`xxx_test.go` 放用例，共享夹具与文件构造放 `xxx_testhelpers_test.go`；按被测关注点分多个测试文件（流程 / 校验 / 快照）。
- 测试辅助函数以 `test`/`must` 前缀命名，避免与生产代码符号（如 `strPtr`）冲突。

提交与验证：

- 每个任务按层拆成逻辑提交：底层工具/存储 → model/store → service → router/配置装配 → docs；每个提交都能独立编译并通过测试。
- 提交前依次执行 `gofmt -w .`、`go vet ./...`、`go test ./... -count=1`；不把失败或半成品提交进历史。
- 文档（`docs/`、`CLAUDE.md`）与代码在同一次开发中更新，不滞后于实现。

## Frontend Rules (React / TypeScript)

- TypeScript strict，不用 `any`；函数组件 + hooks。
- 后台管理端与 H5 使用 React（工程在 `dance-admin/`，Ant Design Pro / Umi Max，非 Vite）；在 `dance-admin/` 执行 `pnpm build` 时由 build 脚本自动同步产物到 `internal/web/dist/`，再由 `internal/web` 用 `//go:embed all:dist` 嵌入。后端在根路径托管 SPA：`/api`、`/h5`、`/static` 未命中返回统一 JSON 404，页面导航（含 `/audio-review/{token}`）回退 `index.html`。`internal/web/dist/` 不入库，只保留 `.gitkeep`。
- 请求封装统一处理响应包装（`code`/`message`/`data`）、Bearer token 与错误码提示；分页遵循统一分页结构。
- 不在前端存放业务规则副本（年龄判定、名额校验等以服务端为准）。

## Forbidden

- 不绕过 `service` 层在 handler 里直接写数据访问逻辑；不绕过 `store` 层拼 SQL。
- 不存储证件号明文、不把 JWT secret / 微信支付密钥等提交入库（密钥只经环境变量注入，`.env` 与 `data/` 不入库）。
- 不手改前端构建生成的产物（改 `dance-admin/` 源码后重新构建）。
- 不做旧 JSON 数据迁移（docs 决策 #10），`data/` 下旧数据仅作历史参考。
- 不新增与已锁定技术栈重复的主要依赖（不使用 echo/chi、不引入 ORM/查询构建器；数据访问保持 `database/sql` + 手写 SQL）。

## Current State Notes

- v1 榜单（JSON 文件存储、原生 JS 音频页）代码已全部下线（2026-11-10），代码库为全新起点；原 `web/` 目录已删除，音频审核 H5 页以 React 形式落入 `dance-admin/src/pages/audio-review/`（路由 `/audio-review/:token`，数据接口 `GET /h5/audio-review/{token}`）。
- 赛事抽签（2026-11-23 合并进系统并改为数据库存储）：后台「赛事管理 → 赛事抽签」页（`dance-admin/src/pages/event/lottery/`，路由 `/event/lottery`）支持两种生成方式——上传报名 Excel 解析分组（可不关联赛事，用自定义抽签名称；关联赛事时同一赛事只能一场），或选择一个报名已结束的赛事读取其有效报名自动分组（必须关联赛事）；生成免登录链接，可导出 xlsx（姓名/身份证号/抽签信息/抽签微信标识），并提供「抽签记录」抽屉查看抽签微信与匹配的小程序账号；列表支持停用/启用（`lottery_sessions.disabled`，迁移 0026：停用后 H5 停止查询/抽签、定时任务跳过）与删除（连带分组/选手/结果）。H5 页面在 `dance-admin/src/pages/lottery/`（路由 `/lottery/:token`），接口见 API 文档 7.2/7.3。数据存 `lottery_sessions` / `lottery_groups` / `lottery_players`；证件号只存 HMAC，Excel 来源另存 AES-GCM 密文（导出解密），赛事报名来源仅哈希（导出身份证号标注「报名库无明文」）。H5 强制公众号网页授权（2026-11-25 起 `snsapi_base`，现改为 `snsapi_userinfo`，可读取昵称/头像），抽签记录 `drawn_openid` / `drawn_unionid` / `drawn_nickname` / `drawn_avatar_url`；抽签只填姓名+证件号（多舞种由服务端返回 choose_genre 弹窗选择），查询只填证件号返回全部记录；结果可生成 Canvas 图片长按保存，并按 token 在 localStorage 记住证件号，再次打开提示上次抽签时间。
- 抽签时间窗口与短信：session 含 `start_at`/`end_at`/`remind_before_minutes`/`sms_*_template`；未到开始时间禁止抽签，截止后未抽选手由 `LotterySweeper`（定时任务）自动分配；截止前提醒、截止后自动分配结果通过阿里云短信通知。实现集中在 `internal/service/lottery_{service,schedule,notify,sweeper,admin,admin_export}.go`、`internal/router/{lottery,admin_lottery}.go`、`internal/store/lottery_store.go` 与 `internal/pkg/sms/`。旧 JSON 抽签数据不做迁移（`data/lottery/` 仅作历史参考）。
- 独立音频核对批次（迁移 0025，2026-12-01）：线下收集音频、不建赛事时，后台「赛事管理 → 音频核对」页（`dance-admin/src/pages/event/audio-review/`，路由 `/event/audio-review`）新建批次后批量上传 mp3，按 `组别-编号-姓名-节目名.mp3` 解析入库，生成与赛事音频审核同格式的免登录链接。数据存 `audio_review_sessions` / `audio_review_items`，文件在 `uploads/audio-review/{session_id}/`；H5 接口 `GET /h5/audio-review/{token}` 先查批次再回退 `events.audio_review_token`，批次来源额外返回 `original_filename`。实现见 `internal/service/audio_review_session_*.go`、`internal/router/admin_audio_review.go`、`internal/store/audio_review_session_store.go`、`internal/pkg/storage/audio_review.go`。API 见文档 10.8。
- 现有基础：SQLite 数据层（`store/db.go` WAL 单连接池、`migrate.go` 版本化迁移、`tx.go` 事务）、`pkg/httpx` 统一响应与错误码、`middleware`（RequestID/AccessLog/Recovery）、`server` 优雅关闭。测试基线：`go test ./...` 全绿。
- 小程序工程模板位于 `miniprogram-ts/`（Annil + TypeScript + MobX）：TypeScript 由微信开发者工具的 `useCompilerPlugins` 编译，`pnpm typecheck` 做类型检查；已含统一请求层、登录态 store、全局注入，以及缓存、分页列表（下拉刷新/上拉加载）、格式化、上传/图片工具与示例页面/组件。后续小程序页面在此基础上新增。
- 业务代码（model/service/各端 handler）已完成报名/支付/退款/候补/资料/后台查询/榜单全链路：T1–T19、T32、T34、T35 与 T28–T31（S4 榜单模块）均已完成；管理端 22 页主体完成（T22–T27），小程序主链路与排行榜完成（T18–T21、S4-3）。逐项差异见 `docs/文档与实现差异清单.md`，后续顺序见 `docs/后续开发计划.md`。S5（2026-11-24）已完成：媒体归档 zip、赛后媒体清理、公开内容读取、公众号二维码图片上传、订单/候补/催收导出；小程序规则/公众号/公告改读 `/api/v1/contents/{key}`。模型以 `docs/优舞盟报名功能/数据库表结构设计.md` v3 为准；数据访问为 `database/sql` 手写 SQL，不是 GORM。
