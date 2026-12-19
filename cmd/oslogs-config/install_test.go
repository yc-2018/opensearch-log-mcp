package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yc-2018/opensearch-log-mcp/internal/logsearch"
)

func TestPendingUpdateRequiresMatchingVersionAndLeavesConfigAlone(t *testing.T) {
	root := t.TempDir()
	serverDir := filepath.Join(root, "server")
	if err := os.MkdirAll(serverDir, 0700); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(serverDir, "oslogs-mcp.exe")
	pending := target + ".pending"
	config := filepath.Join(serverDir, "config.local.json")
	for path, content := range map[string]string{
		target:  "current binary",
		pending: "new binary",
		config:  "saved user config",
	} {
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(pending+".version", []byte("older release"), 0600); err != nil {
		t.Fatal(err)
	}
	applyPendingUpdate(root)
	got, err := os.ReadFile(target)
	if err != nil || string(got) != "current binary" {
		t.Fatalf("stale update replaced the current executable: %q, %v", got, err)
	}
	if fileExists(pending) || fileExists(pending+".version") {
		t.Fatal("stale pending update was not discarded")
	}
	if got, err := os.ReadFile(config); err != nil || string(got) != "saved user config" {
		t.Fatalf("user config was modified: %q, %v", got, err)
	}
	if err := os.WriteFile(pending, []byte("new binary"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pending+".version", []byte(logsearch.Version), 0600); err != nil {
		t.Fatal(err)
	}
	if err := replacePendingFile(pending, target); err != nil {
		t.Fatal(err)
	}
	got, err = os.ReadFile(target)
	if err != nil || string(got) != "new binary" {
		t.Fatalf("valid pending update was not installed: %q, %v", got, err)
	}
}

func TestInstallErrorDoesNotExposePowerShellMarkup(t *testing.T) {
	err := cleanInstallError(errors.New("#< CLIXML><Objs>访问被拒绝</Objs>"))
	if strings.Contains(err.Error(), "CLIXML") || !strings.Contains(err.Error(), "Windows 阻止") {
		t.Fatalf("unclear install message: %v", err)
	}
}
