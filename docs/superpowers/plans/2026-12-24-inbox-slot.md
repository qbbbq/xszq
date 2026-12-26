# 消息一键领取与体育场卡槽实施计划

> 执行人员：使用 executing-plans 逐项实施，以复选框跟踪进度。

**目标：** 已有信件与附件同事务标记，佩戴槽按实例等比展示原卡面。

**架构：** 消息复用任务领取事务和回执，不追加第二次网络写请求。卡槽复用 WebCard 小卡，不改变场上渲染和阵容模型。

**技术栈：** Go、GORM、Gin、Godot 4.5.1。

---

对应 `docs/superpowers/specs/2026-12-24-arena-shop-draw-design.md` 第 5 节。后续独立计划依次为 `2026-12-24-arena.md`（第 4 节）、`2026-12-24-shop-supplies.md`（第 1 节道具）、`2026-12-24-draw.md`（第 1 节球员和第 2、3 节）。先合并道具页再接抽卡入口，避免覆盖 `client/exchange.gd`。非 Git 目录，不提交。仅临时 SQLite、随机本地端口，排除 8080 和 18080，不读正式存档。

```powershell
$env:Path="$(Get-Location)\tools\go\bin;$env:Path"
$env:GODOT_BIN="$env:TEMP\opencode\football-godot\Godot_v4.5.1-stable_win64_console.exe"
$env:CLUB_SHOTS=$null
```

### 任务 1：附件快照与已读范围

- [ ] 在 `server/internal/game/quest_rewards_test.go` 新建 `TestQuestMailThrough`。复用 `TestQuestMailLifecycle` 两封补发夹具，在新旧两封附件之间插入 12 封公告，按最新公告编号领取。核心断言：

```go
in := QuestRequest{Kind: "mail", ThroughID: bound}
for range 2 {
    out, err := s.RedeemQuest(1, "snapshot", in)
    check(t, err)
    if len(out.Rewards) != 1 { t.Fatal(out) }
}
var n int64
check(t, db.Model(&gameMessage{}).Where("owner_id=? AND id<=? AND read_at IS NULL", 1, bound).Count(&n).Error)
if n != 0 { t.Fatal(n) }
```

- [ ] `go -C server test ./internal/game -run TestQuestMailThrough -count=1` 先确认缺字段。再覆盖后到附件未领未读、改上界重用键冲突、余额溢出回滚、单领不影响公告、其他账号不受影响。
- [ ] `server/internal/api/quests.go` 的 `/quests/mail` 解码增加 `ThroughID uint64`（JSON `through_id`），传给 `server/internal/game/quest_rewards.go` 的 `QuestRequest`。后者使用 `json:",omitempty"` 保留旧请求哈希；非零上界要求 `safeCatalogID` 且只允许批领。旧请求缺省上界时在领取事务中查询本人 `COALESCE(MAX(id),0)`，在发奖前冻结。仅批领增加下列查询和更新（更新置于发奖成功后、写回执前）：

```go
q = q.Where("id <= ?", bound)
```
```go
if err := tx.Model(&gameMessage{}).Where("owner_id=? AND id<=? AND read_at IS NULL",owner,bound).UpdateColumn("read_at",now.UnixMilli()).Error; err != nil { return err }
```

- [ ] `client/inbox.gd` 在 `claim` 时固定 `through if id==0 else 0`，将 `bound:int` 传入 `request_claim` 和 `claimed`，超时重试保留同键同上界。保留 `sync_claim` 刷新未读数和资产。

```gdscript
var body := {"id":id}
if id==0:body["through_id"]=bound
app.net.quest_request("quests/mail",body,key,claimed.bind(id,key,bound))
```

- [ ] `go -C server test -count=1 -run 'QuestMail|Message|Quest' ./internal/game ./internal/api` 和 `& $env:GODOT_BIN --headless --path client --script res://tests/messages.gd`，核对通过且无脚本错误。

### 任务 2：真实佩戴槽

- [ ] 在 `client/tests/stadium.gd` 的已佩戴夹具检查 `board` 下的 `WornPlayerCard`；未佩戴则断言节点不存在。执行 `& $env:GODOT_BIN --headless --path client --script res://tests/stadium.gd`，先见缺卡断言。

```gdscript
var mini=board.find_child("WornPlayerCard",true,false)
assert(mini!=null and mini.get_meta("card_id")==worn.id)
assert(mini.size.x*mini.scale.x<=54.01 and mini.size.y*mini.scale.y<=55.01)
assert(mini.get_node("WornLevel").text=="+%d"%worn.level)
```

- [ ] 在 `client/lineup.gd` 保留空槽、原 `hit` 和 `card_popup`，去掉前锋 +8 特判与色块。按 `worn.version_id` 核对版本，使用原始资料而不是位置折损值。等级放在原状态箭头处，不遮姓名。

```gdscript
var mini:=WebCard.new()
place(board,mini,602,260,75,67)
mini.render(v,R.profile_for(app.team.get("version_profiles"),v.id),true)
mini.name="WornPlayerCard"
mini.set_meta("card_id",worn.id)
mini.scale=Vector2.ONE*(54.0/75.0)
mini.get_node("WebStatusArrow").hide()
var level:Label=center(mini,"+%d"%worn.level,46,29,27,23,14,GOLD,true)
level.name="WornLevel"
level.add_theme_color_override("font_outline_color",Color.BLACK)
level.add_theme_constant_override("outline_size",3)
```

- [ ] 复跑体育场测试，再执行 `go -C server test -count=1 -run '^TestGodot(Messages|Flow)$' -v ./cmd/football`。要求不跳过，验证点击佩戴、卸下，切换球员和阵型后卡面不残留，草稿仍需手动保存。截图验收另设 `$env:CLUB_SHOTS=(Join-Path (Get-Location) 'docs')` 后窗口运行，验证后清空。
