# ONVIF Camera Wall

**English** · [简体中文](README.zh-CN.md) · [Windows x64](https://github.com/clinchcc/clinchcc-onvif-camera-wall/tree/windows-onvif-build)

**Download:** [macOS ARM64 and Windows x64 builds](https://github.com/clinchcc/clinchcc-onvif-camera-wall/releases/latest)

ONVIF Camera Wall is a local desktop viewer for multiple IP cameras. Add up to 16 camera feeds to one window, keep the window on top, lock its position and size, or prevent idle display sleep while monitoring. No cloud account is required. The feed limit is a UI limit, not a guarantee of 16 simultaneous 4K streams.

| Platform | Requirements | Source |
| --- | --- | --- |
| macOS | macOS 14+, Apple Silicon, VLC 3.x for Apple Silicon or Universal | This branch |
| Windows | Windows 10/11 x64, VLC 3.x for Windows x64 | [Windows branch](https://github.com/clinchcc/clinchcc-onvif-camera-wall/tree/windows-onvif-build) |

## Screenshots

**macOS interface** from the [lvruan.com product page](https://lvruan.com/app/7041), shown with simulated camera feeds.

![macOS four-camera wall in a 2-by-2 grid](docs/screenshots/macos-four-camera.png)

[View the two-camera layout](docs/screenshots/macos-two-camera.png)

## macOS quick start

1. Install [official VLC 3.x](https://www.videolan.org/vlc/download-macosx.html). Put `VLC.app` in the system **Applications** folder. The Intel-only build cannot load into the native ARM64 app.
2. Build from source with `bash build.sh`, then open `build/ONVIF Camera Wall.app`. Or double-click `构建并打开.command` to build and open. If the Mac lacks Apple’s Command Line Tools, run `xcode-select --install` first. The script produces an ad-hoc-signed ARM64 build; it is not Apple-notarized.
3. Select **＋ 添加** (Add). Enter the camera’s current IP/ONVIF service URL or an RTSP URL. Put the camera’s local username and password in the separate fields. If you provide both URLs, the macOS app tries ONVIF first and uses RTSP as a fallback.

## Camera setup and troubleshooting

- If VLC is installed but not ready, open **ONVIF 摄像墙 → 检查 VLC 播放引擎** in the macOS menu bar. The diagnostic distinguishes a missing installation, an Intel-only library, and load or initialization errors.
- Confirm the camera’s current IP in its own app or settings. For Tapo devices that support ONVIF and RTSP, [TP-Link documents](https://www.tp-link.com/us/support/faq/4465/) ONVIF port `2020` and RTSP port `554`. For example, `http://192.0.2.20:2020/onvif/device_service` or `rtsp://192.0.2.20:554/stream2`. These are illustrative addresses. [VIGI ports may differ](https://www.tp-link.com/ca/support/faq/4201/).
- ONVIF support is **Media 1**. If ONVIF fails but RTSP works, leave ONVIF blank and use the working RTSP URL. Prefer a lower-resolution sub-stream when viewing several cameras at once.
- If macOS prompts for Local Network access, allow it for Camera Wall. For bug reports, include the app version, OS, camera model, protocol and exact error. Do not post camera passwords or private footage.
- Keep-awake is off by default and only inhibits idle display sleep. It does not override lid closure, manual sleep, system lock or power policies.

## Testing and scope

The macOS Actions runs verified compilation, an authenticated loopback ONVIF flow and the official Apple Silicon VLC 3.0.24 engine. Real-camera RTSP playback has also been confirmed for a Tapo C230 on macOS. See the [Windows branch](https://github.com/clinchcc/clinchcc-onvif-camera-wall/tree/windows-onvif-build) for its native Windows smoke tests and dual-stream RTSP result. This is not a device compatibility guarantee.

The app uses the locally installed VLC engine; it is not bundled. macOS passwords are stored in Keychain; Windows uses DPAPI. No cloud account, network scanning, recording, PTZ, or remote-access service is included. Ordinary HTTP and RTSP are not encrypted; keep them on a trusted local network and do not expose camera ports to the internet.

## Credits

- **Author:** [lvruan.com](https://lvruan.com/)
- **Skill support:** Thanks to [CWYZ.COM](https://cwyz.com/) for Skill support.
- **Test footage:** Thanks to [FootageGen](https://footagegen.com/) for making free footage available for testing. Its own 1080p footage is offered under [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/); see the [FootageGen license page](https://footagegen.com/license) and the individual clip’s terms for attribution. Footage is not included in this repository.
