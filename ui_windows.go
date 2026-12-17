package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

var user32 = syscall.NewLazyDLL("user32.dll")
var gdi = syscall.NewLazyDLL("gdi32.dll")

func win(n string, a ...uintptr) uintptr { r, _, _ := user32.NewProc(n).Call(a...); return r }
func gp(n string, a ...uintptr) uintptr  { r, _, _ := gdi.NewProc(n).Call(a...); return r }
func I(n int) uintptr                    { return uintptr(n) }

type rect struct{ L, T, R, B int32 }
type point struct{ X, Y int32 }
type msg struct {
	Hwnd           uintptr
	Message        uint32
	WParam, LParam uintptr
	Time           uint32
	Point          point
	Private        uint32
}
type wclass struct {
	Style                      uint32
	Fn                         uintptr
	ClsExtra, WndExtra         int32
	Hinst, Icon, Cursor, Brush uintptr
	Menu, Class                *uint16
}
type tile struct {
	root, video, label, edit, remove uintptr
	grip, rowButton, focusButton uintptr
	crop, applied atomic.Uint64
	playEpoch, presentation atomic.Uint64
	hidden atomic.Bool
	id, gen                          int
	cancel                           context.CancelFunc
	done                             chan struct{}
	camera                           Camera
	status                           string
	paused                           bool
}
type update struct {
	id, gen int
	s       string
}

var (
	hwnd, inst, font, black                                                                uintptr
	headingFont, mutedBrush, cardBrush, whiteBrush, accentBrush, appIcon, smallIcon        uintptr
	brand, subtitle, empty, emptyHint, startup, cancelForm, addressHint                    uintptr
	formOpen                                                                               bool
	panelTop, panelBottom                                                                  int
	startupPath                                                                            string
	top, lock, awake, info, nameIn, addrIn, userIn, passIn, quality, save, formTitle, stat uintptr
	form                                                                                   [8]uintptr
	v                                                                                      Settings
	tiles                                                                                  []*tile
	engine                                                                                 *Engine
	engerr                                                                                 error
	seq, editing                                                                           int
	inhibit, closed, smoke, playtest                                                       bool
	lastrect                                                                               rect
	updatesMu                                                                              sync.Mutex
	updates                                                                                []update
)

const wsChild = 0x40000000
const wsVisible = 0x10000000
const appEvent = 0x8042

const cueText = "192.168.1.20:2020  /  rtsp://192.168.1.20:554/stream1"

func wnd(c, s string, style, parent, id uintptr) uintptr {
	q := win("CreateWindowExW", 0, wp(c), wp(s), style, 0, 0, 0, 0, parent, id, inst, 0)
	if q != 0 && font != 0 {
		win("SendMessageW", q, 0x30, font, 1)
	}
	return q
}
func btn(s string, id uintptr) uintptr { return wnd("BUTTON", s, wsChild|wsVisible|0x10000, hwnd, id) }
func chk(s string, id uintptr) uintptr {
	return wnd("BUTTON", s, wsChild|wsVisible|0x10000|3, hwnd, id)
}
func label(s string) uintptr { return wnd("STATIC", s, wsChild|wsVisible, hwnd, 0) }
func edt(mask bool) uintptr {
	f := uintptr(0x80)
	if mask {
		f |= 0x20
	}
	return wnd("EDIT", "", wsChild|wsVisible|0x800000|0x10000|f, hwnd, 0)
}
func put(w uintptr, s string) { win("SetWindowTextW", w, wp(s)) }
func get(w uintptr) string {
	var b [4096]uint16
	win("GetWindowTextW", w, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	return syscall.UTF16ToString(b[:])
}
func move(w uintptr, x, y, l, h int) {
	if l < 1 {
		l = 1
	}
	if h < 1 {
		h = 1
	}
	win("MoveWindow", w, I(x), I(y), I(l), I(h), 1)
}
func box(s string) {
	win("MessageBoxW", hwnd, wp(s), wp(tr("ONVIF 摄像墙", "ONVIF Camera Wall")), 0x40)
}
func show(w uintptr, yes bool) {
	q := uintptr(0)
	if yes {
		q = 5
	}
	win("ShowWindow", w, q)
}
func setCheck(w uintptr, x bool) {
	var q uintptr
	if x {
		q = 1
	}
	win("SendMessageW", w, 0xF1, q, 0)
}
func check(w uintptr) bool      { return win("SendMessageW", w, 0xF0, 0, 0) == 1 }
func comboSet(w uintptr, i int) { win("SendMessageW", w, 0x14E, I(i), 0) }
func comboGet(w uintptr) int    { return int(int32(win("SendMessageW", w, 0x147, 0, 0))) }
func displayAwake(x bool) bool {
	f := uintptr(0x80000000)
	if x {
		f |= 2
	}
	r, _, _ := kernel.NewProc("SetThreadExecutionState").Call(f)
	if r == 0 {
		return false
	}
	inhibit = x
	return true
}
func applyTop() {
	z := ^uintptr(0)
	if !v.Top {
		z--
	}
	win("SetWindowPos", hwnd, z, 0, 0, 0, 0, 0x13)
	setCheck(top, v.Top)
}
func applyLock() {
	setCheck(lock, v.Locked)
	if v.Locked {
		win("GetWindowRect", hwnd, uintptr(unsafe.Pointer(&lastrect)))
	}
}
func persist() {
	if smoke || playtest {
		return
	}
	if e := saveSettings(v); e != nil {
		put(stat, tr("保存设置失败：", "Could not save settings: ")+e.Error())
	}
}
func bounded(s string, n int) string {
	a := []rune(strings.TrimSpace(s))
	if len(a) > n {
		a = a[:n]
	}
	return string(a)
}
func setup() {
	brand = label(tr("ONVIF 摄像墙", "ONVIF Camera Wall"))
	win("SendMessageW", brand, 0x30, headingFont, 1)
	subtitle = label(tr("本地多路监看", "LOCAL MULTI-CAMERA MONITOR"))
	top = chk(tr("置顶", "Always on top"), 101)
	lock = chk(tr("锁定窗口", "Lock window"), 102)
	awake = chk(tr("保持亮屏", "Keep screen on"), 103)
	btn(tr("全部重连", "Reconnect all"), 104)
	btn(tr("＋ 添加摄像头", "+ Add camera"), 105)
	btn("lvruan.com ↗", 106)
	info = btn(tr("检查 VLC", "Check VLC"), 107)
	startup = chk(tr("登录时启动", "Start at sign-in"), 113)
	formTitle = label(tr("添加摄像头", "Add camera"))
	form = [8]uintptr{label(tr("名称", "Name")), label(tr("ONVIF / RTSP 地址", "ONVIF / RTSP address")), label(tr("用户名", "Username")), label(tr("密码", "Password")), label(tr("码流", "Stream")), btn(tr("Tapo 端口 2020", "Tapo port 2020"), 111), btn(tr("VIGI 端口 80", "VIGI port 80"), 112), btn(tr("保存并连接", "Save and connect"), 109)}
	save = form[7]
	cancelForm = btn(tr("取消", "Cancel"), 110)
	nameIn = edt(false)
	addrIn = edt(false)
	win("SendMessageW", addrIn, 0x1501, 1, wp(cueText)) // EM_SETCUEBANNER: never part of the field value.
	addressHint = label(tr("ONVIF：IP[:端口] 或 HTTP(S) 完整地址；RTSP：rtsp://IP:554/stream1", "ONVIF: IP[:port] or full HTTP(S) URL; RTSP: rtsp://IP:554/stream1"))
	userIn = edt(false)
	passIn = edt(true)
	quality = wnd("COMBOBOX", "", wsChild|wsVisible|0x10000|0x200000|3, hwnd, 0)
	for _, s := range []string{tr("优先子码流", "Substream first"), tr("优先主码流", "Main stream first")} {
		win("SendMessageW", quality, 0x143, 0, wp(s))
	}
	stat = label("")
	empty = wnd("STATIC", tr("还没有摄像头", "No cameras yet"), wsChild|wsVisible|1, hwnd, 0)
	emptyHint = wnd("STATIC", tr("点「添加摄像头」，连接 ONVIF 或 RTSP", "Select Add camera to connect an ONVIF or RTSP feed."), wsChild|wsVisible|1, hwnd, 0)
	win("SendMessageW", empty, 0x30, headingFont, 1)
	applyTop()
	applyLock()
	setCheck(awake, false)
	if !smoke && !playtest {
		var err error
		startupPath, err = os.Executable()
		if err != nil {
			win("EnableWindow", startup, 0)
		} else {
			refreshStartup()
		}
	}
	for _, c := range v.Cameras {
		insert(c)
	}
	setForm(false)
	if smoke || playtest {
		return
	}
	for _, t := range tiles {
		reopen(t)
	}
}
func refreshStartup() bool {
	on, err := startupState(startupPath)
	if err != nil {
		win("EnableWindow", startup, 0)
		put(stat, tr("无法读取 Windows 启动设置。", "Could not read Windows startup settings."))
		return false
	}
	setCheck(startup, on)
	return true
}
func setForm(open bool) {
	formOpen = open
	for _, q := range form {
		show(q, open)
	}
	for _, q := range []uintptr{formTitle, nameIn, addrIn, userIn, passIn, quality, cancelForm, addressHint} {
		show(q, open)
	}
	if !open {
		editing = -1
		for _, q := range []uintptr{nameIn, addrIn, userIn, passIn} {
			put(q, "")
		}
	}
	relayout()
	win("InvalidateRect", hwnd, 0, 1)
}
func selectForm(i int) {
	editing = i
	setForm(true)
	for _, w := range []uintptr{nameIn, addrIn, userIn, passIn} {
		put(w, "")
	}
	comboSet(quality, 0)
	if i >= 0 && i < len(tiles) {
		t := tiles[i]
		put(formTitle, tr("编辑摄像头", "Edit camera"))
		put(nameIn, t.camera.Name)
		put(addrIn, t.camera.Address)
		put(userIn, t.camera.User)
		if p, e := password(t.camera.Secret); e == nil {
			put(passIn, p)
		}
		if t.camera.Profile == "main" {
			comboSet(quality, 1)
		}
	} else {
		put(formTitle, tr("添加摄像头", "Add camera"))
	}
}
func devicePreset(port string) {
	s := strings.TrimSpace(get(addrIn))
	if s == "" {
		box(tr("请输入此摄像头的 IP 或主机名，再点端口预设。", "Enter the camera IP or hostname before choosing a port preset."))
		return
	}
	u, e := parseAddress(s)
	if e != nil || strings.HasPrefix(u.Scheme, "rtsp") {
		box(tr("请先输入 IP 或 HTTP(S) ONVIF 地址。", "Enter an IP or HTTP(S) ONVIF address first."))
		return
	}
	h := u.Hostname()
	if strings.Contains(h, ":") {
		h = "[" + h + "]"
	}
	u.Host = h + ":" + port
	put(addrIn, u.String())
}
func storage() {
	v.Cameras = nil
	for _, t := range tiles {
		v.Cameras = append(v.Cameras, t.camera)
	}
	persist()
}
func submit() {
	if !formOpen {
		return
	}
	if editing < 0 && len(tiles) >= 16 {
		box(tr("最多可配置 16 路摄像头。", "You can add up to 16 cameras."))
		return
	}
	s := strings.TrimSpace(get(addrIn))
	u, e := parseAddress(s)
	if e != nil {
		box(e.Error())
		return
	}
	se, e := secret(get(passIn))
	if e != nil {
		box(tr("Windows 无法加密密码，未保存。", "Windows could not encrypt the password. Nothing was saved."))
		return
	}
	c := Camera{Name: bounded(get(nameIn), 40), Address: u.String(), User: bounded(get(userIn), 200), Secret: se, Profile: "sub"}
	if c.Name == "" {
		c.Name = u.Hostname()
	}
	if comboGet(quality) == 1 {
		c.Profile = "main"
	}
	if editing < 0 || editing >= len(tiles) {
		insert(c)
		editing = len(tiles) - 1
	} else {
		c.OwnRow = tiles[editing].camera.OwnRow
		tiles[editing].camera = c
	}
	t := tiles[editing]
	if !smoke {
		reopen(t)
	}
	storage()
	setForm(false)
	win("SetFocus", win("GetDlgItem", hwnd, 105))
}
func insert(c Camera) {
	seq++
	t := &tile{camera: c, status: tr("待连接", "Waiting"), id: seq}
	t.root = wnd("WallTile", "", wsChild|wsVisible|0x2000000|0x04000000, hwnd, 0)
	t.video = wnd("WallVideo", "", wsChild|wsVisible|0x04000000, t.root, 0)
	t.label = wnd("STATIC", "", wsChild|wsVisible|0x4000, t.root, 0)
	t.edit = wnd("BUTTON", tr("编辑", "Edit"), wsChild|wsVisible|0x10000, t.root, 2000+I(seq))
	t.remove = wnd("BUTTON", tr("移除", "Remove"), wsChild|wsVisible|0x10000, t.root, 4000+I(seq))
	t.grip = wnd("WallGrip", "", wsChild|wsVisible, t.root, 0)
	t.rowButton = wnd("BUTTON", tr("单行", "Own row"), wsChild|wsVisible|0x10000|0x1002, t.root, 6000+I(seq))
	t.focusButton = wnd("BUTTON", tr("全屏", "Full screen"), wsChild|wsVisible|0x10000, t.root, 8000+I(seq))
	tiles = append(tiles, t)
	setCheck(t.rowButton, t.camera.OwnRow)
	caption(t)
}
func caption(t *tile) { put(t.label, t.camera.Name+"  ·  "+t.status) }
func report(id, gen int, s string) {
	updatesMu.Lock()
	if len(updates) < 400 {
		updates = append(updates, update{id, gen, s})
	}
	updatesMu.Unlock()
	win("PostMessageW", hwnd, appEvent, 0, 0)
}
func collect() {
	updatesMu.Lock()
	u := updates
	updates = nil
	updatesMu.Unlock()
	for _, p := range u {
		for _, t := range tiles {
			if t.id == p.id && t.gen == p.gen {
				t.status = p.s
				if freezeTest && len(freezeTrace) < 100 {
					freezeTrace = append(freezeTrace, fmt.Sprintf("%d: %s", t.id, p.s))
				}
				caption(t)
			}
		}
	}
}
func cancelTile(t *tile) {
	if t.cancel != nil {
		t.cancel()
		t.cancel = nil
	}
}
func reopen(t *tile) {
	cancelTile(t)
	t.gen++
	if engine == nil {
		t.status = tr("VLC 未就绪", "VLC not ready")
		caption(t)
		return
	}
	old := t.done
	ctx, stop := context.WithCancel(context.Background())
	t.cancel = stop
	done := make(chan struct{})
	t.done = done
	c, k, j, target, e := t.camera, t.id, t.gen, t.video, engine
	t.status = tr("连接中", "Connecting")
	caption(t)
	go func() {
		defer close(done)
		if old != nil {
			<-old
		}
		if ctx.Err() != nil {
			return
		}
		pass, err := password(c.Secret)
		if err != nil {
			report(k, j, tr("钥匙串无法解密；编辑此路并重新输入密码", "Windows could not decrypt the password. Edit this camera to re-enter it."))
			return
		}
		delay := 2
		for ctx.Err() == nil {
			rctx, cancel := context.WithTimeout(ctx, 22*time.Second)
			u, err := stream(rctx, c.Address, c.User, pass, c.Profile)
			cancel()
			if ctx.Err() != nil {
				return
			}
			if err == nil {
				p, x := e.open(u, c.User, pass, target)
				err = x
				if err == nil {
					tm := time.NewTicker(450 * time.Millisecond)
					var appliedCrop uint64
					var lastDisplayed uint32
					if playtest { t.playEpoch.Add(1) }
					t.applied.Store(0)
					start := time.Now()
					ready := false
					miss := 0
					var watch frameWatch
					var healthySince time.Time
					recovered := false
				run:
					for {
						select {
						case <-ctx.Done():
							break run
						case <-tm.C:
							state := e.call("media_player_get_state", p)
							now := time.Now()
							out := state == 3 && e.call("media_player_has_vout", p) > 0
							if desired := t.crop.Load(); out && desired != appliedCrop {
								e.setVideoCrop(p, desired)
								appliedCrop = desired
								t.applied.Store(desired)
							}
							hidden := t.hidden.Load()
							if hidden {
								// A hidden video surface may stop presenting frames. Keep its
								// player/session alive and resume frame surveillance on restore.
								watch = frameWatch{}
								miss = 0
							}
							if !hidden && (ready || out) {
								displayed, decoded, valid := e.frameStats(p)
								if playtest && valid && displayed > 1 {
									framesSeen.Store(k, true)
									if displayed > lastDisplayed {
										t.presentation.Add(uint64(displayed-lastDisplayed))
									}
									lastDisplayed = displayed
								}
								if watch.observe(now, displayed, decoded, valid) {
									err = errors.New(tr("画面卡住：8 秒没有新帧", "Video stalled: no new frames for 8 s"))
									report(k, j, tr("画面卡住，正在自动重连…", "Video stalled; reconnecting automatically…"))
									break run
								}
							}
							if out {
								miss = 0
								if healthySince.IsZero() {
									healthySince = now
								}
								if !recovered && now.Sub(healthySince) >= 30*time.Second {
									delay, recovered = 2, true
								}
								if !ready {
									ready = true
									report(k, j, tr("播放中", "Playing"))
								}
								continue
							}
							if state == 6 || state == 7 {
								err = errors.New(tr("RTSP 已结束或被拒绝；检查摄像头密码、通道及码流格式", "RTSP ended or was rejected. Check the camera password, channel and stream format."))
								break run
							}
							if hidden {
								continue
							}
							if ready {
								healthySince = time.Time{}
								miss++
								if miss >= 15 {
									err = errors.New(tr("画面中断", "Video interrupted"))
									break run
								}
							} else if time.Since(start) > 12*time.Second {
								err = errors.New(tr("RTSP 没有视频画面；核对地址、密码和码流", "No RTSP video. Check the address, password and stream."))
								break run
							}
						}
					}
					tm.Stop()
					t.applied.Store(0)
					e.stop(p)
				}
			}
			if ctx.Err() != nil {
				return
			}
			if err == nil {
				err = errors.New(tr("视频中断", "Stream interrupted"))
			}
			report(k, j, fmt.Sprintf(tr("%s · %d 秒后重连", "%s · reconnecting in %d s"), noURL(err.Error()), delay))
			if smoke || (playtest && !freezeTest) {
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Duration(delay) * time.Second):
			}
			if delay < 20 {
				delay = min(20, delay*2)
			}
		}
	}()
}

type monitorInfo struct {
	size         uint32
	bounds, work rect
	flags        uint32
}

func currentMonitor() (monitorInfo, bool) {
	m := monitorInfo{size: uint32(unsafe.Sizeof(monitorInfo{}))}
	handle := win("MonitorFromWindow", hwnd, 2) // nearest monitor
	ok := handle != 0 && win("GetMonitorInfoW", handle, uintptr(unsafe.Pointer(&m))) != 0
	return m, ok
}

func relayout() {
	var r rect
	win("GetClientRect", hwnd, uintptr(unsafe.Pointer(&r)))
	w, h := int(r.R), int(r.B)
	if focusTileID != 0 {
		layoutFullscreen(w, h)
		return
	}
	if w < 360 || h < 180 {
		return
	}
	move(brand, 18, 11, w-36, 34)
	move(subtitle, 20, 47, w-40, 19)
	x, y := 14, 75
	for _, a := range []struct {
		id    uintptr
		width int
	}{
		{105, 132}, {104, 116}, {101, 118}, {102, 108}, {103, 128}, {113, 130}, {107, 92}, {106, 104},
	} {
		if x+a.width > w-14 {
			x, y = 14, y+34
		}
		move(win("GetDlgItem", hwnd, a.id), x, y, a.width, 29)
		x += a.width + 5
	}
	y += 38
	move(stat, 15, y+2, w-30, 20)
	y += 30
	panelTop, panelBottom = 0, 0
	if formOpen {
		panelTop = y
		y += 8
		move(formTitle, 19, y, w-38, 22)
		y += 27
		inputs := []uintptr{nameIn, addrIn, userIn, passIn, quality}
		place := func(i, x, y, width int) {
			move(form[i], x, y, width, 19)
			height := 26
			if i == 4 {
				height = 150
			}
			move(inputs[i], x, y+21, width, height)
		}
		if w >= 840 {
			x = 18
			for i, width := range []int{128, w - 558, 116, 116, 126} {
				place(i, x, y, width)
				x += width + 8
			}
			y += 52
		} else {
			nameWidth := min(124, (w-44)/3)
			place(0, 18, y, nameWidth)
			place(1, 26+nameWidth, y, w-44-nameWidth)
			y += 51
			third := (w - 52) / 3
			for i := 2; i < 5; i++ {
				place(i, 18+(i-2)*(third+8), y, third)
			}
			y += 52
		}
		move(addressHint, 18, y, w-36, 38)
		y += 38
		for i, q := range []uintptr{form[5], form[6], save, cancelForm} {
			if i == 2 && w < 520 {
				y += 35
			}
			col := i
			if w < 520 {
				col = i % 2
			}
			move(q, 18+col*124, y, 116, 28)
		}
		y += 37
		panelBottom = y
		y += 8
	}
	show(empty, len(tiles) == 0)
	show(emptyHint, len(tiles) == 0)
	emptyY := max(y+12, (h+y)/2-32)
	move(empty, 15, emptyY, w-30, 36)
	move(emptyHint, 21, emptyY+41, w-42, 42)
	m, ok := currentMonitor()
	p := ok && m.bounds.B-m.bounds.T > m.bounds.R-m.bounds.L
	ownRows := make([]bool, len(tiles))
	for i, t := range tiles {
		ownRows[i] = t.camera.OwnRow
	}
	for i, cell := range cameraGrid(len(tiles), w, h, p, y, ownRows...) {
		layoutCameraTile(tiles[i], cell)
	}
}
func click(id int) {
	switch id {
	case 115:
		leaveFullscreen()
	case 101:
		v.Top = check(top)
		applyTop()
		persist()
	case 102:
		v.Locked = check(lock)
		applyLock()
		persist()
	case 103:
		if !displayAwake(check(awake)) {
			setCheck(awake, inhibit)
			put(stat, tr("未能更改 Windows 显示器休眠状态", "Windows could not change display sleep settings."))
		}
	case 104:
		if engine == nil {
			engine, engerr = vlcLoad()
			put(stat, diag(engine, engerr))
		}
		for _, t := range tiles {
			reopen(t)
		}
	case 105:
		selectForm(-1)
		win("SetFocus", nameIn)
	case 106:
		shell.NewProc("ShellExecuteW").Call(hwnd, wp("open"), wp("https://lvruan.com/"), 0, 0, 1)
	case 107:
		if engine == nil {
			engine, engerr = vlcLoad()
			if engine != nil {
				for _, t := range tiles {
					reopen(t)
				}
			}
		}
		put(stat, diag(engine, engerr))
		box(diag(engine, engerr))
	case 109:
		submit()
	case 111:
		devicePreset("2020")
	case 112:
		devicePreset("80")
	case 110:
		setForm(false)
		win("SetFocus", win("GetDlgItem", hwnd, 105))
	case 113:
		if smoke || playtest {
			return
		}
		if err := setStartup(check(startup)); err != nil {
			box(tr("无法更改登录启动设置：", "Could not change sign-in startup: ") + err.Error())
		}
		refreshStartup()
	default:
		for i, t := range tiles {
			if id == 8000+t.id {
				toggleFullscreen(t)
				return
			}
			if id == 6000+t.id {
				t.camera.OwnRow = !t.camera.OwnRow
				setCheck(t.rowButton, t.camera.OwnRow)
				storage()
				relayout()
				return
			}
			if id == 2000+t.id {
				selectForm(i)
				return
			}
			if id == 4000+t.id {
				if win("MessageBoxW", hwnd, wp(fmt.Sprintf(tr("移除 %s？", "Remove %s?"), t.camera.Name)), wp(tr("ONVIF 摄像墙", "ONVIF Camera Wall")), 0x24) != 6 {
					return
				}
				cancelTile(t)
				show(t.root, false)
				t.gen++
				if t.done != nil {
					go func(w uintptr, d chan struct{}) { <-d; win("PostMessageW", hwnd, 0x8043, w, 0) }(t.root, t.done)
				} else {
					win("DestroyWindow", t.root)
				}
				tiles = append(tiles[:i], tiles[i+1:]...)
				setForm(false)
				storage()
				relayout()
				return
			}
		}
	}
}
func tileProc(w uintptr, m uint32, wp, lp uintptr) uintptr {
	if m == 0x138 && lp != 0 {
		colorStatic(wp, 0x4e3621)
		return whiteBrush
	}
	if m == 0x111 {
		win("SendMessageW", hwnd, uintptr(m), wp, lp)
		return 0
	}
	return win("DefWindowProcW", w, uintptr(m), wp, lp)
}
func mainProc(w uintptr, m uint32, a, b uintptr) uintptr {
	switch m {
	case 0x100: // WM_KEYDOWN
		if a == 0x1b && focusTileID != 0 {
			leaveFullscreen()
			return 0
		}
	case 0x138: // WM_CTLCOLORSTATIC
		color := uintptr(0x4e3621)
		if b == subtitle || b == stat || b == emptyHint || b == addressHint {
			color = 0x78634e
		}
		if b == brand || b == empty {
			color = 0x3c3920
		}
		colorStatic(a, color)
		if formOpen && b != brand && b != subtitle && b != stat && b != empty && b != emptyHint {
			return cardBrush
		}
		return mutedBrush
	case 0x14: // WM_ERASEBKGND
		var r rect
		win("GetClientRect", w, uintptr(unsafe.Pointer(&r)))
		if focusTileID != 0 {
			win("FillRect", a, uintptr(unsafe.Pointer(&r)), black)
			return 1
		}
		win("FillRect", a, uintptr(unsafe.Pointer(&r)), mutedBrush)
		band := rect{0, 0, r.R, 4}
		win("FillRect", a, uintptr(unsafe.Pointer(&band)), accentBrush)
		if panelBottom > panelTop {
			panel := rect{10, int32(panelTop), r.R - 10, int32(panelBottom)}
			win("FillRect", a, uintptr(unsafe.Pointer(&panel)), cardBrush)
		}
		return 1
	case 1:
		hwnd = w
		setup()
		fullExit = wnd("BUTTON", tr("退出全屏  Esc", "Exit full screen  Esc"), wsChild|0x10000, hwnd, 115)
		put(stat, diag(engine, engerr))
		return 0
	case 0x5, 0x3, 0x7e: // size, move, or change display orientation
		if m == 0x7e && focusTileID != 0 {
			if monitor, ok := currentMonitor(); ok {
				placeFullscreen(monitor.bounds)
			}
		}
		if !(m == 0x5 && a == 1) { // do not relayout on minimize
			relayout()
		}
		return 0
	case 0x24:
		if focusTileID != 0 {
			break
		}
		x := (*[5]point)(unsafe.Pointer(b))
		x[3] = point{450, 500}
		return 0
	case 0x112:
		if v.Locked && (a&0xFFF0 == 0xF000 || a&0xFFF0 == 0xF010 || a&0xFFF0 == 0xF030 || a&0xFFF0 == 0xF120) {
			return 0
		}
	case 0x84:
		if v.Locked {
			x := win("DefWindowProcW", w, uintptr(m), a, b)
			if x == 2 || (x >= 10 && x <= 17) {
				return 1
			}
			return x
		}
	case 0x111:
		if a>>16 == 0 {
			click(int(a & 0xffff))
		}
		return 0
	case appEvent:
		collect()
		return 0
	case 0x8043:
		win("DestroyWindow", a)
		return 0
	case 0x10:
		if closed {
			return 0
		}
		closed = true
		displayAwake(false)
		show(w, false)
		waiting := []chan struct{}{}
		for _, t := range tiles {
			cancelTile(t)
			if t.done != nil {
				waiting = append(waiting, t.done)
			}
		}
		go func() {
			for _, p := range waiting {
				<-p
			}
			win("PostMessageW", w, 0x8044, 0, 0)
		}()
		win("SetTimer", w, 2, 1500, 0)
		return 0
	case 0x8044:
		win("DestroyWindow", w)
		return 0
	case 0x113:
		if a == fullTimer {
			if !closed && focusTileID != 0 && win("GetForegroundWindow") == hwnd &&
				win("GetAsyncKeyState", 0x1b)&0x8000 != 0 {
				leaveFullscreen()
			}
			return 0
		}
		if closed {
			win("DestroyWindow", w)
			return 0
		}
		if playtest || smoke {
			probeTick()
			return 0
		}
	case 0x2:
		displayAwake(false)
		win("PostQuitMessage", 0)
		return 0
	}
	return win("DefWindowProcW", w, uintptr(m), a, b)
}

var freezeTest bool
var deadline time.Time
var freezeSeen bool
var freezeTrace []string
var framesSeen sync.Map // native fixture advances only after real stats have been observed
var sustained int
var playFullscreenStage int
var fixtureAFrame, fixtureBFrame, fixtureAEpoch, fixtureBEpoch uint64
var fixtureBAdvancedWhileStalled bool

func probeTick() {
	if smoke {
		prev := v.Top
		v.Top = true
		applyTop()
		topResult := win("GetWindowLongPtrW", hwnd, ^uintptr(19))&8 != 0
		v.Top = prev
		applyTop()
		v.Locked = true
		applyLock()
		lockResult := win("SendMessageW", hwnd, 0x112, 0xF030, 0) == 0 && win("IsZoomed", hwnd) == 0
		v.Locked = false
		applyLock()
		layoutOK := layoutSmoke()
		tilesOK := tileInteractionSmoke()
		capturePreview(os.Args[2] + "-wall.png")
		formOK, cueOK := formSmoke()
		iconOK := win("SendMessageW", hwnd, 0x7f, 1, 0) != 0 && win("SendMessageW", hwnd, 0x7f, 0, 0) != 0
		localeOK := get(brand) == tr("ONVIF 摄像墙", "ONVIF Camera Wall") &&
			get(win("GetDlgItem", hwnd, 105)) == tr("＋ 添加摄像头", "+ Add camera") &&
			get(startup) == tr("登录时启动", "Start at sign-in") &&
			parseLocaleSmoke()
		wake := displayAwake(true)
		release := displayAwake(false)
		x, _ := secret("local-fixture")
		z, _ := password(x)
		writeSmoke(fmt.Sprintf("Win32 UI opened; top=%v lock=%v display=%v release=%v dpapi=%v vlc=%v portrait=%v form=%v cue=%v icon=%v locale=%v tiles=%v", topResult, lockResult, wake, release, z == "local-fixture", engine != nil, layoutOK, formOK, cueOK, iconOK, localeOK, tilesOK), topResult && lockResult && wake && release && z == "local-fixture" && engine != nil && layoutOK && formOK && cueOK && iconOK && localeOK && tilesOK)
	}
	bothPlaying := len(tiles) == 2 && tiles[0].status == tr("播放中", "Playing") && tiles[1].status == tr("播放中", "Playing")
	if freezeTest && len(tiles) == 2 && len(os.Args) == 6 {
		if _, err := os.Stat(os.Args[5]); err == nil {
			if tiles[1].status != tr("播放中", "Playing") {
				writeSmoke("FAIL: healthy feed lost playback during recovery", false)
			}
			if strings.Contains(tiles[0].status, "Video stalled") || strings.Contains(tiles[0].status, "画面卡住") {
				if !freezeSeen {
					freezeSeen = true
					fixtureAFrame = tiles[0].presentation.Load()
					fixtureBAdvancedWhileStalled = tiles[1].presentation.Load() > fixtureBFrame
				}
			}
		}
	}
	if bothPlaying {
		sustained++
	} else {
		sustained = 0
	}
	if sustained >= 4 {
		_, a := framesSeen.Load(tiles[0].id)
		_, b := framesSeen.Load(tiles[1].id)
		if a && b {
			if !freezeTest {
				switch playFullscreenStage {
				case 0:
					fixtureAFrame = tiles[0].presentation.Load()
					fixtureAEpoch, fixtureBEpoch = tiles[0].playEpoch.Load(), tiles[1].playEpoch.Load()
					win("SendMessageW", tiles[0].focusButton, 0xf5, 0, 0) // BM_CLICK
					if focusTileID != tiles[0].id { writeSmoke("FAIL: live full screen did not open", false) }
					playFullscreenStage = 1
				case 1:
					if tiles[0].applied.Load() != 0 && tiles[0].presentation.Load() > fixtureAFrame {
						fixtureBFrame = tiles[1].presentation.Load()
						win("SendMessageW", fullExit, 0xf5, 0, 0)
						playFullscreenStage = 2
					}
				case 2:
					if focusTileID == 0 && tiles[0].applied.Load() == 0 && !tiles[1].hidden.Load() &&
						tiles[1].presentation.Load() > fixtureBFrame && tiles[0].playEpoch.Load() == fixtureAEpoch && tiles[1].playEpoch.Load() == fixtureBEpoch {
						writeSmoke("OK: two simultaneous RTSP video outputs active; full-screen crop applied and cleared; second player retained", true)
					}
				}
			} else if freezeSeen {
				if fixtureBAdvancedWhileStalled && tiles[0].presentation.Load() > fixtureAFrame &&
					tiles[0].playEpoch.Load() > fixtureAEpoch && tiles[1].playEpoch.Load() == fixtureBEpoch {
					writeSmoke("OK: 8-second frame stall detected; affected feed presented frames in a new session; unaffected feed presented frames during stall without reconnect", true)
				}
			} else {
				if _, err := os.Stat(os.Args[5]); os.IsNotExist(err) {
					fixtureBFrame = tiles[1].presentation.Load()
					fixtureAEpoch, fixtureBEpoch = tiles[0].playEpoch.Load(), tiles[1].playEpoch.Load()
					if err := os.WriteFile(os.Args[5], []byte("pause first session"), 0600); err != nil {
						writeSmoke("FAIL: could not signal the local stall fixture", false)
					}
				}
			}
		}
	}
	if time.Now().After(deadline) {
		s := diag(engine, engerr)
		for _, t := range tiles {
			s += " / " + t.status
		}
		if freezeTest {
			s += " / freezeSeen=" + fmt.Sprint(freezeSeen) + " / " + strings.Join(freezeTrace, "; ")
		}
		writeSmoke("FAIL: "+s, false)
	}
}
func layoutSmoke() bool {
	insert(Camera{Name: "Layout fixture A"})
	insert(Camera{Name: "Layout fixture B"})
	pos := func(w uintptr) rect {
		var r rect
		win("GetWindowRect", w, uintptr(unsafe.Pointer(&r)))
		return r
	}
	orig := pos(hwnd)
	move(hwnd, int(orig.L), int(orig.T), 550, 820)
	relayout()
	a, b := pos(tiles[0].video), pos(tiles[1].video)
	var client rect
	win("GetClientRect", hwnd, uintptr(unsafe.Pointer(&client)))
	stacked := a.L == b.L && a.R == b.R && a.B <= b.T && a.R-a.L == client.R-22
	move(hwnd, int(orig.L), int(orig.T), 1000, 510)
	relayout()
	a, b = pos(tiles[0].video), pos(tiles[1].video)
	wide := a.T == b.T && a.R <= b.L
	win("SendMessageW", hwnd, 0x112, 0xF030, 0)
	maximized := win("IsZoomed", hwnd) != 0
	win("ShowWindow", hwnd, 9)
	return stacked && wide && maximized
}

func colorStatic(dc, color uintptr) {
	gp("SetTextColor", dc, color)
	gp("SetBkMode", dc, 1)
}

func makeFont(height, weight int) uintptr {
	f := gp("CreateFontW", I(height), 0, 0, 0, I(weight), 0, 0, 0, 1, 0, 0, 5, 0, wp("Segoe UI"))
	if f == 0 {
		return gp("GetStockObject", 17)
	}
	return f
}

func parseLocaleSmoke() bool {
	_, e := parseAddress("")
	if e == nil {
		return false
	}
	if len(os.Args) == 4 && os.Args[3] == "zh" {
		return e.Error() == "请输入摄像头地址"
	}
	if len(os.Args) == 4 && os.Args[3] == "en" {
		return e.Error() == "Enter the camera address"
	}
	return e.Error() == tr("请输入摄像头地址", "Enter the camera address")
}

func formSmoke() (bool, bool) {
	visible := func(w uintptr) bool { return win("IsWindowVisible", w) != 0 }
	press := func(id uintptr) { win("SendMessageW", hwnd, 0x111, id, 0) }
	tileY := func() int32 {
		var r rect
		win("GetWindowRect", tiles[0].video, uintptr(unsafe.Pointer(&r)))
		return r.T
	}
	closedY := tileY()
	initial := !visible(addrIn) && !visible(addressHint) && win("GetDlgItem", hwnd, 108) == 0
	press(105)
	capturePreview(os.Args[2] + "-setup.png")
	open := visible(addrIn) && visible(addressHint) && get(addrIn) == "" && tileY() > closedY
	var cue [256]uint16
	gotCue := win("SendMessageW", addrIn, 0x1502, uintptr(unsafe.Pointer(&cue[0])), uintptr(len(cue))) != 0 && syscall.UTF16ToString(cue[:]) == cueText
	put(addrIn, "rtsp://192.0.2.20/stream1")
	press(110)
	cancelled := !visible(addrIn) && get(addrIn) == "" && tileY() == closedY
	press(I(2000 + tiles[0].id))
	edit := visible(addrIn)
	put(addrIn, "rtsp://192.0.2.20/stream1")
	press(109)
	saved := !visible(addrIn) && get(addrIn) == "" && tiles[0].camera.Address == "rtsp://192.0.2.20/stream1" && len(tiles) == 2
	return initial && open && cancelled && edit && saved, gotCue
}

func writeSmoke(s string, ok bool) {
	if len(os.Args) > 2 {
		_ = os.WriteFile(os.Args[2], []byte(s+"\n"), 0600)
	}
	displayAwake(false)
	if ok {
		os.Exit(0)
	}
	os.Exit(2)
}
func main() {
	runtime.LockOSThread()
	smoke = len(os.Args) > 2 && os.Args[1] == "--ui-smoke"
	lang, _, _ := kernel.NewProc("GetUserDefaultUILanguage").Call()
	chineseUI = isChineseLanguage(uint16(lang))
	if smoke && len(os.Args) == 4 {
		switch os.Args[3] {
		case "zh":
			chineseUI = true
		case "en":
			chineseUI = false
		}
	}
	freezeTest = len(os.Args) == 6 && os.Args[1] == "--freeze-smoke"
	playtest = freezeTest || (len(os.Args) == 5 && os.Args[1] == "--play-smoke")
	if !smoke && !playtest {
		v, _ = loadSettings()
	} else if playtest {
		v.Cameras = []Camera{{Name: "Mock A", Address: os.Args[3]}, {Name: "Mock B", Address: os.Args[4]}}
	}
	engine, engerr = vlcLoad()
	i, _, _ := kernel.NewProc("GetModuleHandleW").Call(0)
	inst = i
	font = makeFont(-16, 400)
	headingFont = makeFont(-29, 650)
	mutedBrush = gp("CreateSolidBrush", 0xf6f3ed)
	cardBrush = gp("CreateSolidBrush", 0xfffdfa)
	whiteBrush = gp("GetStockObject", 0)
	accentBrush = gp("CreateSolidBrush", 0x8d7a26)
	appIcon = win("LoadImageW", inst, 2, 1, 32, 32, 0)
	smallIcon = win("LoadImageW", inst, 2, 1, 16, 16, 0)
	black = gp("GetStockObject", 4)
	cur := win("LoadCursorW", 0, 32512)
	for _, z := range []struct {
		c string
		f uintptr
		b uintptr
	}{{"WallMain", syscall.NewCallback(mainProc), mutedBrush}, {"WallTile", syscall.NewCallback(tileProc), whiteBrush}, {"WallVideo", syscall.NewCallback(tileProc), black}, {"WallGrip", syscall.NewCallback(gripProc), whiteBrush}} {
		j := wclass{Fn: z.f, Hinst: inst, Brush: z.b, Cursor: cur, Class: wide(z.c)}
		if z.c == "WallMain" {
			j.Icon = appIcon
		}
		if win("RegisterClassW", uintptr(unsafe.Pointer(&j))) == 0 {
			os.Exit(3)
		}
	}
	w := win("CreateWindowExW", 0, wp("WallMain"), wp(tr("ONVIF 摄像墙 · lvruan.com", "ONVIF Camera Wall · lvruan.com")), 0x02CF0000, 0x80000000, 0x80000000, 1160, 780, 0, 0, inst, 0)
	if w == 0 {
		os.Exit(3)
	}
	win("SendMessageW", w, 0x80, 0, smallIcon)
	win("SendMessageW", w, 0x80, 1, appIcon)
	win("ShowWindow", w, 5)
	win("UpdateWindow", w)
	if smoke || playtest {
		if playtest {
			for _, t := range tiles {
				reopen(t)
			}
		}
		deadline = time.Now().Add(25 * time.Second)
		if freezeTest {
			deadline = time.Now().Add(60 * time.Second)
		}
		win("SetTimer", w, 1, 500, 0)
	} else if len(tiles) == 0 && engine != nil {
		put(stat, tr("可以添加 ONVIF 或直接粘贴 RTSP 地址", "Add a camera using ONVIF or a direct RTSP address"))
	}
	var m msg
	for int32(win("GetMessageW", uintptr(unsafe.Pointer(&m)), 0, 0, 0)) > 0 {
		if focusTileID != 0 && m.Message == 0x100 && m.WParam == 0x1b {
			leaveFullscreen()
			continue
		}
		win("TranslateMessage", uintptr(unsafe.Pointer(&m)))
		win("DispatchMessageW", uintptr(unsafe.Pointer(&m)))
	}
}
