# 收藏册与浅金按钮实施计划

> 执行方式：使用 superpowers:subagent-driven-development 按任务实施并审查。项目非 Git，直接在当前工作区按文件分工，测试使用隔离数据。

**目标：** 接入已确认的双页球员图鉴与浅金深字操作按钮，删除强化窗口两个废弃入口。

**架构：** 共用按钮在 `ui.gd` 统一提供基础样式，`main.gd` 保留弹窗调用约定。`album.gd` 使用真实目录和悬停控件，沿用 `app.layer`、`AlbumSearch`、`AlbumDetail`、`AlbumPortrait` 和现有演练调用。卡片、快照和比赛协议不变。

**技术栈：** Godot 4.5.1、GDScript、Pillow、Go 隔离联调。

### 1. 公共按钮与旧入口

- [x] `client/tests/buttons.gd` 添加离线测试，检查主次按钮文字对比、禁用样式、透明热区和废弃入口。旧版先跑红，换人按钮下沿的重叠点击也单独复现后修正。
- [x] `client/ui.gd` 统一 `button(...,primary,enabled,px)` 的浅金与黑银材质，`client/main.gd` 中 `dialog_button` 透传 primary。`login.gd`、`bag.gd`、`lab.gd`、`lineup.gd` 移除旧红色覆盖，保留原事件、尺寸与禁用行为。`tools/lab_art.py` 及面板资源去掉两项图案，`lab.gd` 删除两项热区。Godot 导入与新增离线测试通过。

### 2. 双页图鉴

- [x] 在 `client/tests/album_book.gd` 校验 `AlbumSpine`、未选字体相同、筛选重置、持有进度和详情数值。运行 `& $env:GODOT_BIN --headless --path client --script res://tests/album_book.gd`，旧版失败，新版通过。
- [x] `client/album.gd` 用 `i%4` 和 `i/4` 定位 12 项，在两列之间留装订槽；用 `R.collected_versions` 和 `owned_count` 更新金色进度，标签不再读取品质色。保留排序与 3 层父节点搜索框结构。详情用 `WebCard.effect_lines(data)` 保留说明，五维条 `clampf(value / 200.0,0,1)`，#105、#301 保留原请求与返回；清空条件调用 `select_filters(0,"")`。离线按钮、图鉴、流程、演练、悬停、网页资料回归通过。

### 3. 交付

- [x] 运行 `& $env:GODOT_BIN --path client --script res://tests/widescreen.gd`，登录与主城六尺寸通过。设置 `$env:CLUB_SHOTS="$pwd\docs"` 后运行 `go -C server test -count=1 -run TestGodotFlow -v ./cmd/football`，normal、lineup-a、preview、hover 四项通过（121.07 秒）。核对实机与定稿，检查两个旧入口无残影、无点击区，演练与返回通过。更新 `client/README.md` 并复核。
