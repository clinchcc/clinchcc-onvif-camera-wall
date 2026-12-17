# ONVIF Camera Wall for Windows

**English** · [简体中文](README.zh-CN.md) · [macOS / project home](https://github.com/clinchcc/clinchcc-onvif-camera-wall)

**Download:** [macOS ARM64 and Windows x64 builds](https://github.com/clinchcc/clinchcc-onvif-camera-wall/releases/latest)

Local multi-camera monitoring for **Windows 10/11 x64**. Add up to 16 camera feeds in one window, with independent controls for always-on-top, window position/size lock, and preventing idle display sleep. No Go or .NET installation is needed to run the compiled application.

![ONVIF Camera Wall](assets/favicon.svg)

## Screenshots

**macOS interface** from the [lvruan.com product page](https://lvruan.com/app/7041), shown with simulated camera feeds.

![macOS four-camera wall in a 2-by-2 grid](docs/screenshots/macos-four-camera.png)

[View the two-camera layout](docs/screenshots/macos-two-camera.png)

If a feed has already started and VLC stops reporting new frames for about 8 seconds, that tile shows a stall warning and reconnects automatically. Other feeds keep playing. A static scene does not trigger the warning if frames are still arriving. Repeated images that the camera continues sending as new frames cannot be distinguished from a still scene.


Drag the ⠿ grip onto another camera to reorder it. **Own row** gives that feed a full-width row; both settings are saved. **Full screen** temporarily covers the current monitor and center-crops the video to fill it without stretching, on both portrait and landscape displays. Click **Exit full screen** or press **Esc** to restore the previous window and camera layout.

## Quick start

1. Install [official VLC 3.x for Windows x64](https://www.videolan.org/vlc/download-windows.html). A standard installation in `C:\Program Files\VideoLAN\VLC` works, or use the official portable build in a `vlc` folder beside the application. Keep `libvlc.dll`, `libvlccore.dll` and the `plugins` folder together. 32-bit VLC is not supported.
2. Extract the application archive and run `ONVIF-Camera-Wall.exe`. Select **检查 VLC** (Check VLC) if the playback engine is not ready. The current build is unsigned; Windows may identify it as from an unknown publisher.
3. Select **Add camera** for an ONVIF camera or a direct RTSP stream. Enter the camera’s local credentials in the separate fields; do not embed them in the URL. If the camera only supports ONVIF Media 2 or ONVIF is not working, use its RTSP URL instead.

For compatible Tapo devices, [TP-Link documents](https://www.tp-link.com/us/support/faq/4465/) ONVIF port `2020` and RTSP port `554`. For example: `rtsp://192.0.2.20:554/stream2` (replace the example IP with the camera’s current address). [VIGI ports may differ](https://www.tp-link.com/ca/support/faq/4201/). Avoid posting passwords or private camera footage when reporting an issue.

Windows uses DPAPI to protect stored camera passwords. The application does not scan your network, record video, or require a cloud account. VLC is a separate dependency. Keep ordinary HTTP/RTSP on a trusted local network. Prevent-idle-display-sleep is off by default and does not override manual sleep, lock, or shutdown.

Camera settings are hidden when the app opens. Select **Add camera** or a feed’s **Edit** button to show the form; saving or canceling closes it. The address field shows sample ONVIF IP:port and RTSP URL syntax without saving any placeholder text. Two feeds stack on portrait monitors or in tall windows, and show side by side otherwise. Standard Windows Maximize remains available; unlock the window first if needed.

The app follows the Windows display language: Chinese locales use Simplified Chinese; all other locales use English. **Start at sign-in** is off by default and registers the current EXE for the current Windows account only. No admin rights are required. Re-enable it after moving the EXE; if it was disabled separately in Windows Startup Apps, re-enable it there.

## Build and verify

Use Go 1.23 or later. Run `./build.sh` or use the following PowerShell commands. The first command embeds the executable icon and native-controls manifest.

```powershell
go run github.com/akavel/rsrc@v0.10.2 -arch amd64 -manifest assets/camera-wall.manifest -ico assets/camera-wall.ico -o camera_wall_windows_amd64.syso
$env:GOOS='windows'; $env:GOARCH='amd64'; $env:CGO_ENABLED='0'
go build -trimpath -buildvcs=false -ldflags '-s -w -H=windowsgui' -o ONVIF-Camera-Wall.exe .
go test -v ./...
```

[Windows CI](https://github.com/clinchcc/clinchcc-onvif-camera-wall/actions/workflows/windows-onvif.yml) verified native window creation, topmost/lock controls, the display assertion and release, DPAPI, VLC 3.0.24 x64, and two simultaneous simulated RTSP video outputs. It does not verify every device, 16-way 4K performance, or a physical monitor’s sleep behavior. See the [Chinese build notes](README.zh-CN.md) for the smoke-test commands.

## Credits

- **Author:** [lvruan.com](https://lvruan.com/)
- **Skill support:** Thanks to [CWYZ.COM](https://cwyz.com/) for Skill support.
- **Test footage:** Thanks to [FootageGen](https://footagegen.com/) for making free footage available for testing. Its own 1080p footage is offered under [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/); see the [FootageGen license page](https://footagegen.com/license) and the individual clip’s terms for attribution. Footage is not included in this repository.
