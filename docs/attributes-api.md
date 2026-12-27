# 十五项属性接口（任务 2）

## 公共结构

`base_attributes`、`attributes` 和各来源分项均为同一结构，按键读取，不依赖 JSON 顺序。下表按**旧五维数组下标**列出。展示顺序如果是进攻、身体、防守、组织、守门，应读取下标 `0,3,1,2,4`。

|下标|综合|子项|
|---|---|---|
|0|进攻|`speed` 速度、`shooting` 射门、`free_kick` 任意球|
|1|防守|`aggression` 侵略性、`interference` 干扰、`tackling` 抢断|
|2|组织|`ball_control` 控球、`passing` 传球、`awareness` 意识|
|3|身体|`control` 控制、`stamina` 体能、`strength` 力量|
|4|守门|`reaction` 反应、`positioning` 位置感、`handling` 手控球|

每组三项平均后四舍五入。`rating` 仍是资料评分，不用五维或十五项覆盖。例：下列对象对应 `[150,74,125,138,24]`。

```json
{
  "speed":190,"shooting":150,"free_kick":110,
  "aggression":74,"interference":74,"tackling":74,
  "ball_control":125,"passing":125,"awareness":125,
  "control":138,"stamina":138,"strength":138,
  "reaction":24,"positioning":24,"handling":24
}
```

## 客户端

`GET /v1/team` 保留原有字段。不要从球员姓名、`player_id`、卡片实例 ID 或数组下标推断版本。

|路径|用途|
|---|---|
|`version_profiles[字符串版 version_id]`|图鉴和卡片基础面板：`base_attributes`、`base_stats`、`attribute_source`（`estimated` 推算，`edited` 人工录入）|
|`players[]`|实例继承版本基础数据。`growth_attributes`、`card_attributes`、`gear_attributes` 是增量，`attributes` 是相加后的最终值，`stats` 是最终综合。未包含位置和阵型加成。|
|`equipment[]`|`base_attributes` 是该类装备 +0 的加成，`attributes` 是按实例 `level` 强化后的加成，`bonus` 是其五维概览。保留佩戴、锁定、冻结等原字段。|
|`lineup.slot_attributes[]`|有效首发阵型才返回。按 `slot_id` 对应 `lineup.slots[slot_id-1]` 的实例 ID。`base_attributes` 已逐项折算位置适应度；`final_attributes` 含本方阵型，未含对方克制和赛中效果。|

球员成长用 `growth_level` 而非资料 `level`。客户端预览应使用服务端版本资料中的 `growth_factor`（每级百分比的百分之一，120 表示每级 1.20%），不要由品质编号大小推断。默认值：绿 100、蓝 105、紫 110、橙和元老 120、传奇和时刻 124、至尊 128。传奇、时刻、至尊的有效单版本配置（1～500，包括 100）优先。只影响等级增量，不修改基础评分、经验、强化或已冻结的战报和历史成交快照。

每项按基础值分别取整：成长 `round(基础值 × (growth_level-1) × growth_factor / 10000)`，同版本佩戴卡 `2 × 卡等级 %`，每件装备按自己的基础值乘 `(100+10 × 强化等级)%` 后再求和。基础射门 200、系数 100、LV30、卡 +9、鞋基础射门 20 且 +9，最终 `200+58+36+38=332`。旧装备组加成等额复制给组内三项。旧数组保持兼容，逐项取整可令综合有差额：`stats = base_stats + growth_bonus + card_bonus + gear_bonus + rounding_delta`（同下标）。面板直接用服务端 `stats`，不要再叠加增量。

- `POST /v1/contests/visit`：`players[].profile.base_attributes` 为版本基础，`players[].attributes` 为实例值，与该项的 `stats` 对应。
- `GET /v1/exchange/listings`、`/v1/exchange/shop`、`/v1/exchange/history` 及对应后台接口：商品 `attributes` 与 `stats` 同口径。卡片为该版本基础，`level` 和 `experience` 单列，不带卖方装备和临时状态；装备为该实例强化后的加成。普通道具不展示属性。旧历史不从当前目录补算；缺少属性或全零而 `stats` 非零时只展示旧五维。合法全零不能替换为默认球员。
- 隐藏数值不在公共对象中。旧比赛和回放不依赖当前图鉴，不从面板反推隐藏参数。

## 管理端

沿用管理员认证和 `application/json`。十五项输入必须包含上述全部键，整数 `0..9999`，拒绝缺项、重复、未知键和 `null`。保留原有五维兼容路径。

- `GET /admin/api/players`、`GET /admin/api/players/:id`：返回 `base_attributes`、`attribute_source`。`POST /admin/api/players`、`PUT /admin/api/players/:id`：保持原新增、整表编辑必填字段，使用 `base_attributes` 代替 `base_stats`。两者同时传时以十五项为准，综合值只读。不要回传 `attribute_source`、绑定、能力状态等只读字段。旧客户端只传五维时，未改变五维不会重分配；修改已人工录入的分布须提交完整十五项，否则冲突。原技能绑定、在售商品、待领奖励保护不变。
- `GET /admin/api/equipment/:kind`、`PUT /admin/api/equipment/:kind`：`kind` 为 `boots`、`gloves` 或 `medal`。PUT 只传 `{"base_attributes":上例完整对象}`，按装备类型全局替换 +0 加成，不改实例、等级或归属。返回 `name`、`base_attributes`、`attributes`、`bonus`。有该类有效玩家挂单时返回 409；当前商城报价变化会递增 `quote_version`，购买冲突需刷新。已成交历史不变。
- `POST /admin/api/formations/preview`：`left_id`、`right_id` 和 `base_attributes` 或 `base_stats`（二选一）。旧数组等额展开。`left/right.slots[]` 返回基础和最终的两套数据及旧序百分比；每项沿用原阵型公式向下取整，组加成和克制只作用一次。
- `GET/PUT /admin/api/players/:id/resistance` 仍走独立管理接口，沿用品质适用范围、基点、覆盖和重置规则。仅服务端 `hiddenRules` 注册稳定键、适用范围、默认值、逐版本加载与效果；不注册新玩法。

## 数据与交接

`game_version_attributes` 按实际版本 ID 保存命名 JSON 和来源。初始化只为无记录的资料生成；旧写入器单独修改五维时仅同步推算记录。位置、技能文案变化或登录不重抽，人工录入不回算。`game_gear_attributes` 按种类保存覆盖。未修改原始归档或永久绑定。

`go -C server test -count=1 -v -run '^TestAttributeMigration$' ./internal/game` 在临时 SQLite 构造 926 版和一条扩展，先只读预演，再逐版核对评分、五维、三项精确和及重启。测试临时目录的 `attributes-report.json` 随测试清理，不写入项目。`changes` 按版本列出前后值、差额、分配、来源和写入动作，`position_only`、`uniform` 列出与位置模板或均分一致的推算；`delete_if_unchanged` 仅列本次新建记录，`restore_previous` 列出同步前值。回退前须核对当前记录与导入结果一致，不删除后续人工编辑。本次不执行真实存档升级或回退。

## 主罚与角球战术

登录后 `GET /v1/tactics` 读取本队方案，`POST /v1/tactics` 用 `application/json` 整表替换。成功均返回 200 和方案本身。以下 ID 仅为示例，请换成本队球员实例 ID，不是版本 ID、槽位或战报下标。

```json
{
  "penalty": [8, 7],
  "direct": [6, 5],
  "indirect": 4,
  "left_corner": 3,
  "right_corner": 2,
  "throw_in": 0,
  "corner_plan": "near"
}
```

- `penalty`（点球）、`direct`（直接任意球）各填两个整数，依次为第一、第二顺位，同一数组不能重复非零 ID。间接任意球、左右角球、界外球各填一个整数。不同职责可复用同一人。
- `0` 表示未指定。未保存时两个数组均为 `[0,0]`，其余 ID 为 `0`，`corner_plan` 为空字符串。可预设替补，已不属于本队的实例读取时置零。比赛中缺阵、被罚下、伤退或暂时不能行动时跳过该人，顺位用尽后按有效能力自动选择。
- 左右按本队进攻方向判断，0 队左侧为 `y=0`，1 队相反。`corner_plan` 可取 `""` 或 `auto`（自动）、`near`（近点）、`far`（远点）、`center`（中路）、`short`（短角球）、`edge`（禁区边缘）。
- 未登录返回 401。缺字段、未知或重复键、`null`、数组长度不对、无效 ID、非本队球员或非法战术返回 400，保留原方案。不要传球队 ID。访问对手和赛前预览不会返回其方案；预览后仍可改战术，以开赛时为准。

## 开赛与回放

新友谊赛、挑战赛和联赛在开赛时私下冻结双方首发、十五项属性、阵型与位置折算结果、技能、冲突策略、抵抗率、主罚方案、种子及规则版本。先按位置逐项折算，再应用阵型及克制，客户端不要重复加成。比赛重试使用冻结输入，不取后续配置。普通练习使用本队方案，专属演练使用演练阵容。

按战报 `rules` 前缀识别 `attributes-v1`。按数组顺序播放，`ms` 为比赛绝对毫秒，零可省略；同毫秒事件不能去重。旧事件用 `second * 1000`。定位球事件的 `actor` 指实际主罚人，角球 `detail` 指实际战术，不代表完整预设。详见[比赛契约](match-attributes.md)。

无版本的旧快照使用旧引擎，未知版本拒绝执行。已存战报直接回放，不按当前配置重算。新联赛战报仅在存储时使用 gzip，旧 JSON 仍可读取，接口均返回 JSON。挑战赛和友谊赛仅参赛方可读；联赛仍受发布时间和成员权限限制。公开战报不含私有快照和抵抗率。
