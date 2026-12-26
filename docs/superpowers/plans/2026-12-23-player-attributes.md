# 十五项属性与比赛实施计划

按已确认的 `../specs/2026-12-23-player-attributes-design.md` 分包实施，Go、GORM、Godot 4.5、Vue。非 Git，分任务代理执行，测试全部使用临时数据库。先建立独立数值包，再并行开发数据与模拟，冻结接口后接入界面。

## 验收记录

第 1～6 项均已实施。隔离库验证 926 个基础版本及 1 个扩展版本，旧序五维守恒；复核间接任意球二触及失败后重登续结算均通过。Go 全量与 vet 通过，后台 21 个文件 172 项通过并已构建。Godot 实机 `TestGodotAttributes` 13.00 秒，`TestGodot` 全组 264.254 秒通过。截图 `docs/club-attributes-{player,tactics,replay}.png`。

300 场固定种子复测：同强组场均 3.28 球，三倍属性差强队两侧均全胜且弱队零进球，不能推断实际球队的普遍胜率。见 `docs/attributes-balance.md`。未对真实存档执行升级。

## 契约与测试顺序（原计划）

- [ ] 1. `server/internal/attributes/values.go`、`values_test.go`：命名字段、按旧序求平均、差异化分配、独立取整。先断言 `Split([5]int{150,74,125,138,24},"FW","速度").Summary()==[5]int{150,74,125,138,24}`，验证速度型样例和射门 332、零值和边界。`go -C server test ./internal/attributes`。
- [ ] 2. `server/internal/game/{models,account,stats,exchange,shop,fixture_snapshot}.go`、`server/internal/api`：测试临时库完整目录守恒、编辑重启、历史与抵抗率隔离；落库并在版本、实例、装备、商品、阵型及管理接口接入，输出 `docs/attributes-api.md`。`go -C server test -count=1 ./internal/game ./internal/api`。
- [ ] 3. `server/internal/match/{match,attributes,simulation,ball,finishing,restarts}.go` 与专项：先测 `P(2,1)=16/17`、四体能锚点、同种子与老快照；按规格实现亚秒动作、独立球路、四次方对抗、动作限制、角度/球速/扑救两次判定及六种定位球，兼容技能和旧事件。`go -C server test -count=1 ./internal/match`。提供 `docs/match-attributes.md`。
- [ ] 4. `server/internal/game/{competition,fixture_snapshot,formation_match}.go` 和战术 API：先测主罚人不可用时轮换、旧比赛重放和隐藏字段不外发，接通新赛制与快照。`go -C server test -count=1 ./...`、`go -C server vet ./...`。
- [ ] 5. `admin/src` 与 `client/{roster,player_hover,album,lineup,exchange,tactics}.gd`、比赛播放器。先测编辑后综合联动、主罚人保存、回放落点一致；再接入，保持卡面和原资料。`npm --prefix admin --offline test`、`npm --prefix admin --offline run build`、Godot 图形离线专项。
- [ ] 6. `server/cmd/football`、`client/tests`、`server/internal/match`：固定种子跑同强/强弱对照，统计射正、进球、扑救、传准、抢断、犯规和重启。指定临时工具链 `GODOT_BIN` 运行 `go -C server test -count=1 -run TestGodot ./cmd/football`。核对图形、快照、迁移报告并记录可复现结果。真实存档另行确认。
