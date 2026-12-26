# 分版本技能系统实施计划

> 沿用整体设计第 2、4、6 节及已确认的逐球星完善顺序，采用子代理分工，工作区无 Git。

**目标：** 先把技能判定、战报、技能详情和球场特效连通，按版本替换通用规则。用 201 的「重甲骑兵」验证，保留射门判定 +20、冷却 300 比赛秒作为测试值，不推定原版数值。

**结构：** 服务端按版本取 `skill_rule`，阵容与战报共用 `id, trigger, bonus, cooldown, effect, dedicated`。`trigger` 为 shot/pass/dribble/intercept/save，本期只改一次动作判定，成功时记录并开始个人冷却（射门在射出时记录）。未配置的版本保留位置通用规则。战报 `events[].skill` 仍为实际发动的技能名。客户端按战报事件和动作时钟绘制，不通过球星姓名决定技能，不改赛果。战报缺少规则时沿用基础光效。技能仅使用原创光效和球路。

**技术：** Go、Godot 4.5.1、SQLite 隔离联调。

---

- [x] 服务端：在 `server/internal/match` 和 `server/internal/game` 用模拟及快照测试确认旧逻辑缺少版本规则；实现按动作取值、各自冷却、同版传递、测试不同加成及冷却。`go -C server test -count=1 ./internal/...` 通过。补测门将无对抗出球不消耗冷却。
- [x] 客户端：在 `client/tests/motion.gd` 测技能时序，在 `client/tests/flow.gd` 核对详情与实际战报。修改 `client/lineup.gd`、`client/practice.gd`、`client/match_motion.gd`、`client/pitch.gd`，新增 `client/skill_fx.gd`，只在有发动记录时显示。Godot `--headless --path client --script res://tests/motion.gd` 通过，包括五类发动、连续动作及老战报回退。
- [x] 验收：规格与质量审查、`go -C server test -count=1 -cover ./...`、`go -C server vet ./...`、`go -C server test -count=1 -run TestGodotFlow -v ./cmd/football` 均通过。核对详情、蓄力、球路实机图；最终隔离联调 A 版在第 202 比赛秒记录专属射门。重新构建 `server/football.exe`、`启动游戏.cmd --check` 通过，已更新两端说明。
