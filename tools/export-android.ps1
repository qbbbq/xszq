param(
    [string]$ToolRoot = "$env:TEMP\opencode\football-godot",
    [switch]$CreateKey
)
$ErrorActionPreference = 'Stop'
$project = Split-Path $PSScriptRoot -Parent
$output = Join-Path $project 'release-football-cn'
$signing = Join-Path $env:LOCALAPPDATA 'FootballAndroid'
$store = Join-Path $signing 'football-release.p12'
$secret = Join-Path $signing 'password.dpapi'
$java = Join-Path $ToolRoot 'jdk17'
$sdk = Join-Path $ToolRoot 'sdk'
$godot = Join-Path $ToolRoot 'Godot_v4.5.1-stable_win64_console.exe'
$build = Join-Path $sdk 'build-tools\35.0.0'
$profile = Join-Path $ToolRoot 'export-profile'
$templates = Join-Path $profile 'Godot\export_templates\4.5.1.stable'
foreach ($p in @($godot,"$java\bin\keytool.exe","$build\lib\apksigner.jar","$ToolRoot\android_release.apk",$env:LOCALAPPDATA,$project)) {
    if (!(Test-Path -LiteralPath $p)) { throw "Missing: $p" }
}
[void][IO.Directory]::CreateDirectory($output)
[void][IO.Directory]::CreateDirectory($templates)
if (!(Test-Path -LiteralPath "$templates\android_release.apk")) {
    New-Item -ItemType HardLink -Path "$templates\android_release.apk" -Target "$ToolRoot\android_release.apk" | Out-Null
}
$alias = 'football'
try {
    if ($CreateKey) {
        if (Test-Path -LiteralPath $signing) { throw 'Signing directory already exists. Refusing to replace it.' }
        [void][IO.Directory]::CreateDirectory($signing)
        $sid = [Security.Principal.WindowsIdentity]::GetCurrent().User.Value
        & icacls.exe $signing /inheritance:r /grant:r "*${sid}:(OI)(CI)F" '*S-1-5-18:(OI)(CI)F' | Out-Null
        if ($LASTEXITCODE) { throw 'Cannot protect signing directory' }
        $bytes = New-Object byte[] 36
        $rng = [Security.Cryptography.RandomNumberGenerator]::Create()
        $rng.GetBytes($bytes); $rng.Dispose()
        $env:GODOT_ANDROID_KEYSTORE_RELEASE_PASSWORD = [Convert]::ToBase64String($bytes)
        $protected = ConvertTo-SecureString $env:GODOT_ANDROID_KEYSTORE_RELEASE_PASSWORD -AsPlainText -Force | ConvertFrom-SecureString
        [IO.File]::WriteAllText($secret, $protected)
        & "$java\bin\keytool.exe" -genkeypair -storetype PKCS12 -keystore $store -storepass:env GODOT_ANDROID_KEYSTORE_RELEASE_PASSWORD -alias $alias -keyalg RSA -keysize 3072 -validity 12000 -dname 'CN=Football Android, O=Whysss'
        if ($LASTEXITCODE) { throw 'Unable to create signing key' }
    }
    if (!(Test-Path -LiteralPath $store)) { throw 'Missing original signing key. Do not regenerate for updates.' }
    $password = ConvertTo-SecureString ([IO.File]::ReadAllText($secret))
    $env:GODOT_ANDROID_KEYSTORE_RELEASE_PASSWORD = [Net.NetworkCredential]::new('', $password).Password
    $env:GODOT_ANDROID_KEYSTORE_RELEASE_PATH = $store
    $env:GODOT_ANDROID_KEYSTORE_RELEASE_USER = $alias
    $env:JAVA_HOME = $java
    $env:ANDROID_HOME = $sdk
    $env:APPDATA = $profile
    $env:LOCALAPPDATA = Join-Path $ToolRoot 'export-cache'
    $env:CLUB_CHECK = '1'
    # Only tracked game sources plus the verified card pack. Never copy local music.
    $work = Join-Path $output ('build-' + [guid]::NewGuid())
    $source = Join-Path $work 'client'
    $files = git -C $project -c core.quotepath=false ls-files --cached -- client
    if ($LASTEXITCODE -or !$files) { throw 'Cannot enumerate client sources' }
    foreach ($file in $files) {
        if ($file -notmatch '^client/' -or $file -match '^client/assets/music/|\.(mp3|p12|jks|keystore|dpapi|apk)$|export_credentials') { throw "Unexpected input: $file" }
        $path = Join-Path $project $file
        if (!(Test-Path -LiteralPath $path -PathType Leaf)) { continue }
        $dest = Join-Path $work $file
        [void][IO.Directory]::CreateDirectory((Split-Path $dest -Parent))
        [IO.File]::Copy($path, $dest)
    }
    # A local content-addressed card pack, never bundled from an arbitrary folder.
    $art = [IO.File]::ReadAllText((Join-Path $source 'card_art_index.json')) | ConvertFrom-Json
    if ($art.file -notmatch '^club-art-[0-9a-f]{16}\.bin$') { throw 'Invalid card pack filename' }
    $pack = Join-Path (Join-Path $output 'packages') $art.file
    if (!(Test-Path -LiteralPath $pack) -or (Get-FileHash -LiteralPath $pack).Hash -ne $art.sha256) { throw 'Build card art with tools/build-card-art.py first' }
    [IO.File]::Copy($pack,(Join-Path $source $art.file))
    $songs = @('6cda2d14e9107f11cac3af310289af97bf6b7b57173f6c0ffab3fbd0bff9815d','6e6e0e3c136106154fc4ed78c2a14185ddf5a61cd370633f8fa847a3a8c34459','c52f80a9cfaf414c92e2e0d2a2c75cd7c543f565568bacc0ecda71c61b55e6ed','f0df84f3923f4b8e5f81a1aee43d96a60ee2be1968d1d8a73c74146c060607a1','b50c8335ad262509c1e20023f1e9b02470a97364548b1fd5dc5ff9907ae8c5c5')
    for ($n=1; $n -le 5; $n++) {
        $track = "club-song-v1-$n.bin"
        $inputFile = Join-Path (Join-Path $output 'packages') $track
        if ((Get-FileHash -LiteralPath $inputFile).Hash -ne $songs[$n-1]) { throw "Track $n mismatch" }
        [IO.File]::Copy($inputFile,(Join-Path $source $track))
    }
    $preset = [IO.File]::ReadAllText("$source\export_presets.cfg").Split([string[]]@('[preset.2]'),[StringSplitOptions]::None)[0]
    if ($preset -notmatch 'version/name="(\d+\.\d+\.\d+)"') { throw 'Missing Android version' }
    $version = $Matches[1]
    if ($preset -notmatch 'version/code=(\d+)') { throw 'Missing Android code' }
    $code = [int]$Matches[1]
    $fileName = "Football-Android-$version.apk"
    $packages = Join-Path $output 'packages'
    [void][IO.Directory]::CreateDirectory($packages)
    $apk = Join-Path $packages $fileName
    if (Test-Path -LiteralPath $apk) { throw 'Release exists. Increment both Android version fields.' }
    $stage = Join-Path $work 'candidate.apk'
    & $godot --headless --path $source --import *> "$work\import.log"
    if ($LASTEXITCODE -or (Select-String -Path "$work\import.log" -Pattern 'SCRIPT ERROR|Parse Error')) { throw "Import failed: $work" }
    & $godot --headless --path $source --export-release 'Football Android' $stage | Out-String -Stream | Where-Object {$_ -match 'ERROR|WARNING|Failed|Godot Engine|Signing'}
    if ($LASTEXITCODE -or !(Test-Path -LiteralPath $stage)) { throw 'Godot export failed' }
    # Android build tools on Windows require relative paths for non-ASCII working directories.
    Push-Location $work
    try {
        $cert = & "$java\bin\java.exe" -jar "$build\lib\apksigner.jar" verify --print-certs candidate.apk
        if ($LASTEXITCODE -or !($cert -match '^Signer #1 certificate SHA-256 digest: 6d7e21572f718c8b3da3b6b2d4be99d01a36994dab92ec25efd88edda53e99de$')) { throw 'Unexpected release signer' }
        $info = & "$build\aapt.exe" dump badging candidate.apk
        if ($LASTEXITCODE -or !$info[0].StartsWith("package: name='cn.whysss.football' versionCode='$code' versionName='$version' ") -or !($info -contains "sdkVersion:'24'")) { throw 'Package, Android SDK or version mismatch' }
        $entries = & "$build\aapt.exe" list candidate.apk
        if ($LASTEXITCODE -or ($entries -match 'assets/music/|\.mp3|\.mp3str')) { throw 'Unexpected audio assets' }
        if (!($entries -contains ("assets/" + $art.file)) -or @($entries -match '^assets/club-song-v1-[1-5][.]bin$').Count -ne 5) { throw 'Card pack or bundled music missing' }
        & "$build\zipalign.exe" -c -P 16 4 candidate.apk
        if ($LASTEXITCODE) { throw 'Alignment check failed' }
    } finally { Pop-Location }
    $hash = (Get-FileHash -LiteralPath $stage).Hash.ToLowerInvariant()
    $manifest = [ordered]@{ package='cn.whysss.football'; version=$version; code=$code; file=$fileName; bytes=(Get-Item $stage).Length; sha256=$hash }
    $metadata = Join-Path $work 'android.json'
    [IO.File]::WriteAllText($metadata, ($manifest | ConvertTo-Json), [Text.UTF8Encoding]::new($false))
    [IO.File]::Move($stage,$apk)
    Copy-Item -LiteralPath $metadata -Destination (Join-Path $packages 'android.json')
    $manifest | ConvertTo-Json
} finally {
    $env:GODOT_ANDROID_KEYSTORE_RELEASE_PASSWORD = $null
}
