$ErrorActionPreference = 'Stop'
$options = @($args)
$clientDir = Join-Path (Split-Path $PSScriptRoot) 'client'
$launcherMutexName = 'Local\FootballAdminLauncher'

function Get-FreePort {
    $listener = [Net.Sockets.TcpListener]::new([Net.IPAddress]::Loopback,0)
    try { $listener.Start(); $listener.LocalEndpoint.Port } finally { $listener.Stop() }
}
function Wait-LocalService($proc,$number,$paths) {
    $deadline = [datetime]::UtcNow.AddSeconds(90)
    do {
        if ($proc.HasExited) { throw "端口 $number 的进程已退出。请检查启动日志；旧存档请参见 docs/catalog-recovery.md，勿删除存档。" }
        $listeners = @(Get-NetTCPConnection -State Listen -LocalPort $number -ErrorAction SilentlyContinue)
        if ($listeners.Count) {
            if ($listeners.Count -ne 1 -or $listeners[0].OwningProcess -ne $proc.Id -or $listeners[0].LocalAddress -ne '127.0.0.1') {
                throw "端口 $number 已被其他进程占用或监听地址错误。"
            }
            $ready = $true
            foreach ($path in $paths) {
                $status = Get-ApiStatus $number $path
                if ($status -eq 0) { $ready = $false; break }
                if ($status -eq 404) { throw "端口 $number 缺少接口 $path (404)，请检查旧版服务或代理。" }
                if ($status -ne 401) { throw "端口 $number 接口 $path 鉴权响应异常 ($status)，请检查管理员配置和代理。" }
                Write-Host "127.0.0.1:$number$path 401 OK"
            }
            if ($ready -and !$proc.HasExited) { return }
        }
        Start-Sleep -Milliseconds 250
    } while ([datetime]::UtcNow -lt $deadline)
    throw "等待端口 $number 接口就绪超时。"
}
function Get-MissingSeabreezeAsset {
    foreach ($asset in 'seabreeze_players','seabreeze_field','seabreeze_net','wreath_aftermath') {
        if (!(Test-Path -Path "$clientDir\.godot\imported\$asset.png-*.ctex" -PathType Leaf)) { return $asset }
        if ($asset -eq 'seabreeze_players' -and (Test-PlayerAtlasStale)) { return $asset }
    }
}
function Test-PlayerAtlasStale {
    $source = [IO.File]::GetLastWriteTimeUtc("$clientDir\assets\seabreeze_players.png")
    foreach ($file in [IO.Directory]::EnumerateFiles("$clientDir\.godot\imported", 'seabreeze_players.png-*.ctex')) {
        if ([IO.File]::GetLastWriteTimeUtc($file) -ge $source) { return $false }
    }
    return $true
}
function Invoke-Game($action) {
    $check = $action -in '--check','--check-stage'
    $trial = $action -eq '--trial'
    $isolated = $check -or $trial
    $stage = $action -eq '--check-stage'
    $svc = $web = $app = $import = $scratch = $lock = $null
    $held = $false
    $oldRoaming,$oldLocal,$oldPort = $env:APPDATA,$env:LOCALAPPDATA,$env:CLUB_PORT
    $oldCheck = $env:CLUB_CHECK
    try {
        # main.gd checks presence, not the value, before accessing user://music.cfg.
        $env:CLUB_CHECK = if ($check) { '1' } else { $null }
        $dir = $serverDir
        $webPort = 5173
        if ($isolated) {
            $port = Get-FreePort
            do { $webPort = Get-FreePort } while ($webPort -eq $port)
        } else {
            $lock = [Threading.Mutex]::new($false,$launcherMutexName)
            try { $held = $lock.WaitOne(0) } catch [Threading.AbandonedMutexException] { $held = $true }
            if (!$held) { throw '已有启动器实例，请先关闭原游戏。' }
            Assert-NoInstance
            Assert-ServerFiles $dir
        }
        $env:CLUB_PORT = $port
        if ($port -eq $webPort) { throw 'CLUB_PORT 不能与管理后台端口 5173 相同。' }
        foreach ($number in $port,$webPort) {
            if (Test-Listening $number) { throw "端口 $number 已被占用，请先关闭占用程序。" }
        }
        $node = (Get-Command node.exe -ErrorAction SilentlyContinue).Source
        if (!$node -or !(Test-Path -LiteralPath $vite -PathType Leaf)) { throw '请安装 Node.js 22.12+ 或 24，并在 admin 运行 npm ci。' }
        $godot = Join-Path $PSScriptRoot 'Godot_v4.5.1-stable_win64.exe'
        if (!(Test-Path -LiteralPath $godot -PathType Leaf)) { $godot = Join-Path $env:TEMP 'opencode\football-godot\Godot_v4.5.1-stable_win64.exe' }
        if (!(Test-Path -LiteralPath $godot -PathType Leaf)) { throw '找不到 Godot 4.5.1，请参见 client/README.md。' }
        $scratch = (New-Item -ItemType Directory -Path (Join-Path $env:TEMP ('football-run-' + [guid]::NewGuid()))).FullName
        if ($stage) {
            $exe = Join-Path $serverDir 'football-20261222.exe'
            if (!(Test-Path -LiteralPath $exe -PathType Leaf)) { throw "缺少候选程序：$exe" }
        } else {
            $exe = Join-Path $scratch 'football.exe'
            Write-Host '正在构建当前服务端源码...'
            Build-Game $exe
        }
        $gameArgs = '--path .'
        $viteArgs = "`"$vite`" --host 127.0.0.1 --port $webPort --strictPort"
        if ($isolated) {
            $dir = $scratch
            $env:APPDATA = [IO.Directory]::CreateDirectory("$scratch\Roaming").FullName
            $env:LOCALAPPDATA = [IO.Directory]::CreateDirectory("$scratch\Local").FullName
            $credential = [pscredential]::new([guid]::NewGuid().ToString('N'),(ConvertTo-SecureString ([guid]::NewGuid().ToString('N')) -AsPlainText -Force))
            if ($trial) {
                Write-Host '临时试玩：请注册测试账号，退出后本次进度不保留。请保持此窗口开启。' -ForegroundColor Yellow
                $gameArgs += ' -- --local-trial'
            } else {
                $gameArgs += ' --headless --quit-after 4'
            }
            # Disable dotenv and keep Vite's dependency cache out of the developer profile.
            $viteArgs = "--input-type=module -e `"import {createServer} from 'vite'; const s=await createServer({envFile:false,cacheDir:process.env.LOCALAPPDATA+'/vite',server:{host:'127.0.0.1',port:$webPort,strictPort:true}});await s.listen()`""
        } else {
            $credential = Get-LocalCredential
        }
        if (Get-MissingSeabreezeAsset) {
            $import = Start-LocalProcess $godot $clientDir '--headless --path . --import'
            if (!$import.WaitForExit(300000) -or $import.ExitCode) { throw 'Godot 资源导入失败或超时。' }
            $missing = Get-MissingSeabreezeAsset
            if ($missing) { throw "Godot 导入后仍缺少资源：$missing.png 的 .ctex 文件。" }
        }
        if (!$isolated) { Assert-NoInstance; Assert-ServerFiles $dir }
        $svc = Start-LocalProcess $exe $dir '-demo' $credential
        $adminPath = '/admin/api/formations/options'
        Wait-LocalService $svc $port @('/v1/lineup','/v1/wallet',$adminPath)
        $web = Start-LocalProcess $node $adminDir $viteArgs
        Wait-LocalService $web $webPort @($adminPath)
        $url = "http://127.0.0.1:$webPort/admin/"
        Assert-AdminPage $url
        if ($svc.HasExited -or $web.HasExited) { throw '服务在启动游戏前已退出。' }
        if (!$isolated) { Start-Process $url }
        $app = Start-LocalProcess $godot $clientDir $gameArgs
        $deadline = [datetime]::UtcNow.AddSeconds(90)
        while (!$app.WaitForExit(500)) {
            if ($check -and [datetime]::UtcNow -gt $deadline) { throw 'Godot 自检超时。' }
            if ($svc.HasExited -or $web.HasExited) { throw '服务意外退出。' }
        }
        if ($app.ExitCode -or $svc.HasExited -or $web.HasExited) { throw '游戏或本机服务异常退出。' }
    } finally {
        $env:CLUB_CHECK = $oldCheck
        $env:APPDATA,$env:LOCALAPPDATA,$env:CLUB_PORT = $oldRoaming,$oldLocal,$oldPort
        try {
            foreach ($proc in $app,$import,$web,$svc) {
                try { Stop-LocalProcess $proc } catch { Write-Warning "清理进程失败：$_" }
            }
            if ($scratch) { Remove-Item -LiteralPath $scratch -Force -Recurse }
        } finally {
            if ($held) { $lock.ReleaseMutex() }
            if ($lock) { $lock.Dispose() }
        }
    }
}
try {
    if ($options.Count -gt 1 -or ($options.Count -and $options[0] -notin '--check','--check-stage','--trial')) { throw '仅支持 --check、--check-stage 或 --trial。' }
    if ($options.Count) { $env:CLUB_PORT = $null }
    . "$PSScriptRoot\launch-local.ps1"
    if ($MyInvocation.InvocationName -eq '.') { return }
    Invoke-Game $options[0]
} catch {
    Write-Host "启动失败：$($_.Exception.Message)" -ForegroundColor Red
    if (!$options.Count -or $options[0] -eq '--trial') { [void](Read-Host '按回车关闭窗口') }
    exit 1
}
