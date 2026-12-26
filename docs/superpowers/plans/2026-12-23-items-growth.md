# 道具与成长实施计划

**目标**：实现已确认的 `../specs/2026-12-23-items-growth-design.md`。沿用分任务代理和独立复核，非 Git，仅临时库。

**验收记录（第 1 至 5 项均完成）**：Go 全量及 vet 通过，后台 159 项与构建通过，Godot 道具专项零失败，双账号交易专项 61.15 秒，更新 11 张 `docs/club-growth-*.png`。修正旧流程对自动换料和属性取整的断言后，`TestGodot` 全组 236.641 秒通过。未转换真实存档。

**架构**：Go/GORM 负责资产、概率与结算，Vue 管理交易开关，Godot 复用卡面、图标与订单。新编号按普通卡、至尊卡、经验卡、满级卡、强化石、保护膜、不错卡包、传奇卡包、至尊碎片排列为 101..109。

- [ ] 1. `server/internal/game/{exchange,shop,account,models,actions}.go`、`server/internal/api/exchange.go`、`server/internal/cards/rules.go`。先在临时库断言旧 1..8→101、9→102、冻结余量与重启守恒、商城 `price[101]==100 && price[102]==1000`。实现原子转换、交易权限、膜余额和 `min(10000,base+2000)`。运行 `go -C server test -count=1 ./internal/game ./internal/cards ./internal/api`。同步 `docs/exchange-api.md`。
- [ ] 2. `server/internal/game/{actions,models,account}.go` 及比赛结算。先测 `99/100/199/200`、空池回滚、并发重放、经验上限、装备转手。实现服务端道具使用、经验与属性 `floor((base*(100+percent)+50)/100)`，比赛结算每人一次。更新接口说明。运行 `go -C server test -count=1 ./...` 与 `go -C server vet ./...`。
- [ ] 3. `tools/item_icons.py`、`client/assets/items` 从附件提取去数量图标；`admin/src/views/ExchangePage.vue`、`admin/src/components/ExchangeProduct.vue`、`admin/src/api.ts` 先测新编号、权限确认与重试，再接管理。`npm --prefix admin --offline test`、`npm --prefix admin --offline run build`。
- [ ] 4. `client/{bag,lab,enhance_icon,exchange,roster}.gd` 与 `client/tests/exchange.gd`。先测六列、交互、材料概率、碎片版本选择、结果刷新和错误拦截，再实现并运行 `--max-fps 60 --path client --script res://tests/exchange.gd -- --with-bag`。
- [ ] 5. `client/tests/exchange_live.gd`、`server/cmd/football/exchange_client_test.go` 扩展临时服双账号交易与道具实操，保留原断言意图。指定 `GODOT_BIN` 与 `CLUB_SHOTS` 跑 `go -C server test -count=1 -run TestGodotExchange -v ./cmd/football`，核对截图与资产，更新使用文档、复审。
