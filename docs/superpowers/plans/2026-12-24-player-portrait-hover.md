# 球员头像与悬浮卡实施计划

**目标：** 列表显示游戏头像，悬停只显示原始资料卡。

**架构：** Vue 复用 NationFace 的 Vite 资源映射；Godot 仅修改公用悬浮层，不改变 WebCard 的详情接口。

**技术栈：** Vue、Vitest、Godot 4.5。

- [ ] 在 `admin/src/views/PlayersPage.test.ts` 验证专属及默认图片，运行 `npm test -- PlayersPage`。在 `admin/src/components/NationFace.vue` 增加列表模式，在 `admin/src/views/PlayersPage.vue` 使用 `<NationFace :player="row" thumbnail />` 替换首字。重测并独立构建。
- [ ] 在 `client/tests/hover.gd`、`hover_live.gd`、`stadium.gd` 断言 `card.size==Vector2(185,224)` 且无附加面板。先运行 `Godot --headless --path client --script res://tests/hover.gd` 验证旧实现失败，再让 `client/player_hover.gd` 的 `_build` 在 `web.render(v,data)` 后结束。回归 hover、stadium、preview、attributes。
