package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

var kernel = syscall.NewLazyDLL("kernel32.dll")
var crypt = syscall.NewLazyDLL("crypt32.dll")
var shell = syscall.NewLazyDLL("shell32.dll")

func wide(s string) *uint16 {
	v, e := syscall.UTF16PtrFromString(s)
	if e != nil {
		return nil
	}
	return v
}
func wp(s string) uintptr { return uintptr(unsafe.Pointer(wide(s))) }

type blob struct {
	Size uint32
	Data *byte
}

func protect(v []byte, decrypt bool) ([]byte, error) {
	if len(v) == 0 {
		return nil, nil
	}
	in := blob{uint32(len(v)), &v[0]}
	var out blob
	proc := "CryptProtectData"
	if decrypt {
		proc = "CryptUnprotectData"
	}
	r, _, e := crypt.NewProc(proc).Call(uintptr(unsafe.Pointer(&in)), 0, 0, 0, 0, 1, uintptr(unsafe.Pointer(&out)))
	if r == 0 {
		return nil, e
	}
	defer kernel.NewProc("LocalFree").Call(uintptr(unsafe.Pointer(out.Data)))
	return append([]byte(nil), unsafe.Slice(out.Data, out.Size)...), nil
}

type Settings struct {
	Cameras     []Camera
	Top, Locked bool
}

func pathConfig() (string, error) {
	d, e := os.UserConfigDir()
	if e != nil {
		return "", e
	}
	return filepath.Join(d, "Lvruan", "ONVIF Camera Wall", "settings.json"), nil
}
func loadSettings() (Settings, error) {
	var v Settings
	p, e := pathConfig()
	if e != nil {
		return v, e
	}
	d, e := os.ReadFile(p)
	if errors.Is(e, os.ErrNotExist) {
		return v, nil
	}
	if e != nil {
		return v, e
	}
	e = json.Unmarshal(d, &v)
	if len(v.Cameras) > 16 {
		v.Cameras = v.Cameras[:16]
	}
	return v, e
}
func saveSettings(v Settings) error {
	p, e := pathConfig()
	if e != nil {
		return e
	}
	if e = os.MkdirAll(filepath.Dir(p), 0700); e != nil {
		return e
	}
	d, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(p), "settings-*.tmp")
	if e != nil {
		return e
	}
	n := f.Name()
	defer os.Remove(n)
	if _, e = f.Write(d); e != nil {
		f.Close()
		return e
	}
	e = f.Close()
	if e != nil {
		return e
	}
	r, _, e := kernel.NewProc("MoveFileExW").Call(wp(n), wp(p), 1|8)
	if r == 0 {
		return e
	}
	return nil
}
func password(secret string) (string, error) {
	if secret == "" {
		return "", nil
	}
	d, e := base64.StdEncoding.DecodeString(secret)
	if e != nil {
		return "", e
	}
	p, e := protect(d, true)
	return string(p), e
}
func secret(pass string) (string, error) {
	p, e := protect([]byte(pass), false)
	return base64.StdEncoding.EncodeToString(p), e
}

type Engine struct {
	h, inst uintptr
	f       map[string]uintptr
	Path    string
}

func findRoots() []string {
	e, _ := os.Executable()
	d := filepath.Dir(e)
	roots := []string{filepath.Join(d, "vlc"), d}
	if p := os.Getenv("ProgramFiles"); p != "" {
		roots = append(roots, filepath.Join(p, "VideoLAN", "VLC"))
	}
	if p := os.Getenv("LOCALAPPDATA"); p != "" {
		roots = append(roots, filepath.Join(p, "Programs", "VideoLAN", "VLC"))
	}
	// Standard machine-wide x64 VLC location (no system DLL search for libvlc).
	return roots
}
func vlcLoad() (*Engine, error) {
	er := tr("未找到 VLC 3 Windows x64；请安装官方 64 位版，或把官方便携版解压到程序旁的 vlc 文件夹", "VLC 3 Windows x64 not found. Install the official 64-bit build or extract the official portable version to a vlc folder next to this app.")
	for _, d := range findRoots() {
		f := filepath.Join(d, "libvlc.dll")
		if _, e := os.Stat(f); e != nil {
			continue
		}
		lib, _, err := kernel.NewProc("LoadLibraryExW").Call(wp(f), 0, 0x1100)
		if lib == 0 {
			if err == syscall.Errno(193) {
				er = tr("找到 VLC，但不是 Windows x64 版", "VLC was found, but it is not the Windows x64 build.")
			} else {
				er = tr("VLC 播放库加载失败，请确认有完整的 x64 VLC 3 安装", "VLC libraries could not load. Check your VLC 3 x64 installation.")
			}
			continue
		}
		a := &Engine{h: lib, f: map[string]uintptr{}, Path: d}
		names := []string{"new", "release", "get_version", "media_new_location", "media_add_option", "media_release", "media_get_stats", "media_player_get_media", "media_player_new", "media_player_set_media", "media_player_set_hwnd", "media_player_play", "media_player_stop", "media_player_get_state", "media_player_release", "media_player_has_vout", "video_set_crop_geometry", "log_unset"}
		valid := true
		for _, n := range names {
			u, _ := syscall.BytePtrFromString("libvlc_" + n)
			p, _, _ := kernel.NewProc("GetProcAddress").Call(lib, uintptr(unsafe.Pointer(u)))
			if p == 0 {
				valid = false
				break
			}
			a.f[n] = p
		}
		if !valid {
			kernel.NewProc("FreeLibrary").Call(lib)
			er = tr("找到 VLC，但播放库接口不完整；请使用 VLC 3 x64", "VLC was found, but is missing required interfaces. Use VLC 3 x64.")
			continue
		}
		v := a.call("get_version")
		if v == 0 {
			kernel.NewProc("FreeLibrary").Call(lib)
			continue
		}
		b := unsafe.Slice((*byte)(unsafe.Pointer(v)), 2)
		if string(b) != "3." {
			kernel.NewProc("FreeLibrary").Call(lib)
			er = tr("需要 VLC 3.x；当前 VLC 版本不兼容", "VLC 3.x is required. The installed version is not compatible.")
			continue
		}
		if e := os.Setenv("VLC_PLUGIN_PATH", filepath.Join(d, "plugins")); e != nil {
			kernel.NewProc("FreeLibrary").Call(lib)
			continue
		}
		args := []string{"--quiet", "--no-video-title-show", "--no-audio", "--no-video-deco", "--no-disable-screensaver", "--no-osd", "--stats"}
		ptr := make([]*byte, len(args))
		for i, s := range args {
			ptr[i], _ = syscall.BytePtrFromString(s)
		}
		a.inst = a.call("new", uintptr(len(ptr)), uintptr(unsafe.Pointer(&ptr[0])))
		if a.inst == 0 {
			kernel.NewProc("FreeLibrary").Call(lib)
			er = tr("找到 VLC，但播放引擎未能初始化；请确认 VLC 插件目录完整", "VLC was found, but did not initialize. Make sure its plugins folder is intact.")
			continue
		}
		a.call("log_unset", a.inst)
		return a, nil
	}
	return nil, errors.New(er)
}
func (a *Engine) call(n string, args ...uintptr) uintptr {
	r, _, _ := syscall.SyscallN(a.f[n], args...)
	return r
}
func (a *Engine) open(u *url.URL, user, pass string, hwnd uintptr) (uintptr, error) {
	raw := *u
	if user != "" {
		raw.User = url.UserPassword(user, pass)
	}
	s, e := syscall.BytePtrFromString(raw.String())
	if e != nil {
		return 0, errors.New(tr("码流地址无效", "Invalid stream address"))
	}
	m := a.call("media_new_location", a.inst, uintptr(unsafe.Pointer(s)))
	if m == 0 {
		return 0, errors.New(tr("无法创建 VLC 码流", "Could not open the stream in VLC"))
	}
	defer a.call("media_release", m)
	for _, opt := range []string{":rtsp-tcp", ":network-caching=600", ":no-audio"} {
		q, _ := syscall.BytePtrFromString(opt)
		a.call("media_add_option", m, uintptr(unsafe.Pointer(q)))
	}
	p := a.call("media_player_new", a.inst)
	if p == 0 {
		return 0, errors.New(tr("无法创建播放器", "Could not create the player"))
	}
	a.call("media_player_set_hwnd", p, hwnd)
	a.call("media_player_set_media", p, m)
	if int32(a.call("media_player_play", p)) != 0 {
		a.call("media_player_release", p)
		return 0, errors.New(tr("无法开始 RTSP 播放", "Could not start RTSP playback"))
	}
	return p, nil
}

// libvlc_media_stats_t in VLC 3: fourteen consecutive 32-bit ints/floats.
// media_player_get_media returns a retained reference, released after reading.
func (a *Engine) frameStats(p uintptr) (uint32, uint32, bool) {
	m := a.call("media_player_get_media", p)
	if m == 0 {
		return 0, 0, false
	}
	defer a.call("media_release", m)
	var s [14]uint32
	r, _, _ := syscall.SyscallN(a.f["media_get_stats"], m, uintptr(unsafe.Pointer(&s[0])))
	if int32(r) == 0 {
		return 0, 0, false
	}
	return s[8], s[6], true
}

// VLC 3 treats "w:h" as a centered crop ratio, including pixel aspect.
func (a *Engine) setVideoCrop(p uintptr, ratio uint64) {
	value := ""
	if ratio != 0 {
		value = fmt.Sprintf("%d:%d", uint32(ratio>>32), uint32(ratio))
	}
	s, _ := syscall.BytePtrFromString(value)
	syscall.SyscallN(a.f["video_set_crop_geometry"], p, uintptr(unsafe.Pointer(s)))
}
func (a *Engine) stop(p uintptr) {
	if p != 0 {
		a.call("media_player_stop", p)
		a.call("media_player_release", p)
	}
}
func (a *Engine) close() { a.call("release", a.inst); kernel.NewProc("FreeLibrary").Call(a.h) }
func diag(v *Engine, e error) string {
	if v == nil {
		if e == nil {
			return tr("VLC 播放引擎不可用", "VLC playback engine unavailable")
		}
		return e.Error()
	}
	return tr("VLC 3 x64 已就绪 · ", "VLC 3 x64 ready · ") + v.Path
}
func noURL(msg string) string {
	if strings.Contains(msg, "://") {
		return fmt.Sprint(tr("连接失败；请检查地址和账号", "Connection failed. Check the address and account."))
	}
	return msg
}
