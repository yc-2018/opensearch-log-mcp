package main

import (
	"runtime"
	"syscall"
	"unsafe"
)

func showError(message string) {
	text, _ := syscall.UTF16PtrFromString(message)
	title, _ := syscall.UTF16PtrFromString("OpenSearch 日志 MCP")
	syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(title)), 0x10)
}

// SHBrowseForFolder requires an STA thread for the resizable dialog.
func chooseFolder() (string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	ole := syscall.NewLazyDLL("ole32.dll")
	shell := syscall.NewLazyDLL("shell32.dll")
	h, _, err := ole.NewProc("OleInitialize").Call(0)
	if int32(h) < 0 {
		return "", err
	}
	defer ole.NewProc("OleUninitialize").Call()
	title, _ := syscall.UTF16PtrFromString("选择项目文件夹")
	var display [260]uint16
	info := struct {
		Owner, Root     uintptr
		Display, Title  *uint16
		Flags           uint32
		Callback, Param uintptr
		Image           int32
	}{Display: &display[0], Title: title, Flags: 0x51}
	id, _, _ := shell.NewProc("SHBrowseForFolderW").Call(uintptr(unsafe.Pointer(&info)))
	if id == 0 {
		return "", nil
	}
	defer ole.NewProc("CoTaskMemFree").Call(id)
	var out [32768]uint16
	ok, _, err := shell.NewProc("SHGetPathFromIDListEx").Call(id, uintptr(unsafe.Pointer(&out[0])), uintptr(len(out)), 0)
	if ok == 0 {
		return "", err
	}
	return syscall.UTF16ToString(out[:]), nil
}
