#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
./build.sh
if [[ ! -d "/Applications/VLC.app" ]]; then
  printf '\n请安装 VLC 3.x 的 Apple Silicon 版，并将 VLC.app 放入「应用程序」。\nhttps://www.videolan.org/vlc/download-macosx.html\n\n'
fi
open "build/ONVIF Camera Wall.app"
