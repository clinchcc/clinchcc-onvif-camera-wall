# ONVIF 摄像墙 · Windows x64

[English](README.md) · **简体中文** · [macOS／项目首页](https://github.com/clinchcc/clinchcc-onvif-camera-wall)

**下载成品：** [Mac ARM64 与 Windows x64](https://github.com/clinchcc/clinchcc-onvif-camera-wall/releases/latest)

![ONVIF Camera Wall](assets/favicon.svg)

## 界面截图

来自 [lvruan.com 产品页](https://lvruan.com/app/7041) 的 **macOS 界面**。下方使用模拟画面，非真实摄像头录像。

![macOS 四路摄像墙，2×2 布局](docs/screenshots/macos-four-camera.png)

[查看双路布局](docs/screenshots/macos-two-camera.png)

已经播放的码流约 8 秒没有新帧时，该路会显示卡住提示并自动重连，其他画面不重启。空房间等静止场景只要还在发送新帧就不会误报。如果摄像头持续把同一张图作为新帧发送，无法和正常静止场景区分。


拖住摄像头卡片的 ⠿ 把手，放到另一张卡片上即可换序；「单行」让该路独占整行。这两项会保存。「全屏」临时铺满当前屏幕，横屏或竖屏都保持画面比例，超出的边缘会居中裁掉。「退出全屏」或 Esc 恢复原窗口和布局。

## 使用
1. 解压后运行 `ONVIF-Camera-Wall.exe`。适用于 Windows 10 / 11 x64，无需安装本软件、Go 或 .NET。
2. 需 [VideoLAN 官方 VLC 3.x 64 位 Windows 版](https://www.videolan.org/vlc/download-windows.html)。常规 64 位安装在 `C:\Program Files\VideoLAN\VLC` 即可识别。也可把官方 x64 便携版解压到与本软件同目录的 `vlc` 子目录，使 `vlc\libvlc.dll`、`vlc\libvlccore.dll` 和 `vlc\plugins` 都存在。不要只拷贝 VLC.exe；不支持 32 位 VLC。
3. 点「检查 VLC」确认引擎，再点「添加摄像头」填名称、ONVIF 或 RTSP 地址及设备本地摄像头账号，点「保存并连接」。不需要 TP-Link 云端账号。Tapo 使用 ONVIF 2020、RTSP 554；VIGI 许多型号默认 ONVIF 80，具体以设备设置为准。Tapo RTSP 子码流示例（仅示例）：`rtsp://192.0.2.20:554/stream2`。地址不要带用户名和密码。
4. 最多配置 16 路。实际并发取决于视频格式、电脑和网络；建议多路先用子码流。画面卡片「编辑」和「移除」独立；连接中断自动退避重试，也可「全部重连」。ONVIF 仅 Media 1，若设备只支持 Media 2 或 ONVIF 不通，填直连 RTSP。
5. 「置顶」和「锁定窗口」相互独立。锁定后标题栏拖动、边缘缩放、系统菜单移动/缩放和最大化被拦截。「保持亮屏」默认关闭，只避免空闲息屏，不阻止关机、睡眠、锁屏或合盖，退出即释放。

没有云端账号、遥测、自动扫描或录像功能。密码由 Windows DPAPI 加密后本地保存，仅当前 Windows 用户可读取；配置在 `%APPDATA%\Lvruan\ONVIF Camera Wall\settings.json`。未签名的测试发行版，公开分发前建议签名。VLC 是独立依赖，不随本应用打包。普通 HTTP／RTSP 不加密，不建议把摄像头端口暴露到公网。反馈问题时请勿贴摄像头密码或私人画面。

Windows 启动后默认隐藏配置面板。点「添加摄像头」或某路「编辑」才展开；取消或保存后收起。地址占位显示 ONVIF IP:端口 与 RTSP URL 的示例，输入框为空时不会保存示例。双路在竖屏或窄高窗口中自动上下排；其他情况下左右并排。标准最大化仍可用，窗口锁定时请先解锁。

Windows 显示语言是中文时用简体中文（含繁中地区的 Windows 语言）；其他语言一律使用英文。勾选「登录时启动」只为当前 Windows 账号登记，默认关闭，不需要管理员权限。移动 EXE 后请在新位置重新开启；如 Windows 启动应用设置单独禁用了它，请在那里恢复。

## 构建与测试
- Go 1.23 或更新版本。可运行 `./build.sh`，或在 PowerShell 先运行 `go run github.com/akavel/rsrc@v0.10.2 -arch amd64 -manifest assets/camera-wall.manifest -ico assets/camera-wall.ico -o camera_wall_windows_amd64.syso` 生成 EXE 图标及清单资源，再运行 `$env:GOOS='windows'; $env:GOARCH='amd64'; $env:CGO_ENABLED='0'; go build -trimpath -buildvcs=false -ldflags '-s -w -H=windowsgui' -o ONVIF-Camera-Wall.exe .`。
- `go test -v ./...` 用 loopback 服务检查 SOAP 1.2 / 1.1、Digest、WSSE、旧设备 GetCapabilities 备用路径、选码流、拒绝重定向和重写广告地址。
- Windows PowerShell：`Start-Process -Wait -FilePath .\ONVIF-Camera-Wall.exe -ArgumentList '--ui-smoke','ui-report.txt'`，检查实际主窗口、置顶、锁定、亮屏与 DPAPI，并报告 VLC 是否加载。
- 在同一 Windows 电脑启动两个本地 RTSP 测试流（例如 MediaMTX 加 FFmpeg），然后 `Start-Process -Wait -FilePath .\ONVIF-Camera-Wall.exe -ArgumentList '--play-smoke','play-report.txt','rtsp://127.0.0.1:18554/north','rtsp://127.0.0.1:18554/south'`。两路需同时出现 libVLC 视频输出才通过。

Windows 原生环境已验证窗口、置顶、锁定、防息屏开关、DPAPI、VLC 3.0.24 x64 和双路模拟 RTSP 同播；新版本也测试中英界面、折叠表单、占位符、图标与独立的注册表测试项。详见 [Windows CI](https://github.com/clinchcc/clinchcc-onvif-camera-wall/actions/workflows/windows-onvif.yml)。测试不代表兼容所有摄像头或可稳定同播 16 路 4K。

## 署名与致谢

- **作者：**[lvruan.com](https://lvruan.com/)
- **Skill 支持：**感谢 [CWYZ.COM](https://cwyz.com/) 提供 Skill 支持。
- **测试素材：**感谢 [FootageGen](https://footagegen.com/) 提供可用于测试的免费素材。其自有 1080p 素材采用 [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)；署名要求见 [FootageGen 许可说明](https://footagegen.com/license)及具体素材页面。本仓库不包含这些素材。
