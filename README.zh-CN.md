# ONVIF 摄像墙 · macOS / Windows

[English](README.md) · **简体中文** · [Windows x64 源码与说明](https://github.com/clinchcc/clinchcc-onvif-camera-wall/tree/windows-onvif-build)

**下载成品：** [Mac ARM64 与 Windows x64](https://github.com/clinchcc/clinchcc-onvif-camera-wall/releases/latest)

本地多路摄像头播放器。Mac 版支持 macOS 14+ 和 Apple Silicon；Windows 版支持 Windows 10/11 x64。两版均支持置顶、窗口锁定和按需防闲置熄屏。

## 界面截图

来自 [lvruan.com 产品页](https://lvruan.com/app/7041) 的 **macOS 界面**。下方使用模拟画面，非真实摄像头录像。

![macOS 四路摄像墙，2×2 布局](docs/screenshots/macos-four-camera.png)

[查看双路布局](docs/screenshots/macos-two-camera.png)

## 安装与打开

1. 从 [VideoLAN 官方网站](https://www.videolan.org/vlc/download-macosx.html) 安装 **VLC 3.x Apple Silicon（或 Universal）**，将 `VLC.app` 放到 **应用程序**，即 `/Applications/VLC.app`。摄像墙只加载它的本地播放引擎，不另外打开 VLC 窗口，不把摄像头地址交给外部服务。
2. 解压，双击 **构建并打开.command**。如果 Mac 还没有命令行工具，在终端运行 `xcode-select --install`，安装完成后再试。无需下载完整 Xcode、Homebrew、Python、ffmpeg 或注册账户才能日常使用。
3. 此操作在你的 Mac 上生成 `build/ONVIF Camera Wall.app`，随后打开。想下次直接打开，可把生成的 .app 拖到「应用程序」。如果双击 .command 被安全设置拦下，可在终端 cd 到解压目录后用 `bash build.sh && open "build/ONVIF Camera Wall.app"`。不必关掉 Gatekeeper。

构建器生成 ARM64、macOS 14+ 的原生 AppKit 应用并进行 ad-hoc 签名，未经 Apple 公证。作者链接在主界面和应用菜单。

## 摄像头怎么添

- 「＋ 添加」→ 输入名字、ONVIF 摄像头 IP（可带端口），也可填完整服务地址（例如 `http://192.168.1.20/onvif/device_service`）；需要的话填摄像头的 ONVIF 用户和密码。先在摄像头后台启用 ONVIF，必要时建立专用只读账户；不要填 Mac 密码。连接后可选择主/子码流。多路并发时，优先选更小的 H.264 子码流。
- 只有 RTSP 地址时，可只填该项。如两项都填，ONVIF 优先；SOAP 失败、VLC 无法启动或播放失败时，尝试一次备用 RTSP，再退避重连。不把用户名、密码写进 URL；使用独立输入框。用户名、地址、选定配置记在本地设置，密码存 Mac 钥匙串；删除摄像头会尝试删其钥匙串密码。同一个条目对 ONVIF 和 RTSP 使用同一账户；不同账户可分别建条目。
- 每个画面可暂停、重连、修改或删除。新版 macOS 如询问「本地网络」权限，允许后才能访问摄像头。程序不做网络扫描。
- 「置顶」浮在普通窗口上；「锁定窗口」禁止拖动、改变大小和通过绿钮缩放，两个开关独立。窗口位置保存在本机，关闭后可恢复。
- 「保持亮屏」仅阻止闲置导致的显示器休眠。开关默认关闭；关掉或退出释放系统请求。不会唤醒已经熄灭的显示器，不阻止合盖、手动睡眠/关机，也不会越过系统锁屏或电源策略。VLC 本身不发出保持亮屏请求。

## 常见问题

- 已安装 VLC 仍未就绪：在菜单栏选择「ONVIF 摄像墙 → 检查 VLC 播放引擎」，确认使用的是官方 Apple Silicon 或 Universal 版 VLC 3.x，而不是 Intel 版。
- 摄像头反复重连：先去设备设置确认当前 IP，再检查摄像头本地账号。支持 ONVIF 的 [Tapo](https://www.tp-link.com/us/support/faq/4465/) 通常用 `2020`，RTSP 用 `554`；[VIGI](https://www.tp-link.com/ca/support/faq/4201/) 的 ONVIF 端口可能不同。ONVIF 失败但 RTSP 能播时，清空 ONVIF 栏，保留已跑通的 RTSP 地址。
- 反馈问题请提供系统版本、App 版本、摄像头型号、协议及报错，不要贴密码或私人画面。

## 边界

界面最多容纳 16 个同时运行的会话；**不是保证 16 路 4K**。实际路数取决于编码、帧率、带宽、摄像头最大连接数和设备负载。自动码流发现使用 ONVIF Media 1 / GetServices / GetCapabilities / GetProfiles / GetStreamUri；只提供 Media 2 的设备请手填 RTSP。未实现录像、PTZ、设备组播发现、音频播放或远程账号。常见 H.264/H.265 的实际支持由所装 VLC 和摄像头决定。ONVIF 服务器广播的媒体 URL 会绑定回所填设备主机，保留端口和路径，不向不同主机转发 ONVIF 账户。不跟随 SOAP 重定向；HTTPS 使用系统证书验证，拒绝 HTTPS → HTTP 设备服务降级。普通 HTTP/RTSP 并不加密，建议限可信局域网，不要对公网开放。

## 开发与验证

- `./build.sh`，然后 `./build/ONVIF\ Camera\ Wall.app/Contents/MacOS/ONVIFWall --ui-smoke`：在有桌面会话的 Mac 上检查置顶层级、固定/解锁、系统亮屏断言和释放。这是代码层检查，不代替物理亮屏时长测试。
- 用 [MediaMTX 官方发行版](https://github.com/bluenviron/mediamtx/releases) 和本地 FFmpeg，在另一个终端运行 `tests/mock_rtsp.sh serve`。将两路真实编码的视频发布到本机 18554，仅用于测试。随后在 Mac 桌面运行 `./build/ONVIF\ Camera\ Wall.app/Contents/MacOS/ONVIFWall --play-smoke`，检查两个 VLC 会话同时报告「播放中」。再在正常窗口中检查两种图案确实同时显示。
- 另开终端运行 `python3 tests/mock_onvif.py --auth --fallback --advertise-host 192.0.2.17`；在项目目录运行 `./build/onvif-probe --auth`，用正式 Objective-C 协议代码验证 digest、GetCapabilities 回退、两个 Profile 的 GetStreamUri 和广播地址绑定。也可以用不带参数的 mock 和 probe 验证无鉴权正常路径。
- macOS 验证：通过原生编译、带身份验证的本地 ONVIF 测试与官方 VLC 3.0.24 ARM64 加载测试。Tapo C230 的 RTSP 实机播放已确认，但不保证兼容全部型号。
- `build.sh` 的可选 `ONVIF_BUILD_DIR` 可指定构建目标；仓库的 Actions 可运行 macOS 构建。

第三方软件不打包：VLC/libVLC 参见 [VideoLAN 法律与许可证](https://www.videolan.org/legal.html)；测试可选的 MediaMTX、FFmpeg 也不包含。协议和系统 API 参考：[ONVIF Media 1](https://www.onvif.org/specs/srv/media/ONVIF-Media-Service-Spec-v221.pdf) · [LibVLC 3 播放器](https://videolan.videolan.me/vlc-3.0/group__libvlc__media__player.html) · [Apple 显示器休眠断言](https://developer.apple.com/documentation/iokit/kiopmassertiontypepreventuseridledisplaysleep)。

## 署名与致谢

- **作者：**[lvruan.com](https://lvruan.com/)
- **Skill 支持：**感谢 [CWYZ.COM](https://cwyz.com/) 提供 Skill 支持。
- **测试素材：**感谢 [FootageGen](https://footagegen.com/) 提供可用于测试的免费素材。其自有 1080p 素材采用 [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)；署名要求见 [FootageGen 许可说明](https://footagegen.com/license)及具体素材页面。本仓库不包含这些素材。
