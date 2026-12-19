//go:build windows

package main

import (
	"debug/pe"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/yc-2018/opensearch-log-mcp/internal/logsearch"
)

func TestWindowsPowerShellLiteralEscapesQuotes(t *testing.T) {
	got := psLiteral(`C:\Users\O'Brien\logs`)
	want := `'C:\Users\O''Brien\logs'`
	if got != want {
		t.Fatalf("psLiteral() = %q, want %q", got, want)
	}
}

func TestBusyMCPExecutableDefersAndContinuesWithoutOverwriting(t *testing.T) {
	root := t.TempDir()
	serverDir := filepath.Join(root, "server")
	if err := os.MkdirAll(serverDir, 0700); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(serverDir, "oslogs-mcp.exe")
	pending := target + ".pending"
	for path, content := range map[string]string{
		target:               "running server",
		pending:              "updated server",
		pending + ".version": logsearch.Version,
		filepath.Join(serverDir, "config.local.json"): "saved data source",
	} {
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	name, err := syscall.UTF16PtrFromString(target)
	if err != nil {
		t.Fatal(err)
	}
	handle, err := syscall.CreateFile(name, syscall.GENERIC_READ, 0, nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	handleOpen := true
	defer func() {
		if handleOpen {
			_ = syscall.CloseHandle(handle)
		}
	}()
	if err := applyPendingUpdate(root); err == nil {
		t.Fatal("busy service should leave its update pending")
	}
	if !fileExists(pending) {
		t.Fatal("pending update was lost")
	}
	config := filepath.Join(serverDir, "config.local.json")
	if got, err := os.ReadFile(config); err != nil || string(got) != "saved data source" {
		t.Fatalf("saved data source changed: %q, %v", got, err)
	}
	if err := syscall.CloseHandle(handle); err != nil {
		t.Fatal(err)
	}
	handleOpen = false
	got, err := os.ReadFile(target)
	if err != nil || string(got) != "running server" {
		t.Fatalf("running service was replaced: %q, %v", got, err)
	}
	if err := applyPendingUpdate(root); err != nil {
		t.Fatalf("deferred update did not install after the lock was released: %v", err)
	}
	got, err = os.ReadFile(target)
	if err != nil || string(got) != "updated server" {
		t.Fatalf("pending service was not installed: %q, %v", got, err)
	}
}

func TestWindowsPowerShellEncodingOmitsStringTerminator(t *testing.T) {
	encoded := utf16LE("Write-Output 'ready'")
	if len(encoded) < 2 || (encoded[len(encoded)-2] == 0 && encoded[len(encoded)-1] == 0) {
		t.Fatal("encoded PowerShell command ends with an extra NUL")
	}
}

func TestWindowsExecutableContainsIconResources(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	binary, err := pe.Open(executable)
	if err != nil {
		t.Fatal(err)
	}
	defer binary.Close()
	if len(binary.Sections) == 0 {
		t.Fatal("test executable has no PE sections")
	}
	var resourceTable []byte
	for _, section := range binary.Sections {
		if section.Name == ".rsrc" {
			resourceTable, err = section.Data()
			if err != nil {
				t.Fatal(err)
			}
			break
		}
	}
	if len(resourceTable) == 0 {
		t.Fatal("Windows .rsrc section is missing from the configurator")
	}
}

func TestStageInstallPowerShellCopiesOnlyTheUnifiedExecutable(t *testing.T) {
	root, err := os.MkdirTemp(".", "oslogs-stage-test-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)
	source := filepath.Join(root, "release", "配置中心.exe")
	target := filepath.Join(root, "installed", "server", "oslogs-mcp.exe")
	if err := os.MkdirAll(filepath.Dir(source), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(source, []byte("single executable"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("running mcp"), 0600); err != nil {
		t.Fatal(err)
	}
	err = stageInstallPowerShell(source, target)
	if err != nil {
		t.Fatalf("PowerShell install failed: %v", err)
	}
	for name, want := range map[string]string{
		target:                      "running mcp",
		target + ".pending":         "single executable",
		target + ".pending.version": logsearch.Version + "\r\n",
	} {
		got, err := os.ReadFile(name)
		if err != nil || string(got) != want {
			t.Fatalf("%s = %q, %v, want %q", name, got, err, want)
		}
	}
}
