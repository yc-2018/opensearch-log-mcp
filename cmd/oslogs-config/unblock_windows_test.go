//go:build windows

package main

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// writeZoneIdentifier adds the mark of the web that Windows attaches to
// downloaded files.
func writeZoneIdentifier(t *testing.T, path string) {
	t.Helper()
	name, err := syscall.UTF16PtrFromString(path + ":Zone.Identifier")
	if err != nil {
		t.Fatal(err)
	}
	handle, err := syscall.CreateFile(
		name,
		syscall.GENERIC_WRITE,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE,
		nil,
		syscall.CREATE_ALWAYS,
		syscall.FILE_ATTRIBUTE_NORMAL,
		0,
	)
	if err != nil {
		t.Fatalf("creating the zone stream failed: %v", err)
	}
	defer syscall.CloseHandle(handle)
	mark := []byte("[ZoneTransfer]\r\nZoneId=3\r\n")
	var written uint32
	if err := syscall.WriteFile(handle, mark, &written, nil); err != nil {
		t.Fatalf("writing the zone stream failed: %v", err)
	}
}

func zoneIdentifierExists(path string) bool {
	name, err := syscall.UTF16PtrFromString(path + ":Zone.Identifier")
	if err != nil {
		return false
	}
	handle, err := syscall.CreateFile(
		name,
		syscall.GENERIC_READ,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE,
		nil,
		syscall.OPEN_EXISTING,
		syscall.FILE_ATTRIBUTE_NORMAL,
		0,
	)
	if err != nil {
		return false
	}
	_ = syscall.CloseHandle(handle)
	return true
}

func TestClearDownloadMarkRemovesOnlyTheMark(t *testing.T) {
	path := filepath.Join(t.TempDir(), "program.exe")
	if err := os.WriteFile(path, []byte("program"), 0600); err != nil {
		t.Fatal(err)
	}
	writeZoneIdentifier(t, path)
	if !zoneIdentifierExists(path) {
		t.Fatal("the zone stream should exist before the cleanup")
	}
	if err := clearDownloadMark(path); err != nil {
		t.Fatalf("clearDownloadMark() = %v", err)
	}
	if zoneIdentifierExists(path) {
		t.Fatal("the zone stream should be gone after the cleanup")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("the program itself must stay in place: %v", err)
	}
}

func TestClearDownloadMarkAcceptsAFileWithoutTheMark(t *testing.T) {
	path := filepath.Join(t.TempDir(), "program.exe")
	if err := os.WriteFile(path, []byte("program"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := clearDownloadMark(path); err != nil {
		t.Fatalf("clearDownloadMark() = %v", err)
	}
}
