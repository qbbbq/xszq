# 商城与友谊赛统一翻牌实施计划

**目标：** 两处用相同代码绘制 119 × 162 卡片。

**架构：** `client/reward_cards.gd` 继承 `ui.gd`，提供牌桌、单张牌、翻转和中奖标记。`friendly_reward.gd` 与 `shop_draw.gd` 继承它，各自保留原有请求、结算与恢复逻辑。

**技术栈：** Godot 4.5、Go 隔离服。

- [ ] `client/tests/shop_draw.gd` 核验两包卡背材质、尺寸、姓名与品质框、对勾及跳过复位。用旧版本运行确认测试能识别差异。
- [ ] 迁移友谊赛绘制函数，共享 `draw_back`、`draw_face`、`highlight` 与每半程 0.3 秒的翻转。商城按 134 像素间隔排五列，双排留出对勾；保留巨星额外展示。
- [ ] 运行 `res://tests/friendly_rewards.gd`、`res://tests/shop_draw.gd` 及设置 `GODOT_BIN` 的 `go test ./cmd/football -run TestGodotShopDraw -count=1`，检查发卡及扣款。
