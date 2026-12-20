package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yc-2018/opensearch-log-mcp/internal/config"
)

func TestRemoveAllClearsAgentsConfigAndAppData(t *testing.T) {
	a, h := testApp(t)
	root := t.TempDir()
	localRoot := filepath.Join(root, "Local", "opensearch-log-mcp")
	localLowRoot := filepath.Join(root, "LocalLow", "opensearch-log-mcp")
	a.dataRoots = []string{localRoot, localLowRoot}
	for _, dir := range []string{filepath.Join(localRoot, "server"), filepath.Join(localLowRoot, "webview2")} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "stale.dat"), []byte("old data"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	keep := filepath.Join(root, "keep.txt")
	if err := os.WriteFile(keep, []byte("not mcp data"), 0600); err != nil {
		t.Fatal(err)
	}

	src := config.DefaultSource()
	src.User, src.Password = "test-user", "test-password"
	if err := config.Save(a.configPath, config.Config{DefaultSource: src.Name, Sources: []config.Source{src}}); err != nil {
		t.Fatal(err)
	}

	codexPath := filepath.Join(a.manager.Home, ".codex", "config.toml")
	if err := os.MkdirAll(filepath.Dir(codexPath), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(codexPath, []byte("model = \"test\"\n\n[mcp_servers.keep]\ncommand = \"keep-codex\"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cursorPath := filepath.Join(a.manager.Home, ".cursor", "mcp.json")
	if err := os.MkdirAll(filepath.Dir(cursorPath), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cursorPath, []byte(`{"mcpServers":{"keep":{"command":"keep-cursor"}},"theme":"dark"}`), 0600); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"codex", "cursor"} {
		if err := a.manager.Install(id, "global", "", a.command, nil); err != nil {
			t.Fatalf("install %s: %v", id, err)
		}
	}
	project := t.TempDir()
	if err := a.manager.Install("vscode", "project", project, a.command, nil); err != nil {
		t.Fatalf("install project vscode: %v", err)
	}

	data := callAPI(t, h, "remove-all", a.token, map[string]string{"project": project}, 200)
	if !strings.Contains(string(data), "removed_agents") || !strings.Contains(string(data), "Codex") {
		t.Fatalf("unexpected response: %s", data)
	}
	if fileExists(a.configPath) {
		t.Fatal("MCP config file still exists after removal")
	}

	paths := a.takeCleanupAfterExit()
	if len(paths) < 2 {
		t.Fatalf("app data was not queued for removal: %v", paths)
	}
	if err := removeAfterExit(paths, 5*time.Second); err != nil {
		t.Fatalf("remove app data: %v", err)
	}
	for _, path := range []string{localRoot, localLowRoot} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("app data path still exists: %s (%v)", path, err)
		}
	}
	if _, err := os.Stat(keep); err != nil {
		t.Fatalf("unrelated file was removed: %v", err)
	}

	items, err := a.manager.Scan(project, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range items {
		if item.GlobalInstalled || item.ProjectInstalled {
			t.Fatalf("oslogs still installed for %s", item.Name)
		}
	}
	for _, path := range []string{codexPath, cursorPath} {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "[mcp_servers.oslogs]") || strings.Contains(string(b), `"oslogs"`) {
			t.Fatalf("oslogs entry still present in %s", path)
		}
		if !strings.Contains(string(b), "keep") {
			t.Fatalf("unrelated service was removed from %s", path)
		}
	}
	if _, err := os.Stat(filepath.Join(project, ".vscode", "mcp.json")); err == nil {
		b, _ := os.ReadFile(filepath.Join(project, ".vscode", "mcp.json"))
		if strings.Contains(string(b), "oslogs") {
			t.Fatal("project oslogs entry still present")
		}
	} else if !os.IsNotExist(err) {
		t.Fatal(err)
	}
}
