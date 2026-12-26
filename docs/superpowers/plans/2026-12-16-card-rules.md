# 球星版本与卡片规则实施计划

> **执行技能：** 使用 `subagent-driven-development` 或 `executing-plans` 逐项执行，按复选框跟踪。

**目标：** 在 Go 服务端独立验证品质、版本准入、佩戴与强化，拒绝时不产生资产变化。

**架构：** 首个单元只处理由服务端装载的、可信的版本定义和资产值。不接收客户端提交的胜负或随机数。规则只返回变更方案，后续资产服务负责在 MySQL 事务中应用。头像用布尔策略测试，实际绘制属于客户端。数据库约束、联网资产、Godot 界面以及对战分别制定后续计划。

**技术栈：** Go 1.26.6、标准库 `testing`。无 Git 仓库，不执行提交。以下命令在 `server` 运行，当前机器先执行 `$env:Path="$env:TEMP\opencode\football-go-toolchain\go\bin;$env:Path"`。

---

**执行结果（2026-12-16）：** 两项均已完成。以下为实施时的示例，实际源码以 `server/internal/cards` 为准。Go 1.26.6 下 `go test -count=1 -v -cover ./...` 的 7 个顶层测试均通过，当前规则包语句覆盖率 100%；`go vet ./...` 和 `gofmt -l .` 无输出。复核时补齐佩戴等级 0、1、9、10 的边界测试。未验证数据库事务或客户端展示。

### 1. 品质、版本与头像策略

- [x] 创建 `server/go.mod`：

```go
module football

go 1.26.0
```

- [x] 创建 `server/internal/cards/version_test.go`：

```go
package cards

import "testing"

func TestVersions(t *testing.T) {
    for i, q := range []Quality{Green, Purple, Orange, Veteran, Legend, Red} {
        if int(q) != i+1 || q.ShowFace() != (q != Green) { t.Fatal(q) }
        for _, other := range []Quality{Purple, Orange, Veteran} {
            a, b := Version{1, 8, "a", q}, Version{2, 8, "b", other}
            if CanAdd([]Version{a}, b) != (q == Green || q >= Legend) { t.Fatal(a, b) }
        }
    }
    a := Version{1, 8, "legend", Legend}
    for _, v := range []Version{{2,8,"red",Red},{3,8,"special",Legend},{4,9,"legend",Legend}} {
        if !CanAdd([]Version{a}, v) { t.Fatal(v) }
    }
    for _, v := range []Version{{1,9,"red",Red},{2,8,"legend",Red},{0,8,"x",Red},{2,8,"x",7}} {
        if CanAdd([]Version{a}, v) { t.Fatal(v) }
    }
}
```

- [x] `go test ./internal/cards -run TestVersions` 应因 `Quality` 未定义失败。
- [x] 创建 `server/internal/cards/version.go`：

```go
package cards

type Quality uint8
const (
    Green Quality = iota + 1
    Purple
    Orange
    Veteran
    Legend
    Red
)
func (q Quality) ShowFace() bool { return q >= Purple && q <= Red }
func (q Quality) exclusive() bool { return q >= Purple && q <= Veteran }
type Version struct {
    ID, Player uint64
    Code string
    Quality Quality
}
func CanAdd(existing []Version, v Version) bool {
    if v.ID == 0 || v.Player == 0 || v.Code == "" || v.Quality < Green || v.Quality > Red { return false }
    for _, old := range existing {
        if old.ID == v.ID { return false }
        if old.Player == v.Player && (old.Code == v.Code || old.Quality.exclusive() && v.Quality.exclusive()) { return false }
    }
    return true
}
```

- [x] `go test ./internal/cards -run TestVersions` 应通过。

### 2. 共用匹配规则与强化结果

- [x] 创建 `server/internal/cards/rules_test.go`：

```go
package cards

import "testing"

func TestMatch(t *testing.T) {
    a := Card{ID:1, Owner:7, Version:11, Level:8}
    b := Card{ID:2, Owner:7, Version:11, Level:1}
    if !CanEquip(7,11,a) || CanEquip(7,12,a) || CanEquip(8,11,a) { t.Fatal(a) }
    for _, field := range []string{"version","owner","self","level","locked","equipped","max","film"} {
        m,s := a,b
        switch field {
        case "version": s.Version = 12
        case "owner": s.Owner = 8
        case "self": s.ID = m.ID
        case "level": s.Level = 2
        case "locked": s.Locked = true
        case "equipped": s.Equipped = true
        case "max": m.Level = 9
        }
        if d,ok := Enhance(7,m,s,field=="film",0,10000,0); ok || d != (Change{}) { t.Fatal(field) }
    }
}
func TestOutcomes(t *testing.T) {
    a := Card{ID:1, Owner:7, Version:11, Level:8}
    b := Card{ID:2, Owner:7, Version:11, Level:1}
    for _, tc := range []struct{film bool; roll int; want Change}{
        {false,4999,Change{9,true,false}}, {true,4999,Change{9,true,false}},
        {false,5000,Change{8,true,false}}, {true,5000,Change{8,false,true}},
    } {
        if d,ok := Enhance(7,a,b,tc.film,1,5000,tc.roll); !ok || d != tc.want { t.Fatal(tc,d) }
    }
}
```

- [x] `go test ./internal/cards` 应因 `Card` 未定义失败。
- [x] 创建 `server/internal/cards/rules.go`。版本 ID 全局唯一并由服务端查出，所以不重复存球星名或品质。概率使用万分比；暂按失败才耗膜的建议配置验证。

```go
package cards

type Card struct {
    ID, Owner, Version uint64
    Level int
    Locked, Equipped bool
}
func CanEquip(owner, version uint64, c Card) bool {
    return owner != 0 && version != 0 && c.ID != 0 && c.Owner == owner && c.Version == version &&
        c.Level >= 1 && c.Level <= 9 && !c.Locked && !c.Equipped
}
type Change struct {
    Level int
    ConsumeMaterial, ConsumeFilm bool
}
// 概率取自服务端配置，roll 是服务端在 [0,10000) 内抽取的值。
func Enhance(owner uint64, main, material Card, film bool, stock, chance, roll int) (Change,bool) {
    if !CanEquip(owner,main.Version,main) || !CanEquip(owner,main.Version,material) ||
        main.ID == material.ID || main.Level == 9 || material.Level != 1 || film && stock < 1 ||
        chance < 0 || chance > 10000 || roll < 0 || roll >= 10000 { return Change{},false }
    if roll < chance { return Change{main.Level+1,true,false},true }
    return Change{main.Level,!film,film},true
}
```

- [x] `go fmt ./...`、`go test -count=1 ./...`、`go vet ./...` 均应返回 0。失败拒绝与合法强化失败必须可区分：前者返回零变更和 false，后者返回原等级及耗材方案和 true。
