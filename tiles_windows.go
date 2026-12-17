package main

import (
	"syscall"
	"unsafe"
)

const fullTimer = 3

var (
	focusTileID int
	fullExit uintptr
	oldStyle uintptr
	oldPlacement windowPlacement
	dragTile *tile
	dragOrigin point
)

// Native WINDOWPLACEMENT. Flags include the restore-to-maximized state;
// the normal rectangle is in workspace coordinates and must not be
// converted to screen coordinates before passing it back to Windows.
type windowPlacement struct {
	length, flags, show uint32
	min, max point
	normal rect
}

func toggleFullscreen(t *tile) {
	if focusTileID != 0 {
		leaveFullscreen()
		return
	}
	m, ok := currentMonitor()
	if !ok || m.bounds.R <= m.bounds.L || m.bounds.B <= m.bounds.T {
		return
	}
	oldPlacement = windowPlacement{length: uint32(unsafe.Sizeof(windowPlacement{}))}
	if win("GetWindowPlacement", hwnd, uintptr(unsafe.Pointer(&oldPlacement))) == 0 {
		return
	}
	cancelDrag()
	oldStyle = win("GetWindowLongPtrW", hwnd, ^uintptr(15))
	focusTileID = t.id
	for _, q := range mainCardControls() {
		show(q, false)
	}
	for _, feed := range tiles {
		feed.hidden.Store(feed != t)
		if feed != t {
			show(feed.root, false)
		}
	}
	if win("IsZoomed", hwnd) != 0 {
		win("ShowWindow", hwnd, 9) // SW_RESTORE before switching to borderless
	}
	style := oldStyle &^ uintptr(0x00cf0000) // remove WS_OVERLAPPEDWINDOW
	win("SetWindowLongPtrW", hwnd, ^uintptr(15), style|0x80000000) // WS_POPUP
	if !placeFullscreen(m.bounds) {
		leaveFullscreen()
		return
	}
	win("SetTimer", hwnd, fullTimer, 60, 0)
	relayout()
	win("InvalidateRect", hwnd, 0, 1)
	win("SetFocus", fullExit)
}

func placeFullscreen(bounds rect) bool {
	const flags = 0x20 | 0x10 | 0x04 // FRAMECHANGED | NOACTIVATE | NOZORDER
	return win("SetWindowPos", hwnd, 0, I(int(bounds.L)), I(int(bounds.T)),
		I(int(bounds.R-bounds.L)), I(int(bounds.B-bounds.T)), flags) != 0
}

func leaveFullscreen() {
	id := focusTileID
	if id == 0 {
		return
	}
	focusTileID = 0
	win("KillTimer", hwnd, fullTimer)
	show(fullExit, false)
	for _, feed := range tiles {
		feed.crop.Store(0)
		feed.hidden.Store(false)
		show(feed.root, true)
		for _, q := range tileHeader(feed) {
			show(q, true)
		}
	}
	for _, q := range mainCardControls() {
		show(q, true)
	}
	if !formOpen {
		for _, q := range formCardControls() {
			show(q, false)
		}
	}
	win("SetWindowLongPtrW", hwnd, ^uintptr(15), oldStyle)
	win("SetWindowPos", hwnd, 0, 0, 0, 0, 0, 0x37) // FRAMECHANGED | no move/size/z/activation
	win("SetWindowPlacement", hwnd, uintptr(unsafe.Pointer(&oldPlacement)))
	relayout()
	win("InvalidateRect", hwnd, 0, 1)
	for _, feed := range tiles {
		if feed.id == id {
			win("SetFocus", feed.focusButton)
			break
		}
	}
}

func tileHeader(t *tile) []uintptr {
	return []uintptr{t.label,t.grip,t.rowButton,t.focusButton,t.edit,t.remove}
}

func formCardControls() []uintptr {
	return []uintptr{form[0],form[1],form[2],form[3],form[4],form[5],form[6],form[7],
		formTitle,nameIn,addrIn,userIn,passIn,quality,cancelForm,addressHint}
}

func mainCardControls() []uintptr {
	result := []uintptr{brand, subtitle, stat, empty, emptyHint}
	for _, id := range []uintptr{101,102,103,104,105,106,107,113} {
		result = append(result, win("GetDlgItem", hwnd, id))
	}
	return append(result, formCardControls()...)
}

func layoutFullscreen(w, h int) {
	if w < 1 || h < 1 {
		return
	}
	for _, t := range tiles {
		if t.id != focusTileID { continue }
		for _, q := range tileHeader(t) {
			show(q, false)
		}
		move(t.root, 0, 0, w, h)
		move(t.video, 0, 0, w, h)
		t.crop.Store(uint64(uint32(w))<<32 | uint64(uint32(h)))
		break
	}
	// This button is a sibling above the video region, not a strip that
	// reserves space; the video still fills the complete monitor rectangle.
	win("SetWindowPos", fullExit, 0, I(max(0,w-168)), 12, 156, 34, 0x40|0x10)
}

func layoutCameraTile(t *tile, a area) {
	move(t.root, a.x, a.y, a.w, a.h)
	const margin, gap = 5, 3
	width := max(1, a.w - margin*2)
	move(t.label, margin, 4, width, 20)
	x,y := margin, 25
	for _, c := range []struct{ hwnd uintptr; width int }{
		{t.grip, 28}, {t.rowButton, 69}, {t.focusButton, 82}, {t.edit, 42}, {t.remove, 65},
	} {
		c.width = min(width,c.width)
		if x != margin && x+c.width > a.w-margin {
			x,y = margin,y+25
		}
		move(c.hwnd,x,y,c.width,22)
		x += c.width+gap
	}
	y += 25
	move(t.video, 1, y, a.w-2, a.h-y-1)
}

func mousePoint(lp uintptr) point {
	return point{int32(int16(lp)), int32(int16(lp >> 16))}
}

func getWindowRect(w uintptr) rect {
	var r rect
	win("GetWindowRect",w,uintptr(unsafe.Pointer(&r)))
	return r
}

func cancelDrag() {
	if dragTile == nil {
		return
	}
	q := dragTile.grip
	dragTile = nil
	if win("GetCapture") == q {
		win("ReleaseCapture")
	}
	win("InvalidateRect", q, 0, 1)
}

func reorderDrop(t *tile,p point) {
	from,to := -1,-1
	var editingTile *tile
	if editing >= 0 && editing < len(tiles) {
		editingTile = tiles[editing]
	}
	for i,q := range tiles {
		if q == t { from = i }
		b := getWindowRect(q.root)
		if p.X >= b.L && p.X < b.R && p.Y >= b.T && p.Y < b.B {
			to = i
		}
	}
	if !moveInOrder(tiles,from,to) {
		return
	}
	if editingTile != nil {
		for i,q := range tiles {
			if q == editingTile { editing = i; break }
		}
	}
	storage()
	relayout()
}

func gripProc(w uintptr, m uint32, a, b uintptr) uintptr {
	switch m {
	case 0x20: // WM_SETCURSOR
		win("SetCursor",win("LoadCursorW",0,32646)) // IDC_SIZEALL
		return 1
	case 0x201: // WM_LBUTTONDOWN
		if focusTileID == 0 && len(tiles) > 1 {
			for _,t := range tiles {
				if t.grip != w { continue }
				dragOrigin = mousePoint(b)
				dragTile = t
				win("SetCapture",w)
				win("InvalidateRect",w,0,1)
				break
			}
		}
		return 0
	case 0x202: // WM_LBUTTONUP; destination can be another card under capture
		if dragTile != nil && dragTile.grip == w {
			t := dragTile
			p := mousePoint(b)
			dx,dy := p.X-dragOrigin.X,p.Y-dragOrigin.Y
			cancelDrag()
			if dx*dx+dy*dy >= 20 && win("ClientToScreen",w,uintptr(unsafe.Pointer(&p))) != 0 {
				reorderDrop(t,p)
			}
		}
		return 0
	case 0x215, 0x1f: // WM_CAPTURECHANGED, WM_CANCELMODE
		if dragTile != nil && dragTile.grip == w { cancelDrag() }
		return 0
	case 0x0f: // WM_PAINT
		var ps [80]byte
		dc := win("BeginPaint",w,uintptr(unsafe.Pointer(&ps[0])))
		var r rect
		win("GetClientRect",w,uintptr(unsafe.Pointer(&r)))
		brush := cardBrush
		if dragTile != nil && dragTile.grip == w { brush = accentBrush }
		win("FillRect",dc,uintptr(unsafe.Pointer(&r)),brush)
		gp("SelectObject",dc,font)
		colorStatic(dc,0x4e3621)
		q, _ := syscall.UTF16PtrFromString("⠿")
		win("DrawTextW",dc,uintptr(unsafe.Pointer(q)),^uintptr(0),uintptr(unsafe.Pointer(&r)),0x25)
		win("EndPaint",w,uintptr(unsafe.Pointer(&ps[0])))
		return 0
	}
	return win("DefWindowProcW",w,uintptr(m),a,b)
}

func tileInteractionSmoke() bool {
	first, second := tiles[0], tiles[1]
	// Deliberately send mouse input across the grip's capture boundary.
	src,dst := getWindowRect(first.grip),getWindowRect(second.root)
	pack := func(x,y int32) uintptr {
		return uintptr(uint32(uint16(x))|uint32(uint16(y))<<16)
	}
	win("SendMessageW", first.grip,0x201,1,pack(4,4))
	captured := win("GetCapture") == first.grip
	win("SendMessageW", first.grip,0x202,0,pack((dst.L+dst.R)/2-src.L,(dst.T+dst.B)/2-src.T))
	ordered := captured && win("GetCapture")==0 && tiles[0]==second && tiles[1]==first &&
		len(v.Cameras)==2 && v.Cameras[0].Name==second.camera.Name
	win("SendMessageW", second.rowButton, 0xf5, 0, 0)
	rowA,rowB := getWindowRect(second.root),getWindowRect(first.root)
	var rc rect
	win("GetClientRect",hwnd,uintptr(unsafe.Pointer(&rc)))
	own := second.camera.OwnRow && v.Cameras[0].OwnRow && rowA.R-rowA.L==rc.R-20 && rowA.B<rowB.T
	before := getWindowRect(hwnd)
	previousStyle := win("GetWindowLongPtrW",hwnd,^uintptr(15))
	m,ok := currentMonitor()
	win("SendMessageW", second.focusButton,0xf5,0,0)
	var fullClient rect
	win("GetClientRect",hwnd,uintptr(unsafe.Pointer(&fullClient)))
	crop := second.crop.Load()
	filled := ok && focusTileID==second.id && getWindowRect(hwnd)==m.bounds &&
		getWindowRect(second.video)==m.bounds && first.hidden.Load() &&
		win("IsWindowVisible",fullExit)!=0 && uint32(crop>>32)==uint32(fullClient.R) && uint32(crop)==uint32(fullClient.B)
	win("SendMessageW",fullExit,0xf5,0,0)
	restored := focusTileID==0 && getWindowRect(hwnd)==before &&
		win("GetWindowLongPtrW",hwnd,^uintptr(15))==previousStyle &&
		getWindowRect(second.root)==rowA && getWindowRect(first.root)==rowB &&
		!first.hidden.Load() && second.crop.Load()==0 && !first.camera.OwnRow
	// Repeat from a maximized, top-most, locked window and leave using Esc.
	win("SendMessageW",hwnd,0x112,0xf030,0)
	v.Top,v.Locked = true,true
	applyTop()
	applyLock()
	win("SendMessageW",second.focusButton,0xf5,0,0)
	entered := focusTileID==second.id
	win("SendMessageW",hwnd,0x100,0x1b,0)
	maxRestored := entered && focusTileID==0 && win("IsZoomed",hwnd)!=0 &&
		win("GetWindowLongPtrW",hwnd,^uintptr(19))&8!=0 && v.Top && v.Locked
	v.Top,v.Locked = false,false
	applyTop()
	applyLock()
	win("ShowWindow",hwnd,9)
	return ordered && own && filled && restored && maxRestored
}
