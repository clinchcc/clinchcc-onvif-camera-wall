#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
if [[ $(uname -s) != Darwin ]]; then
  printf '%s\n' '请在 Mac 上运行；本机脚本不依赖第三方 macOS SDK。' >&2
  exit 2
fi
if ! xcrun --find clang >/dev/null 2>&1; then
  printf '%s\n' '先在终端运行 xcode-select --install 安装苹果命令行工具，然后再次执行本脚本。' >&2
  exit 3
fi
out="${ONVIF_BUILD_DIR:-$PWD/build}"
mkdir -p "$out"
out="$(cd "$out" && pwd)"
app="$out/ONVIF Camera Wall.app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
cp Info.plist "$app/Contents/Info.plist"
/usr/bin/plutil -lint "$app/Contents/Info.plist"
common=(-arch arm64 -mmacosx-version-min=14.0 -fobjc-arc -fblocks -Wall -Wextra -Wno-unused-parameter -Wno-deprecated-declarations -O2)
xcrun clang "${common[@]}" Sources/ONVIF.m Sources/Playback.m Sources/Vault.m Sources/App.m \
  -framework Cocoa -framework QuartzCore -framework IOKit -framework Security \
  -Wl,-rpath,/Applications/VLC.app/Contents/MacOS/lib -o "$app/Contents/MacOS/ONVIFWall"
xcrun clang "${common[@]}" Sources/ONVIF.m Sources/Probe.m \
  -framework Foundation -framework Security -o "$out/onvif-probe"
/usr/bin/codesign --force --sign - "$app" >/dev/null
/usr/bin/codesign --verify --strict "$app"
/usr/bin/file "$app/Contents/MacOS/ONVIFWall" | /usr/bin/grep 'arm64'
printf '\n已生成: %s\n' "$app"
