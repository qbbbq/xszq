param([switch]$Check)
$ErrorActionPreference='Stop'
$env:CLUB_PORT=$null
. "$PSScriptRoot\launch-game.ps1"
$adb=Join-Path $env:TEMP 'opencode\football-godot\sdk\platform-tools\adb.exe'
$mapped=$false
$scratch=$svc=$null
function Connect-TrialUsb {
    # A physical reconnect drops reverse mappings. Never replace another app's rule.
    $devices=@(& $adb devices)
    if ($LASTEXITCODE -or !($devices -match ('^'+[regex]::Escape($serial)+'\s+device\s*$'))) {
        Write-Warning '原手机未连接或未授权。请重新连接同一部手机，解锁并确认 USB 调试。'
        return $false
    }
    $rules=@(& $adb -s $serial reverse --list)
    if ($LASTEXITCODE) { Write-Warning '无法检查手机端口。'; return $false }
    if ($rules -match "\s+tcp:18080\s+tcp:$port\s*$") { return $true }
    if ($rules -match '\s+tcp:18080\s+') { Write-Warning '手机端口 18080 已被其他服务占用，未覆盖。'; return $false }
    & $adb -s $serial reverse --no-rebind tcp:18080 "tcp:$port" | Out-Null
    if ($LASTEXITCODE) { Write-Warning '转发未成功，请检查数据线和 USB 调试授权。'; return $false }
    return $true
}
try {
    if (!(Test-Path -LiteralPath $adb -PathType Leaf)) { throw '找不到 Android SDK 的 adb.exe。' }
    if (!$Check) {
        # Honor DNN-AN00 with the generic Windows WinUSB driver can be invisible
        # to the default backend. Only affect servers started by this launcher.
        if (!$env:ADB_LIBUSB) { $env:ADB_LIBUSB='1' }
        $serial=(& $adb -d get-serialno 2>$null)
        if ($LASTEXITCODE -or !$serial -or $serial -eq 'unknown') { throw '请只连接一部安卓手机，开启 USB 调试并允许本机连接。' }
        $state=(& $adb -s $serial get-state)
        if ($LASTEXITCODE -or $state -ne 'device') { throw '请在手机上确认 USB 调试授权。' }
    }
    $port=Get-FreePort
    $env:CLUB_PORT=[string]$port
    $scratch=(New-Item -ItemType Directory -Path (Join-Path $env:TEMP ('football-usb-' + [guid]::NewGuid()))).FullName
    $exe=Join-Path $scratch 'football.exe'
    Build-Game $exe
    # Avoid blocking game requests on a selected console window's per-request logs.
    $env:GIN_MODE='release'
    $svc=Start-LocalProcess $exe $scratch '-demo' $null
    Wait-LocalService $svc $port @('/v1/lineup','/v1/wallet')
    if ($Check) { Write-Host 'USB 试玩临时服务自检通过，未连接手机。'; return }
    do {
        if ($svc.HasExited) { throw '临时服务已结束，请重新启动试玩。' }
        $mapped=Connect-TrialUsb
        if ($mapped) { Write-Host '已连接。请打开「热血球球·USB试玩」并注册测试账号，保持 USB 连接。' -ForegroundColor Green }
        $choice=Read-Host '断线后重新插好数据线，输入 R 回车恢复连接；直接回车停服并清除临时进度'
    } while ($choice -ne '')
} catch {
    if ($Check) { throw }
    Write-Host "启动失败：$($_.Exception.Message)" -ForegroundColor Red
    [void](Read-Host '按回车关闭窗口')
    exit 1
} finally {
    if ($mapped) {
        try {
            $rules=@(& $adb -s $serial reverse --list 2>$null)
            if ($rules -match "\s+tcp:18080\s+tcp:$port\s*$") { & $adb -s $serial reverse --remove tcp:18080 }
        } catch { Write-Warning '手机已断开，按本机停服流程退出。' }
    }
    Stop-LocalProcess $svc
    if ($scratch -and (Split-Path $scratch -Leaf) -match '^football-usb-[0-9a-f-]{36}$' -and (Split-Path $scratch) -eq (Resolve-Path $env:TEMP).Path) {
        Remove-Item -LiteralPath $scratch -Recurse -Force
    }
}
