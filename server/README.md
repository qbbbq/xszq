# 足球经理服务端：账号与卡片背包

这是本地可运行的 **HTTP 服务**，包含账号、资产和练习赛模拟。所有命令在 `server` 目录的 PowerShell 中执行。

## 本机体验

已有 Windows 版本 `football.exe` 时，只需执行：

```powershell
.\football.exe -demo
```

也可使用 Go 1.26 从源码启动：

```powershell
# 若仅有本机临时工具链，在当前窗口临时加入路径。
$env:Path="$env:TEMP\opencode\football-go-toolchain\go\bin;$env:Path"
$env:GOPROXY='https://goproxy.cn|https://mirrors.aliyun.com/goproxy|https://goproxy.io'
go run ./cmd/football -demo
```

进程默认只监听 `127.0.0.1:18080`（可用 `CLUB_PORT` 指定其他 1～65535 的本机端口），按 Ctrl+C 停止。本机记录存于启动目录的 `football-demo.db`，含登录和背包信息，勿上传或共享。演示模式不会访问远程数据库。请使用测试账号，不要复用真实密码。

另开 PowerShell 窗口，以下示例每次注册一个新演示账号，查询阵容并连续两次提交**同一个**冲卡请求：

```powershell
$url='http://127.0.0.1:18080/v1'
$user=@{username='demo'+[guid]::NewGuid().ToString('N');password=[guid]::NewGuid().ToString()}
$body=($user+@{manager='Coach';club='Green'}) | ConvertTo-Json
Invoke-RestMethod "$url/register" -Method Post -ContentType 'application/json' -Body $body
$auth=Invoke-RestMethod "$url/login" -Method Post -ContentType 'application/json' -Body ($user | ConvertTo-Json)
$h=@{Authorization='Bearer '+$auth.token}
$team=Invoke-RestMethod "$url/team" -Headers $h
$team.players | Format-Table
$team.cards | Format-Table
$h['Idempotency-Key']=[guid]::NewGuid().ToString()
$op=@{kind='enhance';card_id=$team.cards[0].id;material_id=$team.cards[1].id;film=$true} | ConvertTo-Json
1..2 | ForEach-Object { Invoke-RestMethod "$url/actions" -Method Post -Headers $h -ContentType 'application/json' -Body $op }
$after=Invoke-RestMethod "$url/team" -Headers $h
$after.cards | Format-Table
$after.wallet
```

预期：7 名绿卡首发（1 门、2 后、3 中、1 前），初始 13 张卡、10 张膜。两次返回同一个 +2 结果，剩 12 张卡、10 张膜。初始卡中 12 张为传奇梅西版本 101，另 1 张为版本 102，两个版本不能混用。每次新操作必须换 `Idempotency-Key`，仅网络重试复用原键及原请求。

## 接口

### 公共资料管理后台

新增独立的 `admin/` 浏览器后台，使用 `/admin/api`，不复用玩家登录。先在 `admin` 执行 `npm ci` 和 `npm run build`，在启动新版 Go 服务的进程中设置 `ADMIN_USERNAME`、`ADMIN_PASSWORD`，访问 `http://127.0.0.1:18080/admin/`。未配置管理员凭据时管理接口关闭，原游戏接口不受影响。`ADMIN_WEB_DIR` 默认为从 `server` 启动时的 `../admin/dist`。

球员资料迁移只补缺，不覆盖管理员编辑。位置可选 1～3 项、自动显示英文缩写，保留旧比赛分类不改变阵型。系统版本及被引用版本不可删除。**升级真实本机存档前先停止旧服务并备份。** 本机本轮已在备份并校验后启动临时目录新版，未覆盖原 `server/football.exe`；开发测试仍全部使用隔离库。完整运行、备份及独立管理员配置见[后台说明](../admin/README.md)和[阵型验证记录](../docs/superpowers/admin-formation-management-verification.md)。

「阵型模板」使用 `/admin/api/formations`，子路径 `/places` 返回纵向球场固定位置。七个站位只有一个门将，至少一个后卫；名称按后卫、中场、前锋人数及持久字母序号显示，如 `2-3-1C`。历史序号键仍按前中后储存，防止旧编号重复使用。固定布局首次迁移在写锁事务内转换旧模板并导入八套启用预设，保留 ID 和引用。后续不覆盖管理修改。升级前先停服备份，前后端必须配套更新；如提示球员目录需单独升级，不要删库重建。双阵型对照只使用示例五维，不修改玩家资产、Godot 或比赛结算。MySQL 未做真实库联调。

演示服注册可额外传 `"lineup_a":true`，仅为本次新建的账号创建截图 A 对应的 7 名首发与 4 名替补、13 张梅西卡和一张已装备的希勒 +8 卡。未传字段时走原有七名绿卡流程。非演示服拒绝 A 版注册，不发演示装备。

### 金币、点券钱包与后台调账

- 数据：`game_accounts` 保存 `coins`、`vouchers`（默认 0）和 `films`；`game_wallet_entries` 只追加，含货币、有符号 `delta`、`balance_after`、来源 `opening|dismantle|admin_grant|admin_deduct`、原因、操作人、`created_at`（Unix 毫秒）、请求摘要和唯一幂等键。幂等键以 `idem:` 前缀存入 `varbinary(133)`，避免 SQLite 把纯数字键归一化，同时保持 MySQL 字节比较；原始键上限 128 字节 UTF-8。
- 迁移：旧账号保留原金币、保护膜等资产，`vouchers` 补 0；对无任何流水且余额大于 0 的非机器人账号，每个正余额币种补一条 `opening`「期初余额」，重复迁移不重复，机器人排除。`UpgradeUnifiedCatalogChecked` 在资产保持检查通过后的同一 SQLite 写锁事务内执行钱包迁移和期初补记，失败整体回滚；离线演练再执行 `Migrate` 无变化。曾被修复前版本标记为 unified 但缺钱包结构的库不要再次执行离线 `-catalog upgrade`（会报已升级），正常启动或 `-migrate` 会补齐。真实库升级前仍须停服备份。
- 玩家：`GET /v1/team` 的 `wallet` 为 `{coins,vouchers,films}`。`GET /v1/wallet?currency=coins|vouchers&type=all|income|expense&page=1&page_size=10` 只读取 token 所属玩家，返回 `balances,currency,type,items,page,page_size,total`；条目含 `id,currency,direction(income|expense),delta,balance_after,source,reason,created_at`，不含操作人。未知、重复或越界参数返回 400。
- 成功分解在删除卡片、入账金币的同一事务内追加 `dismantle` 流水，原动作幂等重放不重复记账；失败或回滚不写流水。金币和点券余额仅在事务内原子更新。
- 后台接口（管理员 Bearer，`Cache-Control: no-store`）：`GET /admin/api/wallets?keyword=&page=&page_size=`（默认 20、最多 50，排除机器人，可搜账号、经理、俱乐部或数字账号 ID）；`GET /admin/api/wallets/:id/ledger`（默认 10，条目含 `operator`：管理员名、`system` 或 `player`）；`POST /admin/api/wallets/:id/adjust`，严格 JSON 仅含 `currency`、`direction:grant|deduct`、`amount`、`reason`，必带 `Idempotency-Key`。单笔 1～1,000,000,000；余额上限 9,999,999,999；原因去除首尾空白后 1～100 字符且不含控制字符。响应为 `entry,balances,replayed`。同键、同账号、同内容只执行一次并重放原结果（`replayed:true`）；同键不同账号或内容返回 409；余额不足或超上限 409 且无新流水；未知或机器人账号 404；非法请求 400/413。操作人取 `ADMIN_USERNAME`；配置名空白、超 64 字符、含控制字符或非法 UTF-8 时管理功能视为未配置。
- MySQL 的上述表结构、分页、CAS 更新、`FOR UPDATE` 行锁和带编码请求键的 INSERT 通过 GORM DryRun 生成 SQL 断言，尚未连接真实远程 MySQL 联调；MySQL DDL 会隐式提交，期初补记循环在事务内完成。

`GET /v1/team` 的 `equipment` 返回装备实例（`id`、`kind`、`name`、`bonus`、`player_id`，未佩戴时 `player_id` 为 null）。球鞋 `boots` 仅非门将、手套 `gloves` 仅门将、勋章 `medal` 不限位置且独立占槽。穿脱后重新获取快照。首次迁移旧 SQLite 演示库时仅为没有装备的账号补齐一套。MySQL 需要在独立开发库重新运行迁移以建立装备表，本轮未接入远程库。

`players[]` 的 `level` 是版本资料，不是实例等级 `growth_level`。`stats = base_stats + growth_bonus + gear_bonus + card_bonus`，顺序为进攻、防守、组织、身体、守门。本体从 LV1 起每升一级加 1%，佩戴球员卡每级加 2%，分别按基础属性计算；装备每级增加原加成的 10%。各来源独立四舍五入，不复利。技能仍按版本规则和 `skill_level` 判定。

旧交易表没有道具 v2 标记时，新版会拒绝启动。须另行确认停服、备份与校验后，在独占 SQLite 副本上用 `cmd/convert-items` 离线转换，复核资产和重启结果后再安排切换。禁止删库重建或手工补标记。详见[道具契约](../docs/exchange-api.md)。

`POST /v1/register` 传 `username`、`password`、`manager`、`club`；`POST /v1/login` 传 `username`、`password`，返回有效期 24 小时的 `token`。`GET /v1/team` 返回经理、俱乐部、钱包、球员、卡片、版本目录。球队、练习赛和操作均要求 `Authorization: Bearer <token>`。

`POST /v1/practice` 仅传 JSON `{}`。每次从一致快照读取七名首发，使用最终五维与技能状态，对阵固定电脑队。阵容不合法或指定比分、种子等额外字段返回 400。每次新生成种子，不写库，无奖励，无需幂等键；重播直接使用原响应。返回 `clubs`、`players`、`seed`、`rules`、`score`、`shots`、`saves` 和 `events`。事件含 `second`（0～5400）、`kind`、`actor`、`target`（球员数组下标）、`positions`、`ball`（1000×600 球场坐标）、当时 `score` 及触发的 `skill`。当前不提供真人对战和历史战报。

### 图鉴版本资料

`GET /v1/team` 保留 `versions` 目录，并返回只读对象 `version_profiles`，键为版本 ID 的十进制字符串，例如 `version_profiles["104"]`。每条含 `rating`、`level`、`country`、`club`、`base_stats`、`skill`、`skill_level` 和 `skill_rule`。基础五维顺序为进攻、防守、组织、身体、守门。不含装备、强化加成或个人激活状态。仅返回当前数据库目录中有配置的资料，不依赖账号是否持有，不新增表或写入资产。缺资料时客户端提示更新，不用同名版本替代。

当前收集数为 `players` 与 `cards` 的 `version_id` 并集和 `versions` 目录的交集，不保存历史解锁。SQLite 演示目录有 24 个版本，普通新账号 9/24、A 版 13/24，梅西筛选 2/5（未计定向赠卡）；A 版专用种子、世界冠军 #105 及马尔蒂尼 #301 不写入 MySQL。

### 世界冠军与定向验收卡

新增独立红卡 #105「梅西（世界冠军）」，身份沿用 10、代码 `world-champion`，评分 113、LV30、阿根廷、世界冠军，基础五维 `[165,67,123,132,37]`，技能「蓝白加冕」。旧 #101～104 目录、普通初始资产及 A 版强化和装备关系不变。

仅 `demo=true` 且 SQLite，密码校验成功后按数据库中账号名精确匹配 `whysss`。登录事务为已完成清单 `[105,301]` 各创建一张未锁定、未佩戴的 **+9 卡**，按账号 ID + 版本 ID 唯一登记在 `game_preview_grants`。登记与发卡共同提交，失败回滚；重复登录、分解后重登均不补发。迁移不代建账号、不提前发卡，其他账号、非演示模式和 MySQL 均不发。不使用或记录玩家密码。

已有指定账号在更新并重启新版服务后，需退出并以 `whysss` 重新成功登录才到账。这是规则说明，不是对真实玩家库的发放确认。**只允许 +1 卡消耗招募，+9 不能招募**；本次不自动创建 #105/#301 球员本体，没有同版球员不能佩戴，但可直接预览。

客户端路径：「卡片背包」选 #105/#301 →「技能预览」资料 →「播放技能」。固定训练队不读写账号阵容，不耗卡、不发奖励；支持暂停、1/2/4 倍速和确定性「重播技能」，返回恢复同一背包、资料弹窗、所选卡、搜索、筛选和页码，音乐不中断。图鉴 #105 详情也可进「蓝白加冕演练」并返回原详情，#301 原入口保留。蓝白光环、球迹、红黑效果和通用训练角色均为项目原创演出，不是网页动画。

### 分版本技能

阵容与练习赛的 `players[].skill_rule` 共用服务端快照。例如版本 201：`{"id":"heavy_cavalry","trigger":"shot","bonus":20,"cooldown":300,"effect":"heavy_cavalry","dedicated":true}`。无技能的电脑球员规则为零值。技能名、门槛与按 `version_id` 选择的规则见 `internal/game/stats.go`，未单独配置的版本使用 `match.PositionRule`。规则不入库，不需要迁移；不要按姓名匹配。

`trigger` 支持 `shot/pass/dribble/intercept/save`。通用判定仅激活且就绪时增加 `bonus` 点，并非进球概率直接增加同等百分点。#105 使用下文独立两段射门、#301 使用直接断球，不叠加通用 +20。射门射出、其他动作成功时写 `events[].skill` 并从该事件时间起冷却 `cooldown` 比赛秒。门将直接传给后卫不参与对抗，不发动；扑救按射门后 4 秒的实际扑救时刻检查冷却。客户端按事件和 `effect` 选取演出，不回算结果。

### 持续效果和技能演练

登录后 `POST /v1/crown-drill` 仅接受 JSON `{}`，不能上传阵容、种子或技能值。真实模拟固定通用训练队、种子 2，红方 7 号使用已激活的 #105 规则 `blue_white_crown`，首次第 337 秒技能射门，第 3825 秒射门、第 3829 秒 `miss`、第 3831 秒 `goal_kick`。战报包含完整的刷新状态，不修改账号资产。Godot 对真实响应执行 `Practice.has_preview(report,105)` 后才播放。

**项目试用规则，不是已核实的网页公式：** #105 无技能时基础射正率 80%，技能就绪并发动时 +15 个百分点至 95%；射正后旧攻防公式限制在 5%～85% 的条件进球率另加 13 个百分点，上限 100%。专属 `bonus=0`、`on_target_bonus=15`、`goal_bonus=13`、`cooldown=300`，不叠加通用射门 +20。出脚时登记己方全队（含门将）进攻 +4% 持续 900 比赛秒，同来源刷新不叠加，本次结算不倒用新增益。旧区间可在下一次真实发动时提前结束，UI 仍按本次发动起的自然 15 分钟倒计时，不预告下次刷新。

射偏仍计一次射门，不计进球、扑救或发动门将技能。`shot` 后 4 秒 `miss`，再 2 秒由对方门将 `goal_kick` 重启；客户端不把射偏表现为抱球扑救。其他球员版本的射门逻辑与随机序列不变。演练响应只读、无奖励，重复观看无需幂等键。

登录后 `POST /v1/red-black-drill` 仅接受 `{}`，用通用训练队与种子 2338 模拟，不发 #301、不读取账号阵容、不写资产。红方 2 号使用 #301 的规则 `red_black_soul`，首次于第 251 秒发动。`direct_chance:35` 是实际参与拦截时直接断球的百分比。失败时退回无技能加成的普通判定，不记录技能或扣冷却。实战同版本 +9 佩戴激活。

仅直接断球成功后己方全员防守及身体各 +6%（900 比赛秒），对方全员 `shot_chance` −8%（300 比赛秒）。项目试用规则：个人冷却 900 比赛秒；原射门条件成立后才以 8% 概率改走普通推进，非命中率或属性衰减。固定种子对照测试验证第 439 秒射门改为传球。

登录后 `POST /v1/skill-drill` 仅接受 `{}`，由 `internal/game/practice.go` 创建两支无账号实例的固定训练队，用种子 17 运行真实比赛模拟。与 `/v1/practice` 独立，不能指定阵容、效果或种子。无新增数据库表，不修改现有球星规则。

`skill_rule.effects[]` 为可选附加效果。如 `{"scope":"enemies","exclude_keeper":true,"kind":"confuse","seconds":180}`。`scope` 支持 self、opponent（事件目标必须是对手）、allies、enemies，均可排除门将。`kind` 支持 stat、shot_chance、stun、down、confuse；stat 取 `stat` 下标 0～4 和有符号百分比 `percent`。`seconds` 正数为比赛秒数，0 为持续至发动方失去球权或进球、半场结束。附加效果在动作结算后登记，不反改本次判定。相同来源、目标和种类（属性分维度）刷新；多来源同维百分比相加，最低 −100%，困惑在此后将组织减半。控制限制见客户端说明。

战报可选 `statuses[]` 的 `source`、`target` 为战报下标，`start`、`end` 为左闭右开的比赛秒区间，`kind`、`stat`、`percent` 标明具体效果。无附加效果时省略新字段，保持旧格式。演练参数调整时同步更新 `client/lineup.gd` 中的演练说明及定点验收资料。

`POST /v1/actions` 额外要求 `Idempotency-Key`（1–128 字节）。请求体必须为 JSON，不传账号 ID。示例中的 ID 需替换为自己背包中的实例 ID：

| 操作 | 请求体 |
|---|---|
| 用卡创建球员 | `{"kind":"use","card_id":1}` |
| 强化 | `{"kind":"enhance","card_id":2,"material_id":3,"expected_level":1,"film":true}` |
| 佩戴 | `{"kind":"equip","card_id":2,"player_id":8}` |
| 卸下 | `{"kind":"unequip","player_id":8}` |
| 分解 | `{"kind":"dismantle","card_id":4,"expected_level":1}`，等级须与确认时一致 |
| 同位置换人 | `{"kind":"swap","player_id":8,"starter_id":7}`，前者为替补，后者为首发 |
| 穿戴装备 | `{"kind":"wear_gear","player_id":8,"gear_id":1}` |
| 卸下装备 | `{"kind":"remove_gear","player_id":8,"gear_id":1}` |

`player_id` 用 `players[].id`，不是版本目录里的球星编号。强化成功率按万分比返回，当前测试值依次为 100%、85%、70%、55%、40%、30%、20%、10%。正常强化失败为 HTTP 200、`success:false`，主卡不掉级，有膜只耗膜，无膜只耗副卡。分解奖励暂为强化等级 × 100 金币。请求不合法返回 400；登录失效 401；重复账号或操作键冲突 409；超出 8 KiB 返回 413。

## MySQL 开发库

仅在获准操作的独立空库使用。准备 MySQL 8.4、InnoDB、utf8mb4，证书须受本机信任并与主机名匹配。按 `.env.example` 设置进程环境变量，程序不自动加载文件。不要把密码放在命令参数、文档或版本库里。先备份，使用迁移专用账号执行 `./football.exe -migrate`，它会建表、添加版本唯一约束并初始化种子数据后退出；MySQL DDL 不保证整体回滚。切换日常读写账号后执行 `./football.exe`，常规启动不迁移、不发测试卡或保护膜。

当前只验证了本机 SQLite，MySQL 尚未实测。上线前还需在独立 MySQL 测试库复测并发、迁移及回滚，并在服务前配置 HTTPS、访问频率限制等。不要直接向公网开放本机演示服务。

## 验证

下列服务端命令在 `server` 目录执行。客户端联调从项目根目录执行后一组命令；本轮交付不要求构建可执行文件。

```powershell
go test -count=1 ./...
go vet ./...
```

```powershell
$env:Path="$env:TEMP\opencode\football-go-toolchain\go\bin;$env:Path"
$env:GODOT_BIN="$env:TEMP\opencode\football-godot\Godot_v4.5.1-stable_win64_console.exe"
$env:CLUB_SHOTS="$pwd\docs" # 图形实机截图；设为 $null 则 headless
go -C server test -count=1 -run 'TestGodot(Flow|Preview)' -v ./cmd/football
```

`TestGodotFlow` 的 `normal`、`lineup-a` 实际运行原有完整比赛流程；`preview` 子测试调用独立 `client/tests/preview_live.gd`；`wallet` 子测试调用 `client/tests/wallet_live.gd`，在临时 SQLite 中预建 A 版 `whysss` 并完成首次登录后，用随机管理员密码经真实管理员 HTTP 接口发放、扣减、超额拒绝，再由 Godot 以真实鼠标和钱包窗口验证同步、筛选、重开与重登。临时 SQLite、随机 `127.0.0.1` 端口（拒绝 8080、18080），随机密码不打印，仅临时库预建 A 版 `whysss`。测试核对首次每版一张 +9、无球员本体、旧资产与装备完整快照不变、再次登录不发，以及真实鉴权 POST `{}`、状态刷新、射偏重启、暂停倍速重播和返回原 UI。无需外部服务，不连接玩家数据库，不手工设置联调端口或密码。`GODOT_BIN` 未设置时会跳过客户端联调，不代表实测通过。

隔离服截图：[背包](../docs/club-preview-bag.png) · [梅西资料](../docs/club-preview-messi.png) · [蓄力](../docs/club-crown-charge.png) · [球路](../docs/club-crown-flight.png) · [增益](../docs/club-crown-status.png) · [射偏](../docs/club-crown-miss.png) · [马尔蒂尼资料](../docs/club-preview-maldini.png) · [红黑断球](../docs/club-preview-red-black.png)。钱包联调截图：[主城余额](../docs/club-wallet-home.png) · [点券钱包](../docs/club-wallet-vouchers.png) · [金币钱包](../docs/club-wallet-coins.png)，均来自临时 SQLite 与随机本机端口。

后台实际浏览器联调可使用显式夹具：设置 `ADMIN_BROWSER_STATE`（已存在的临时目录内状态文件）、`ADMIN_BROWSER_PASSWORD`，以及 `ADMIN_BROWSER_FIXTURE=wallet` 可在 `TestAdminBrowser` 临时库预置两名玩家和可追溯的调账流水（仅该夹具，不读玩家库）；测试默认跳过。后台钱包页面截图：[列表](../docs/admin-wallet-list.png) · [调账](../docs/admin-wallet-adjust.png) · [明细](../docs/admin-wallet-ledger.png)。
