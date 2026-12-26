# 三维攻防样片实施计划：第一批资源与骨骼验证

> 在当前会话使用 executing-plans 顺序执行，不分派、不提交、不覆盖客户端。

**目标**：先证明 Godot 能从自包含 GLB 读出真实的蒙皮、骨架和可驱动的动作，再筛选足球资源。技术样本不是美术验收品。

**架构**：`tools/match3d` 为独立 Godot 项目，命令行只读输入，禁止访问正式服务。首批用官方测试样本作正例、无动画的蒙皮作反例。专业资源需单独核验授权与动作质量。

**技术栈**：Godot 4.5.1，GDScript，GLTFDocument，Skeleton3D，AnimationPlayer，PowerShell 5.1。

## 任务一：确认资源边界

- [x] 核对 `docs/superpowers/specs/2026-12-22-3d-match-preview-design.md`、`client/project.godot` 和项目内三维文件。不改 `client/runner.gd`、`client/pitch.gd`。
- [x] 核对官方发布页的授权范围、商标和免费版限制。样本只下载到临时目录，来源写入 `tools/match3d/README.md`。

## 任务二：验证导入与骨骼采样

- [x] 新建 `tools/match3d/project.godot`，渲染器 `gl_compatibility`。新建 `tools/match3d/test.gd`，先运行下列断言，缺少检查器时应失败：

```gdscript
const Probe = preload("res://probe.gd")
# 对真实场景先禁用动画，再恢复，分别验证拒绝与通过。
var player = scene.find_children("*", "AnimationPlayer", true, false)[0]
var clips = player.get_animation_library("")
player.remove_animation_library("")
assert(not Probe.inspect(scene).ok)
player.add_animation_library("", clips)
assert(Probe.inspect(scene).ok)
```

- [x] 在项目根目录执行以下命令，样本路径使用本次临时下载的实际路径。首次失败后补齐检查器，再运行相同测试。

```powershell
$godot="$env:TEMP\opencode\football-godot\Godot_v4.5.1-stable_win64.exe"
& $godot --headless --path tools/match3d --script res://test.gd -- "$sample" | Out-String
```

- [x] 新建 `tools/match3d/probe.gd`。`inspect(scene:Node) -> Dictionary` 只接受绑定到非空骨架的蒙皮网格；逐段 `play`，按归一化时间 `seek(time,true)`，比较同一已绑定骨架的局部骨骼变换，排除仅根节点移动。返回 `ok`、骨骼数、蒙皮数、有效片段；空路径、损坏输入和无有效动作返回非零退出码。检查器不承担资源授权及人体自然度评分。
- [x] 正例应输出有效动作名、长度和活动骨骼数；无动画、空场景、错误路径均不得通过。验证退出码，记录复现命令。

## 任务三：足球资源准入与后续分批

- [ ] 使用同一检查器验证有授权的足球运动员及其已重定向动作。对照身材、球衣、头颈、支撑脚、转身和球鞋接触点实机检查，记录来源及可分发范围。缺少模型或动作时暂停人物制作并列明缺口，不用通用样本代替。
- [ ] 通过后单独制定下一批人物计划：`tools/match3d/player.tscn` 和 `motion.gd`，先验收接球、跑动、抢断、滑铲、倒地起身、扑救及原地困惑与静止。原速固定侧视不合格不得进入运镜验收。
- [ ] 场地与时间轴批次：`stadium.tscn`、`timeline.gd`、`ball.gd`，60×40 米、两队各七人、日夜切换、主片与站立抢断分支；验证暂停、慢放、反复定位和脚球接触一致。
- [ ] 运镜与交付批次：`director.gd`、`preview.tscn`，固定侧视和混合镜头对照，1280×720 记录日夜帧时间及硬件，交付本地入口及实机片段。正式战报适配另立规格。
