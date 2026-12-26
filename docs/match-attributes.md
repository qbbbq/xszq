# 比赛属性、主罚与回放契约

## game 接入

```go
var plans [2]match.SetPieces
plans[0] = match.SetPieces{
    Penalty: [2]uint64{firstID, secondID}, Direct: [2]uint64{firstID, secondID},
    Indirect: freeKickID, LeftCorner: leftID, RightCorner: rightID,
    ThrowIn: throwerID, CornerPlan: "near",
}
report := match.SimulateWithSetPieces(clubs, players, seed, &shape, policy, plans)
```

签名的前五项与 `SimulateWithPolicy` 相同，最后是 `[2]match.SetPieces`，下标对应 `clubs`。阵型可为 `nil`。旧入口使用空策略。`Player.Attributes` 类型为 `attributes.Values`，标签 `json:"attributes,omitzero"`。传入已经结算成长、球员卡、装备、阵型和战术的十五项，旧整组加成向对应三项各加一次；同步 `Stats = Attributes.Summary()` 供旧技能、转移与概览使用。模拟不再叠加开场加成。每队首位为门将，顺序为 0..6、7..13。`Active` 是技能开关，不是出场资格。

十四人属性全零时完全走原引擎，旧 JSON 不增加属性或轨迹键。任一非零时进入 `attributes-v1`，混编中未提供属性的球员按自身旧五维等额展开。版本识别用 `rules` 前缀。历史事件直接播放，不用现行配置补算。调用方应在私有快照中同时冻结版本、双方球员、阵型、技能、冲突策略、主罚策略、抵抗率和种子。`Resistance` 不参与公开 JSON，返回前清零；不能用公开战报反推私有快照。

主罚值为本队冻结的 `Player.ID`，不是版本 ID 或事件下标。零表示未指定。`penalty`、`direct` 各为两个 ID 的数组；`indirect`、`left_corner`、`right_corner`、`throw_in` 是单个 ID。按进攻方向分左右，0 队左侧为 y=0，1 队相反。`corner_plan` 支持空或 `auto`、`near`、`far`、`center`、`short`、`edge`。缺阵、罚下、伤退、冻结、倒地、眩晕或惯性中不可选，按顺位再按有效能力回退；球门球优先门将。无人可动则推进时钟等待，最多到半场哨。

## 时间和轨迹

- 新事件按数组顺序处理。`ms` 是比赛绝对毫秒，零可省略，旧 `second` 是向下取整的秒；旧回放使用 `second * 1000`。同一毫秒可能有多条，不能按时间去重。`halftime` 为 2700000，`end` 为 5400000。两半场不换边，重新站位占用比赛时间。哨响可截断在途球或待执行的死球，不补判。
- `positions[14]`、`ball` 是该时刻的实际关键帧。沿用 1000 × 600 坐标，对应 60 × 40 米，0 队攻向 x=1000。`actor`、`target` 都是球员下标。相邻帧按时间插值，不把接应人直接移到落点；死球后到重启之间是站位与摆球，不是活球争夺。播放倍速只影响显示时钟。
- `aim` 是计划终点或偏移后的瞄准点，可能在场外，绝不是提前结算的接球点。实际球路以起点到下一结果事件的 `ball` 为准。`speed` 是取整公里/小时，`height` 是球门平面落点厘米（0..244），零值字段可省略。扑救只播到 `save.ball`，不可先播到 `shot.aim` 再倒退。依据球门中心 y=300、半宽约 55 和高度选择正面、侧扑、飞身或倒地表现。
- 只序列化动作、结果和状态关键帧，不下发内部步进。普通步长上限 200 ms，传射飞行上限 60 ms；跑位决策间隔 2400 ms，贴防半径 2.4 米，上抢半径 1.45 米，个人上抢间隔 1800 ms。状态到期、倒地或惯性结束会切分运动步长。持续时长和冷却配置仍是秒，服务端从发动的绝对毫秒起算。
- 组织期也是活球：球员回收、拉宽、短传和接应，受压会提前出球。两次触球可能相隔十几秒，整段按 `ms` 插值，不能把这个间隔当成上一次传球的飞行时间。定位球的等待在重启事件之前，飞行与补射不等待组织完成。调整节奏会改变同一种子的旧模拟结果，已存事件仍按原顺序播放。
- 传球和反弹按连续线段首次越界的位置和时间裁剪，恰好停在线上仍在场内；同时穿过角点优先底线。门框范围按未量化的底线交点判定，不能根据整数 `ball` 或越界后的 `aim` 二次判球。示例 `(59.9,39.5) → (60.5,40.1)` 在 `(60,39.6)` 出底线。

## 客户端计时

战报根对象新增四个可省略的数组，索引与原数组一一对应，必须在排序或筛选前配对。精确时间优先，旧战报缺少对应项才使用秒字段。不要按值是否为零判断是否存在。

| 精确字段 | 对应记录 | 旧战报回退 |
|---|---|---|
| `status_ms[i]` | `statuses[i]` 的 `[startMS,endMS]` | `[start*1000,end*1000]` |
| `transfer_ms[i]` | `transfers[i]` 的 `[startMS,endMS]` | 同上 |
| `mark_ms[i]` | `marks[i]` 的绝对毫秒 | `second*1000` |
| `incident_ms[i]` | `incidents[i]` 的绝对毫秒 | `second*1000` |

区间均左闭右开。例如 `status_ms[i]=[1990,2990]` 在 2000 ms 仍生效，2990 ms 解除；原 `start=1,end=2` 仅用于兼容。发动技能以事件自身非空 `skill` 为准，新版在 `pass_start` 显示并开始冷却，旧回放仍可能在 `pass` 上带技能。不要根据球员技能配置自行推断或重复播放。

## 事件

| kind | 处理 |
|---|---|
| `kickoff` | 中场开球，随后才是出球。|
| `pass_start` | actor 起脚，target 是预期接应者；不改成接应者持球。`detail` 可为重启类型。传球技能在此生效、记录并消费冷却，线路控制先于沿途截球；被截、越位或出界均不退还。|
| `pass` | 成功接到，target 是实际接球者；只在成功时交付接球人下一脚射门加成，不再发动传球技能。|
| `dribble` | 持球者突破对抗，target 是防守者。|
| `intercept` | actor 断球，target 是原持球人；`detail` 为 `pass`、`tackle` 或 `block`（封堵后看反弹）。`dribble_skill` 可记录被断者提前释放的技能。|
| `inertia` / `collision` | 前者 actor 沿原方向减速，后者 target 被撞倒，至 `until_ms`；不是自动判罚。|
| `shot` | actor 起脚，target 为门将。`detail` 为 `miss`、`center`、`normal`、`difficult`、`corner`（死角）或 `wall`（被墙挡）；`rebound` 表示跟进射门。|
| `miss` / `save` | 偏出不做扑救。扑救 actor 为门将，`direct_save` 标识直接扑救；`detail=held` 抱稳，`spill` 脱手。独立补射技能可接管后续。|
| `deflect` / `loose` / `recover` | 二次飞行、无人球、actor 取得球权。`detail=skill_rebound` 是技能补射回传，后接实际射门。|
| `goal` / `domain` / `rewind` | 仅 `goal` 加分，直接进球也受冲突策略约束；领域或回溯按事件球权恢复。以事件 `score` 为准。|
| `foul` / `out` | `foul.detail` 为判罚。危险动作和越位均为 `indirect_free_kick`；越位时 actor 是触球人，target 是对方球员，不代表身体接触。出界 `detail` 为 `touchline` 或 `goal_line`。不自行重启。红黄牌、两黄和伤退看 `incidents` 的 `yellow`、`red`、`second_yellow`、`exit`。|
| `penalty` / `direct_free_kick` / `indirect_free_kick` / `corner` / `goal_kick` / `throw_in` | 一次重启，actor 为实际主罚人。`wall` 为人墙人数，角球 `detail` 为选定战术。紧随的 `shot` 或 `pass_start` 才是球路。间接球未经他人触球直接入对方球门判球门球。|

间接任意球开出后，`loose` 和追球不算触球。直到其他球员实际触球（接球、成功拦截、追回或碰球反弹）或死球，主罚人不得再次触球。主罚人先追回时直接记录 `foul`，`actor` 为主罚人，`detail=indirect_free_kick`，对手在二次触球点重启；不先播 `recover`，不自动出牌。沿用原事件字段。

越位按起脚时是否在对方半场且比球与倒数第二名对手更靠近底线判断，实际接球或追到无人球才判，重启点取参与位置。直接接球门球、角球、界外球豁免。不模拟无触球干扰或造越位战术。

## 离线复验

`go -C server test -count=1 ./internal/match`。用 `-v -run TestAttributeReplay` 可查看固定种子的原始 JSON 字节数、事件计数和比分。1,500,000 字节是原样本的回归预算，平衡专项对三组固定阵容另测 600,000 字节预算，均非网络硬上限，不能截断事件。基准、300 场实测和限制见 [属性比赛平衡](attributes-balance.md)。
