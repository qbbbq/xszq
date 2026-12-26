# 本机双击启动实现计划

按已选择的当前会话方式，使用 executing-plans。目标是从任意目录运行两个入口，不覆盖旧游戏启动器。采用 ASCII 批处理入口和带 BOM 的 Windows PowerShell 5.1 调度脚本，使用 Go、Node、Vite 及当前 Windows 用户的凭据存储。

1. 在 `tools/test-launch-local.ps1` 先写隔离回归。运行 `powershell -NoProfile -File tools/test-launch-local.ps1`，没有入口应失败。验证从其他目录调用、缺少原库拒绝启动、404/503/未知服务拒绝、401 管理鉴权可用、重复启动复用。
2. 新建 `启动后端.bat` 和 `启动管理后台.bat`，通过 `"%~dp0tools\launch-local.ps1"` 分别传入 `Server` 和 `Admin`。错误时暂停。共享脚本通过 `$PSScriptRoot` 取根目录，检测端口；只在后端子进程读取 `Import-Clixml` 凭据、设置环境并 `go -C $server run ./cmd/football -demo`。前端使用项目 Vite 的 `--strictPort`。等待有超时，确认页面和代理再打开浏览器，不结束已有进程。
3. 使用 `Export-Clixml -NoClobber` 初始化项目外用户配置。复跑隔离测试及实际入口检查，记录使用方式到 `admin/README.md`。现有 503 只提示如何停止旧实例，不强制接管。无 Git 操作。
