param([ValidateSet('Server','Admin','BackendWorker')]$Mode = 'Server')
$ErrorActionPreference = 'Stop'
$rootDir = Split-Path $PSScriptRoot
$serverDir = Join-Path $rootDir 'server'
$adminDir = Join-Path $rootDir 'admin'
$vite = Join-Path $adminDir 'node_modules\vite\bin\vite.js'
$env:ADMIN_PASSWORD = $null
$env:ADMIN_USERNAME = $null
$adminUrl = 'http://127.0.0.1:5173/admin/'
$port = if ($env:CLUB_PORT) { $env:CLUB_PORT } else { '18080' }
if ($port -notmatch '^[1-9][0-9]{0,4}$' -or [int]$port -gt 65535) { throw 'CLUB_PORT 必须是 1～65535 的端口。' }
$port = [string][int]$port
$env:CLUB_PORT = $port

function Assert-ServerFiles($dir) {
    foreach ($name in 'football-demo.db','go.mod','cmd\football\main.go') {
        $path = Join-Path $dir $name
        if (!(Test-Path -LiteralPath $path -PathType Leaf)) { throw "找不到 $path，已停止，避免创建空存档。" }
    }
}
function Test-Listening($port) {
    return [bool]([Net.NetworkInformation.IPGlobalProperties]::GetIPGlobalProperties().GetActiveTcpListeners() | Where-Object Port -eq $port)
}
function Get-ApiStatus($port, $path='/admin/api/formations/options') {
    # 无令牌只读请求：不向未知端口发送任何凭据。
    $req = [Net.HttpWebRequest]::Create("http://127.0.0.1:$port$path")
    $req.Proxy = $null
    $req.Timeout = 2500
    $req.ReadWriteTimeout = 2500
    $req.AllowAutoRedirect = $false
    try { $res = $req.GetResponse() } catch [Net.WebException] { $res = $_.Exception.Response }
    if (!$res) { return 0 }
    try {
        $status = [int]$res.StatusCode
        if ($status -eq 401) {
            $body = [IO.StreamReader]::new($res.GetResponseStream()).ReadToEnd()
            $expected = if ($path.StartsWith('/admin/')) { '管理员账号密码错误或登录已失效' } else { '账号密码错误或登录已失效' }
            if ($res.ContentType -notmatch '^application/json' -or ($body | ConvertFrom-Json).error -ne $expected) { return -1 }
        }
        return $status
    } finally { $res.Dispose() }
}
function Assert-Api($status, $port) {
    switch ($status) {
        401 { return }
        503 { throw "端口 $port 的服务管理功能未配置或不可用。请在原后端窗口按 Ctrl+C，再双击启动管理后台。" }
        404 { throw "端口 $port 缺少管理接口，可能是旧版游戏服务。请先关闭旧服务再重试。" }
        default { throw "端口 $port 无法确认是本项目的管理服务（状态 $status）。请检查占用或代理配置。" }
    }
}
function Start-Worker($jobMode, $port) {
    $frontend = $jobMode -eq 'FrontendWorker'
    if ($frontend) {
        if (Test-Listening $port) { throw "端口 $port 已被占用，请先关闭原前端。" }
        $worker = Start-Frontend
    } else {
        $arguments = '-NoProfile -ExecutionPolicy Bypass -File "' + $PSCommandPath + '" BackendWorker'
        $worker = Start-Process powershell.exe -ArgumentList $arguments -WorkingDirectory $rootDir -PassThru
    }
    try {
        $until = [DateTime]::UtcNow.AddSeconds(90)
        do {
            if ($worker.HasExited) { throw "端口 $port 的启动进程已退出，请检查服务窗口。" }
            if ($frontend) {
                $listeners = @(Get-NetTCPConnection -State Listen -LocalPort $port -ErrorAction SilentlyContinue)
                if ($listeners.Count) {
                    if ($listeners.Count -ne 1 -or $listeners[0].OwningProcess -ne $worker.Id -or $listeners[0].LocalAddress -ne '127.0.0.1') {
                        throw "端口 $port 已被其他进程占用或监听地址错误。"
                    }
                    return
                }
            } elseif (Test-Listening $port) { return }
            Start-Sleep -Milliseconds 400
        } while ([DateTime]::UtcNow -lt $until)
        throw "等待端口 $port 超时，请查看服务窗口。"
    } catch {
        if ($frontend) { Stop-LocalProcess $worker }
        throw
    }
}
function Assert-NoInstance {
    if (Get-Process -Name 'football','football-*' -ErrorAction SilentlyContinue) {
        throw '已有足球服务实例，请先退出旧游戏或停止原服务。'
    }
}
function Assert-BackendPort {
    if ($port -eq '5173') { throw 'CLUB_PORT 不能与管理后台端口 5173 相同。' }
}
function Ensure-Server {
    Assert-BackendPort
    if ($Mode -eq 'Admin' -and (Test-Listening 5173)) { throw '端口 5173 已被占用，无法确认代理目标，请先关闭原前端。' }
    if (!(Test-Listening $port)) {
        Assert-NoInstance
        Assert-ServerFiles $serverDir
        Start-Worker BackendWorker $port
    }
    Assert-Api (Get-ApiStatus $port) $port
    "后端已就绪：http://127.0.0.1:$port/admin/"
}
function Get-GoTool {
    $localGo = Join-Path $PSScriptRoot 'go\bin\go.exe'
    if (Test-Path -LiteralPath $localGo -PathType Leaf) { return $localGo }
    $go = (Get-Command go.exe -CommandType Application -ErrorAction SilentlyContinue).Source
    if (!$go) { $go = Join-Path $env:TEMP 'opencode\football-go-toolchain\go\bin\go.exe' }
    if (!(Test-Path -LiteralPath $go -PathType Leaf)) { throw '找不到 Go，请将 Go 1.26 解压到 tools\go 或安装后加入 PATH。' }
    return $go
}
function Get-LocalCredential {
    $credentialFile = Join-Path $env:LOCALAPPDATA 'FootballAdmin\local.credential.xml'
    if (!(Test-Path -LiteralPath $credentialFile)) {
        $new = Get-Credential -Message '首次使用，请设置本机后台管理员账号和密码'
        if (!$new -or !$new.Password.Length) { throw '未设置管理员凭据。' }
        [void][IO.Directory]::CreateDirectory((Split-Path $credentialFile))
        $new | Export-Clixml -LiteralPath $credentialFile -NoClobber
    }
    $credential = Import-Clixml -LiteralPath $credentialFile
    if (!$credential.UserName -or !$credential.Password.Length) { throw '本机管理员配置无效，请重新设置。' }
    return $credential
}
function Build-Game($exe) {
    $go = Get-GoTool
    & $go -C $serverDir build -mod=readonly -o $exe ./cmd/football
    if ($LASTEXITCODE) { throw 'Go 构建失败，请检查工具链和依赖。' }
}
function New-GameProcess($info) { [Diagnostics.Process]::Start($info) }
function Start-LocalProcess($file,$dir,$arguments,$credential) {
    $info = [Diagnostics.ProcessStartInfo]::new($file,$arguments)
    $info.UseShellExecute = $false
    $info.WorkingDirectory = $dir
    if ($credential) {
        $info.EnvironmentVariables['ADMIN_USERNAME'] = $credential.UserName
        $info.EnvironmentVariables['ADMIN_PASSWORD'] = $credential.GetNetworkCredential().Password
        $info.EnvironmentVariables['ADMIN_WEB_DIR'] = Join-Path $adminDir 'dist'
    }
    New-GameProcess $info
}
function Stop-LocalProcess($proc) {
    if ($proc -and !$proc.HasExited) {
        Stop-Process -InputObject $proc
        $proc.WaitForExit()
    }
}
function Start-Backend {
    Assert-BackendPort
    Assert-NoInstance
    Assert-ServerFiles $serverDir
    if (Test-Listening $port) { throw "$port 已被占用，不重复启动。可设置 CLUB_PORT 为其他空闲端口。" }
    $exe = Join-Path $env:TEMP ("football-" + [guid]::NewGuid() + '.exe')
    $svc = $null
    try {
        Build-Game $exe
        $credential = Get-LocalCredential
        Assert-NoInstance
        Assert-ServerFiles $serverDir
        '正在运行后端源码。保留此窗口，按 Ctrl+C 停止。'
        $svc = Start-LocalProcess $exe $serverDir '-demo' $credential
        while (!$svc.WaitForExit(500)) {}
        if ($svc.ExitCode) { throw '后端已退出，请勿删除存档；参见 docs/catalog-recovery.md。' }
    } finally {
        Stop-LocalProcess $svc
        [IO.File]::Delete($exe)
    }
}
function Assert-AdminPage($url) {
    $page = Invoke-WebRequest -UseBasicParsing -Uri $url -TimeoutSec 5 -MaximumRedirection 0
    $html = [Text.Encoding]::UTF8.GetString($page.RawContentStream.ToArray())
    if ($html -notlike '*<meta name="application-name" content="football-club-admin"*' -or $html -notlike '*/admin/src/main.ts*') { throw "$url 不是本项目的管理页面。" }
}
function Start-Frontend {
    $node = (Get-Command node.exe -ErrorAction SilentlyContinue).Source
    if (!$node) { throw '请先安装 Node.js 22.12 或 24。' }
    if (!(Test-Path -LiteralPath $vite)) { throw '请在 admin 目录运行 npm ci 安装依赖。' }
    Start-Process $node -WorkingDirectory $adminDir -ArgumentList "`"$vite`" --host 127.0.0.1 --port 5173 --strictPort" -PassThru
}
if ($MyInvocation.InvocationName -eq '.') { return }
try {
    if ($Mode -eq 'BackendWorker') { Start-Backend; return }
    $lock = [Threading.Mutex]::new($false,'Local\FootballAdminLauncher')
    try {
        try { $held = $lock.WaitOne(0) } catch [Threading.AbandonedMutexException] { $held = $true }
        if (!$held) { throw '另一个启动窗口正在准备服务，请稍候。' }
        Ensure-Server
        if ($Mode -eq 'Admin') {
            Start-Worker FrontendWorker 5173
            Assert-Api (Get-ApiStatus 5173) 5173
            Assert-AdminPage $adminUrl
            Start-Process $adminUrl
        }
    } finally {
        if ($held) { $lock.ReleaseMutex() }
        $lock.Dispose()
    }
} catch {
    Write-Host $_.Exception.Message -ForegroundColor Red
    if ($Mode -like '*Worker') { [void](Read-Host '按回车关闭窗口') }
    exit 1
}
