#!/usr/bin/env bash
# Linux x86_64, clean checkout. Never run on the live game host.
set -euo pipefail
root=$(pwd)
base=https://github.com/godotengine/godot-builds/releases/download/4.5.1-stable
work=$(mktemp -d)
export XDG_DATA_HOME="$work/data" XDG_CONFIG_HOME="$work/config" XDG_CACHE_HOME="$work/cache"
templates="$XDG_DATA_HOME/godot/export_templates/4.5.1.stable"
mkdir -p "$templates" "$root/bundle/public/play"
cd "$work"
curl -fLsS --retry 3 "$base/Godot_v4.5.1-stable_linux.x86_64.zip" -o engine.zip
curl -fLsS --retry 3 "$base/Godot_v4.5.1-stable_export_templates.tpz" -o templates.tpz
sha256sum -c <<'SUMS'
02ec53d1cc7dbb9cc6355393c61b9ab43d1244751a124f10248a4802830788cd  engine.zip
1998af37f1387684e2c211cdb483daf492fc64dc6b12096bddcdca25b6910c86  templates.tpz
SUMS
unzip -q engine.zip
unzip -p templates.tpz templates/web_nothreads_release.zip > "$templates/web_nothreads_release.zip"
engine="$work/Godot_v4.5.1-stable_linux.x86_64"
cd "$root"
node tools/prepare-web.mjs client
"$engine" --headless --path client --import 2>&1 | tee "$work/import.log"
"$engine" --headless --path client --export-release 'Football Web' "$root/bundle/public/play/index.html" 2>&1 | tee "$work/export.log"
if grep -E 'SCRIPT ERROR|Parse Error|Export failed|Failed loading resource' "$work"/*.log; then exit 1; fi
for ext in html js wasm pck; do test -s "bundle/public/play/index.$ext"; done
node tools/web-boot.mjs bundle/public/play
node tools/compress-web.mjs bundle/public/play
