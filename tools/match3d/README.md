# 三维球员资源预检

这是独立的 Godot 4.5.1 检查工具，不是比赛样片。仅输入来源可信、带骨架和动作的自包含 GLB。不会加载正式客户端。以下命令在项目根目录的 PowerShell 执行。

```powershell
$godot="$env:TEMP\opencode\football-godot\Godot_v4.5.1-stable_win64.exe"
$sample="$env:TEMP\opencode\match3d-cesium-1222.glb"
& $godot --headless --path tools/match3d --script res://probe.gd -- "$sample" | Out-String
```

传入自有球员时将 `$sample` 改为绝对路径。退出码 0 表示至少一个片段的 16 个时间采样中，至少一根有蒙皮绑定的非根骨骼局部变换发生变化。1 表示不能读取或未通过；2 表示参数数量错误。纯动作库需先绑定到目标角色。该检查不能证明权重质量、人体比例、足底接触或动作自然度；采样之间的极短动作也可能漏检。

## 可复现的技术测试

仅使用 [Cesium Man](https://github.com/KhronosGroup/glTF-Sample-Assets/tree/main/Models/CesiumMan)，Cesium，2017，[CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)，[原始声明及商标说明](https://github.com/KhronosGroup/glTF-Sample-Assets/blob/main/Models/CesiumMan/metadata.json)。未在项目中分发样本。测试只在内存中临时切换动画库，不使用其标识制作球衣。

```powershell
if ((Test-Path -LiteralPath "$env:TEMP\opencode") -and !(Test-Path -LiteralPath $sample)) {
    curl.exe -fsSL --max-time 30 -o "$sample" 'https://raw.githubusercontent.com/KhronosGroup/glTF-Sample-Assets/main/Models/CesiumMan/glTF-Binary/CesiumMan.glb'
}
& $godot --headless --path tools/match3d --script res://test.gd -- "$sample" | Out-String
```

预期：空场景、移除动画、只有整体平移均拒绝；原样本 1 个蒙皮、19 根骨骼，2 秒片段中检测到 18 根活动非根骨骼。`test.gd` 专用于该已知样本，不用于未知资源。

## 样片资源状态

- [Quaternius Universal Animation Library](https://quaternius.com/packs/universalanimationlibrary.html)：作者标注 CC0，免费版只覆盖部分内容。仅作为基础移动候选，未下载验证，不能据此认定有足球动作。
- 缺带完整蒙皮、头发和可换球衣的半写实运动员及门将装备；缺接球、带球、护球、站抢、铲球、失衡起身、传射、侧扑及接球落地等配套动作。需确认来源、可修改和分发范围，并在同一骨架上检查脚球、手球、双人接触与连续重心。状态动作可在选定骨架后制作。
