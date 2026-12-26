param([switch]$Integration)
$ErrorActionPreference = 'Stop'
$project = Split-Path $PSScriptRoot
foreach ($file in '启动后端.bat','启动管理后台.bat') {
    if ((Test-Path -LiteralPath (Join-Path $project $file)) -or ![IO.File]::ReadAllText((Join-Path $PSScriptRoot $file)).Contains('%~dp0launch-local.ps1')) { throw "启动文件路径错误：$file" }
}
$env:CLUB_PORT = $null
. "$PSScriptRoot\launch-local.ps1"
function Reject($action, $pattern) {
    try { & $action } catch { if ($_.Exception.Message -match $pattern) { return }; throw }
    throw "应拒绝：$pattern"
}
Reject { Assert-ServerFiles $PSScriptRoot } 'football-demo.db'
Reject { Assert-Api 404 18080 } '旧版'
Reject { Assert-Api 503 18080 } '未配置'
Reject { Assert-Api 200 5173 } '5173'
Assert-Api 401 18080
if ($port -ne '18080' -or $env:CLUB_PORT -ne '18080') { throw '默认端口应为 18080' }
if ($Integration) {
    $state = Join-Path $env:TEMP ('opencode\launcher-' + [guid]::NewGuid() + '.state')
    if (!(Test-Path -LiteralPath (Split-Path $state))) { throw '缺少临时测试目录' }
    $env:ADMIN_BROWSER_STATE = $state
    $env:ADMIN_BROWSER_PASSWORD = [guid]::NewGuid().ToString()
    $go = Join-Path $env:TEMP 'opencode\football-go-toolchain\go\bin\go.exe'
    $fixture = Start-Process $go -WorkingDirectory $serverDir -ArgumentList 'test -run ^TestAdminBrowser$ -count=1 -timeout 12m ./cmd/football' -PassThru -NoNewWindow
    try {
        $end = [datetime]::UtcNow.AddSeconds(60)
        while (!(Test-Path -LiteralPath $state)) {
            if ($fixture.HasExited -or [datetime]::UtcNow -gt $end) { throw '临时服务未就绪' }
            Start-Sleep -Milliseconds 300
        }
        $url = [uri][IO.File]::ReadAllText($state)
        if ($url.Host -ne '127.0.0.1' -or $url.Port -in 8080,18080) { throw '不是隔离库' }
        Assert-Api (Get-ApiStatus $url.Port) $url.Port
        $body = @{ username='browser-test'; password=$env:ADMIN_BROWSER_PASSWORD } | ConvertTo-Json
        $auth = Invoke-RestMethod -Method Post -Uri "${url}api/login" -Body $body -ContentType 'application/json'
        if (!$auth.token) { throw '隔离登录失败' }
        '隔离管理接口及登录验证通过'
    } finally {
        [IO.File]::WriteAllText("$state.stop", 'stop')
        if ($fixture.WaitForExit(15000)) {
            [IO.File]::Delete($state)
            [IO.File]::Delete("$state.stop")
        }
    }
}
function Test-Listening($port) { $port -in $occupied }
function Get-ApiStatus { $calls.probes++; return 401 }
function Get-Process($Name,$ErrorAction) {
    if ($existing -and 'football' -in $Name -and 'football-*' -in $Name) { @{Id=123} }
}
function Assert-ServerFiles { throw '不应访问存档' }
function Get-LocalCredential { throw '不应读取凭据' }
function Start-Process { throw '不应启动进程' }
$calls = @{probes=0}
$occupied = @(5173,18080)
$Mode = 'Admin'
Reject { Ensure-Server } '5173.*占用'
$occupied = @()
foreach ($Mode in 'Server','Admin') {
    $port = '5173'
    Reject { Ensure-Server } 'CLUB_PORT.*5173'
    $port = '18081'
    $existing = $true
    Reject { Ensure-Server } '已有足球服务实例'
}
Reject { Start-Backend } '已有足球服务实例'
if ($calls.probes) { throw '拒绝启动前不应探测接口' }
$occupied = @(18081)
Ensure-Server
if ($calls.probes -ne 1) { throw '复用同端口后端前应验证管理接口' }
function Get-NetTCPConnection { @{OwningProcess=$owner;LocalAddress='127.0.0.1'} }
function Start-Frontend { [pscustomobject]@{Id=123;HasExited=$false} }
function Stop-LocalProcess($proc) { $calls.stopped += @($proc.Id) }
$owner = 999
Reject { Start-Worker FrontendWorker 5173 } '5173.*其他进程'
$owner = 123
Start-Worker FrontendWorker 5173
if (($calls.stopped -join ',') -ne '123') { throw '只应清理启动失败的本次前端' }
if ($serverDir -ne (Join-Path $project 'server')) { throw '目录定位错误' }
'启动检查通过'
