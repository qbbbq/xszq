# 友谊赛开发路线与第一阶段体能服务实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**目标：** 独立交付可由登录玩家查询、离线恢复和幂等使用饮料的体能服务，不改变现有比赛结果或钱包。

**架构：** 用独立账号体能表按需建档，服务端按时间戳结算，不启动后台定时器。事务先锁账号，再结算和持久化；比赛阶段可直接复用事务内函数，不嵌套提交。

**技术栈：** Go、Gin、GORM、临时 SQLite、Godot 4.5.1。

---

设计依据：[已批准的友谊赛奖励设计](../specs/2026-12-22-friendly-rewards-design.md)。本文件详细执行范围是第一阶段，以下为各独立交付的依赖和验收边界。

| 阶段 | 代码边界 | 验收门槛 |
|---|---|---|
| 1 体能服务 | 下列任务 1–4 | 两个接口可用，时钟、重试、账户隔离和回归通过 |
| 2 首页 | `client/home.gd`、`client/main.gd`、`client/network.gd`、新增 `client/stamina.gd` | 只显示金币、点券、体能；倒计时到期同步，饮料确认重试复用请求号；旧服不伪造体能；`client/tests/{wallet,flow,widescreen}.gd` 覆盖六尺寸、隐藏资产及钱包入口 |
| 3 比赛与首轮 | `server/internal/game/competition.go`、新增 `server/internal/game/friendly_reward.go`、`server/internal/api/friendly_reward.go` | `StartContest` 已开赛分支不收费；新友谊赛在同一事务扣 1 点、存战报及五格，账号互斥；查询、选卡和结束按轮次校验；穷举品质 1/7/2/3/4 各 600/268/100/30/2，橙卡元老仅专属头像；允许重复，未选隐藏，选中只创建一张独立 `gameCard` |
| 4 付费轮 | `server/internal/game/wallet.go`、`server/internal/game/friendly_reward.go`、`admin/src/views/WalletsPage.vue`、`client/wallet.gd` | 首轮卡保留，确认才扣 10 点券；与流水和新五格同事务；余额 9/10、扣费与结束竞争、重试只扣一次，第二轮不扣体能、不得第三轮；两端流水可查 |
| 5 翻牌与恢复 | `client/competitions.gd`、`client/main.gd`、新增 `client/friendly_reward.gd` | 区分回放与开赛；播放结束、跳过、重登、再次进友谊赛均按服务端状态恢复；确认按钮只结束不发卡；首轮、付费轮分别断线重试；不重载阵容草稿 |
| 6 音画与联调 | `client/assets/friendly/`、`client/music.gd`、`client/tests/friendly_live.gd`、`server/cmd/football/client_test.go` | 对照 `rare-sound-v5.html` 验证卡背、同步翻开、亮一暗四、绿勾、仅选中稀有卡触发对应音画，静音及重连不重复播放。完整隔离回归含钱包、手动保存、比赛回放 |

第 2、3 阶段都依赖第 1 阶段。第 4 阶段依赖第 3 阶段；第 5 阶段汇合前述接口。第 3–6 阶段必须配套验收后才能考虑上线，避免旧客户端卡在待领奖状态。后续阶段各自编写执行清单，不将路线表视为已实现的代码。

## 执行环境

在项目根目录使用 PowerShell，命令均不启动正式服务。不是 Git 仓库，不初始化、不提交。不得读写正式数据库、运行或覆盖正式服务端、连接远程数据库。集成测试只用临时 SQLite 和随机本地端口，排除 8080、18080。MySQL 仅作 SQL 生成检查。

```powershell
$env:Path="$env:TEMP\opencode\football-go-toolchain\go\bin;$env:Path"
go -C server version
```

## 任务 1：可控时钟和上限

- [ ] 新建 `server/internal/game/stamina_test.go`，验证绝对时间、余数、超额与跨上限。后续测试追加在此文件。

```go
package game

import "testing"

func TestStaminaClock(t *testing.T) {
    for _, c := range [][5]int64{
        {16,1900,1899,16,1900}, {16,1900,1900,17,2800},
        {16,1900,2801,18,3700}, {16,1900,99999,20,0},
        {25,0,99999,25,0}, {19,0,1000,19,1900},
        {19,1900,1900,20,0}, {24,1900,1200,24,0},
    } {
        s := gameStamina{Energy:c[0],NextAt:c[1]}
        s.settle(c[2])
        if s.Energy != c[3] || s.NextAt != c[4] { t.Fatalf("%v: %+v",c,s) }
    }
}
```

- [ ] 运行 `go -C server test ./internal/game -run '^TestStaminaClock$' -count=1`，预期缺少 `gameStamina`。
- [ ] 新建 `server/internal/game/stamina.go`。时间单位为 Unix 秒；每次改变体能前、后各结算一次，前者补齐完整周期，后者维护停表和重新起计。

```go
package game

type gameStamina struct {
    OwnerID uint64 `gorm:"primaryKey;autoIncrement:false"`
    Energy int64 `gorm:"not null"`
    Drinks int64 `gorm:"not null"`
    NextAt int64 `gorm:"not null"`
}

func (s *gameStamina) settle(now int64) {
    if s.Energy >= 20 { s.NextAt = 0; return }
    if s.NextAt == 0 { s.NextAt = now+900; return }
    if now < s.NextAt { return }
    n := 1+(now-s.NextAt)/900
    if n >= 20-s.Energy { s.Energy=20; s.NextAt=0; return }
    s.Energy += n
    s.NextAt += n*900
}
```

- [ ] 重跑 `go -C server test ./internal/game -run '^TestStaminaClock$' -count=1`，预期 `ok`。

## 任务 2：迁移、按需建档和饮料去重

- [ ] 在 `server/internal/game/stamina_test.go` 追加测试。`walletFileDB` 使用 `t.TempDir()` 并调用 `Migrate`。过期请求重试返回当前状态而非旧余额。

```go
func TestStaminaStorage(t *testing.T) {
    db := walletFileDB(t)
    check(t,db.Exec(`INSERT INTO game_accounts (id,is_bot,username,password_hash,manager,club,coins,films,vouchers) VALUES (1,0,'energy','hash','manager','club',0,0,0)`).Error)
    svc := New(db,false)
    for _, c := range []struct{k string; e,d int64}{
        {"",20,3},{"a",25,2},{"a",25,2},{"b",30,1},{"c",35,0},{"a",35,0},
    } {
        got,err := svc.stamina(1,c.k); check(t,err)
        if got.Energy!=c.e || got.Drinks!=c.d || got.Remaining!=0 { t.Fatal(got) }
    }
    if _,err:=svc.stamina(1,"d"); err==nil { t.Fatal("零库存仍可使用") }
    check(t,Migrate(db))
    got,err:=svc.stamina(1,""); check(t,err)
    if got.Drinks!=0 || got.Energy!=35 { t.Fatal(got) }
}
```

- [ ] 运行 `go -C server test ./internal/game -run '^TestStaminaStorage$' -count=1`，预期缺少 `stamina` 方法。
- [ ] 在 `server/internal/game/stamina.go` 包声明后引入 `time`、`gorm.io/gorm`，追加下列定义。账号锁由外层持有。空键仅用于查询，公开饮料方法须先拒绝空键。

```go
type gameDrinkUse struct {
    OwnerID uint64 `gorm:"primaryKey;autoIncrement:false"`
    RequestID string `gorm:"primaryKey;size:64"`
}
type StaminaView struct {
    Energy int64 `json:"energy"`
    Drinks int64 `json:"drinks"`
    Remaining int64 `json:"remaining_seconds"`
}
func migrateStamina(db *gorm.DB) error {
    return db.AutoMigrate(&gameStamina{}, &gameDrinkUse{})
}
func loadStamina(tx *gorm.DB, owner uint64, now int64) (gameStamina,error) {
    var s gameStamina
    err:=tx.Where("owner_id = ?",owner).Attrs(gameStamina{OwnerID:owner,Energy:20,Drinks:3}).FirstOrCreate(&s).Error
    if err==nil { s.settle(now) }
    return s,err
}
func (svc *Service) stamina(owner uint64,key string) (StaminaView,error) {
    var out StaminaView
    err:=svc.db.Transaction(func(tx *gorm.DB) error {
        if tx.Dialector.Name()=="sqlite" {
            if err:=tx.Exec("UPDATE game_accounts SET id=id WHERE id=? AND is_bot=0",owner).Error; err!=nil { return err }
        }
        var account gameAccount
        if err:=lockedWalletAccountQuery(tx,owner).Select("id").Take(&account).Error; err!=nil { return catalogNotFound(err) }
        now:=time.Now().Unix()
        s,err:=loadStamina(tx,owner,now); if err!=nil {return err}
        if key!="" {
            use:=gameDrinkUse{OwnerID:owner,RequestID:key}
            var count int64
            if err:=tx.Model(&gameDrinkUse{}).Where(&use).Count(&count).Error; err!=nil {return err}
            if count==0 {
                if s.Drinks==0 {return ErrInvalid}
                if err:=tx.Create(&use).Error; err!=nil {return err}
                s.Drinks--; s.Energy+=5; s.settle(now)
            }
        }
        if err:=tx.Save(&s).Error; err!=nil {return err}
        out=StaminaView{s.Energy,s.Drinks,max(int64(0),s.NextAt-now)}
        return nil
    })
    return out,publicError(err)
}
```

- [ ] 在 `server/internal/game/models.go` 的 `migrate` 中将 `return sqliteCatalogTransaction(db, migrateWallet)` 替换为以下两行：

```go
if err:=sqliteCatalogTransaction(db,migrateWallet); err!=nil {return err}
return sqliteCatalogTransaction(db,migrateStamina)
```

- [ ] 同函数最后的 `return migrateWallet(db)` 替换为：

```go
if err:=migrateWallet(db); err!=nil {return err}
return migrateStamina(db)
```

- [ ] 在 `server/internal/game/unified_catalog.go` 的 `UpgradeUnifiedCatalog` 内、`migrateWallet(tx)` 成功后且 `return validateUnifiedBindings(tx)` 之前插入：

```go
if err:=migrateStamina(tx); err!=nil {return err}
```

- [ ] 运行 `go -C server test ./internal/game -run 'TestStamina|TestWalletLegacyMigration' -count=1`，预期全部通过，重复迁移不重置数据。

## 任务 3：认证接口及并发验证

- [ ] 在 `server/internal/api/wallet_test.go` 追加下列用例，复用 `adminFixture`、`walletPlayerAccount` 和已有 `game` 导入。

```go
func TestStaminaHTTP(t *testing.T) {
    c,s:=adminFixture(t)
    anon:=&testClient{t:t,router:c.router}
    anon.call("stamina","","",401,nil)
    a,_:=walletPlayerAccount(t,c.router,s,"energyA","Manager A","Club A")
    b,_:=walletPlayerAccount(t,c.router,s,"energyB","Manager B","Club B")
    var got game.StaminaView
    a.call("stamina/drink",`{}`,"",400,nil)
    a.call("stamina/drink",`{"request_id":"bad key"}`,"",400,nil)
    for i:=0;i<2;i++ {
        a.call("stamina/drink",`{"request_id":"use-1"}`,"",200,&got)
        if got.Energy!=25 || got.Drinks!=2 { t.Fatal(got) }
    }
    b.call("stamina","","",200,&got)
    if got.Energy!=20 || got.Drinks!=3 { t.Fatal(got) }
    b.call("stamina/drink",`{"request_id":"use-1"}`,"",200,&got)
    if got.Energy!=25 || got.Drinks!=2 { t.Fatal(got) }
}
```

- [ ] 运行 `go -C server test ./internal/api -run '^TestStaminaHTTP$' -count=1`，预期未注册接口返回 404。
- [ ] 在 `server/internal/game/stamina.go` 增加 `regexp` 导入和公开方法。请求号限制为小写 ASCII，避免数据库排序规则对大小写处理不同。

```go
var drinkKey = regexp.MustCompile(`^[a-z0-9_-]{1,64}$`)
func (s *Service) Stamina(owner uint64) (StaminaView,error) {return s.stamina(owner,"")}
func (s *Service) Drink(owner uint64,key string) (StaminaView,error) {
    if !drinkKey.MatchString(key) {return StaminaView{},ErrInvalid}
    return s.stamina(owner,key)
}
```

- [ ] 在 `server/internal/api/api.go` 的 `registerContests(v1.Group("/contests"), s)` 后注册两个受保护的路由。

```go
v1.GET("/stamina",func(c *gin.Context){
    state,err:=s.Stamina(c.GetUint64("owner"))
    if err!=nil {fail(c,err);return}
    c.JSON(200,state)
})
v1.POST("/stamina/drink",func(c *gin.Context){
    var input struct{RequestID string `json:"request_id"`}
    if !decode(c,&input) {return}
    state,err:=s.Drink(c.GetUint64("owner"),input.RequestID)
    if err!=nil {fail(c,err);return}
    c.JSON(200,state)
})
```

- [ ] 在 `server/internal/game/stamina_test.go` 追加并发用例，临时库允许十个连接，每次请求共享同一业务键。

```go
func TestStaminaConcurrentDrink(t *testing.T) {
    db:=walletFileDB(t)
    check(t,db.Exec(`INSERT INTO game_accounts (id,is_bot,username,password_hash,manager,club,coins,films,vouchers) VALUES (1,0,'drink','hash','manager','club',0,0,0)`).Error)
    svc:=New(db,false)
    done:=make(chan error,8)
    for i:=0;i<8;i++ {go func(){_,err:=svc.Drink(1,"once");done<-err}()}
    for i:=0;i<8;i++ {check(t,<-done)}
    got,err:=svc.Stamina(1);check(t,err)
    if got.Energy!=25 || got.Drinks!=2 {t.Fatal(got)}
}
```

- [ ] 运行 `go -C server test ./internal/game ./internal/api -run TestStamina -count=3`，预期两个包均为 `ok`，无锁错误。

## 任务 4：独立验收

- [ ] 从项目根执行以下命令，要求格式检查无输出、测试为 `ok`、静态检查退出码为零。格式不一致只修本阶段改动。不要把零匹配当作通过。

```powershell
gofmt -l server/internal/game/stamina.go server/internal/game/stamina_test.go server/internal/game/models.go server/internal/game/unified_catalog.go server/internal/api/api.go server/internal/api/wallet_test.go
go -C server test -count=1 -v -run TestStamina ./internal/game ./internal/api
if ($?) { go -C server test -count=1 ./internal/game ./internal/api }
if ($?) { go -C server vet ./internal/game ./internal/api }
```

- [ ] 记录四个 `TestStamina` 用例名、两个包回归结果和实际改动文件。此阶段不宣称已完成首页、体能扣减或翻牌；仅在临时库验证，不执行正式迁移。
