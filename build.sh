#!/bin/sh
set -eu
cd "$(dirname "$0")"
mkdir -p dist
unset GOOS GOARCH
"${GO_BIN:-go}" run github.com/akavel/rsrc@v0.10.2 -arch amd64 -manifest assets/camera-wall.manifest -ico assets/camera-wall.ico -o camera_wall_windows_amd64.syso
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 "${GO_BIN:-go}" build -trimpath -buildvcs=false -ldflags="-s -w -H=windowsgui" -o dist/ONVIF-Camera-Wall.exe .
