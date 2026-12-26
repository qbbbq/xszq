param([switch]$Check)
$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot
$client = Join-Path $root 'client'
$env:Path = "$PSScriptRoot\go\bin;$env:Path"
$bin = $env:GODOT_BIN
if (!$bin) {
    foreach ($folder in @($PSScriptRoot, "$env:TEMP\opencode\football-godot")) {
        foreach ($exe in 'Godot_v4.5.1-stable_win64_console.exe','Godot_v4.5.1-stable_win64.exe') {
            $candidate = Join-Path $folder $exe
            if (Test-Path -LiteralPath $candidate -PathType Leaf) { $bin = $candidate; break }
        }
        if ($bin) { break }
    }
}
if (!$bin) { throw 'Godot 4.5.1 required. See client/README.md.' }
function Invoke-Viewer([string]$options) {
    $logs = @{}
    if ($Check -and $options.Contains('--script')) {
        $logs.RedirectStandardOutput = Join-Path $scratch 'viewer.log'
        $logs.RedirectStandardError = Join-Path $scratch 'viewer.err'
    }
    $p = Start-Process -FilePath $bin -WorkingDirectory $client -ArgumentList "--path . --audio-driver Dummy $options" -NoNewWindow -Wait -PassThru @logs
    if ($logs.Count) {
        $log = [IO.File]::ReadAllText($logs.RedirectStandardOutput) + [IO.File]::ReadAllText($logs.RedirectStandardError)
        $log
        if (!$log.Contains('PASS: ') -or $log.Contains('ERROR:') -or $log.Contains('leaked at exit')) { throw 'Incomplete window check.' }
    }
    if ($p.ExitCode) { throw "Godot exit code: $($p.ExitCode)" }
}
$scratch = Join-Path $env:TEMP ('seabreeze-' + [guid]::NewGuid().ToString('N'))
if (!(Test-Path -LiteralPath $env:TEMP -PathType Container)) { throw 'TEMP not found' }
[void](New-Item -ItemType Directory -Path $scratch)
try {
    $env:CLUB_DEFENSE_WINDOW = Join-Path $scratch 'match.json'
    $env:CLUB_CHECK = '1'
    $env:CLUB_SHOTS = $null
    $env:CLUB_WIDE_SHOTS = $null
    go -C (Join-Path $root 'server') test -mod=readonly -count=1 ./internal/match -run '^TestDefenseWindowReport$'
    if ($LASTEXITCODE -or !(Test-Path -LiteralPath $env:CLUB_DEFENSE_WINDOW)) { throw 'Offline simulation failed.' }
    foreach ($asset in 'seabreeze_players','seabreeze_field','seabreeze_net','court_players') {
        if (!(Test-Path -Path "$client\.godot\imported\$asset.png-*.ctex")) {
            Invoke-Viewer '--headless --single-threaded-scene --import'
            break
        }
    }
    $scene = if ($Check) { 'defense_window' } else { 'defense_viewer' }
    Invoke-Viewer "--resolution 1152x648 --max-fps 60 --script res://tests/$scene.gd -- `"$env:CLUB_DEFENSE_WINDOW`""
} finally {
    Remove-Item -LiteralPath $scratch -Recurse -Force
}
