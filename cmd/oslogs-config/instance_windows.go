//go:build windows

package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const (
	registryValueURL = "Url"
	registryValueLog = "State"
	stateStarting    = "starting"
	stateReady       = "ready"
	// waitForWindow bounds how long a second launch waits for a window that
	// is still starting up.
	waitForWindow = 20 * time.Second
)

type configuratorInstance struct {
	mutex      syscall.Handle
	ownsMutex  bool
	url        string
	candidates []string
}

// urlCandidates lists the places that can hold the address of the running
// window. The install folder is preferred; a protected folder falls back to
// the temporary folder so a second launch still finds this window.
func urlCandidates(installDir string) []string {
	candidates := []string{
		filepath.Join(installDir, "configurator.url"),
		filepath.Join(os.TempDir(), "opensearch-log-mcp-configurator.url"),
	}
	if roaming := os.Getenv("APPDATA"); filepath.IsAbs(roaming) {
		candidates = append(candidates, filepath.Join(roaming, "opensearch-log-mcp", "configurator.url"))
	}
	return candidates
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
	// A mutex belongs to the thread that owns it. Pinning this goroutine
	// keeps that thread alive for the whole run, so the lock is never
	// abandoned while the window is still open.
	runtime.LockOSThread()
	handle, primary, err := acquireConfiguratorMutex(name)
	if err != nil {
		return nil, false, err
	}
	if primary {
		instance := &configuratorInstance{mutex: handle, ownsMutex: true, url: candidates[0], candidates: candidates}
		// Drop the address of an earlier run and announce that this window
		// is still starting up, so a second launch waits instead of opening
		// a dead address.
		_ = deleteRegistryValue(registryValueURL)
		_ = setRegistryValue(registryValueLog, stateStarting)
		return instance, true, nil
	}

	// Another window owns the lock. Find its address and show it again.
	address, err := waitForConfiguratorAddress(handle, candidates)
	if err != nil {
		_ = syscall.CloseHandle(handle)
		return nil, false, err
	}
	err = openBrowser(address, browserProfileDirectory(installDir))
	_ = syscall.CloseHandle(handle)
	if err != nil {
		return nil, false, fmt.Errorf("无法打开已运行的配置中心窗口：%w", err)
	}
	return nil, false, nil
}

// acquireConfiguratorMutex creates the single instance lock and reports
// whether this process owns it. The owner is decided by waiting on the mutex
// instead of reading the last error code, because Windows leaves that code
// untouched when a call succeeds, so a stale value can misreport a fresh
// mutex as an existing one.
func acquireConfiguratorMutex(name *uint16) (syscall.Handle, bool, error) {
	kernel := syscall.NewLazyDLL("kernel32.dll")
	handle, _, callErr := kernel.NewProc("CreateMutexW").Call(0, 1, uintptr(unsafe.Pointer(name)))
	if handle == 0 {
		return 0, false, callErr
	}
	event, _ := syscall.WaitForSingleObject(syscall.Handle(handle), 0)
	switch event {
	case syscall.WAIT_OBJECT_0, syscall.WAIT_ABANDONED:
		// The lock is ours. An abandoned lock means the previous owner died
		// without releasing it, which took its window down as well.
		return syscall.Handle(handle), true, nil
	case syscall.WAIT_TIMEOUT:
		return syscall.Handle(handle), false, nil
	default:
		_ = syscall.CloseHandle(syscall.Handle(handle))
		return 0, false, fmt.Errorf("无法锁定配置中心窗口")
	}
}

// waitForConfiguratorAddress looks for the address published by the running
// window. The registry is read first because it is writable for every user;
// the files are a fallback for installs that run without registry access.
func waitForConfiguratorAddress(handle syscall.Handle, candidates []string) (string, error) {
	deadline := time.Now().Add(waitForWindow)
	for {
		if address, ok := publishedAddress(candidates); ok {
			return address, nil
		}
		if !mutexHeld(handle) {
			return "", fmt.Errorf("之前的配置中心窗口已经关闭，请重新双击打开")
		}
		if time.Now().After(deadline) {
			if state, _ := getRegistryValue(registryValueLog); state == stateStarting {
				return "", fmt.Errorf("配置中心还在启动中，请稍后再双击打开")
			}
			return "", fmt.Errorf("配置中心已经启动，但没能读取到它的窗口地址。请关闭“配置中心”进程后重新双击打开")
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// mutexHeld reports whether another process still owns the lock. Waiting for
// an unowned mutex takes ownership of it, so it is released right away.
func mutexHeld(handle syscall.Handle) bool {
	event, _ := syscall.WaitForSingleObject(handle, 0)
	if event == syscall.WAIT_OBJECT_0 {
		releaseMutex(handle)
		return false
	}
	return true
}

// releaseMutex gives the lock back after it was found without an owner.
func releaseMutex(handle syscall.Handle) {
	kernel := syscall.NewLazyDLL("kernel32.dll")
	kernel.NewProc("ReleaseMutex").Call(uintptr(handle))
}

func publishedAddress(candidates []string) (string, bool) {
	if address, ok := getRegistryValue(registryValueURL); ok && strings.HasPrefix(address, "http://127.0.0.1:") {
		return address, true
	}
	for _, path := range candidates {
		address, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		text := strings.TrimSpace(string(address))
		if strings.HasPrefix(text, "http://127.0.0.1:") {
			return text, true
		}
	}
	return "", false
}

func (i *configuratorInstance) SetURL(address string) error {
	var problems []string
	published := false
	if err := setRegistryValue(registryValueURL, address); err != nil {
		problems = append(problems, "注册表："+err.Error())
	} else {
		published = true
		_ = setRegistryValue(registryValueLog, stateReady)
	}
	for _, path := range i.candidates {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			problems = append(problems, err.Error())
			continue
		}
		if err := os.WriteFile(path, []byte(address+"\n"), 0600); err != nil {
			problems = append(problems, err.Error())
			continue
		}
		published = true
		if i.url == "" {
			i.url = path
		}
	}
	if published {
		// The window can be found again, so a fallback that failed does not
		// need to bother the user.
		return nil
	}
	return errors.New(strings.Join(problems, "；"))
}

func (i *configuratorInstance) Close() {
	if i == nil {
		return
	}
	if i.ownsMutex {
		_ = deleteRegistryValue(registryValueURL)
		_ = deleteRegistryValue(registryValueLog)
	}
	for _, path := range i.candidates {
		_ = os.Remove(path)
	}
	if i.mutex != 0 {
		// Give the lock back before the handle goes away, so another launch
		// can open its window right away.
		releaseMutex(i.mutex)
		_ = syscall.CloseHandle(i.mutex)
	}
}
