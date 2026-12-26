# 国家挑战赛实施计划

**目标**：落实同日 national-challenge-design.md，首期草稿不发布。**架构**：Gin + GORM 独立期数、锁定期数行后在同一事务同步模拟结算，不引入悬挂比赛；Vue 管理端，Godot 客户端。

## 固定协议（以 server/internal/game/nation_types.go 为准）
时间为 Unix 毫秒，难度1..5，列表用数组，空奖励允许。阵容按比赛引擎位置顺序，formation 为阵型名称。状态 draft/scheduled/active/ended/settled。后台 GET /admin/api/nations → {seasons: NationSeason[]}，PUT /admin/api/nations 请求 {action:"save"|"publish"|"withdraw"|"end",season:NationSeason} 返回 NationSeason；新建 id=revision=0，状态由后端派生。GET /admin/api/nations/records?season=1 → NationHistory。严格请求不缺字段。玩家 GET /v1/nations → NationState，season 为 null 表示未开放。POST /v1/nations/buy 和 /v1/nations/play 均带 Idempotency-Key，body {season:1,difficulty:1} 购买 difficulty=0，返回 NationResult。GET /v1/nations/history?season=1 → NationHistory，season=0 最近一期非草稿。GET /v1/nations/replay?id=1 返回 match.Report。历史仅本人战绩、公开排名。后台记录含所有玩家与发奖。错误沿用现有 fail/adminFail。

## 分工与验收
- [ ] 球员：server/internal/game/nation_japan.go 先测重复安装与七种技能，再实现 `installJapan(tx *gorm.DB)(string,[]uint64,error)` 返回阵型、位置顺序版本号，使用独立新增版本，不修改旧资产。核对技能实际生效。
- [ ] 比赛：server/internal/game/nation_match.go 测满级、增幅、回放后实现 `buildNation(tx *gorm.DB, s NationSeason, difficulty int)(NationTeam,error)`、`simulateNation(tx *gorm.DB, owner uint64, team NationTeam, seed int64)(match.Report,error)`，复用现有球队生成和模拟。NationTeam 内部字段 Squad [7]match.Player 对外隐藏。
- [ ] 配置：server/internal/game/nation_config.go 测重叠、版本冲突、禁金币、撤回；实现 `migrateNations(db *gorm.DB)error`（调用 installJapan、migrateNationPlay）、`(*Service).Nations()([]NationSeason,error)`、`(*Service).SaveNation(action string, s NationSeason)(NationSeason,error)`、`lockNation(tx *gorm.DB,id uint64,now int64)(NationSeason,error)` id=0 当前期，无则 ErrNotFound；`nationTeams(tx *gorm.DB,s NationSeason)([]NationTeam,error)` 返回冻结五档；`dueNations(db *gorm.DB,now int64)([]uint64,error)`、`markNationSettled(tx *gorm.DB,id uint64)error`。
- [ ] 交易与结算：server/internal/game/nation_play.go 测重复键、跨日、首胜、排行排序、重复结算；实现 `migrateNationPlay(db *gorm.DB)error`、Service 方法 `Nation(owner uint64)(NationState,error)`、`NationAction(owner uint64,key,action string,id uint64,difficulty int)(NationResult,error)`、`NationHistory(owner,id uint64)(NationHistory,error)` owner=0 为管理端、`NationReplay(owner,id uint64)(match.Report,error)`、`SettleNations()error`。先锁期数再锁账号，同期截止无在途结算。邮件复用附件。钱包来源 nation。
- [ ] 后台 admin/src/views/NationsPage.vue 和 App.vue：期数编辑与校验、发布控制、排行战绩。`npm test`、`npm run build -- --outDir dist-check-nations` 全通过。
- [ ] 客户端 client/nations.gd、competitions.gd：入口、预览、购买、挑战回放、记录榜单和重试。`Godot --headless --path client --script res://tests/nations.gd` 零失败。
- [ ] 集成 server/internal/api/nations.go、api.go、admin.go、game/models.go、cmd/football/main.go：鉴权、定时结算、迁移、实际 API 测试。`go test -count=1 -timeout 12m ./...`、`go vet ./...`，隔离旧库验证。不提交、不部署。
