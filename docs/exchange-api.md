# 交易所 API

成功返回 200 JSON，时间均为 Unix 毫秒。交易写入和 actions 使用 `Content-Type: application/json` 和唯一 `Idempotency-Key` 请求头（非空，最多 128 字节）。拒绝未知字段、重复字段、大小写别名、`null` 和多余 JSON。交易写入不带查询参数，体积上限 32 KiB，actions 为 8 KiB，超限 413。

## 认证和错误

玩家接口需要 `Authorization: Bearer <token>`，管理接口改用独立管理令牌。玩家交易键按账号隔离，管理交易键全局共享，actions 独立。超时原键原参数重试；成功回执是成交当时的快照，刷新资产和列表后再下新单。统一错误结构为：

```json
{"error":"余额不足，无法扣减"}
```

常见 HTTP 状态：400 参数或资产状态错误，401 未登录/令牌失效，404 资源不存在，409 余额、库存、价格、批次、并发状态或幂等键冲突，500 服务错误。重复使用相同幂等键和相同请求会返回首次结果且不会再次扣款；相同键改变请求内容返回 409。

## 查询参数和分页

`quality`、`level`、`min_price`、`max_price` 不筛选时省略；显式传值必须是正整数，传 `0` 返回 400。价格上下限可相等，不能倒置。

分页 GET 可选 `name`（子串）、`kind`（`item`/`card`/`gear`）、`quality`（1 至 8）、`position`（如 CF、GK、FW）、`level`（1 至 9）、`min_price`、`max_price`（含边界）、`page`、`page_size`（1 至 50），默认第 1 页 8 条，ID 倒序。未知或重复参数报错。`listings` 和 `history` 可加 `seller_id`；仅管理员挂单可加 `status=active|expired|sold|cancelled|forced`，历史可加 `buyer_id` 和 `direction=buy|sell|system`。例如 `GET /v1/exchange/listings?kind=card&quality=5&position=CF&page=1&page_size=8`。

球员品质 `quality`：1 绿色、2 优秀、3 球星、4 元老、5 传奇、6 时刻、7 不错、8 至尊。道具没有品质，`item` 只接受 101 普通强化卡、102 至尊强化卡、103 经验卡（中）、104 满级卡、105 强化石、106 卡牌保护膜、107 不错卡包、108 传奇卡包、109 至尊碎片。仅 101、102 默认常驻，单价分别为 100、1000 点券，初始库存各 10000，其他道具需后台定价上架。`product_id` 是独立商品 ID，不是 `item`。装备 `gear_kind=boots|gloves|medal`。所有金额为整数点券，数量为正整数。商品快照字段平铺，零值可选字段省略，`stats` 始终是五个整数。

分页响应的共同字段如下，具体数组见各端点：

```json
{"total":0,"page":1,"page_size":8,"server_time":1797936000000,"listings":[]}
```

### `GET /v1/exchange/rules`

玩家无需请求体：

```json
{"id":1,"min_price":1,"max_price":9999999,"max_listings":10,"hours":72,"fee_bps":500}
```

### `GET /v1/exchange/listings`

显示全服有效挂单，含本人但禁止自购。数组元素也是 `list`、`cancel` 的直接返回对象：

```json
{"total":1,"page":1,"page_size":8,"server_time":1797936000000,"listings":[{"id":12,"seller_id":8,"kind":"item","item":102,"name":"至尊强化卡","stats":[0,0,0,0,0],"quantity":3,"unit_price":3000,"remaining":2,"fee_bps":500,"status":"active","created_at":1797930000000,"expires_at":1798189200000}]}
```

### `GET /v1/exchange/mine`

只返回当前玩家自己的挂单，返回结构与 `listings` 相同。

### `GET /v1/exchange/history`

返回当前玩家的买入、卖出和系统购买历史：

```json
{"total":1,"page":1,"page_size":8,"server_time":1797936000000,"trades":[{"id":31,"source":"system","listing_id":101,"seller_id":0,"buyer_id":8,"kind":"item","item":102,"name":"至尊强化卡","stats":[0,0,0,0,0],"quantity":2,"unit_price":1000,"total":2000,"fee":0,"net":0,"remaining":8,"created_at":1797936000000,"direction":"system","delta":-2000}]}
```

### `GET /v1/exchange/shop`

支持 `status=daily|permanent`，省略时返回两者。系统商城购买不收玩家交易手续费。

```json
{"total":1,"page":1,"page_size":8,"server_time":1797936000000,"batch":{"id":4,"expires_at":1797955200000},"products":[{"id":102,"batch_id":4,"quote_version":1,"stock_version":1,"kind":"card","version_id":301,"name":"示例球员","quality":8,"position":"FW","position_codes":"CF/LW","stats":[100,80,90,70,20],"portrait_file":"301.png","level":1,"stock":1,"unit_price":5000,"enabled":true}]}
```

每件商品独立返回 `quote_version`（报价版本）和 `stock_version`（库存版本），初始均为 1。价格、商品快照或上下架状态改变时递增报价版本，同价重新上架也会使旧报价失效。成交或后台调整余量时递增库存版本，单纯库存变化不影响报价。两者均不同于球员 `version_id` 和精选 `batch_id`。

精选按北京时间零点按需生成，全服共用批次和库存；`batch.expires_at` 是刷新倒计时目标。默认总量 24：至尊 1、传奇 3、时刻 3、元老 4、球星 4、优秀 5、装备 4。精选球员只从品质白名单 `8,5,6,4,3,2` 抽取，不会抽取绿色或不错；默认精选卡为 +1。

### `POST /v1/exchange/list`

```http
Idempotency-Key: list-001
```

```json
{"kind":"item","item":102,"quantity":3,"unit_price":3000}
```

实例卡或装备使用 `instance_id` 且 `quantity` 必须为 1：

```json
{"kind":"card","instance_id":77,"quantity":1,"unit_price":9999}
```

成功返回完整 `Listing` 快照。商品锁定至成交、撤单或过期；不能出售已佩戴、锁定或重复挂单资产。

### `POST /v1/exchange/buy`

```json
{"listing_id":12,"quantity":2,"unit_price":3000}
```

只传确认时单价，不传总价。手续费为挂单累计成交额乘挂牌时 `fee_bps/10000` 向下取整减去已收费用。卖方历史同结构，`direction` 为 `sell`，`delta` 为 `net`。买入返回：

```json
{"id":32,"source":"player","listing_id":12,"seller_id":8,"buyer_id":9,"kind":"item","item":102,"name":"至尊强化卡","stats":[0,0,0,0,0],"quantity":2,"unit_price":3000,"total":6000,"fee":300,"net":5700,"remaining":0,"created_at":1797936000000,"direction":"buy","delta":-6000}
```

### `POST /v1/exchange/cancel`

```json
{"listing_id":12}
```

返回上述 `listings` 元素，`status` 为 `cancelled`，免费释放余量。

### `POST /v1/exchange/shop/buy`

```http
Idempotency-Key: shop-001
```

```json
{"product_id":101,"quantity":2,"unit_price":1000,"quote_version":3}
```

常驻和精选都必须原样提交确认时的 `quote_version` 和 `unit_price`，不传 `stock_version`。缺少版本或版本非正返回 400；报价过期返回 409，即使价格相同。不要静默换成新报价重试。已成交请求超时可原键原参数重放，返回原回执，不受之后的上下架、售罄或换批影响。

直接返回上文 `trades` 系统成交元素，`listing_id` 指商品 ID，`seller_id/fee/net` 均为 0。卡和装备单次最多 100 件，单件返回 `instance_id`，多件刷新 team 获取实例。整单一次扣款、流水和通知，来源 `shop_buy`（玩家交易为 `exchange_buy`、`exchange_sell`）。用商品 ID 校验批次，旧批、变价、下架、缺货返回 409，不减少数量，刷新后重新确认。

## 管理接口

管理员先 `POST /admin/api/login`：

```json
{"username":"operator","password":"test-only-password"}
```

返回 `{"token":"..."}`。以下接口使用 `Authorization: Bearer <admin-token>`，仅 POST 需要 `Idempotency-Key`。

### `GET /admin/api/exchange/rules`

GET 返回以下对象。`POST` 同路径全量更新并返回相同结构，id 可省略。单价 1 至 9999999999，笔数 1 至 10000，小时 1 至 87600，费率 0 至 10000 基点。已有挂单费率和截止时间不变。

```json
{"id":1,"min_price":1,"max_price":9999999,"max_listings":10,"hours":72,"fee_bps":500}
```

### `GET /admin/api/exchange/daily`

返回精选配置：

```json
{"tiers":[
{"quality":8,"count":1,"unit_price":5000,"stock":1,"weights":[1,0,0,0,0,0,0,0,0],"multipliers":[100,200,300,400,500,600,700,800,900]},
{"quality":5,"count":3,"unit_price":2000,"stock":1,"weights":[1,0,0,0,0,0,0,0,0],"multipliers":[100,200,300,400,500,600,700,800,900]},
{"quality":6,"count":3,"unit_price":1500,"stock":1,"weights":[1,0,0,0,0,0,0,0,0],"multipliers":[100,200,300,400,500,600,700,800,900]},
{"quality":4,"count":4,"unit_price":800,"stock":1,"weights":[1,0,0,0,0,0,0,0,0],"multipliers":[100,200,300,400,500,600,700,800,900]},
{"quality":3,"count":4,"unit_price":400,"stock":1,"weights":[1,0,0,0,0,0,0,0,0],"multipliers":[100,200,300,400,500,600,700,800,900]},
{"quality":2,"count":5,"unit_price":100,"stock":1,"weights":[1,0,0,0,0,0,0,0,0],"multipliers":[100,200,300,400,500,600,700,800,900]},
{"quality":0,"count":4,"unit_price":100,"stock":1}]}
```

`POST` 同路径替换并返回完整配置，下批生效。每档一次，count 0 至 100，单品 stock 1 至 10 亿。0 为装备，不传数组；球员两数组均为 9 项，对应 +1 至 +9。权重 0 至 100 万，不能全零；倍率 1 至 100 万，售价为基础价乘倍率除 100 取整，必须在 1 至 9999999999。活动目录同档不足循环选取，空档跳过，不跨品质补位。

### `POST /admin/api/exchange/refresh`

请求体 `{}`，返回新批次：

```json
{"id":5,"expires_at":1797955200000}
```

相同幂等键重放同一批次；旧批次商品立即不可购买。

### `GET /admin/api/exchange/shop`

支持 `status=daily|permanent` 和全部商城筛选，返回与玩家商城相同的 `ShopPage`，包括已下架商品。

### `POST /admin/api/exchange/product`

创建常驻商品时省略或置零 `id`，两个期望版本均必传 0：

```json
{"kind":"item","item":109,"stock":100,"unit_price":3000,"enabled":true,"quote_version":0,"stock_version":0}
```

装备：`{"kind":"gear","gear_kind":"boots","stock":10,"unit_price":200,"enabled":true,"quote_version":0,"stock_version":0}`；球员卡：`{"kind":"card","version_id":301,"level":1,"stock":3,"unit_price":5000,"enabled":true,"quote_version":0,"stock_version":0}`。

编辑、上架和下架均提交完整表单，携带商品 `id` 和打开表单时读取的两个正版本号。缺少版本或取值非法返回 400，任一版本过期返回 409，整单不写入。重新 GET 并让管理员核对当前库存后再提交，禁止用新版本号自动重发旧绝对库存。例：创建后未售出，改价、调整余量并下架：

```json
{"id":101,"kind":"item","item":109,"stock":50,"unit_price":2800,"enabled":false,"quote_version":1,"stock_version":1}
```

库存为绝对余量 0 至 10 亿，单价 1 至 9999999999。更换版本、等级或种类时下架旧商品并新建，避免同价误购。返回示例：

```json
{"id":101,"batch_id":0,"kind":"item","item":109,"name":"至尊碎片","stats":[0,0,0,0,0],"stock":50,"unit_price":2800,"enabled":false,"quote_version":2,"stock_version":2}
```

### `GET /admin/api/exchange/listings`、`GET /admin/api/exchange/history`

分别返回上文 `listings` 和 `trades` 分页 JSON。例 `?seller_id=8&status=forced`、`?buyer_id=9&direction=buy`。历史默认从买方看，`sell` 改为卖方视角；系统成交单独用 `system`。

### `POST /admin/api/exchange/cancel`

```json
{"listing_id":12}
```

管理强制下架，返回状态为 `forced` 的挂单。

### `GET /admin/api/exchange/item-permissions`

返回按编号升序排列的九个对象组成的 JSON 数组，元素如 `{"item":101,"name":"普通强化卡","usage":"强化任意品质球员卡","tradable":true}`。同路径 `POST` 必传 `{"item":101,"tradable":false}` 及幂等键，返回更新后的单个对象。默认全部允许拆分交易。关闭时同事务强制撤销该种有效挂单（`forced`），仅释放未成交余量；禁止新挂单，不影响商城、发放、持有或使用。重新开启不恢复旧单。超时用原键重放后重新查询。

### `GET /admin/api/exchange/items/{owner_id}`

```json
{"items":[{"item":101,"name":"普通强化卡","usage":"强化任意品质球员卡","tradable":true,"available":3,"frozen":0,"locked":false}]}
```

### `POST /admin/api/exchange/grant`

```json
{"owner_id":8,"item":101,"quantity":3}
```

发放 1 至 10 亿个，直接返回上述对应元素。查询实际含九种，此处只示一项。

## 背包、强化和快照

`GET /v1/team` 返回当前资产快照，其中 `cards`、`equipment`、`items`、`wallet` 和 `enhancement_chances` 是交易所页面所需字段：

```json
{"wallet":{"coins":1000,"vouchers":5000,"films":2},"items":[{"item":106,"name":"卡牌保护膜","usage":"球员卡强化失败时消耗并保留材料","tradable":true,"available":1,"frozen":1,"locked":false}],"cards":[{"id":77,"version_id":301,"level":1,"locked":false,"frozen":false,"player_id":null}],"equipment":[{"id":9,"kind":"boots","name":"疾风球鞋","bonus":[8,0,3,4,0],"locked":false,"frozen":false,"player_id":null}],"enhancement_chances":[10000,8500,7000,5500,4000,3000,2000,1000],"supreme_enhancement_chances":[10000,10000,9000,7500,6000,5000,4000,3000],"unread_messages":1}
```

`POST /v1/actions` 也必须带幂等键。保持原操作 `lock`、`unlock`、`wear_gear`、`remove_gear`、`equip`、`unequip`、`dismantle`、`swap`；强化请求示例：

```json
{"kind":"enhance","card_id":77,"expected_level":1,"item":102,"film":true}
```

也可以指定一张同版 +1 卡作为材料：

```json
{"kind":"enhance","card_id":77,"expected_level":1,"material_id":88,"film":false}
```

每次只能选择 `item`、`material_id` 之一，不自动换料。101 和同版 +1 副卡用 `enhancement_chances`，102 用 `supreme_enhancement_chances`（基础加 2000，封顶 10000），按当前等级减一索引。两种强化卡适用于所有品质。成功消耗材料，不耗膜；失败不降级，无膜耗材料，用膜耗膜保材料。106 复用 `wallet.films` 总量，等于 `available + frozen`，不能重复相加；锁定或无可用膜时拒绝 `film:true`。返回：

```json
{"kind":"enhance","card_id":77,"player_id":0,"success":true,"level":2,"chance":10000,"material_consumed":true,"film_consumed":false,"coins_gained":0}
```

`enhance` 无论使用道具 `item` 还是副卡 `material_id`，都必须提交确认时主卡的 `expected_level`（整数 1 至 8）。缺失或越界返回 400，合法但与当前等级不符返回 409。两者均不抽取随机数、不扣材料或保护膜。等级过期后刷新 team 并重新确认，不要自动替换等级重试；超时仍以原键原参数重放。`chance` 为万分比。

强化卡不能招募或佩戴。锁定或解锁三选一：`{"kind":"lock","card_id":77}`、`{"kind":"unlock","gear_id":9}`、`{"kind":"lock","item":101}`。返回如 `{"kind":"unlock","gear_id":9,"success":true,"card_id":0,"player_id":0,"level":0,"chance":0,"material_consumed":false,"film_consumed":false,"coins_gained":0}`。

team 示例只截交易字段；用 `version_id` 查 `versions` 与 `version_profiles`。`frozen` 对实例是布尔值，对道具是数量，`available` 已扣冻结。成交、撤单或到期后重取快照。交易记录使用成交快照，不用当前目录回填。

## 道具与成长

以下均为 `POST /v1/actions`，每行一个独立请求，示例字段必须全部提供，不要额外发送零值字段。沿用玩家令牌、JSON 和 `Idempotency-Key`。取消确认不发请求。超时只用原键、原参数重试；成功后重取 `GET /v1/team`，同步失败只重试读取，不再提交操作。回执、扣料、抽取与发放在同一事务中完成。

```json
{"kind":"use_exp","item":103,"player_id":12,"expected_level":4}
```

`player_id` 是 `players[].id` 实例，不是版本或目录球员编号。`expected_level` 取 `players[].growth_level`，不要用原目录的 `level`（可能为 null）。103 消耗一张增加 1000 经验，104 消耗一张直升 LV30。`experience` 是累计经验 0..29000，`growth_level = 1 + floor(experience/1000)`，未满级时本级进度为 `experience % 1000`。满级拒绝使用。回执例：

```json
{"kind":"use_exp","success":true,"player_id":12,"card_id":0,"level":5,"experience":4200,"chance":0,"material_consumed":true,"film_consumed":false,"coins_gained":0}
```

友谊赛、挑战赛、联赛首次结算时，双方战报中的实际参赛实例各获 100 经验，封顶 29000。未上场、练习、演练、重放和历史比赛不发。比赛完成后刷新 team；已冻结的比赛沿用开赛属性。

### 装备及属性

```json
{"kind":"enhance_gear","item":105,"gear_id":9,"expected_level":0}
```

`equipment[].level` 是 +0..+9，`expected_level` 必传当前值 0..8，含 0。只能强化本人未佩戴、未锁定、未冻结的球鞋、手套、勋章。`team.gear_enhancement_chances` 为 `[10000,9000,8000,7000,6000,5000,4000,3000,2000]`，按当前等级直接索引。每次消耗一颗强化石，失败也返回 HTTP 200、`success:false`、`material_consumed:true`，等级不变。回执与球员卡强化相同，另有 `gear_id`，`card_id` 为 0，`level` 为结果等级。挂单、成交、历史中的 `level` 为装备强化等级（省略即 +0），`stats` 为当时的实际加成；买方保留原实例 ID 和等级。

阵容与悬浮详情直接展示 `players[].stats`，五维逐项等于 `base_stats + growth_bonus + card_bonus + gear_bonus`。目录基础值不改；本体每级（LV1 以上）加 1%，所佩戴球员卡每级加 2%，分别按目录原值计算。每件装备按原加成每级加 10%，`equipment[].bonus` 已含强化。各来源独立四舍五入，百分比提升后的值为 `floor((base*(100+percent)+50)/100)`，不复利。比赛在此基础上再应用站位和阵型规则。

### 开包与碎片

|操作|请求体|
|---|---|
|单开不错或传奇|`{"kind":"open_pack","item":107}` 或 `{"kind":"open_pack","item":108}`|
|全部打开|`{"kind":"open_all","nice_count":2,"legend_count":0}`|
|100 碎片随机|`{"kind":"redeem_random","item":109}`|
|200 碎片自选|`{"kind":"redeem_choice","item":109,"version_id":301}`（编号仅示意）|

全开只处理 107、108，两项数量取确认时对应的 `available`（锁定则按 0，冻结部分已扣除），都必传且至少一项大于 0。数量不符或任一所需卡池为空则整批不扣、不发，不消耗碎片。每包独立等概率、有放回，107 对应品质 7，108 对应品质 5。

碎片两个入口互不替代。用最新 `team.versions` 中 `quality == 8` 且有 `version_profiles[字符串形式的 id]` 的版本做本地搜索和分页，展示名称、`code`、版本 ID、卡面和消耗后余额；自选只传该版本的 `id`，随机不能传 `version_id`。服务端在当前有效至尊目录中校验或等概率抽取，不排除重复。

全部产出为背包内独立、未锁定的 +1 球员卡。`rewards` 按版本 ID 字符串汇总数量，单开或碎片兑换的 `card_id` 为新实例 ID，全开固定为 0，实例清单从 team 刷新。全开示例：

```json
{"kind":"open_all","success":true,"card_id":0,"player_id":0,"level":1,"rewards":{"314":2},"chance":0,"material_consumed":true,"film_consumed":false,"coins_gained":0}
```

参数、归属或目标状态非法返回 400；等级过期、可用道具不足或锁定、全开数量变化、卡池为空、自选版本无效或幂等键冲突返回 409。展示 `error` 并刷新，禁止自动改选版本、材料或数量。后台禁止交易不影响使用。

## 旧道具离线转换

新库直接初始化 v2。旧交易库无 v2 标记时禁止正常启动或自动迁移。真实存档须另行确认；仅在已停服、独占的隔离 SQLite 副本上演练：`go -C server run ./cmd/convert-items -db "<隔离库绝对路径>" -confirm-offline`。无默认路径，不创建数据库，不启动服务。单事务撤销旧道具挂单、停用旧报价，按账号将旧 1..8（含旧至尊）合并为 101，旧 9 转为 102，数量取当前持有总量，不另加冻结余量，锁定取并集。保留历史成交及回执快照，创建新商品并写入版本标记，失败整体回滚；重复执行或重启不再转换或补库存。
