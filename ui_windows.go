package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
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
	hwnd, inst, font, dark, black                                                          uintptr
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
const on = 1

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
func box(s string) { win("MessageBoxW", hwnd, wp(s), wp("ONVIF 摄像墙"), 0x40) }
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
	if e := saveSettings(v); e != nil {
		put(stat, "保存设置失败："+e.Error())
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
	top = chk("置顶", 101)
	lock = chk("锁定窗口", 102)
	awake = chk("保持亮屏", 103)
	btn("全部重连", 104)
	btn("添加摄像头", 105)
	btn("lvruan.com ↗", 106)
	info = btn("检查 VLC", 107)
	btn("铺满宽度", 108)
	formTitle = label("添加摄像头")
	form = [8]uintptr{label("名称"), label("ONVIF / RTSP 地址"), label("用户名"), label("密码"), label("码流"), btn("Tapo 端口 2020", 111), btn("VIGI 端口 80", 112), btn("保存并连接", 109)}
	save = form[7]
	nameIn = edt(false)
	addrIn = edt(false)
	userIn = edt(false)
	passIn = edt(true)
	quality = wnd("COMBOBOX", "", wsChild|wsVisible|0x10000|0x200000|3, hwnd, 0)
	for _, s := range []string{"子码流优先", "主码流优先"} {
		win("SendMessageW", quality, 0x143, 0, wp(s))
	}
	stat = label("")
	applyTop()
	applyLock()
	setCheck(awake, false)
	for _, c := range v.Cameras {
		insert(c)
	}
	selectForm(-1)
	if smoke || playtest {
		return
	}
	for _, t := range tiles {
		reopen(t)
	}
}
func selectForm(i int) {
	editing = i
	for _, w := range []uintptr{nameIn, addrIn, userIn, passIn} {
		put(w, "")
	}
	comboSet(quality, 0)
	if i >= 0 && i < len(tiles) {
		t := tiles[i]
		put(formTitle, "编辑摄像头")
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
		put(formTitle, "添加摄像头")
	}
}
func devicePreset(port string) {
	s := strings.TrimSpace(get(addrIn))
	if s == "" {
		box("请输入此摄像头的 IP 或主机名，再点端口预设。")
		return
	}
	u, e := parseAddress(s)
	if e != nil || strings.HasPrefix(u.Scheme, "rtsp") {
		box("请先输入 IP 或 HTTP(S) ONVIF 地址。")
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
	if editing < 0 && len(tiles) >= 16 {
		box("最多可配置 16 路摄像头。")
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
		box("Windows 无法加密密码，未保存。")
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
		tiles[editing].camera = c
	}
	t := tiles[editing]
	reopen(t)
	storage()
	selectForm(-1)
	relayout()
}
func insert(c Camera) {
	seq++
	t := &tile{camera: c, status: "待连接", id: seq}
	t.root = wnd("WallTile", "", wsChild|wsVisible|0x2000000, hwnd, 0)
	t.video = wnd("WallVideo", "", wsChild|wsVisible|0x4000000, t.root, 0)
	t.label = wnd("STATIC", "", wsChild|wsVisible|0x4000, t.root, 0)
	t.edit = wnd("BUTTON", "编辑", wsChild|wsVisible|0x10000, t.root, 2000+I(seq))
	t.remove = wnd("BUTTON", "移除", wsChild|wsVisible|0x10000, t.root, 4000+I(seq))
	tiles = append(tiles, t)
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
		t.status = "VLC 未就绪"
		caption(t)
		return
	}
	old := t.done
	ctx, stop := context.WithCancel(context.Background())
	t.cancel = stop
	done := make(chan struct{})
	t.done = done
	c, k, j, target, e := t.camera, t.id, t.gen, t.video, engine
	t.status = "连接中"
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
			report(k, j, "钥匙串无法解密；编辑此路并重新输入密码")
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
					start := time.Now()
					ready := false
					miss := 0
				run:
					for {
						select {
						case <-ctx.Done():
							break run
						case <-tm.C:
							state := e.call("media_player_get_state", p)
							if state == 3 && e.call("media_player_has_vout", p) > 0 {
								if !ready {
									ready = true
									miss = 0
									delay = 2
									report(k, j, "播放中")
								}
								continue
							}
							if state == 6 || state == 7 {
								err = errors.New("RTSP 已结束或被拒绝；检查摄像头密码、通道及码流格式")
								break run
							}
							if ready {
								miss++
								if miss >= 15 {
									err = errors.New("画面中断")
									break run
								}
							} else if time.Since(start) > 12*time.Second {
								err = errors.New("RTSP 没有视频画面；核对地址、密码和码流")
								break run
							}
						}
					}
					tm.Stop()
					e.stop(p)
				}
			}
			if ctx.Err() != nil {
				return
			}
			if err == nil {
				err = errors.New("视频中断")
			}
			report(k, j, fmt.Sprintf("%s · %d 秒后重连", noURL(err.Error()), delay))
			if smoke || playtest {
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Duration(delay) * time.Second):
			}
			if delay < 20 {
				delay *= 2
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

func fitWidth() {
	if v.Locked {
		put(stat, "请先取消锁定窗口")
		return
	}
	if win("IsZoomed", hwnd) != 0 {
		win("ShowWindow", hwnd, 9) // restore before changing width only
	}
	m, ok := currentMonitor()
	var r rect
	if !ok || win("GetWindowRect", hwnd, uintptr(unsafe.Pointer(&r))) == 0 {
		return
	}
	work := m.work
	target := widthFit(area{int(r.L), int(r.T), int(r.R - r.L), int(r.B - r.T)},
		area{int(work.L), int(work.T), int(work.R - work.L), int(work.B - work.T)})
	win("SetWindowPos", hwnd, 0, I(target.x), I(target.y), I(target.w), I(target.h), 0x14)
	relayout()
}

func relayout() {
	var r rect
	win("GetClientRect", hwnd, uintptr(unsafe.Pointer(&r)))
	w, h := int(r.R), int(r.B)
	if w < 360 || h < 180 {
		return
	}
	x, y := 14, 10
	for _, a := range []struct {
		id    uintptr
		width int
	}{
		{101, 68}, {102, 88}, {103, 91}, {104, 88}, {105, 98}, {107, 90}, {108, 89}, {106, 108},
	} {
		if x+a.width > w-14 {
			x, y = 14, y+34
		}
		move(win("GetDlgItem", hwnd, a.id), x, y, a.width, 28)
		x += a.width + 5
	}
	y += 38
	move(formTitle, 14, y, 108, 20)
	y += 24
	inputs := []uintptr{nameIn, addrIn, userIn, passIn, quality}
	place := func(i, x, y, width int) {
		move(form[i], x, y, width, 19)
		height := 26
		if i == 4 {
			height = 150
		}
		move(inputs[i], x, y+21, width, height)
	}
	if w >= 760 {
		x = 14
		for i, width := range []int{140, w - 558, 116, 116, 126} {
			place(i, x, y, width)
			x += width + 8
		}
		y += 53
	} else {
		first := min(140, (w-36)/3)
		place(0, 14, y, first)
		place(1, 22+first, y, w-36-first)
		y += 51
		third := (w - 44) / 3
		for i := 2; i < 5; i++ {
			place(i, 14+(i-2)*(third+8), y, third)
		}
		y += 53
	}
	buttonWidth := min(124, (w-44)/3)
	for i := 5; i < 8; i++ {
		move(form[i], 14+(i-5)*(buttonWidth+8), y, buttonWidth, 28)
	}
	if w >= 740 {
		move(stat, 420, y+4, w-434, 20)
		y += 36
	} else {
		move(stat, 14, y+32, w-28, 20)
		y += 56
	}
	m, ok := currentMonitor()
	p := ok && m.bounds.B-m.bounds.T > m.bounds.R-m.bounds.L
	for i, cell := range cameraGrid(len(tiles), w, h, p, y) {
		t := tiles[i]
		a, b := cell.w, cell.h
		move(t.root, cell.x, cell.y, a, b)
		move(t.label, 7, 6, a-120, 38)
		move(t.edit, a-109, 5, 50, 27)
		move(t.remove, a-55, 5, 50, 27)
		move(t.video, 1, 46, a-2, b-47)
	}
}
func click(id int) {
	switch id {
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
			put(stat, "未能更改 Windows 显示器休眠状态")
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
	case 108:
		fitWidth()
	case 109:
		submit()
	case 111:
		devicePreset("2020")
	case 112:
		devicePreset("80")
	default:
		for i, t := range tiles {
			if id == 2000+t.id {
				selectForm(i)
				return
			}
			if id == 4000+t.id {
				if win("MessageBoxW", hwnd, wp("移除 "+t.camera.Name+"？"), wp("ONVIF 摄像墙"), 0x24) != 6 {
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
				selectForm(-1)
				storage()
				relayout()
				return
			}
		}
	}
}
func tileProc(w uintptr, m uint32, wp, lp uintptr) uintptr {
	if m == 0x111 {
		win("SendMessageW", hwnd, uintptr(m), wp, lp)
		return 0
	}
	return win("DefWindowProcW", w, uintptr(m), wp, lp)
}
func mainProc(w uintptr, m uint32, a, b uintptr) uintptr {
	switch m {
	case 1:
		hwnd = w
		setup()
		put(stat, diag(engine, engerr))
		return 0
	case 0x5, 0x3, 0x7e: // size, move, or change display orientation
		if !(m == 0x5 && a == 1) { // do not relayout on minimize
			relayout()
		}
		return 0
	case 0x24:
		x := (*[5]point)(unsafe.Pointer(b))
		x[3] = point{400, 460}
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
		click(int(a & 0xffff))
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

var deadline time.Time
var sustained int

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
		wake := displayAwake(true)
		release := displayAwake(false)
		x, _ := secret("local-fixture")
		z, _ := password(x)
		writeSmoke(fmt.Sprintf("Win32 UI opened; top=%v lock=%v display=%v release=%v dpapi=%v vlc=%v portrait=%v", topResult, lockResult, wake, release, z == "local-fixture", engine != nil, layoutOK), topResult && lockResult && wake && release && z == "local-fixture" && engine != nil && layoutOK)
	}
	if len(tiles) == 2 && tiles[0].status == "播放中" && tiles[1].status == "播放中" {
		sustained++
	} else {
		sustained = 0
	}
	if sustained >= 4 {
		writeSmoke("OK: two simultaneous RTSP video outputs active", true)
	}
	if time.Now().After(deadline) {
		s := diag(engine, engerr)
		for _, t := range tiles {
			s += " / " + t.status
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
	m, ok := currentMonitor()
	before := pos(hwnd)
	win("SendMessageW", hwnd, 0x111, 108, 0)
	after := pos(hwnd)
	fitted := ok && after.L == m.work.L && after.R == m.work.R &&
		after.B-after.T == min(before.B-before.T, m.work.B-m.work.T)
	win("SendMessageW", hwnd, 0x112, 0xF030, 0)
	maximized := win("IsZoomed", hwnd) != 0
	win("ShowWindow", hwnd, 9)
	return stacked && wide && fitted && maximized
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
	playtest = len(os.Args) == 5 && os.Args[1] == "--play-smoke"
	if !smoke && !playtest {
		v, _ = loadSettings()
	} else if playtest {
		v.Cameras = []Camera{{Name: "Mock A", Address: os.Args[3]}, {Name: "Mock B", Address: os.Args[4]}}
	}
	engine, engerr = vlcLoad()
	i, _, _ := kernel.NewProc("GetModuleHandleW").Call(0)
	inst = i
	font = gp("GetStockObject", 17)
	dark = gp("CreateSolidBrush", 0x312420)
	black = gp("GetStockObject", 4)
	cur := win("LoadCursorW", 0, 32512)
	for _, z := range []struct {
		c string
		f uintptr
		b uintptr
	}{{"WallMain", syscall.NewCallback(mainProc), 16}, {"WallTile", syscall.NewCallback(tileProc), 16}, {"WallVideo", syscall.NewCallback(tileProc), black}} {
		j := wclass{Fn: z.f, Hinst: inst, Brush: z.b, Cursor: cur, Class: wide(z.c)}
		if win("RegisterClassW", uintptr(unsafe.Pointer(&j))) == 0 {
			os.Exit(3)
		}
	}
	w := win("CreateWindowExW", 0, wp("WallMain"), wp("ONVIF 摄像墙 · lvruan.com"), 0xCF0000, 0x80000000, 0x80000000, 1160, 780, 0, 0, inst, 0)
	if w == 0 {
		os.Exit(3)
	}
	win("ShowWindow", w, 5)
	win("UpdateWindow", w)
	if smoke || playtest {
		if playtest {
			for _, t := range tiles {
				reopen(t)
			}
		}
		deadline = time.Now().Add(25 * time.Second)
		win("SetTimer", w, 1, 500, 0)
	} else if len(tiles) == 0 && engine != nil {
		put(stat, "可以添加 ONVIF 或直接粘贴 RTSP 地址")
	}
	var m msg
	for int32(win("GetMessageW", uintptr(unsafe.Pointer(&m)), 0, 0, 0)) > 0 {
		win("TranslateMessage", uintptr(unsafe.Pointer(&m)))
		win("DispatchMessageW", uintptr(unsafe.Pointer(&m)))
	}
	_ = strconv.IntSize
}
