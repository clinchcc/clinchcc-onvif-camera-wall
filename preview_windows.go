package main

import (
	"image"
	"image/png"
	"os"
	"unsafe"
)

// Optional CI screenshot of synthetic UI state only. Never runs in normal mode.
func capturePreview(path string) {
	if !smoke { return }
	var r rect
	if win("GetClientRect", hwnd, uintptr(unsafe.Pointer(&r))) == 0 { return }
	w,h:=int(r.R),int(r.B)
	if w<100 || h<100 || w>2200 || h>2200 { return }
	dc := win("GetDC", hwnd)
	if dc == 0 { return }
	defer win("ReleaseDC", hwnd, dc)
	mem := gp("CreateCompatibleDC", dc)
	if mem == 0 { return }
	defer gp("DeleteDC", mem)
	header:=[10]uint32{40,uint32(w),uint32(int32(-h)),0x00200001,0,uint32(w*h*4)}
	var data uintptr
	bmp:=gp("CreateDIBSection",dc,uintptr(unsafe.Pointer(&header[0])),0,uintptr(unsafe.Pointer(&data)),0,0)
	if bmp==0 || data==0 { return }
	defer gp("DeleteObject",bmp)
	previous:=gp("SelectObject",mem,bmp)
	defer gp("SelectObject",mem,previous)
	win("RedrawWindow",hwnd,0,0,0x185)
	if win("PrintWindow",hwnd,mem,3)==0 { return }
	gp("GdiFlush")
	raw:=unsafe.Slice((*byte)(unsafe.Pointer(data)),w*h*4)
	img:=image.NewRGBA(image.Rect(0,0,w,h))
	colors := make(map[uint32]struct{})
	for i:=0;i<len(raw);i+=4 {
		fill:=uint32(raw[i])|uint32(raw[i+1])<<8|uint32(raw[i+2])<<16
		if len(colors)<16 { colors[fill]=struct{}{} }
		img.Pix[i],img.Pix[i+1],img.Pix[i+2],img.Pix[i+3]=raw[i+2],raw[i+1],raw[i],255
	}
	if len(colors)<8 { return }
	f,err:=os.Create(path)
	if err!=nil { return }
	defer f.Close()
	_ = png.Encode(f,img)
}
