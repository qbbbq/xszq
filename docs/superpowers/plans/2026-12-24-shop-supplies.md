# 商城常驻保护膜与体力水实施计划

> **执行者必读：** 按任务使用 `superpowers:subagent-driven-development` 或 `superpowers:executing-plans` 执行，使用 `- [ ]` 跟踪步骤。

**目标：** 在系统商城常驻区按每张 50 点券出售保护膜、每瓶 10 点券出售体力水，直接增加既有库存，只有使用饮料才加 5 体能，允许超过 20。

**架构：** 复用 `ShopProduct`、`exchange/shop`、`exchange/shop/buy` 和 `exchangeWrite`，在商城已有事务和交易锁内按需补齐两条 `BatchID=0` 的报价。保护膜走 `changeItem`，体力水用仅系统商品支持的 `kind=drink` 写入 `gameStamina.Drinks`，不扩展通用背包目录。客户端继续读 `team`，购买体力水后另读 `stamina`。

**技术栈：** Go、GORM、SQLite memdb、Godot 4/GDScript、PowerShell。

---

依据 `docs/superpowers/specs/2026-12-24-arena-shop-draw-design.md` 第 1 节首条及验收第 2、4 条中的相关要求。只做两项补给。以下均为后续实施步骤，不是本次编写计划时执行的操作。非 Git 工作区，不建分支、不提交。命令从项目根目录执行；不启动部署程序、不使用正式库或正式存档。

## 文件分工

| 路径 | 职责 |
| --- | --- |
| `server/internal/game/shop_test.go` | 修改 `TestShopSale`，新增常驻、购买、回滚和轮换测试，复用现有导入 |
| `server/internal/game/shop.go` | `shop` 补齐常驻报价；`BuyProduct` 在原交易内发放饮料 |
| `server/internal/game/exchange_query.go` | `ExchangeFilter.query` 将饮料归入道具筛选，分页前过滤 |
| `client/tests/exchange.gd` | 离线 Mock 商品、订单及独立体能回读 |
| `client/tests/exchange_live.gd` | 更新 `shop()` 的隔离新库常驻断言 |
| `client/exchange.gd`、`client/exchange_order.gd` | `goods` 的饮料显示、确认说明、数量和回读 |

只读参照：`server/internal/game/item_migration.go:15-42,70-87` 限定道具 101～109，`initializeItems` 只负责初始化，单改它会漏掉已有 v2 库。`inventory.go:57-81,170-186` 中 106 是账号 `films` 的投影；`stamina.go:32-63,77-119` 已处理首次 20 体能、3 瓶、自然恢复、重复使用请求及超额。`exchange.go:234-295` 已加交易锁、账号锁并保存请求回执。`shop_daily.go:116-179` 不改。以上短路径均相对 `server/internal/game/`。

## 任务一：常驻报价与轮换隔离

**修改及测试：** `server/internal/game/shop_test.go`、`server/internal/game/shop.go`、`server/internal/game/exchange_query.go`。

- [ ] **1. 更新新库基线。** 在 `TestShopSale` 第 288 行把 `page.Total != 2` 改为 `page.Total != 4`，保留原有售价、库存、品质及后续交易断言。追加以下测试；用真实查询返回的 ID，不假设插入顺序。

```go
func supplyPage(t *testing.T, s *Service, owner uint64) (ShopProduct, ShopProduct) {
    t.Helper()
    p, err := s.Shop(owner, ExchangeFilter{Status: "permanent", Kind: "item", PageSize: 50})
    check(t, err)
    var film, water ShopProduct
    for _, v := range p.Products {
        if v.BatchID != 0 || !v.Enabled || v.QuoteVersion < 1 || v.StockVersion < 1 {
            t.Fatal(v)
        }
        switch {
        case v.Kind == "item" && v.Item == FilmItem:
            film = v
        case v.Kind == "drink":
            water = v
        }
    }
    if p.Total != 4 || len(p.Products) != 4 || film.ID == 0 || water.ID == 0 ||
        film.UnitPrice != 50 || film.Name != "卡牌保护膜" || water.UnitPrice != 10 ||
        water.Name != "体力水" || water.Item != 0 {
        t.Fatalf("常驻商品错误: %+v", p.Products)
    }
    return film, water
}

func TestShopSuppliesRotation(t *testing.T) {
    s, owner, _ := demoAccount(t)
    now := time.Date(2026, 12, 23, 15, 59, 59, 0, time.UTC)
    s.shopNow = func() time.Time { return now }
    f := ExchangeFilter{Status: "daily", PageSize: 50}
    first, err := s.Shop(owner, f)
    check(t, err)
    film, water := supplyPage(t, s, owner)
    if film.Stock != 10000 || water.Stock != 10000 { t.Fatal(film, water) }
    same, err := s.Shop(owner, f)
    check(t, err)
    if !reflect.DeepEqual(first, same) { t.Fatal("常驻查询改动了当日批次") }
    now = now.Add(time.Second)
    next, err := s.Shop(owner, f)
    check(t, err)
    if next.Batch.ID == first.Batch.ID { t.Fatal("跨日未刷新") }
    for _, page := range []ShopPage{first, next} {
        if page.Total != 24 || len(page.Products) != 24 { t.Fatal(page.Total) }
        for _, v := range page.Products {
            if v.BatchID != page.Batch.ID || v.Kind == "drink" || v.Item == FilmItem { t.Fatal(v) }
        }
    }
    a, b := supplyPage(t, s, owner)
    if a != film || b != water { t.Fatal("轮换覆盖常驻报价") }
}
```

- [ ] **2. 模拟已有 v2 库。** `demoAccount` 使用 `account_test.go:37-48` 的内存库。首次读取商城前用现有管理接口创建一条同价保护膜，只缺饮料；检查不会覆盖已有行，也不会在重读时补满售出库存。

```go
func TestShopSuppliesExisting(t *testing.T) {
    s, owner, _ := demoAccount(t)
    old, err := s.AdminSaveProduct("op", "existing-film", ShopInput{
        Kind: "item", Item: FilmItem, UnitPrice: 50, Stock: 7, Enabled: true,
    })
    check(t, err)
    film, water := supplyPage(t, s, owner)
    if film != old { t.Fatal("已有保护膜被重建", film, old) }
    check(t, Migrate(s.db))
    check(t, CheckItemSchema(s.db))
    a, b := supplyPage(t, s, owner)
    if a != old || b != water { t.Fatal(a, b) }
}
```

- [ ] **3. 确认红灯。** 执行 `go -C server test ./internal/game -run '^TestShop(Sale|SuppliesRotation|SuppliesExisting)$' -count=1 -v`。预期新库只有两项，已有库缺体力水；不能以编译错误替代断言失败。

- [ ] **4. 补齐常驻商品。** 在 `shop.go` 的 `itemProduct` 后新增函数。常驻指不随日期轮换，初始可售库存沿用现有 10000，不是用户持有量。以常驻、资产、单价标识默认报价；已有同价行即使售罄或被停用也不恢复，不改不同价的自定义商品。不要在每日生成器里插入，也不要把 `drink` 编为 110。

```go
func ensureShopSupplies(tx *gorm.DB) error {
    for _, p := range []ShopProduct{
        {Product: itemProduct(FilmItem), Stock: 10000, UnitPrice: 50, Enabled: true},
        {Product: Product{Asset: Asset{Kind: "drink"}, Name: "体力水"}, Stock: 10000, UnitPrice: 10, Enabled: true},
    } {
        var n int64
        if err := tx.Model(&ShopProduct{}).
            Where("batch_id = 0 AND kind = ? AND item = ? AND unit_price = ?", p.Kind, p.Item, p.UnitPrice).
            Count(&n).Error; err != nil { return err }
        if n == 0 {
            if err := expectRows(tx.Create(&p), 1); err != nil { return err }
        }
    }
    return nil
}
```

在 `Service.shop` 已取得 `lockExchange`、校验账号后，`now := s.shopNow()` 前插入。这样未重复执行迁移的 v2 库也会在第一次读常驻或合并列表时补齐，列表计数与取页在同一事务内。

```go
if f.Status == "permanent" || f.Status == "" {
    if err := ensureShopSupplies(tx); err != nil { return err }
}
```

- [ ] **5. 道具筛选与回归。** 在 `exchange_query.go:57-59` 替换原精确种类条件。仅扩大道具查询结果，不放开玩家出售、后台创建或请求参数中的新种类；交易历史同样可按道具查到饮料。

```go
if f.Kind == "item" {
    q = q.Where("kind IN ?", []string{"item", "drink"})
} else if f.Kind != "" {
    q = q.Where("kind = ?", f.Kind)
}
```

执行 `go -C server test ./internal/game -run '^TestShop(Sale|Daily|SuppliesRotation|SuppliesExisting)$' -count=1 -v`，预期全部 PASS，原 101/102 仍为 100/1000 点券，默认每日仍为 24 项。

## 任务二：扣款、入库与使用

**修改及测试：** `server/internal/game/shop_test.go`、`server/internal/game/shop.go:190-261`。

- [ ] **1. 测试购买与使用分离。** `exchange_test.go:15-19` 的 `marketBuyer` 有 10000 点券。先买后查体能，以覆盖首次创建饮料库存；同键重试应返回同笔交易。

```go
func TestShopSuppliesBuy(t *testing.T) {
    s, _, _ := demoAccount(t)
    id := marketBuyer(t, s, "supplies")
    film, water := supplyPage(t, s, id)
    before := snapshot(t, s, id)
    for _, p := range []ShopProduct{film, water} {
        req := ShopPurchase{ProductID: p.ID, Quantity: 2, UnitPrice: p.UnitPrice, QuoteVersion: p.QuoteVersion}
        tr, err := s.BuyProduct(id, p.Name, req)
        check(t, err)
        again, err := s.BuyProduct(id, p.Name, req)
        check(t, err)
        if tr != again || tr.Total != 2*p.UnitPrice || tr.Remaining != p.Stock-2 { t.Fatal(tr, again) }
        req.Quantity = 1
        _, err = s.BuyProduct(id, p.Name, req)
        wantError(t, err, ErrConflict)
    }
    after := snapshot(t, s, id)
    i := FilmItem-NormalItem
    if after.Wallet.Vouchers != 9880 || after.Wallet.Films != before.Wallet.Films+2 ||
        after.Items[i].Available != before.Items[i].Available+2 || len(after.Items) != len(before.Items) {
        t.Fatal(after.Wallet, after.Items)
    }
    a, b := supplyPage(t, s, id)
    if a.Stock != film.Stock-2 || b.Stock != water.Stock-2 { t.Fatal(a, b) }
    h, err := s.ExchangeHistory(id, ExchangeFilter{Direction: "system", Kind: "item"})
    check(t, err)
    if h.Total != 2 || h.Trades[0].Delta != -20 || h.Trades[1].Delta != -100 { t.Fatal(h) }
    st, err := s.Stamina(id)
    check(t, err)
    if st != (StaminaView{Energy: 20, Drinks: 5}) { t.Fatal(st) }
    for _, key := range []string{"use-one", "use-one"} {
        used, err := s.Drink(id, key)
        check(t, err)
        if used != (StaminaView{Energy: 25, Drinks: 4}) { t.Fatal(used) }
    }
    if snapshot(t, s, id).Wallet.Vouchers != 9880 { t.Fatal("使用再次扣款") }
}
```

- [ ] **2. 测试拒单及事务回滚。** 沿用 `shop_test.go:190-201` 的内存库消息写入故障，验证已发货后失败也能撤销；两个商品分别用独立买家。

```go
func TestShopSuppliesRollback(t *testing.T) {
    s, _, _ := demoAccount(t)
    for _, kind := range []string{"item", "drink"} {
        id := marketBuyer(t, s, "reject"+kind)
        film, water := supplyPage(t, s, id)
        p := film
        if kind == "drink" { p = water }
        before := snapshot(t, s, id)
        st, err := s.Stamina(id)
        check(t, err)
        req := ShopPurchase{p.ID, 10000/p.UnitPrice+1, p.UnitPrice, p.QuoteVersion}
        _, err = s.BuyProduct(id, "poor", req)
        wantError(t, err, ErrInsufficientBalance)
        req.Quantity = 1
        bad := req
        bad.UnitPrice++
        _, err = s.BuyProduct(id, "price", bad)
        wantError(t, err, ErrConflict)
        bad = req
        bad.QuoteVersion++
        _, err = s.BuyProduct(id, "quote", bad)
        wantError(t, err, ErrConflict)
        check(t, s.db.Exec(`CREATE TRIGGER fail_supply BEFORE INSERT ON game_messages BEGIN SELECT RAISE(ABORT,'fail'); END`).Error)
        _, err = s.BuyProduct(id, "retry", req)
        if err == nil { t.Fatal("未回滚") }
        check(t, s.db.Exec(`DROP TRIGGER fail_supply`).Error)
        a, b := supplyPage(t, s, id)
        after := snapshot(t, s, id)
        got, err := s.Stamina(id)
        check(t, err)
        h, err := s.ExchangeHistory(id, ExchangeFilter{Direction: "system"})
        check(t, err)
        if h.Total != 0 || a != film || b != water || got != st ||
            !reflect.DeepEqual(before.Wallet, after.Wallet) || !reflect.DeepEqual(before.Items, after.Items) {
            t.Fatal(kind, h, got, after.Wallet)
        }
        _, err = s.BuyProduct(id, "retry", req)
        check(t, err)
    }
}
```

- [ ] **3. 确认红灯。** `go -C server test ./internal/game -run '^TestShopSupplies(Buy|Rollback)$' -count=1 -v`。预期体力水落入未知类型分支，且大数量被实例商品的 100 件限制提前拒绝。

- [ ] **4. 在原订单事务发货。** `shop.go:203` 改为 `if p.Kind != "item" && p.Kind != "drink" && in.Quantity > 100 {`。在 `BuyProduct` 的 `switch p.Kind` 中原 `case "item"` 后增加以下分支。此处 `now` 是毫秒，`loadStamina` 用秒；不能调用另开事务的 `s.Drink`，也不要在购买时增加 `Energy`。保护膜继续由 `changeItem(tx, owner, p.Item, in.Quantity)` 处理。

```go
case "drink":
    if p.BatchID != 0 || p.Item != 0 { return t, ErrInvalid }
    st, err := loadStamina(tx, owner, now/1000)
    if err != nil { return t, err }
    if st.Drinks > math.MaxInt64-in.Quantity { return t, ErrInvalid }
    st.Drinks += in.Quantity
    if err := expectRows(tx.Save(&st), 1); err != nil { return t, err }
```

保留 `saveShopChange`、创建 `Trade` 和 `tradeWallet` 的位置及错误返回，发货、扣款、消息、商品余量和回执一起提交或回滚。

- [ ] **5. 验证。** 执行 `gofmt -w server/internal/game/shop.go server/internal/game/shop_test.go server/internal/game/exchange_query.go`，再执行 `go -C server test ./internal/game -run '^Test(Shop|Stamina)' -count=1 -v`。预期全部 PASS，含同键重放、扣款不足、过期报价、每日刷新竞争和饮料超额使用。

## 任务三：客户端显示和库存回读

**修改及测试：** `client/tests/exchange.gd`、`client/tests/exchange_live.gd`、`client/exchange.gd`、`client/exchange_order.gd`。只用离线 Mock 做自动化，不运行 `exchange_live.gd` 连接默认地址。

- [ ] **1. 准备离线响应。** 在 `client/tests/exchange.gd` 的 `Mock` 成员中加 `var stamina_reads:=0`，在 `send` 的 `match path:` 中加入下列分支。仅在原第 47 行填满八格之后、第 48 行返回之前替换常驻列表末两格，保持原有测试商品和分页。

```gdscript
"stamina":
    stamina_reads+=1
    return {"energy":20,"drinks":5,"remaining_seconds":0}
```

```gdscript
if path=="exchange/shop" and data.get("status")=="permanent":
    rows[6]=product.merged({"id":48,"name":"卡牌保护膜","item":106,"unit_price":50},true)
    rows[7]={"id":49,"name":"体力水","kind":"drink","stock":200,"unit_price":10,"quote_version":3}
```

- [ ] **2. 插入交互测试。** 放在第 232 行原有 `net.writes.size()==4` 断言之后、恢复 `net.product.stock` 前。代码块缩进按目标文件使用制表符。故意不给饮料返回 `item`，验证 UI 不再索引缺失字段。

```gdscript
check(net.query.status=="permanent" and find("Buy48")!=null and find("Buy49")!=null,"常驻补给")
await click("Buy48")
check(find("UnitPrice").text=="50","保护膜单价")
await click("确认购买")
check(net.writes.back()[1]=={"product_id":48,"quantity":1,"unit_price":50,"quote_version":3},"保护膜订单")
var supply_reads:=net.stamina_reads
await click("Buy49")
check(has_text(app.layer,"存入体能饮料，使用时体能 +5，可超过 20"),"说明使用时才恢复")
edit("Quantity","101")
check(not find("确认购买").disabled,"饮料不是实例商品")
edit("Quantity","2")
await click("确认购买")
check(net.writes.back()[0]=="exchange/shop/buy" and net.writes.back()[1]=={"product_id":49,"quantity":2,"unit_price":10,"quote_version":3},"体力水订单")
check(net.stamina_reads==supply_reads+1 and app.stamina.drinks==5 and app.stamina.energy==20,"购买只回读饮料")
```

在 `client/tests/exchange_live.gd:170-172` 替换原查找和断言，不在已有余额序列中额外消费。`client/roster.gd:126-129` 的 `Roster.find` 直接索引字段，饮料的零值 `item` 被 JSON 省略，所以先过滤再按编号查找：

```gdscript
var supplies:Array=permanent.products.filter(func(p):return p.has("item"))
var normal:=Roster.find(supplies,"item",101)
var item:=Roster.find(supplies,"item",102)
if not check(permanent.total==4 and normal.unit_price==100 and item.unit_price==1000 and normal.stock==10000 and item.stock==10000,"常驻商品错误"):return false
var film:=Roster.find(supplies,"item",106)
var water:=Roster.find(permanent.products,"kind","drink")
if not check(film.get("unit_price")==50 and water.get("unit_price")==10 and water.get("name")=="体力水","补给报价错误"):return false
```

- [ ] **3. 确认红灯。** 后续实施时使用 PATH 中的 Godot 4 控制台程序，执行 `godot --headless --path client --script res://tests/exchange.gd`。预期原 `goods()` 访问 `row.item` 出错，或饮料说明、回读断言失败。若缺少 Godot，记录阻塞，不以启动游戏代替。

- [ ] **4. 显示饮料。** 在 `client/exchange.gd:259` 通用道具 `else` 之前加独立分支。复用 `client/home.gd:79-82,118` 的体能图标区域；保护膜继续使用现有 106 图标。

```gdscript
elif row.kind=="drink":
    desc="体能饮料"
    var bottle:=AtlasTexture.new()
    bottle.atlas=preload("res://assets/city_header.png")
    bottle.region=Rect2(1485,43,52,52)
    image(anchor,bottle,14,10,70,70)
    anchor.tooltip_text+="\n使用时体能 +5，可超过 20"
```

- [ ] **5. 修正确认框和同步。** `client/exchange_order.gd:87` 替换为 `if path=="shop/buy" and row.kind not in ["item","drink"]:limit=mini(100,limit)`。在第 102 行 `note` 定义后加下行：

```gdscript
if row.kind=="drink":note="存入体能饮料，使用时体能 +5，可超过 20"
```

在第 172 行 `if key!="":refresh.call()` 前及第 207 行 `refresh.call(...)` 前分别插入下行。前者覆盖结果未知时选择重新同步，后者覆盖正常返回；仅查询，不在本地累加，不重发订单。保留 `exchange.gd:138-168,309-311` 原有 `team` 回读，保护膜和钱包以它为准。`client/stamina.gd:65-80` 已包含请求版本校验。

```gdscript
if key!="" and path=="shop/buy" and goods.kind=="drink":app.stamina.refresh()
```

- [ ] **6. 验证离线 UI。** 分别执行 `godot --headless --path client --script res://tests/exchange.gd` 和 `godot --headless --path client --script res://tests/wallet.gd`。预期退出码均为 0，无 `SCRIPT ERROR` 或 `FAIL:`；原有确认防重、余额同步、使用饮料和断线重试仍通过。

## 任务四：隔离验收

- [ ] **1. 服务端复验。** 执行 `go -C server test ./internal/game ./internal/api -run 'Test.*(Shop|Exchange|Stamina)' -count=1`。预期两包 `ok`。使用测试夹具创建的内存库或临时目录，不传正式库路径。记录命令、退出码和失败用例，不把预期写成实测结果。
- [ ] **2. 后续实机验收前置条件。** 仅在另行获准的临时库、新测试账号和隔离端口上手工验收。先确认客户端目标确实是隔离地址；缺一项即停止，不运行默认启动脚本，不复制正式存档。以下步骤不属于本次文档编写操作。
- [ ] **3. 检查页面。** 打开交易所 → 系统商城 → 常驻商品，核对原有两项及两项补给、图标、单价、道具筛选和购买按钮。切换每日精选再返回，核对精选倒计时、默认 24 个名额、常驻报价及余量；刷新每日批次后仍不互相覆盖。
- [ ] **4. 核对库存。** 记录点券、保护膜、饮料及体能。满 20 时买 2 张膜、2 瓶水，点券共减 120，保护膜和饮料各加 2，体能仍为 20；回到主页打开体能饮料，使用 1 瓶后为 25/20、饮料净增 1、无自然恢复倒计时。重新登录核对钱包、背包 106、饮料和两笔系统购买记录一致。
- [ ] **5. 核对失败路径。** 用低余额测试账号分别尝试购买两项，确认无法成交、余额和双方库存不变；取消确认不发订单。断线后用原请求重试或重新同步，核对同一笔只扣一次、只入库一次。仅在上述检查有证据时勾选完成。
