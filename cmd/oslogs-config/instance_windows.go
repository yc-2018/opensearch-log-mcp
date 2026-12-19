//go:build windows

package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

type configuratorInstance struct {
	mutex syscall.Handle
	url   string
}

func startConfiguratorInstance(installDir string, noOpen, _ bool) (*configuratorInstance, bool, error) {
	urlPath := filepath.Join(installDir, "configurator.url")
	if noOpen {
		return &configuratorInstance{url: urlPath}, true, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, false, err
	}
	digest := sha256.Sum256([]byte(strings.ToLower(filepath.Clean(home)) + "|" + strings.ToLower(filepath.Clean(installDir))))
	name, err := syscall.UTF16PtrFromString(fmt.Sprintf("Local\\OpenSearchLogMCPConfigurator-%x", digest[:12]))
	if err != nil {
		return nil, false, err
	}
	kernel := syscall.NewLazyDLL("kernel32.dll")
	handle, _, callErr := kernel.NewProc("CreateMutexW").Call(0, 1, uintptr(unsafe.Pointer(name)))
	if handle == 0 {
		return nil, false, callErr
	}
	instance := &configuratorInstance{mutex: syscall.Handle(handle), url: urlPath}
	if callErr != syscall.Errno(183) {
		return instance, true, nil
	}
	_ = syscall.CloseHandle(instance.mutex)
	instance.mutex = 0

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		address, err := os.ReadFile(urlPath)
		if err == nil && strings.HasPrefix(string(address), "http://127.0.0.1:") {
			if err := openBrowser(strings.TrimSpace(string(address))); err != nil {
				return nil, false, err
			}
			return nil, false, nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return nil, false, fmt.Errorf("配置中心已启动，但尚未准备好显示窗口。请稍后再试")
}

func (i *configuratorInstance) SetURL(address string) error {
	if err := os.MkdirAll(filepath.Dir(i.url), 0700); err != nil {
		return err
	}
	return os.WriteFile(i.url, []byte(address+"\n"), 0600)
}

func (i *configuratorInstance) Close() {
	if i == nil {
		return
	}
	if i.url != "" {
		_ = os.Remove(i.url)
	}
	if i.mutex != 0 {
		_ = syscall.CloseHandle(i.mutex)
	}
}
