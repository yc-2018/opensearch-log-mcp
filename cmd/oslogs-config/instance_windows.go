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
	mutex      syscall.Handle
	url        string
	candidates []string
}

// urlCandidates lists the places that can hold the address of the running
// window. The install folder is preferred; a protected folder falls back to
// the temporary folder so a second launch still finds this window.
func urlCandidates(installDir string) []string {
	return []string{
		filepath.Join(installDir, "configurator.url"),
		filepath.Join(os.TempDir(), "opensearch-log-mcp-configurator.url"),
	}
}

func startConfiguratorInstance(installDir string, noOpen, _ bool) (*configuratorInstance, bool, error) {
	candidates := urlCandidates(installDir)
	if noOpen {
		return &configuratorInstance{url: candidates[0], candidates: candidates}, true, nil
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
	instance := &configuratorInstance{mutex: syscall.Handle(handle), url: candidates[0], candidates: candidates}
	if callErr != syscall.Errno(183) {
		return instance, true, nil
	}
	_ = syscall.CloseHandle(instance.mutex)
	instance.mutex = 0

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		for _, path := range candidates {
			address, err := os.ReadFile(path)
			if err != nil || !strings.HasPrefix(string(address), "http://127.0.0.1:") {
				continue
			}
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
	var lastErr error
	for _, path := range i.candidates {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			lastErr = err
			continue
		}
		if err := os.WriteFile(path, []byte(address+"\n"), 0600); err != nil {
			lastErr = err
			continue
		}
		i.url = path
		for _, other := range i.candidates {
			if other != path {
				_ = os.Remove(other)
			}
		}
		return nil
	}
	return lastErr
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
