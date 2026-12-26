# 金币、点券钱包与后台调账实施计划

> 执行方式：superpowers:subagent-driven-development。项目不是 Git 仓库，直接在 `E:\item\热血球球2` 分工修改；不提交 Git，不操作用户存档或进程。

**目标：** 玩家可查看点券、金币余额和流水；后台可按账号发放或扣减并留下不可修改的明细。

**架构：** `game_accounts` 保存余额，`game_wallet_entries` 只追加；后台调账与分解金币在同一事务更新余额并写流水。Go `/v1/wallet` 供玩家读取，`/admin/api/wallets` 提供列表、明细和调账；Vue 后台增加钱包管理页；Godot 主城资源区增加点券与钱包窗口。

**技术栈：** Go 1.26 / Gin / GORM / SQLite 演示与 MySQL 迁移兼容；Vue 3 + TypeScript + Element Plus + Vitest；Godot 4.5.1 / GDScript。设计见 `docs/superpowers/specs/2026-12-21-wallet-currencies-design.md`。

## 任务 1：服务端钱包账本、迁移、玩家及后台接口

**文件：** 修改 `server/internal/game/models.go`、`account.go`、`actions.go`、`unified_catalog.go`；创建 `server/internal/game/wallet.go`、`wallet_test.go`、`server/internal/api/wallet.go`、`wallet_test.go`；按需调整 `server/internal/api/api.go`、`admin.go`、`admin_auth.go` 和相关测试。

接口与数据必须遵循设计规范：`wallet_entries` 追加明细、`request_key` 幂等唯一、`opening|dismantle|admin_grant|admin_deduct` 来源、`coins|vouchers` 货币；`GET /v1/wallet` 和 `/admin/api/wallets` 等字段名见规范。管理员操作人为登录配置中的用户名（`adminAuth` 会话需取得该名字），机器人不进列表、不可调账。

**步骤：**

- [x] 新建 `wallet_test.go` 先写失败测试：旧库加 `vouchers` 列和期初明细（迁移两次不重复）、新账号点券 0、发放／扣减前后余额、负余额拒绝、原因与数量校验、同键同请求重放、同键不同请求冲突、并发不丢账、分解成功写对应流水且不重复、失败分解不写、机器人排除、`Snapshot.Wallet.Vouchers`。
- [x] 先运行 `go -C server test -count=1 ./internal/game -run Wallet` 验证旧版失败。
- [x] 实现模型、迁移、余额原子更新、明细追加与玩家分解入账。注意 `UpgradeUnifiedCatalogChecked` 内部的资产保持断言：钱包表迁移放在 `Migrate` 的正常迁移路径，不能改变该升级函数前后原始资产快照；空库 `createMissingGameTables` 包含新表。`migrate` 的 SQLite 分支须在同一写锁事务中完成钱包迁移；MySQL 复用迁移入口。
- [x] 实现 `game.Wallet` 查询和 `AdminAdjustWallet`、后台列表／明细服务；HTTP 层实现 `GET /v1/wallet`、`GET /admin/api/wallets`、`GET /admin/api/wallets/:id/ledger`、`POST /admin/api/wallets/:id/adjust`。严格 JSON 字段与幂等键；余额不足返回 409 可辨识错误；`adminFail` 对应中文提示；`/v1/team` 添加 `wallet.vouchers`，`films` 不变。
- [x] 在 `api/wallet_test.go` 用临时 SQLite 实测鉴权、自己流水隔离、发放／扣减、无效请求、幂等冲突、余额不足、机器人排除、缓存响应头。先写测试看失败，实现后全部通过。
- [x] 运行 `gofmt -w` 相关 Go 文件，`go -C server test -count=1 -cover ./...`、`go -C server vet ./...`，汇报结果与剩余风险。

## 任务 2：管理后台钱包管理

**依赖：** 任务 1 的接口字段固定；可以先按契约实现组件和测试，再联调临时后端。

**文件：** 修改 `admin/src/App.vue`、`admin/src/api.ts`、`admin/src/types.ts`；创建 `admin/src/views/WalletsPage.vue`、`WalletsPage.test.ts`；按需修正 `admin/src/style.css` 与测试 fixtures。

**步骤：**

- [x] 先写 Vitest：侧栏「钱包管理」可切换、账号列表和余额显示、搜索重置分页、调账弹窗正整数／必填原因／扣减超额校验、确认防重复提交及同一请求重试、成功后刷新列表与明细、金币／点券和收入／支出筛选与分页、失败提示。
- [x] 运行 `npm test -- --run src/views/WalletsPage.test.ts` 确认旧版失败（无该页或菜单）。
- [x] 实现钱包列表、调账弹窗、明细抽屉和菜单入口；沿用现有管理后台视觉、表格内部滚动和严格类型；Token 仍只存内存，刷新重新登录。菜单切换有未保存调账时不要静默丢输入。请求地址、幂等键头、字段与任务 1 完全一致；展示真实数据，不写死。
- [x] 运行 `npm test -- --run` 与 `npm run build`，复制最终构建产物到 `admin/dist` 时遵循现有构建流程，并汇报截图所需启动方式或测试结果。

## 任务 3：Godot 点券余额、顶部钱包入口与窗口

**依赖：** 任务 1 的接口字段固定。只改 `client/` 的客户端部分。

**文件：** 新增 `client/wallet.gd`、`client/assets/voucher.svg`（原创票券色彩适配黑银/浅金，不碰现有图鉴图标）、`client/tests/wallet.gd`；修改 `client/home.gd`、`client/main.gd`、`client/network.gd`（如已有 `send` 可复用则不扩展）、相关客户端离线测试与 `client/README.md` 由主控整合。

**步骤：**

- [x] 先写 `client/tests/wallet.gd` 并运行 `& $env:GODOT_BIN --headless --path client --script res://tests/wallet.gd` 验证失败：检查 `HomeCoins` 和 `HomeVouchers` 数值、点券资产、点击金币或点券打开 `WalletWindow`、`GET /v1/wallet` 只调用当前币种与筛选、分页参数、空记录、失败提示与重试、关闭回原页并保留阵容/主城状态。
- [x] 实现主城顶部资源区新布局：保留原主城外观、建筑热区、保护膜与球员卡，新增点券图标和余额；金币与点券可点击打开钱包，旧的点击区域不要互相遮挡。遵循 `widescreen.gd` 六种尺寸和 `flow.gd` 的 `check_home()` 标签约定，必要时更新所需断言但保留原行为。
- [x] 实现 `WalletWindow` 黑银/浅金窗口：双余额、金币/点券切换、全部/收入/支出、每页 10 条、空/加载/失败重试、银色圆关闭键；打开和切换读取真实接口并更新 `app.team.wallet`，关闭不重建主城或改变选中状态。数字使用整数处理；金额变化颜色用浅金和银灰。
- [x] 通过 Godot 导入、离线钱包／主城测试，不启动真实服务或写 8080。

## 任务 4：审查、隔离联调与交付

- [x] 任务 1 规格审查与代码质量审查；任务 2、3 分别审查。
- [x] 用临时 SQLite + `go test -run TestGodotFlow` 扩展或新增 wallet 流程：注册临时账号、后台发放金币和点券、Godot 点同步或重开钱包后余额与明细更新、后台扣减后对应更新、超扣被拒绝且无变化。不得读改 `server/football-demo.db`；测试端口非 8080/18080。
- [x] Playwright 对临时 Go 服务的管理后台实际截图（列表、调账、明细）、Godot 实际截图（主城点券、钱包窗口），统一归档 `docs/`。
- [x] 更新 `server/README.md`、`admin/README.md`、`client/README.md` 与计划勾选；运行全量 Go 测试、后台 build/test、Godot 离线回归和隔离联调，汇报实际证据。若需重建 `football.exe`，先确认没有运行进程，备份用户存档后才能升级，未经明确许可不改运行中的服务或原库。

## 执行结果（2026-12-21）

- **服务端：** 完成金币/点券余额、只追加流水、旧库期初迁移、分解入账、玩家查询、后台列表/明细/发放/扣减与幂等。独立审查发现离线统一升级未执行钱包迁移（B1），已把 `migrateWallet` 纳入 `UpgradeUnifiedCatalogChecked` 同一 SQLite 写锁事务；旧账号离线演练后再次 `Migrate` 无增量，失败回滚不留下钱包结构或期初流水。审查再发现 SQLite 将 `varbinary(128)` 按 NUMERIC 亲和归一化数字型幂等键，已统一编码为 `idem:` 前缀并扩为 `varbinary(133)`，补数字形态键、UTF-8 128 字节边界、跨账号冲突和 MySQL INSERT DryRun 测试。`catalogAssetState` 不再排除 `vouchers`；管理员配置名非法时管理功能关闭。曾由修复前版本标为 unified 但缺钱包结构的旧库，正常启动/`Migrate` 可补齐，不能再次离线 `-catalog upgrade`。
- **管理后台：** 新增「钱包管理」菜单、列表/搜索/分页、调账弹窗（校验、预览、防重复、失败重试复用键、表单变更换键）、只读流水抽屉（币种/类型筛选、分页）及未提交离开确认。实际浏览器联调中调账弹窗成功发放 50 点券（280 → 330），列表刷新、明细出现第 4 条记录；操作人列完整显示。抽屉宽度调整为 940px 解决操作人截断。Vitest 14 个文件、122 项通过，`npm run build` 成功。
- **Godot 客户端：** 主城新增金币/点券胶囊、自适应 5～10 位字号、完整 tooltip 和原创票券图标；点击打开 `WalletWindow`，支持双余额、币种和收支筛选、每页 10 条、本地时间、正负金额、来源标签、加载/空/失败重试、分页、乱序保护与关闭后迟到响应忽略。修正了审查指出的主城余额截断、最大单笔金额截断和失败页残留旧统计；同步刷新主城标签时同样更新字号和 tooltip。补齐 `flow.gd` 离线图鉴夹具版本 1000869。`wallet.gd`、`flow.gd`、`buttons.gd`、`album_book.gd`、`music.gd` 和窗口化 `widescreen.gd` 均通过。
- **隔离联调与截图：** `TestGodotFlow/wallet` 用临时 SQLite、随机非 8080 端口、真实管理员 HTTP 接口和 Godot 真实鼠标完成发放金币 1250/点券 320、同步、筛选、扣减金币 200/点券 40、超扣 999999 返回 409 且无流水、重登保持；结束后完整快照仅金币 +1050、点券 +280，保护膜、球员、卡片、装备、阵容和日志不变。图形模式生成 [主城金币与点券](../../club-wallet-home.png)、[点券钱包](../../club-wallet-vouchers.png)、[金币钱包](../../club-wallet-coins.png)。独立浏览器夹具生成 [钱包列表](../../admin-wallet-list.png)、[调账弹窗](../../admin-wallet-adjust.png)、[流水明细](../../admin-wallet-ledger.png)，均来自临时库。
- **最终验证命令：** `go -C server vet ./...` 无输出；`go test -count=1 ./...` 六个包全部通过（game 88.259s、api 12.477s、cmd/football 7.672s 等）。设置 `GODOT_BIN` 与 `CLUB_SHOTS=$pwd\docs` 后完整图形 `go -C server test -count=1 -run TestGodotFlow -v ./cmd/football` 七个子场景（normal、lineup-a、tactics、preview、hover、web-album、wallet）全部通过（209.60s）。Godot 离线 `wallet.gd`、`flow.gd`、`buttons.gd`、`album_book.gd`、`preview.gd`、`hover.gd`、`music.gd` 及窗口化 `widescreen.gd` 全部通过。后台 `npm test -- --run` 14 文件 122 项通过，`npm run build` 成功。
- **边界与未验证项：** 未连接或实测远程 MySQL；未重建、覆盖或升级 `server/football.exe` 和用户 `server/football-demo.db`，真实库升级仍需停服、备份并获授权。后台没有多角色权限或通用操作审计，仅适合本机管理员。调账弹窗的本地余额拦截基于打开时的列表快照；若其他操作已改变余额，按后台说明刷新列表/明细后再提交，服务端始终以事务内余额为准。
