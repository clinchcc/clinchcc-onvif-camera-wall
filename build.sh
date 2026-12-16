#!/bin/sh
set -eu
cd "$(dirname "$0")"
mkdir -p dist
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 "${GO_BIN:-go}" build -trimpath -buildvcs=false -ldflags="-s -w -H=windowsgui" -o dist/ONVIF-Camera-Wall.exe .
