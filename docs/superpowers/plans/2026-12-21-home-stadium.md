# 首页资源与球场实施计划

> 使用 executing-plans 逐步执行。当前目录无 Git，直接在工作区验证，不提交。

**目标：** 五个等高独立资源槽，体育场进阵容，中心球场只提供友谊赛与联赛。

**架构：** `client/home.gd` 从 TOP 单独取图标并以干净金属底替换旧资源区。`client/main.gd` 统一余额字号和赛事打开保护，`client/competitions.gd` 增加选择模式，复用 `preview("friendly",0)` 和 `league()`，不改接口。

**工具：** Godot 4.5.1、Go 临时服务。

- [x] `client/tests/wallet.gd` 检查五槽、旧人数提示、体育场；`client/tests/widescreen.gd` 更新建筑名；`client/tests/flow.gd` 检查中心球场两项、关闭、底栏完整入口及体育场，原练习赛改用 `ui.start_practice()` 并等待计时开始。
- [x] `home.gd` 绘制五个槽，`venue` 绑定阵容和赛事选择；`tools/clean_city_counter.py` 修复底图，接入 `tools/club_hd.py`。钱包及离线流程通过。
- [x] 窗口化六尺寸通过；检查 `docs/club-home.png`、`docs/club-stadium.png`，更新 `client/README.md`。图形联调首轮 preview 和 hover 失败，第二轮仅 web-album 音乐检查失败，单独复跑 web-album 通过（41.958 秒）。七场景均有通过记录，未取得同轮全绿结果。
