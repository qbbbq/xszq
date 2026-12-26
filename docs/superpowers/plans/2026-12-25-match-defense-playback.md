# 第四批：战报采样与海风球场窗口演示

依据[防守设计 §3–4、6](../specs/2026-12-25-match-defense-motion-design.md)和[总控表](2026-12-25-match-defense-motion.md)。演示只用包内测试生成的战报和独立 Godot 入口；不选用正式模型、不连接服务器、不开数据库、不结算。第五批才做专属动作匹配及替换效果。

- [x] 先在 `client/tests/defense_motion.gd` 构造主战报和可选段，验证原序号、同刻位置、半开区间、尝试与控制优先级、球和相机边界、暂停/倒带和降级。首轮失败为“真实跑位和镜头尚未接入 Practice”。
- [x] `Practice` 校验并装载，`DefenseTrack` 按人合并主坐标和可选路径并索引；`Motion` 采样事实，`match_actions.gd` 按米数、时机和事件选择唯一身体动作；`match_camera.gd` 从同一比赛毫秒采样跟球窗口。无合法轨道沿旧路径播放。保持展示时间映射和正式入口不变。
- [x] `python -B tools/seabreeze_art.py --check`：两张 1280×680 球场及前网，3744×2800 图集，14 人 × 24 姿态 × 12 帧。`match_art.gd` 统一透视、脚底、触点、球影及深度。`Pitch` 分层绘制，屏幕信息不跟随世界变换。默认关提示和号码，不依赖光效。
- [x] `TestDefenseWindowReport` 显式导出内存模拟结果供独立窗口脚本读取；按真实职责、尝试和事件找片段，支持切换、全场、重播、定位、倍速。无常驻临时服务，不把测试战报装入客户端。
- [x] Godot 4.5.1：`& $env:GODOT_BIN --headless --audio-driver Dummy --path client --script res://tests/defense_motion.gd` 及 `defense_track/attribute_replay/album_bond_replay/motion/preview/court_players` 回归。`go -C server test -count=1 -v ./internal/match -run '^(TestDefenseTraceGodot|TestDefenseTraceIsolation|TestMotionWire|TestAttributeReplay)$'` 运行跨端测试，另做比赛包回归与 vet。
- [x] 非无头 `--resolution 1152x648` 实测 1× 普通视角、0.5/2/4×、暂停、回看、重播、耗时、截图。独立规格与质量审查反例已加测、修复并复审通过。

## 观看与复测

双击根目录 `海风球场.cmd`；[静音窗口录像](../../seabreeze-defense.mp4) 为 1×、无提示、1152×648、60 帧/秒，20.05 秒，四个片段并非同一次攻防。窗口从同一场内存模拟里选取清晰例子，不挪动球或人物。前四个按钮按比赛时间等时轮播；“全场”保留原 `playback_times()`，1× 把 90 分钟压至 120 秒，不能将两者的动作可读性等同。拖动定位并暂停，空格切换播放，左右键各 250 毫秒，R 重播，H 开关提示，Esc 退出。提示用箭头和战报内球员初始属性，不显示隐藏判定，不代表即时加成。

```powershell
$env:Path="$(Get-Location)\tools\go\bin;$env:Path"
$env:GODOT_BIN="$env:TEMP\opencode\football-godot\Godot_v4.5.1-stable_win64_console.exe"
$env:CLUB_SHOTS=$null; $env:CLUB_WIDE_SHOTS=$null
& $env:GODOT_BIN --audio-driver Dummy --path client --resolution 1152x648 --script res://tests/defense_motion.gd
powershell.exe -NoProfile -ExecutionPolicy Bypass -File tools/seabreeze.ps1 -Check
go -C server test -count=1 -timeout 5m ./internal/match
go -C server vet ./internal/match
```

## 本地记录

- 均值阵容桥接：1222 段、186 次尝试；旧种子 12 保持 310737 字节、1096 事件。演示为双向镜像、队内速度/侵略/抢断/意识有差异的另一阵容，1173 事件，1812 段，1048 个不同毫秒的最后坐标组全数核对，310/310 次尝试符合对应姿势。检查四段关键时刻前后截图；被接球队员遮住的未及示例由可见性筛选排除，不改事实。
- 窗口 `PASS: 防守动作`、`PASS: 海风球场窗口`，GTX 1050 Ti，60 帧上限；1× 实时轮播 1200 帧 / 19976 毫秒，四位焦点分别看到 49、46、37、20 个不同动作帧。1/2/4/0.5× 各 60 次等步进采样均值 0.840/0.815/0.823/0.829 毫秒，帧间隔中位 16.67/16.69/16.66/16.65 毫秒，P95 为 17.28/17.00/17.04/17.00 毫秒。实播计时不含独立录像编码。
- 规格审查先复现 79.70 像素人球分离、同刻惯性吞射门及扑救高度、终场回拖漏刷。修复控球段同步、`last` 坐标与 `play` 有效动作索引分离及清除旧结算层。质量复审补测缺少单类轨道时不启动四段演示，窗口自检同时要求退出码、成功标记和无错误泄漏。两个独立复审通过。
- 比赛包、`vet`、四项旧快照回归、Godot 七个离线脚本均有成功结果。原 `attribute_replay/album_bond_replay/preview` 各有 1 个退出未释放资源，不高于既有基线，新测试未见泄漏。首次编辑器资源导入异常退出，随后单线程导入完成，编辑器退出报告 1 个未释放资源；曾发现两个脚本为空字节，已从当次读取及补丁恢复并对新旧播放器重测。未执行部署、正式库操作或全赛事启用。
- [ ] 用户以正常速度实看并确认人物及攻防可读性。技能专属、变体目录及完整联调分别留第五、六批。
