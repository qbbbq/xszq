# 联网账号与卡片背包实施计划

> **执行技能：** 使用 `subagent-driven-development` 或 `executing-plans`，按测试驱动方式实施。

**目标：** 两个独立账号能注册、登录、读取球队，服务端依据账号操作卡片，重试不能多扣资产。

**架构：** `server/internal/game` 在 GORM 事务中复用 `internal/cards`；`server/internal/api` 只接受身份凭据、实例 ID 和操作意图。MySQL 连接与迁移分开；仅本机演示和测试允许 SQLite。此单元不含比赛和客户端。

**技术栈：** Go、Gin、GORM、MySQL 8.4、gormlite、bcrypt。工作目录 `server`，沿用卡片规则计划的 Go 路径，当前目录不是 Git 仓库。

---

### 1. 账号与首发

- [x] `internal/game/account_test.go` 用临时库测试 `Register` 和 `Login`，断言重复账号失败、密码不可明文、重登不重复发放、七名绿卡位置为 1/2/3/1。`go test ./internal/game` 首次应缺少类型定义。
- [x] `internal/game/models.go`、`account.go` 定义账号、会话、球星版本、球员、卡片、流水；唯一账号，令牌只存摘要；注册时事务创建俱乐部和首发，开发资产明确开关。`go test ./internal/game -count=1` 验证。

### 2. 资产写入

- [x] `internal/game/actions_test.go` 验证同键同参数等结果、同键异参冲突、跨账号拒绝与失败回滚。运行 `go test ./internal/game` 确认尚无操作入口。
- [x] `internal/game/actions.go` 锁当前账号，按 `(owner,requestID)` 重放记录，读取归属内实例，调用 `cards.CanEquip`、`cards.Enhance`，提交扣卡、用膜、分解金币和操作日志。`go test -count=1 ./internal/game`。

### 3. 连接、接口与实际验证

- [x] `internal/api/api_test.go`、`cmd/football/main_test.go` 测试真实 HTTP 注册与登录流程、无凭据拒绝、配置缺失拒绝。`go test ./...` 验证缺少实现。
- [x] `internal/api/api.go`、`cmd/football/main.go`：绑定本机、限制请求大小、统一错误、拒绝自报归属；显式 `-demo` 使用本机库，MySQL 默认校验 TLS 且不自动建表。`server/.env.example` 仅提供配置键。
- [x] `go mod tidy`、`go test -count=1 ./...`、`go vet ./...`、`go build ./...`。在 `server/README.md` 记录调用示例、配置、开发模式边界。不得连接用户远程库或将 SQLite 测试宣称为 MySQL 验证。

实测：本地演示进程注册、登录、读取球队、同键两次提交强化，结果均为 +2；复查 7 名首发、12 张剩余卡、10 张膜。已关闭验证进程。未连接远程数据库。
