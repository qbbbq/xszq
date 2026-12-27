$ErrorActionPreference = 'Stop'
function Require($ok,$message) { if (!$ok) { throw "$scenario : $message" } }
$cmd = [IO.File]::ReadAllText((Join-Path (Split-Path $PSScriptRoot) '启动游戏.cmd'))
Require ($cmd -notmatch 'Start-Sleep -Seconds 2') 'Fixed delay accepts missing lineup/wallet routes'
Require ($cmd.Contains('%~dp0tools\launch-game.ps1" %*')) 'Expected explicit argument forwarding'
foreach ($script in 'launch-game','launch-local','test-launch-local','test-game-check') {
    $bytes = [IO.File]::ReadAllBytes("$PSScriptRoot\$script.ps1")
    Require ([BitConverter]::ToString($bytes,0,3) -eq 'EF-BB-BF') "UTF-8 BOM missing: $script"
}
$env:CLUB_PORT = $null
$env:ADMIN_PASSWORD = 'inherited-test-value'
$env:ADMIN_USERNAME = 'inherited-test-user'
$env:LOCALAPPDATA = 'C:\fake local'
. "$PSScriptRoot\launch-game.ps1"
$launcherMutexName = 'Local\FootballLauncherTest-' + [guid]::NewGuid()
$serverDir = 'C:\fake game\server'
function Test-Path($LiteralPath,$PathType,$Path) {
    if ($Path) {
        Require ($PathType -eq 'Leaf' -and $Path -match '\\\.godot\\imported\\(?:seabreeze|wreath)_(players|field|net|aftermath)\.png-\*\.ctex$') "unexpected path: $Path"
        if ($scenario -eq 'importFailure') { return $false }
        if ($scenario -eq 'incomplete') { return $Matches[1] -ne 'net' -and ($Matches[1] -ne 'players' -or $calls.imports.Count -gt 0) }
        return $scenario -ne $Matches[1] -or $calls.imports.Count -gt 0
    }
    !($scenario -eq 'missing' -and $LiteralPath -like '*football-demo.db')
}
function Test-PlayerAtlasStale { $scenario -eq 'oldAtlas' -and $calls.imports.Count -eq 0 }
function Test-Listening($port) { ($scenario -eq 'busy' -and $port -eq 18080) -or ($scenario -eq 'frontend' -and $port -eq 5173) }
function Assert-NoInstance { if ($scenario -eq 'duplicate') { throw 'duplicate' } }
function Get-LocalCredential { $calls.local++; [pscredential]::new('fake',(ConvertTo-SecureString 'dummy' -AsPlainText -Force)) }
function Build-Game($exe) { Require (!$env:ADMIN_PASSWORD -and !$env:ADMIN_USERNAME) 'build received credentials'; $calls.build=$exe; if ($scenario -eq 'build') { throw 'build' } }
function New-GameProcess($info) {
    # Capture the lazy environment snapshot at simulated process creation.
    [void]$info.EnvironmentVariables
    if ($info.Arguments -like '*--import*') { $calls.imports += $info }
    else { $calls.started += $info }
    $p = [pscustomobject]@{Id=40+$calls.started.Count;HasExited=($scenario -eq 'early');ExitCode=[int]($scenario -in 'failed','importFailure')}
    $p | Add-Member ScriptMethod WaitForExit { $this.HasExited=$true; return $true }
    $p
}
function Stop-Process($InputObject) { $calls.stopped += $InputObject.Id }
function Get-NetTCPConnection($State,$LocalPort,$ErrorAction) {
    @{LocalAddress='127.0.0.1';OwningProcess=if ($scenario -eq 'foreign'){99}elseif ($LocalPort -eq $env:CLUB_PORT){41}else{42}}
}
function Get-ApiStatus($port,$path) {
    $calls.probes += "${port}$path"
    if ($path -eq "/v1/$scenario" -or ($scenario -eq 'proxy' -and $port -eq 5173)) { return 404 }
    return 401
}
function Assert-AdminPage($url) { $calls.page=$url }
function Start-Process($FilePath) { Require (!$env:ADMIN_PASSWORD) 'browser received password'; $calls.browser=$FilePath }
$importCases = 'importFailure','players','field','net','incomplete','oldAtlas','aftermath'
$scenarios = 'missing','busy','frontend','duplicate','build','early','foreign','lineup','wallet','proxy','failed','normal','custom','trial','check','stage'
foreach ($scenario in $scenarios + $importCases) {
    $calls=@{started=@();imports=@();stopped=@();probes=@();local=0}
    $flag=switch ($scenario) { {$_ -eq 'check' -or $_ -in $importCases} {'--check'} trial {'--trial'} stage {'--check-stage'} default {''} }
    $priorCheck = if ($scenario -ne 'check') { 'caller-marker' }
    $env:CLUB_CHECK = $priorCheck
    $port=if ($scenario -eq 'custom') {'18081'} else {'18080'}
    $failure=$null
    try { Invoke-Game $flag } catch { $failure=$_ }
    Require ($env:CLUB_CHECK -ceq $priorCheck) 'CLUB_CHECK not restored'
    Require ($calls.imports.Count -eq [int]($scenario -in $importCases)) "unexpected import count: $failure"
    foreach ($info in $calls.imports + $calls.started) {
        if ($info.Arguments -ne '-demo') {
            Require (!$info.EnvironmentVariables['ADMIN_PASSWORD'] -and !$info.EnvironmentVariables['ADMIN_USERNAME']) 'non-server received credentials'
        }
        if ($info.Arguments -like '*--path*') {
            if ($flag -and $scenario -ne 'trial') { Require ($info.EnvironmentVariables['CLUB_CHECK'] -eq '1') 'Godot missing self-check marker' }
            else { Require (!$info.EnvironmentVariables.ContainsKey('CLUB_CHECK')) 'Godot inherited stale self-check marker' }
        }
    }
    if ($scenario -in 'importFailure','incomplete') {
        Require ($failure -and !$calls.local -and !$calls.started.Count -and !$calls.browser) 'import failure isolation'
        if ($scenario -eq 'incomplete') { Require ($failure -match 'seabreeze_net') 'missing asset diagnostic' }
        continue
    }
    Require (($null -eq $failure) -eq ($scenario -in 'normal','custom','trial','check','stage','players','field','net','oldAtlas','aftermath')) "unexpected result $failure"
    if ($scenario -in 'missing','busy','frontend','duplicate','build') { Require (!$calls.started.Count) 'started despite preflight'; continue }
    $svc=$calls.started[0]
    Require ($svc.Arguments -eq '-demo' -and $svc.EnvironmentVariables['ADMIN_PASSWORD']) 'server credential missing'
    if ($scenario -eq 'early') { Require (!$calls.stopped.Count) 'stopped dead process'; continue }
    if ($scenario -in 'foreign','lineup','wallet','proxy') {
        Require (!$calls.browser -and ($calls.stopped -join ',' -eq $(if ($scenario -eq 'proxy') {'42,41'} else {'41'}))) 'unsafe failure cleanup'
        if ($scenario -eq 'foreign') { Require (!$calls.probes.Count) 'probed foreign process' } else { Require ($failure -match '404') 'missing 404 diagnostic' }
        continue
    }
    Require (($calls.stopped -join ',') -eq '42,41') 'cleanup'
    Require ($calls.probes.Count -ge 4 -and $calls.page) 'missing probes'
    foreach ($info in $calls.started[1..2]) { Require (!$info.EnvironmentVariables['ADMIN_PASSWORD'] -and $info.EnvironmentVariables['CLUB_PORT'] -eq $svc.EnvironmentVariables['CLUB_PORT']) 'child environment' }
    if ($flag) {
        Require (!$calls.local -and !$calls.browser -and $svc.WorkingDirectory -ne $serverDir -and ![IO.Directory]::Exists($svc.WorkingDirectory)) 'isolation'
        if ($scenario -eq 'trial') {
            Require ($calls.started[2].Arguments -eq '--path . -- --local-trial') 'interactive local trial only'
        } else {
            Require ($calls.started[2].Arguments -like '*--headless*--quit-after 4*') 'headless'
        }
        Require ($svc.EnvironmentVariables['APPDATA'] -eq "$($svc.WorkingDirectory)\Roaming") 'profile'
        foreach ($key in 'ADMIN_USERNAME','ADMIN_PASSWORD') {
            $secret = $svc.EnvironmentVariables[$key]
            Require ($secret -match '^[0-9a-f]{32}$') 'expected temporary credential'
            foreach ($info in $calls.started) { Require (!$info.Arguments.Contains($secret)) 'credential in command line' }
        }
        if ($scenario -eq 'stage') { Require (!$calls.build -and $svc.FileName -eq "$serverDir\football-20261222.exe") 'stage target' }
    } else {
        Require ($calls.browser -eq 'http://127.0.0.1:5173/admin/' -and $svc.WorkingDirectory -eq $serverDir -and $svc.EnvironmentVariables['CLUB_PORT'] -eq $port) 'normal launch'
    }
    if ($scenario -ne 'stage') { Require ($calls.build -eq $svc.FileName -and !$svc.FileName.StartsWith($serverDir)) 'temporary build required' }
}
"PASS: $($scenarios.Count + $importCases.Count) mocked game launcher scenarios"
