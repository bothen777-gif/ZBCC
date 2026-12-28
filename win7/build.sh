#!/bin/bash
# 编译 Win7 版。需要：Go 1.20（GO120）、旧版 golang.org/x 源码（XOLD）、Electron 22.3.27 win32-x64 压缩包（ELECTRON_ZIP）、node + resedit、NSIS
set -euo pipefail
cd "$(dirname "$0")/.."; ROOT=$PWD; B=$(mktemp -d); OUT=$ROOT/build/win7
cp *.go catalog.json portals.tsv "$B/"; rm -f "$B/window_webview.go" "$B/page_webview.go"; cp -r ui win7 "$B/"
cat > "$B/go.mod" <<M
module biaoxun
go 1.20
require (
	golang.org/x/net v0.29.0
	golang.org/x/sys v0.25.0
	golang.org/x/text v0.18.0
)
replace (
	golang.org/x/net => $XOLD/net-old
	golang.org/x/sys => $XOLD/sys-old
	golang.org/x/text => $XOLD/text-old
)
M
export GOTOOLCHAIN=local
(cd "$B" && "$GO120" mod tidy && "$GO120" test -tags win7 . && GOOS=windows GOARCH=amd64 "$GO120" vet -tags win7 . && GOOS=windows GOARCH=amd64 "$GO120" build -tags win7 -trimpath -ldflags "-s -w -H windowsgui" -o backend.exe . && "$GO120" build -tags win7 -o backend .)
rm -rf "$OUT"; mkdir -p "$OUT"; unzip -q "$ELECTRON_ZIP" -d "$OUT"
rm -f "$OUT"/resources/default_app.asar; find "$OUT/locales" -type f ! -name zh-CN.pak ! -name en-US.pak -delete
mkdir -p "$OUT/resources/app"; cp win7/main.js win7/package.json "$B/backend.exe" "$OUT/resources/app/"
node -e 'const f=require("fs");f.writeFileSync(process.argv[1],f.readFileSync("win7/page.js","utf8").replace("__PAGEJS__",()=>f.readFileSync("ui/page.js","utf8").replace("__NAME__","name")))' "$OUT/resources/app/page.js"
node win7/brand.js "$OUT/electron.exe" "$OUT/ZhaobiaoCaiji.exe" "$(sed -n 's/.*"version":"\([^"]*\)".*/\1/p' win7/package.json)"; rm "$OUT/electron.exe"
[ -n "${KEEP_BACKEND:-}" ] && cp "$B/backend" "$KEEP_BACKEND"
rm -rf "$B"; (cd build && makensis -INPUTCHARSET UTF8 -DWIN7 setup.nsi | tail -1)
