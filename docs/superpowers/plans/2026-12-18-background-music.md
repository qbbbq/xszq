# 五首背景音乐实施计划

> 已确认连续播放方案。使用 subagent-driven-development 与测试驱动；本地无 Git，不提交或创建分支。

**目标**：登录页自动播放，跨页面不重启，固定五首首尾循环，开关可持久化。

**架构**：`client/main.gd` 在页面及弹窗之外只挂载一次 `client/music.gd`。单个 AudioStreamPlayer 按 finished 信号切曲，播放位置由 stream_paused 保留。只存 `user://music.cfg` 的布尔值。Godot 4.5.1 导入本地 MP3，Python 只用于准备副本。

- [x] `client/tests/music.gd`：启动真实主场景；以独立 `music_settings_path` 避免写玩家设置。检查 `ui.music.player` 的 stream、playing、播放位置；对每首 `player.seek(player.stream.get_length()-0.6)` 观察自然结束和 1→2→3→4→5→1；验证暂停、重开、缺曲跳过。运行 `& $env:GODOT_BIN --headless --path client --script res://tests/music.gd` 确认播放器缺失，再实现。
- [x] `tools/import_music.py` 按设计文档的原文件名生成 `client/assets/music/01.mp3` 至 `05.mp3`，只复制、不转码、不修改原件，核对摘要。`python tools/import_music.py` 后执行 `& $env:GODOT_BIN --headless --path client --import --quiet`。
- [x] `client/music.gd` 使用 `ResourceLoader.exists` 与 `load` 读取单首、关闭单曲循环，至多查找一轮。`main.gd` 仅 `_ready` 初始化；音乐按钮在页面层外，适配宽屏；`match_status.gd` 避免蓝队面板覆盖。测试真实点击与写入失败、无曲状态。
- [x] `client/tests/flow.gd` 隔离设置，验证登录/阵容/图鉴/比赛/退出后仍是同一播放节点，实机截图检查点击区域。`go -C server test -count=1 -run TestGodotFlow -v ./cmd/football` 用临时库。离线测试、实机音频、启动验证后更新 `client/README.md`。

验收：五份 SHA-256 一致；Godot 窗口及无窗口均检测到五首混音信号，曲尾跳转测试通过。窄屏主城、背包和研究所按钮避让验证通过。两类账号图形联调 46.622 秒通过，启动器自检通过。截图 `docs/club-login.png`、`docs/club-music-muted.png`、`docs/club-red-black-drill.png`。
