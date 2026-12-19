//go:build windows

package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
)

// onNewThread runs fn on a thread of its own. A mutex can be taken again by
// the thread that already owns it, so a second caller needs its own thread.
func onNewThread(t *testing.T, fn func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer close(done)
		fn()
	}()
	<-done
}

func TestConfiguratorMutexIsOwnedByTheFirstCaller(t *testing.T) {
	name, err := syscall.UTF16PtrFromString("Local\\OpenSearchLogMCPConfigurator-test-" + strings.ReplaceAll(t.Name(), "/", "-"))
	if err != nil {
		t.Fatal(err)
	}

	// The owner keeps a thread of its own for the whole test, because a
	// mutex belongs to the thread that owns it.
	ownerReady := make(chan struct{})
	ownerDone := make(chan struct{})
	releaseOwner := make(chan struct{})
	var handle syscall.Handle
	var primary bool
	var ownerErr error
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		handle, primary, ownerErr = acquireConfiguratorMutex(name)
		close(ownerReady)
		<-releaseOwner
		// Only the owning thread may release the lock.
		releaseMutex(handle)
		syscall.CloseHandle(handle)
		close(ownerDone)
	}()
	<-ownerReady
	if ownerErr != nil {
		t.Fatalf("creating the lock failed: %v", ownerErr)
	}
	if !primary {
		t.Fatal("the first caller should own the lock")
	}

	var second syscall.Handle
	var secondPrimary bool
	var secondErr error
	onNewThread(t, func() {
		second, secondPrimary, secondErr = acquireConfiguratorMutex(name)
	})
	if secondErr != nil {
		t.Fatalf("opening the lock failed: %v", secondErr)
	}
	defer syscall.CloseHandle(second)
	if secondPrimary {
		t.Fatal("a second caller must not own the lock")
	}

	held := false
	onNewThread(t, func() {
		held = mutexHeld(second)
	})
	if !held {
		t.Fatal("the lock should still be held by the first caller")
	}

	// The first caller leaves, so the lock becomes free again.
	close(releaseOwner)
	<-ownerDone
	onNewThread(t, func() {
		held = mutexHeld(second)
	})
	if held {
		t.Fatal("the lock should be free after the first caller left")
	}
}

func TestRegistryAddressRoundTrip(t *testing.T) {
	const name = "AddressUnderTest"
	deleteRegistryValue(name)
	defer deleteRegistryValue(name)

	if _, ok := getRegistryValue(name); ok {
		t.Fatalf("%s should not exist yet", name)
	}
	if err := setRegistryValue(name, "http://127.0.0.1:12345/#token"); err != nil {
		t.Fatalf("writing the registry value failed: %v", err)
	}
	value, ok := getRegistryValue(name)
	if !ok || value != "http://127.0.0.1:12345/#token" {
		t.Fatalf("registry value = %q, %v", value, ok)
	}
	if err := deleteRegistryValue(name); err != nil {
		t.Fatalf("deleting the registry value failed: %v", err)
	}
	if _, ok := getRegistryValue(name); ok {
		t.Fatal("the registry value should be gone")
	}
}

func TestPublishedAddressUsesTheFileFallback(t *testing.T) {
	deleteRegistryValue(registryValueURL)
	defer deleteRegistryValue(registryValueURL)

	install := t.TempDir()
	candidates := urlCandidates(install)
	file := filepath.Join(install, "configurator.url")
	if err := os.WriteFile(file, []byte("http://127.0.0.1:11111/#file\n"), 0600); err != nil {
		t.Fatal(err)
	}
	address, ok := publishedAddress(candidates)
	if !ok || address != "http://127.0.0.1:11111/#file" {
		t.Fatalf("publishedAddress() = %q, %v", address, ok)
	}
}

func TestPublishedAddressPrefersTheRegistry(t *testing.T) {
	deleteRegistryValue(registryValueURL)
	defer deleteRegistryValue(registryValueURL)

	install := t.TempDir()
	candidates := urlCandidates(install)
	file := filepath.Join(install, "configurator.url")
	if err := os.WriteFile(file, []byte("http://127.0.0.1:11111/#file\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := setRegistryValue(registryValueURL, "http://127.0.0.1:54321/#abc"); err != nil {
		t.Fatalf("writing the registry value failed: %v", err)
	}
	address, ok := publishedAddress(candidates)
	if !ok || address != "http://127.0.0.1:54321/#abc" {
		t.Fatalf("publishedAddress() = %q, %v", address, ok)
	}
}

func TestSetURLSurvivesAnUnwritableInstallFolder(t *testing.T) {
	deleteRegistryValue(registryValueURL)
	defer deleteRegistryValue(registryValueURL)

	install := t.TempDir()
	locked := filepath.Join(install, "locked")
	if err := os.Mkdir(locked, 0500); err != nil {
		t.Fatal(err)
	}
	instance := &configuratorInstance{candidates: []string{filepath.Join(locked, "configurator.url")}}
	// The registry keeps the address even when the folder refuses the file.
	if err := instance.SetURL("http://127.0.0.1:43210/#abc"); err != nil {
		t.Fatalf("SetURL() = %v", err)
	}
	address, ok := publishedAddress(instance.candidates)
	if !ok || address != "http://127.0.0.1:43210/#abc" {
		t.Fatalf("publishedAddress() = %q, %v", address, ok)
	}
}
