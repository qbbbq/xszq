# 防守第一批实施计划：冻结版本和跑位战报契约

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**目标：**建立双端都能验证的可选动作数据，确保未启用的防守版本不能悄悄使用旧算法，旧战报不变。

**架构：**比赛快照只在服务端持有 `defense_model`。公开 `Report` 用可空指针挂载 `motion`；缺失等于旧战报。Godot 解析器独立测试，不在本批接管正式渲染。完整阶段与后续接点见[总计划](2026-12-25-match-defense-motion.md)。

**技术栈：**Go 1.26.6、`encoding/json`、Godot 4.5.1、PowerShell 5.1。

---

## 执行记录（2026-12-25）

- [x] 任务 1：先重现版本 1 被旧引擎忽略，再重现显式 `null` 被 Go 整数解码为 0。实际使用底层为 `int` 的 `defenseModel` 并校验解码；缺失或 0 兼容，非零、显式 `null`、字符串和小数均拒绝。4 项内存库专项全部通过。
- [x] 任务 2：红测缺少类型和字段；共享 JSON 就位后 `TestMotionWire` 四个子项通过。实测旧秒级和毫秒级两种战报都能在去掉可选记录后按字节还原。种子 12 仍为 1096 个事件、310737 字节、0:0、射门 11:4、扑救 1:7。
- [x] 任务 3：红测读不到解析器；加入独立解析后 `PASS: 防守轨道契约`、退出码 0。加测同毫秒的羁绊和断球按序号区分。仍未接入正式播放器。
- [x] 任务 4：独立审查无阻断项，补强未知版本及跨半场两条单因素测试。最终 `internal/match` 全包、4 项比赛快照测试、`go vet ./internal/match ./internal/game` 通过，改动 Go 文件 `gofmt -l` 无输出。5 个 Godot 脚本均输出预期标记；`attribute_replay`、`album_bond_replay`、`preview` 仍各有 2、1、1 个资源退出未释放，与基线一致，未作为本批修复。未做新模型平衡、实机画面或部署验收。

## 执行环境与约束

根目录 `E:\item\热血球球2`，无 Git，无工作树。只改本批列出的文件；每任务以红绿证据、独立规格及代码审查代替提交。不要改动已有测试预期。每个新命令会话先设置：

```powershell
$env:Path="$(Get-Location)\tools\go\bin;$env:Path"
$env:GODOT_BIN="$env:TEMP\opencode\football-godot\Godot_v4.5.1-stable_win64_console.exe"
$env:CLUB_SHOTS=$null; $env:CLUB_WIDE_SHOTS=$null
```

当前 `TestAttributeReplay` 的种子 12 为 1096 个事件、310737 字节、比分 0:0、射门 11:4、扑救 1:7。该数值用于发现意外差异，不写成与无关功能耦合的硬编码比赛断言。`database(t)` 使用 `vfs=memdb`；不得打开玩家存档、运行正式服务、更新依赖或执行迁移命令。

### 任务 1：模拟版本边界

**文件：**新增 `server/internal/game/defense_model_test.go`，修改 `server/internal/game/fixture_snapshot.go` 的 `fixtureSnapshot` 与 `playFixture`。不修改 `freezeWithPolicy` 的默认选择。测试用 `account_test.go`、`tactics_test.go` 现有辅助。

- [x] **1.1 建立旧快照、显式零、未支持值三组测试。** 先用 JSON 字段插入，保证失败是因为错误地按旧模型执行，不是缺字段编译失败。

```go
package game

import (
    "bytes"
    "encoding/json"
    "errors"
    "reflect"
    "testing"
)

func TestFrozenDefenseModel(t *testing.T) {
    db := database(t)
    svc := New(db, true)
    var teams [2]fixtureTeam
    for i, name := range []string{"left", "right"} {
        team, _, err := competitionTeam(db, register(t, svc, name))
        check(t, err)
        teams[i] = team
    }
    raw, err := freezeFixture("league", 123, 42, teams)
    check(t, err)
    if bytes.Contains(raw, []byte(`"defense_model"`)) { t.Fatal("默认不启用新模型") }
    old, err := playFixture(raw)
    check(t, err)
    var fields map[string]json.RawMessage
    check(t, json.Unmarshal(raw, &fields))
    for _, version := range []string{"0", "1", "2", "-1", "65537"} {
        fields["defense_model"] = json.RawMessage(version)
        data, err := json.Marshal(fields)
        check(t, err)
        got, err := playFixture(data)
        if version == "0" {
            check(t, err)
            if !reflect.DeepEqual(old, got) { t.Fatal("版本 0 改变了旧战报") }
        } else if !errors.Is(err, ErrInvalid) || len(got.Events) != 0 {
            t.Fatalf("未支持的版本 %s 不能按旧模型开赛: %v", version, err)
        }
    }
}
```

- [x] **1.2 运行红测。** `go -C server test -count=1 ./internal/game -run '^TestFrozenDefenseModel$'`，预期版本 1 被忽略而失败。
- [x] **1.3 增加字段与入口守卫。** 使用底层为 `int` 的版本类型，不将大整数截断成 0。放在反序列化成功之后、装载首发之前，替换原版本条件。缺省保持零值，不提前开放 1。

```go
// fixtureSnapshot 中，与 RuleVersion 并列
DefenseModel defenseModel `json:"defense_model,omitempty"`

// playFixture 中
if s.DefenseModel != 0 || (s.RuleVersion != "" && s.RuleVersion != attributeRules) {
    return match.Report{}, ErrInvalid
}
```

- [x] **1.4 运行绿测。** `go -C server test -count=1 -v ./internal/game -run '^(TestFrozenDefenseModel|TestFormationFixtureSnapshot|TestFrozenLegacyAndMissingKicker|TestAttributeContestFreeze)$'`。预期四项 PASS，原字段、种子、私有输入及历史查询断言不变。

### 任务 2：公开战报扩展与双端共用样例

**文件：**新增 `client/tests/fixtures/defense_motion_v1.json`、`server/internal/match/motion_test.go`、`server/internal/match/motion.go`；修改 `server/internal/match/match.go` 的 `Report`，不改 `Event` 或 `record`。样例只是 `motion` 子对象，不是完整战报。

- [x] **2.1 写共用样例。** 事件引用从 0 起，显式 0 不能被省略。`target` 可省略，序号 0 也能被关注。

```json
{
  "version": 1,
  "segments": [
    {"actor": 8, "role": "press", "target": 0, "start_ms": 0, "end_ms": 600, "points": [[0,560,300],[600,538,303]]},
    {"actor": 9, "role": "lane", "target": 4, "start_ms": 100, "end_ms": 1200, "points": [[100,620,176],[650,605,182],[1200,588,195]]},
    {"actor": 10, "role": "cover", "start_ms": 100, "end_ms": 1300},
    {"actor": 8, "role": "recover_run", "start_ms": 600, "end_ms": 900}
  ],
  "attempts": [{"actor": 8, "kind": "reach", "ms": 600, "event_index": 0},{"actor": 9, "kind": "late", "ms": 1200}]
}
```

- [x] **2.2 写测试。** 比较结构化 JSON 而不是只检查冒号或关键字。原比赛没有记录时必须省略整个对象。写回后再删去指针，验证无旁路副作用。

```go
package match

import (
    "bytes"
    "encoding/json"
    "os"
    "reflect"
    "testing"
)

func TestMotionWire(t *testing.T) {
    raw, err := os.ReadFile("../../../client/tests/fixtures/defense_motion_v1.json")
    if err != nil { t.Fatal(err) }
    var sample Motion
    if err := json.Unmarshal(raw, &sample); err != nil { t.Fatal(err) }
    if sample.Version != 1 || len(sample.Segments) != 4 || len(sample.Attempts) != 2 { t.Fatal(sample) }
    for _, p := range [][14]Player{lineup(), detailedLineup()} {
        r := Simulate(clubs, p, 12)
        baseline, err := json.Marshal(r)
        if err != nil || bytes.Contains(baseline, []byte(`"motion"`)) { t.Fatal("缺省格式改变", err) }
        if p[0].Attributes == (Player{}).Attributes { continue }
        r.Motion = &sample
        wire, err := json.Marshal(r)
        if err != nil { t.Fatal(err) }
        var fields map[string]json.RawMessage
        if err := json.Unmarshal(wire, &fields); err != nil { t.Fatal(err) }
        var want, got any
        if json.Unmarshal(raw, &want) != nil || json.Unmarshal(fields["motion"], &got) != nil || !reflect.DeepEqual(want, got) { t.Fatal("样例字段或显式零丢失") }
        var saved Report
        if err := json.Unmarshal(wire, &saved); err != nil || !reflect.DeepEqual(saved.Motion, &sample) { t.Fatal("回放丢失", err) }
        saved.Motion = nil
        again, err := json.Marshal(saved)
        if err != nil || !bytes.Equal(baseline, again) { t.Fatal("主战报改变", err) }
    }
}
```

- [x] **2.3 确认红测。** `go -C server test -count=1 ./internal/match -run '^TestMotionWire$'`，预期缺少 `Motion` 与 `Report.Motion`。
- [x] **2.4 新增公开结构和一个可空字段。** 不序列化身体帧、技能参数或模拟版本。`Points` 用固定三元组，`StartMS` 与 `MS` 的零不得省略。

```go
package match

type Motion struct {
    Version int `json:"version"`
    Segments []MotionSegment `json:"segments,omitempty"`
    Attempts []MotionAttempt `json:"attempts,omitempty"`
}

type MotionSegment struct {
    Actor int `json:"actor"`
    Role string `json:"role"`
    Target *int `json:"target,omitempty"`
    StartMS int `json:"start_ms"`
    EndMS int `json:"end_ms"`
    Points [][3]int `json:"points,omitempty"`
}

type MotionAttempt struct {
    Actor int `json:"actor"`
    MS int `json:"ms"`
    Kind string `json:"kind"`
    EventIndex *int `json:"event_index,omitempty"`
}
```

```go
// match.go 的 Report 内
Motion *Motion `json:"motion,omitempty"`
```

- [x] **2.5 运行绿测。** `go -C server test -count=1 -v ./internal/match -run '^(TestMotionWire|TestReplay|TestAttributeReplay|TestBondReplay|TestPassCastAtKick)$'`，预期五项 PASS，原始种子与旧键数不变。

### 任务 3：Godot 可选轨道读取与降级

**文件：**新增 `client/defense_track.gd`、`client/tests/defense_track.gd`。读取任务 2 的同一 JSON。仅测试解析器，本批不改变 `Practice` 的播放分支。正式接线顺序必须是 `Practice.playable` 校验主战报成功、`Practice.timed` 确认毫秒战报、再调用 `DefenseTrack.parse`；不可把空索引当作主战报有效的依据。

- [x] **3.1 写失败脚本。** 对比原始输入，覆盖零号目标和事件、无字段、相邻边界、反向参与者、半场、非法值、路径倒序、同人重叠和错误引用。

```gdscript
extends SceneTree

func _initialize():
    var reader=load("res://defense_track.gd")
    if reader==null:
        quit(1)
        return
    var data:Dictionary=JSON.parse_string(FileAccess.get_file_as_string("res://tests/fixtures/defense_motion_v1.json"))
    var original:=data.duplicate(true)
    var events:=[{"kind":"dribble","ms":600,"actor":0,"target":8}]
    var index:Dictionary=reader.parse(data,events)
    if index.is_empty() or index.segments[8].size()!=2 or index.attempts[8][0].event_index!=0 or index.segments[8][0].target!=0:
        quit(2)
        return
    var invalid:=[null,{},[],{"version":2},{"version":1,"attempts":{}},{"version":1,"segments":[null]}]
    for patch in [{"actor":14},{"actor":7},{"target":9},{"target":1.5},{"role":"shot"},{"end_ms":0},{"end_ms":2700001},{"end_ms":700},{"points":[[200,500,0],[199,500,0]]},{"points":[[0,1001,0]]},{"points":[[0,1,601]]},{"points":[[601,1,2]]}]:
        var bad:=data.duplicate(true)
        bad.segments[0].merge(patch,true)
        invalid.append(bad)
    for patch in [{"actor":9},{"actor":0},{"event_index":1},{"event_index":-1},{"ms":599},{"kind":"success"}]:
        var bad:=data.duplicate(true)
        bad.attempts[0].merge(patch,true)
        invalid.append(bad)
    for bad in invalid:
        if not reader.parse(bad,events).is_empty():
            printerr("无效轨道未回退：",bad)
            quit(3)
            return
    if data!=original or not reader.parse(data,[]).is_empty():
        quit(4)
        return
    print("PASS: 防守轨道契约")
    quit(0)
```

- [x] **3.2 确认红测。** `& $env:GODOT_BIN --headless --audio-driver Dummy --path client --script res://tests/defense_track.gd`，预期 `res://defense_track.gd` 不存在。
- [x] **3.3 实现。** 仅索引有数据的外场球员，使用数字的整数值兼容 Godot JSON 浮点。`dribble` 的防守者是 `target`，`intercept` 的防守者是 `actor`。未抢到球不强制绑定主事件。非法可选轨道整体丢弃，不排序篡改原战报。Godot 文件统一用制表符缩进。

```gdscript
extends RefCounted

const HALF=2700000
const FINAL=5400000

static func whole(v:Variant,limit:int) -> bool:
    return (v is float or v is int) and v>=0 and v<=limit and int(v)==v

static func runner(v:Variant) -> bool:
    return whole(v,13) and int(v)%7!=0

static func parse(data:Variant,events:Array) -> Dictionary:
    if not data is Dictionary or not whole(data.get("version"),1) or data.version!=1:return {}
    var segments:={}
    var attempts:={}
    if not data.get("segments",[]) is Array or not data.get("attempts",[]) is Array:return {}
    for seg in data.get("segments",[]):
        if not seg is Dictionary or not runner(seg.get("actor")):return {}
        var i:=int(seg.actor)
        if seg.get("role") not in ["press","lane","cover","recover_run"]:return {}
        if seg.has("target") and (not whole(seg.target,13) or int(seg.target)/7==i/7):return {}
        if not whole(seg.get("start_ms"),FINAL) or not whole(seg.get("end_ms"),FINAL):return {}
        if seg.end_ms<=seg.start_ms or (seg.start_ms<HALF and seg.end_ms>HALF):return {}
        if not segments.has(i):segments[i]=[]
        if not segments[i].is_empty() and segments[i][-1].end_ms>seg.start_ms:return {}
        if not seg.get("points",[]) is Array:return {}
        var last:=int(seg.start_ms)-1
        for pt in seg.get("points",[]):
            if not pt is Array or pt.size()!=3:return {}
            if not whole(pt[0],int(seg.end_ms)) or pt[0]<=last or not whole(pt[1],1000) or not whole(pt[2],600):return {}
            last=int(pt[0])
        segments[i].append(seg)
    for row in data.get("attempts",[]):
        if not row is Dictionary or not runner(row.get("actor")) or not whole(row.get("ms"),FINAL-1):return {}
        if row.get("kind") not in ["reach","late"]:return {}
        var i:=int(row.actor)
        if row.has("event_index"):
            if not whole(row.event_index,events.size()-1):return {}
            var e:Dictionary=events[int(row.event_index)]
            if e.get("ms",0)!=row.ms:return {}
            if not ((e.kind=="intercept" and e.actor==i) or (e.kind=="dribble" and e.target==i)):return {}
        if not attempts.has(i):attempts[i]=[]
        if not attempts[i].is_empty() and attempts[i][-1].ms>=row.ms:return {}
        attempts[i].append(row)
    if segments.is_empty() and attempts.is_empty():return {}
    return {"segments":segments,"attempts":attempts}
```

- [x] **3.4 运行绿测。** 重跑 3.2，预期退出码 0、`PASS: 防守轨道契约`，无解析和脚本错误。确认 `load` 失败、测试脚本未执行或缺成功标记均不能算通过。

### 任务 4：独立验收

- [x] **4.1** 先核对 Go 新文件的格式，`go -C server test -count=1 -timeout 5m ./internal/match`，预期 `ok`。再跑 1.4，确认私有规则不进公开战报，旧快照可播放。
- [x] **4.2** 运行以下命令，预期轨道脚本 PASS，另四项分别有 `attribute replay OK`、`album bond replay OK`、`PASS: 姓名`、`PASS: preview rules`。原始基线中第 2、3、5 项退出分别残留 2、1、1 个资源；记录差异，不隐藏任何 `ERROR`，不将退出清理异常归为新功能通过。

```powershell
foreach($scene in 'defense_track','attribute_replay','album_bond_replay','motion','preview'){ & $env:GODOT_BIN --headless --audio-driver Dummy --path client --script "res://tests/$scene.gd"; if($LASTEXITCODE){exit $LASTEXITCODE} }
```

- [x] **4.3** 规格审查验证不提前启用、无新增比赛事件、主战报校验不变、可选轨道失效不影响回放。质量审查验证零值、同毫秒引用、私有字段、索引只读、缺失/非法降级和测试隔离。按实测记录哪些通过、哪些仍待处理。仅通过契约不能宣称正式防守或新画面已经完成。
