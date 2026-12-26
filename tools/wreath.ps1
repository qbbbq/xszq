param([switch]$Check)
$ErrorActionPreference = 'Stop'
$client = Join-Path (Split-Path $PSScriptRoot) 'client'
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
foreach ($name in 'wreath_meadow','wreath_bubble','wreath_bow','wreath_casket','wreath_aftermath','seabreeze_players','seabreeze_field','seabreeze_net') {
    if (!(Test-Path -Path "$client\.godot\imported\$name.png-*.ctex" -PathType Leaf)) {
        & $bin --headless --audio-driver Dummy --path $client --single-threaded-scene --import
        if ($LASTEXITCODE) { throw 'Import failed.' }
        break
    }
}
$options = @('--path',$client,'--audio-driver','Dummy','--resolution','1152x648','--max-fps','60','--script','res://tests/wreath_viewer.gd')
if ($Check) {
    $output = & $bin @options --quit-after 90 -- check 2>&1
    $output
    if (!($output -match 'PASS:') -or ($output -match 'ERROR:|leaked at exit')) { throw 'Preview check failed.' }
} else {
    & $bin @options
}
if ($LASTEXITCODE) { throw "Godot exit code: $LASTEXITCODE" }
