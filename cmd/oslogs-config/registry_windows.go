//go:build windows

package main

import (
	"fmt"
	"syscall"
	"unsafe"
)

// The window address is published under the per user key of this project.
// HKCU is writable for every user, so a second launch finds the window even
// when the install folder refuses to accept new files.
const registryKey = `Software\OpenSearchLogMCP`

// setRegistryValue stores a string under the per user key of this project.
func setRegistryValue(name, value string) error {
	advapi := syscall.NewLazyDLL("advapi32.dll")
	key, err := openRegistryKey(advapi, true)
	if err != nil {
		return err
	}
	defer syscall.RegCloseKey(key)
	keyName, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	data, err := syscall.UTF16FromString(value)
	if err != nil {
		return err
	}
	code, _, _ := advapi.NewProc("RegSetValueExW").Call(
		uintptr(key),
		uintptr(unsafe.Pointer(keyName)),
		0,
		syscall.REG_SZ,
		uintptr(unsafe.Pointer(&data[0])),
		uintptr(len(data)*2),
	)
	if code != 0 {
		return fmt.Errorf("注册表写入失败（错误码 %d）", code)
	}
	return nil
}

// getRegistryValue reads a string from the per user key of this project.
func getRegistryValue(name string) (string, bool) {
	advapi := syscall.NewLazyDLL("advapi32.dll")
	key, err := openRegistryKey(advapi, false)
	if err != nil {
		return "", false
	}
	defer syscall.RegCloseKey(key)
	keyName, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return "", false
	}
	var valueType uint32
	var size uint32
	code, _, _ := advapi.NewProc("RegQueryValueExW").Call(
		uintptr(key),
		uintptr(unsafe.Pointer(keyName)),
		0,
		uintptr(unsafe.Pointer(&valueType)),
		0,
		uintptr(unsafe.Pointer(&size)),
	)
	if code != 0 || size == 0 {
		return "", false
	}
	buffer := make([]uint16, size/2+1)
	code, _, _ = advapi.NewProc("RegQueryValueExW").Call(
		uintptr(key),
		uintptr(unsafe.Pointer(keyName)),
		0,
		uintptr(unsafe.Pointer(&valueType)),
		uintptr(unsafe.Pointer(&buffer[0])),
		uintptr(unsafe.Pointer(&size)),
	)
	if code != 0 {
		return "", false
	}
	return syscall.UTF16ToString(buffer), true
}

// deleteRegistryValue removes a value from the per user key of this project.
func deleteRegistryValue(name string) error {
	advapi := syscall.NewLazyDLL("advapi32.dll")
	key, err := openRegistryKey(advapi, true)
	if err != nil {
		return err
	}
	defer syscall.RegCloseKey(key)
	keyName, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	code, _, _ := advapi.NewProc("RegDeleteValueW").Call(
		uintptr(key),
		uintptr(unsafe.Pointer(keyName)),
	)
	if code != 0 {
		return fmt.Errorf("注册表删除失败（错误码 %d）", code)
	}
	return nil
}

// openRegistryKey opens the per user key of this project. The key is created
// on demand when write access is requested, and a read never creates it.
func openRegistryKey(advapi *syscall.LazyDLL, write bool) (syscall.Handle, error) {
	const (
		keyReadAccess  = 0x20019
		keyWriteAccess = 0x20019 | 0x2
	)
	subKey, err := syscall.UTF16PtrFromString(registryKey)
	if err != nil {
		return 0, err
	}
	root := syscall.Handle(syscall.HKEY_CURRENT_USER)
	var handle syscall.Handle
	if !write {
		code, _, _ := advapi.NewProc("RegOpenKeyExW").Call(
			uintptr(root),
			uintptr(unsafe.Pointer(subKey)),
			0,
			uintptr(keyReadAccess),
			uintptr(unsafe.Pointer(&handle)),
		)
		if code != 0 {
			return 0, fmt.Errorf("注册表打开失败（错误码 %d）", code)
		}
		return handle, nil
	}
	var disposition uint32
	code, _, _ := advapi.NewProc("RegCreateKeyExW").Call(
		uintptr(root),
		uintptr(unsafe.Pointer(subKey)),
		0,
		0,
		0,
		uintptr(keyWriteAccess),
		0,
		uintptr(unsafe.Pointer(&handle)),
		uintptr(unsafe.Pointer(&disposition)),
	)
	if code != 0 {
		return 0, fmt.Errorf("注册表打开失败（错误码 %d）", code)
	}
	return handle, nil
}
