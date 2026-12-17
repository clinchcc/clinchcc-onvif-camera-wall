package main

import (
	"fmt"
	"os"
	"syscall"
	"testing"
	"unsafe"
)

func TestStartupEntryInIsolatedKey(t *testing.T) {
	// An isolated test key, never the real Windows Run key.
	base := fmt.Sprintf(`Software\Lvruan.CameraWall.CITest.%d`, os.Getpid())
	p, _ := syscall.UTF16PtrFromString(base)
	var k syscall.Handle
	r, _, _ := advapi.NewProc("RegCreateKeyExW").Call(syscall.HKEY_CURRENT_USER, uintptr(unsafe.Pointer(p)), 0, 0, 0, syscall.KEY_QUERY_VALUE|syscall.KEY_SET_VALUE, 0, uintptr(unsafe.Pointer(&k)), 0)
	if r != 0 { t.Fatal(syscall.Errno(r)) }
	defer func() { syscall.RegCloseKey(k); advapi.NewProc("RegDeleteKeyW").Call(syscall.HKEY_CURRENT_USER, uintptr(unsafe.Pointer(p))) }()
	path := `C:\Program Files\Camera Wall\ONVIF.exe`
	if got := startupCommand(path); got != `"C:\Program Files\Camera Wall\ONVIF.exe"` { t.Fatal(got) }
	state := func(path string, want bool) {
		t.Helper()
		ok, err := startupStateForKey(k, startupName, path)
		if err != nil || ok != want { t.Fatalf("enabled=%v error=%v want %v", ok, err, want) }
	}
	state(path, false)
	if err := writeStartupEntry(k, startupName, path, true); err != nil { t.Fatal(err) }
	state(path, true)
	state(`C:\Other\ONVIF.exe`, false)
	if err := writeStartupEntry(k, startupName, path, false); err != nil { t.Fatal(err) }
	state(path, false)
}
