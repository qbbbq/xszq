# 替补席只显示已入队球员实施计划

> **执行要求：** 使用 `superpowers:executing-plans` 在当前会话按项执行，使用复选框跟踪。用户已经选择本会话执行，不分派子代理。

**目标：** [按已确认规格](../specs/2026-12-24-bench-bag-only-design.md)，球员卡只能在背包确认使用，体育场仅编排现有球员。

**架构：** 服务端编辑器只读本队球员、阵容和阵型；保留指纹、修订、席位校验与事务，利用既有严格解码拒绝旧招募请求。客户端用球员实例编号组成草稿，按未筛选替补人数判断空态。背包继续使用 `actions.go` 的 `use` 和 `bag.gd` 的确认流程，退回与扩充逻辑不变。

**技术栈：** Go 1.26.6、Gin、GORM、SQLite、Godot 4.5.1、PowerShell 5.1。

---

所有命令从 `E:\item\热血球球2\server` 执行；每个新终端先设置：

```powershell
$go='..\tools\go\bin\go.exe'; $fmt='..\tools\go\bin\gofmt.exe'; $env:GIN_MODE='release'; $env:GODOT_BIN="$env:TEMP\opencode\football-godot\Godot_v4.5.1-stable_win64.exe"
```

仅使用 `database(t)`、`adminFixture(t)` 的测试库和 `runGodotFlows` 的临时库、随机端口。不启动正式服务，不改正式数据库、启动器、可执行文件、后台产物或技能动画。工作区没有 Git，各项以定向测试和文档记录为检查点，不初始化仓库、不提交。

### 一、把保存阵容与招募分开

涉及 `server/internal/game/lineup_recruit_test.go`（库存、身份与冲突）、`bench_return_test.go`（培养往返、满员）、`quest_events_test.go`（计数）、`server/internal/api/lineup_test.go`（协议与副作用）。生产改动仅在 `server/internal/game/lineup.go`、`server/internal/api/lineup.go`。

- [x] 1. 替换旧的拖卡成功断言。`TestLineupInventoryIsolation` 在普通七人账号加入两张同版卡，验证增减库存不改变编辑器，原指纹仍可保存。`TestLineupBagRecruit` 检查来自其他账号、锁定、强化卡不可用，指定卡成功一次、重放不重复，旧指纹失效。

```go
s, owner, _ := demoAccount(t)
before, err := s.Lineup(owner)
check(t, err)
cards := []gameCard{{OwnerID: owner, VersionID: 105, Level: 1}, {OwnerID: owner, VersionID: 105, Level: 1, Experience: 3200}}
check(t, s.db.Create(&cards).Error)
after, err := s.Lineup(owner)
check(t, err)
if !reflect.DeepEqual(before, after) { t.Fatal("未使用卡改变了阵容或指纹") }
```

- [x] 2. `TestLineupRejectsLegacyRecruit` 在内存库配 `lineup`、`recruit` 两项任务。检查 GET 不含 `recruits`；用七人账号第一张可用卡和实际版本、指纹提交旧格式，包含正常换位，检查 400、前后 `team`、`lineup` 和两项进度相同。普通成功保存用 `TestLineupEditor` 校验评分与七个编号。

```go
slots := state.Slots
slots[1], slots[2] = slots[2], slots[1]
slots[6] = 0
body, err := json.Marshal(map[string]any{
    "formation_id": state.FormationID, "revision": state.Revision, "fingerprint": state.Fingerprint,
    "slots": slots, "bench": []uint64{state.Slots[6]}, "recruits": []uint64{0,0,0,0,0,0,team.Cards[0].ID},
})
if err != nil { t.Fatal(err) }
c.call("lineup", string(body), "", 400, nil)
```

- [x] 3. 在 `TestBenchReturnRoundTrip` 用返还卡恢复球员，验证不自动上场、追加到保留顺序末尾；`TestBenchLimitFinalLineup` 满员拒绝用卡但允许一换一。`TestQuestEventsLineup` 先普通保存及冲突重放，再同键使用两次，检查计数分别为 `(1,0)`、`(1,1)`。

```go
used := apply(t, s, owner, "restore", Action{Kind:"use", CardID:r.CardID})
after, err := s.Lineup(owner)
check(t, err)
if after.Slots != state.Slots || !slices.Equal(after.Bench, append(slices.Clone(state.Bench), used.PlayerID)) { t.Fatal(after.Bench) }
```

- [x] 4. 运行 `& $go test -count=1 -run 'Lineup|Bench|Recruit|QuestEvents' ./internal/game ./internal/api`。将测试任务奖励改为允许的点券后，旧实现因指纹变化、返回候选字段和旧请求返回 200 而失败。
- [x] 5. 删除 `RecruitCard`、输入输出的 `Recruits`、`game_cards` 查询、`SaveLineupResolved` 包装及卡片转球员事务分支。`SaveLineup` 直接保留原锁、修订/指纹校验、`checkBenchLimit`、`orderedBench`、完整顺序检查和 `saveTeamLineup`。下列分别是查询结尾、保存事务结尾和 API 成功分支。`api.go::decode` 已拒绝未知字段。

```go
state.Bench = orderedBench(state.Players, state.Slots, line.Bench)
raw, err := json.Marshal(state)
state.Fingerprint = digest(string(raw))
return state, err
```
```go
score, err = saveTeamLineup(tx, line)
if err != nil { return err }
return questEvent(tx, owner, "lineup", 1, time.Now())
```
```go
score, err := s.SaveLineup(c.GetUint64("owner"), in)
// 原 switch err 的 case nil：
c.JSON(200, gin.H{"score": score, "slots": in.Slots})
```

- [x] 6. 本次六个 Go 文件 `gofmt -d` 无差异，无需改写；定向测试 `internal/game` 和 `internal/api` 均通过，保留旧普通保存省略 `bench` 的兼容性。

```powershell
$files=@('internal/game/lineup.go','internal/game/lineup_recruit_test.go','internal/game/bench_return_test.go','internal/game/quest_events_test.go','internal/api/lineup.go','internal/api/lineup_test.go'); & $fmt -d $files; if ($LASTEXITCODE) {exit $LASTEXITCODE}; & $go test -count=1 -run 'Lineup|Bench|Recruit|QuestEvents' ./internal/game ./internal/api
```

### 二、客户端只编排本队球员

涉及 `client/tests/stadium.gd`（模拟旧服务、筛选和退回）、`client/tests/flow.gd`（背包入口与真实换人）、`client/tests/tactics.gd`（真实拖放和重登）、`client/tactics.gd`（草稿）、`client/lineup.gd`（展示）、`client/main.gd`（提交和回读）。

- [x] 1. 保留 `Wire` 下发的旧候选，检查同版卡和已失效的卡不会参与校验，不能形成负编号、拖动、翻页或提交。筛选门将无结果没有招募入口；退回前锋最后一页唯一球员后回到第一页，检查余下四人次序及退回卡经验。保留佩戴、扩充、冲突和离开保护测试。

```gdscript
check(app.tactics.players.size()==app.team.players.size() and not app.tactics.players.has(-1051),"旧候选卡不进球员表")
check(app.tactics.swapped(-1051,1000).is_empty(),"旧卡号不能换入首发")
check(wire.writes.all(func(body):return not body.has("recruits")),"阵容保存不得携带卡号")
```

- [x] 2. `flow.gd` 普通账号在 13 张卡、七名球员时通过「去招募」进背包；取消后无新增，成功后仅一名替补。A 队只显示真实前锋，第五人必须在确认使用后才出现。`tests/tactics.gd` 将原拖卡段替换为真实替补排序、保存资产不变、退回与重新招募检查。

```gdscript
if not check(ui.tactics.current.bench.is_empty() and not ui.page.find_child("Bench7",true,false) and actionable("去招募"),"有卡但无替补"):return
await touch("去招募")
```

- [x] 3. 运行 `& $env:GODOT_BIN --headless --path ..\client --script 'res://tests/stadium.gd' | Out-String; exit $LASTEXITCODE`，测试变量显式标注 `Array` 后，旧实现出现 8 条行为断言失败，包括负编号换人、库存变化重读、筛选空态和退回页码。
- [x] 4. 在 `tactics.gd` 删除卡快照检查、候选预览、负数试排与特殊转换；只装载本队球员，保留空位 0、身份和位置校验。普通换人按草稿数组交换，补空位时移出替补；推荐使用 `players.keys()`。

```gdscript
for p in state.players:players[int(p.id)]=p
# valid 的最终条件：
return seen.size()==players.size()
```

- [x] 5. `lineup.gd::redraw_lineup` 仅从 `app.team.players` 查出草稿实例；删除候选追加、标记、详情和扣卡提示，保留佩戴标识及退回限制。过滤前记录是否有替补，过滤后按四人分页钳制页码，将标志传给 `bench_players`。

```gdscript
var has_bench:=not bench.is_empty()
bench=bench.filter(func(p):return app.bench_position=="" or app.version(p).position==app.bench_position)
app.offset=clampi(app.offset,0,maxi(0,bench.size()-1)/4*4)
```
```gdscript
if not has_bench:
    center(board,"暂无替补球员，点击这里进入背包",263,475,429,55,15,SILVER)
    hit(Rect2(265,459,420,86),"去招募",app.show_tab.bind(2))
elif bench.is_empty():
    center(board,"该位置暂无替补球员",263,475,429,55,15,SILVER)
```

- [x] 6. `main.gd::save_lineup` 直接提交当前草稿和并发标记，无分数或错误保留草稿。删除阵容用卡特有的不确定分支；回读核对修订、首发、替补顺序和阵型，响应中有 `slots` 时也比较编号；不改背包批量请求恢复流程。

```gdscript
var result:=await net.send("lineup",next.merged({"revision":revision,"fingerprint":tactics.state.fingerprint}))
```
```gdscript
if int(editor.state.revision)!=result.revision or editor.confirmed!=result.next or not result.slots is Array or Tactics.ids(result.slots)!=result.next.slots:
    return lineup_conflict("保存后阵容或版本已变化")
```

- [x] 7. 重跑 `& $env:GODOT_BIN --headless --path ..\client --script 'res://tests/stadium.gd' | Out-String; exit $LASTEXITCODE`，出现 `PASS: stadium mouse`，无脚本错误。`flow.gd` 和 `tests/tactics.gd` 均通过 `--check-only`。

### 三、隔离验收

- [x] 1. `TestGodotFlow` 普通账号、A 队、布阵、预览、悬停、图鉴、钱包和友谊赛八项实际运行通过。指定 `GODOT_BIN`，用 `CLUB_CHECK=1` 隔离本机自动跳过比赛设置。真实窗口批量分解首次点击未命中，单独复测及后续整包均通过，未放宽断言。
- [x] 2. 六个 Go 文件 `gofmt -l` 无输出，`go vet ./...` 通过。所有含测试的包分批通过，非单次全量通过，详见下方记录。
- [x] 3. 复核两端业务代码，旧 `recruits` 只留在兼容测试中；阵容保存仅计 `lineup`，背包用卡仅计 `recruit`。按 12 月 25 日后续规格，已保存替补点击直接退回，重新招募仍须在背包确认使用。

#### 分批验收记录

- `GOMAXPROCS=2`、`GOMEMLIMIT=512MiB`，`go test -count=1 -p 1 -timeout 12m ./...` 在 `cmd/football`、`internal/api`、`internal/attributes`、`internal/cards`、`internal/catalogio` 通过后因 Windows 虚拟内存不足（1455）中断。`cmd/convert-items` 无测试。可选后台浏览器夹具未启用。
- 单独复测 `internal/match` 通过。按 `go test -list '^(Test|Example|Fuzz)' ./internal/game` 清单，以精确名称分六批串行运行，逐批比对通过名称与清单，60+60+60+60+60+29，共 329/329 项顶层测试通过。阵容、替补、招募、任务及球员生命周期等专项再次通过。
- Godot `res://tests/stadium.gd` 断言通过，退出码 0；退出时仍报一项资源未释放，`--verbose` 指向 `res://portrait_catalog.gd`，本批未改头像模块。
- 使用内存库或临时 SQLite 与随机端口，未修改正式存档，未替换可执行文件或部署。
