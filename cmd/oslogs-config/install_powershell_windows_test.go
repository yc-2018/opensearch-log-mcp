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

func TestStageInstallPowerShellCopiesChangedFilesAndDefersRunningService(t *testing.T) {
	root, err := os.MkdirTemp(".", "oslogs-stage-test-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)
	source := filepath.Join(root, "release")
	destination := filepath.Join(root, "installed")
	for name, content := range map[string]string{
		"配置中心.exe":              "configurator-v2",
		"server/oslogs-mcp.exe": "mcp-v2",
		"使用说明.txt":              "release notes",
	} {
		path := filepath.Join(source, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	oldService := filepath.Join(destination, "server", "oslogs-mcp.exe")
	if err := os.MkdirAll(filepath.Dir(oldService), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(oldService, []byte("mcp-v1"), 0600); err != nil {
		t.Fatal(err)
	}
	err = stageInstallPowerShell(
		filepath.Join(source, "配置中心.exe"),
		destination,
		[]string{filepath.Join("server", "oslogs-mcp.exe")},
		[]string{"配置中心.exe", "使用说明.txt"},
	)
	if err != nil {
		t.Fatalf("PowerShell install failed: %v", err)
	}
	for name, want := range map[string]string{
		"配置中心.exe":                              "configurator-v2",
		"使用说明.txt":                              "release notes",
		"server/oslogs-mcp.exe":                 "mcp-v1",
		"server/oslogs-mcp.exe.pending":         "mcp-v2",
		"server/oslogs-mcp.exe.pending.version": logsearch.Version + "\r\n",
	} {
		got, err := os.ReadFile(filepath.Join(destination, filepath.FromSlash(name)))
		if err != nil || string(got) != want {
			t.Fatalf("%s = %q, %v, want %q", name, got, err, want)
		}
	}
}

func TestInstalledVersionIsReadFromMarker(t *testing.T) {
	dir := t.TempDir()
	if got := installedVersion(dir); got != "" {
		t.Fatalf("missing marker returned %q", got)
	}
	if err := os.WriteFile(filepath.Join(dir, "version.txt"), []byte("1.0.0\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := installedVersion(dir); got != "1.0.0" {
		t.Fatalf("installed version = %q", got)
	}
	executable := filepath.Join(dir, "配置中心.exe")
	if err := os.WriteFile(executable, []byte("installed program"), 0600); err != nil {
		t.Fatal(err)
	}
	server := filepath.Join(dir, "server", "oslogs-mcp.exe")
	if err := os.MkdirAll(filepath.Dir(server), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(server, []byte("installed service"), 0600); err != nil {
		t.Fatal(err)
	}
	if installedVersionMatches(dir) != (logsearch.Version == "1.0.0") {
		t.Fatal("the marker comparison did not follow the current program version")
	}
	if err := os.WriteFile(filepath.Join(dir, "version.txt"), []byte(logsearch.Version), 0600); err != nil {
		t.Fatal(err)
	}
	if !installedVersionMatches(dir) {
		t.Fatalf("matching version %s triggered an update", logsearch.Version)
	}
}
