package main

import (
	"errors"
	"os"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

const startupKey = `Software\Microsoft\Windows\CurrentVersion\Run`
const startupName = "Lvruan.ONVIFCameraWall"
var advapi = syscall.NewLazyDLL("advapi32.dll")

func startupCommand(path string) string { return `"` + path + `"` }

func startupState(path string) (bool, error) {
	name, err := syscall.UTF16PtrFromString(startupKey)
	if err != nil { return false, err }
	var key syscall.Handle
	err = syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, name, 0, syscall.KEY_QUERY_VALUE, &key)
	if errors.Is(err, syscall.ERROR_FILE_NOT_FOUND) { return false, nil }
	if err != nil { return false, err }
	defer syscall.RegCloseKey(key)
	return startupStateForKey(key, startupName, path)
}

func startupStateForKey(key syscall.Handle, name, path string) (bool, error) {
	label, err := syscall.UTF16PtrFromString(name)
	if err != nil { return false, err }
	var typ, bytes uint32
	err = syscall.RegQueryValueEx(key, label, nil, &typ, nil, &bytes)
	if errors.Is(err, syscall.ERROR_FILE_NOT_FOUND) { return false, nil }
	if err != nil { return false, err }
	if typ != syscall.REG_SZ || bytes < 2 || bytes > 65536 || bytes%2 != 0 { return false, nil }
	data := make([]uint16, bytes/2)
	err = syscall.RegQueryValueEx(key, label, nil, &typ, (*byte)(unsafe.Pointer(&data[0])), &bytes)
	if err != nil { return false, err }
	return typ == syscall.REG_SZ && strings.EqualFold(syscall.UTF16ToString(data), startupCommand(path)), nil
}

func writeStartupEntry(key syscall.Handle, name, path string, enabled bool) error {
	label, err := syscall.UTF16PtrFromString(name)
	if err != nil { return err }
	if !enabled {
		r, _, _ := advapi.NewProc("RegDeleteValueW").Call(uintptr(key), uintptr(unsafe.Pointer(label)))
		runtime.KeepAlive(label)
		if r == 0 || r == uintptr(syscall.ERROR_FILE_NOT_FOUND) { return nil }
		return syscall.Errno(r)
	}
	data, err := syscall.UTF16FromString(startupCommand(path))
	if err != nil { return err }
	r, _, _ := advapi.NewProc("RegSetValueExW").Call(uintptr(key), uintptr(unsafe.Pointer(label)), 0, syscall.REG_SZ, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)*2))
	runtime.KeepAlive(label); runtime.KeepAlive(data)
	if r != 0 { return syscall.Errno(r) }
	return nil
}

func setStartup(enabled bool) error {
	path, err := os.Executable()
	if err != nil { return err }
	if len([]rune(startupCommand(path))) > 260 && enabled {
		return errors.New(tr("启动命令太长，请把程序移到较短的路径。", "The startup command is too long. Move the app to a shorter path."))
	}
	p, err := syscall.UTF16PtrFromString(startupKey)
	if err != nil { return err }
	var key syscall.Handle
	err = syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, p, 0, syscall.KEY_SET_VALUE, &key)
	if errors.Is(err, syscall.ERROR_FILE_NOT_FOUND) {
		if !enabled { return nil }
		r, _, _ := advapi.NewProc("RegCreateKeyExW").Call(syscall.HKEY_CURRENT_USER, uintptr(unsafe.Pointer(p)), 0, 0, 0, syscall.KEY_SET_VALUE, 0, uintptr(unsafe.Pointer(&key)), 0)
		runtime.KeepAlive(p)
		if r != 0 { return syscall.Errno(r) }
	} else if err != nil { return err }
	defer syscall.RegCloseKey(key)
	return writeStartupEntry(key, startupName, path, enabled)
}
