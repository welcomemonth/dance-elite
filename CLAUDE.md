# CLAUDE.md

This file provides guidance to Claude Code when working with code in this repository.

## Project

**优舞盟（dance-elite）** — 少儿中国舞赛事系统：微信小程序端（报名/支付/资料上传/榜单）、PC 后台管理端、免登录音频审核 H5。

配套设计文档（在 `docs/` 下，改动涉及业务规则时必须先读）：
- `docs/系统API.md` — 接口规范、错误码、三类端（小程序 `/api/v1`、后台 `/api/v1/admin`、H5 `/h5`）
- `docs/系统数据库表结构.md` — ER 关系与设计决策（先读第 0 节）
- `docs/日志规范.md` — 日志字段字典、错误分级、业务事件与脱敏规则（新增日志前必读）
- `docs/小程序/优舞盟小程序页面与功能设计.md` —
- `docs/后台/优舞盟后台管理页面与功能设计.md`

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

# 生成 dev 全量测试数据（仅 APP_ENV=dev；每次清空业务数据，保留管理员/用户/settings）
go run ./cmd/devseed

# Build frontend (pnpm build 自动同步到 internal/web/dist；本地开发用 pnpm dev 可跳过)
cd dance-admin && pnpm build

# Build & test
go build ./...
go test ./...
go vet ./...
gofmt -w .

# Docker 打包推送（Aliyun）
bash scripts/build.sh && bash scripts/push-aliyun.sh
```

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

