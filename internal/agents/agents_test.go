package agents

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestJSONInstallPreservesExistingServersAndIsIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cursor", "mcp.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	initial := `{"other":true,"mcpServers":{"files":{"command":"node","args":["fs"]}}}`
	if err := os.WriteFile(path, []byte(initial), 0o600); err != nil {
		t.Fatal(err)
	}
	entry := map[string]any{"command": "C:\\Users\\me\\oslogs-mcp.exe", "args": []string{}}
	if err := editJSON(path, "mcpServers", entry, false); err != nil {
		t.Fatal(err)
	}
	if err := editJSON(path, "mcpServers", map[string]any{"command": "wrong"}, false); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err = json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if got["other"] != true {
		t.Fatalf("lost unrelated field: %#v", got)
	}
	servers := got["mcpServers"].(map[string]any)
	if servers["files"] == nil {
		t.Fatalf("lost existing server: %#v", servers)
	}
	oslogs := servers[ServerName].(map[string]any)
	if oslogs["command"] != "C:\\Users\\me\\oslogs-mcp.exe" {
		t.Fatalf("wrong oslogs command: %#v", oslogs)
	}
	if err = editJSON(path, "mcpServers", nil, true); err != nil {
		t.Fatal(err)
	}
	data, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), ServerName) || !strings.Contains(string(data), `"files"`) || !strings.Contains(string(data), `"other": true`) {
		t.Fatalf("unexpected uninstall output: %s", data)
	}
}

func TestMalformedJSONIsNeverOverwritten(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	original := []byte(`{"mcpServers":`)
	if err := os.WriteFile(path, original, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := editJSON(path, "mcpServers", map[string]any{"command": "oslogs"}, false); err == nil {
		t.Fatal("expected invalid JSON error")
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(original) {
		t.Fatalf("original file changed: %q", got)
	}
}

func TestCodexInstallAndUninstallPreserveOtherTOML(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	initial := "model = \"gpt\"\n\n[mcp_servers.files]\ncommand = \"node\"\n\n[projects.\"C:/work\"]\ntrust_level = \"trusted\"\n"
	if err := os.WriteFile(path, []byte(initial), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := editCodex(path, `C:\Users\me\oslogs-mcp.exe`, []string{"--flag", "中文"}, false); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	for _, want := range []string{"[mcp_servers.files]", "[projects.\"C:/work\"]", "[mcp_servers.oslogs]", `C:\\Users\\me\\oslogs-mcp.exe`, `"中文"`} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in %s", want, text)
		}
	}
	if found, err := codexState(path); err != nil || !found {
		t.Fatalf("server not detected: %v", err)
	}
	if err = editCodex(path, "", nil, true); err != nil {
		t.Fatal(err)
	}
	b, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "mcp_servers.oslogs") || !strings.Contains(string(b), "mcp_servers.files") {
		t.Fatalf("unexpected uninstall: %s", b)
	}
}

func TestDSHRemoveOnlyManagedInsert(t *testing.T) {
	input := "- insert:\n    - id: mcp-other\n      name: other\n    - id: mcp-oslogs\n      config:\n        serverName: oslogs\n        transport: stdio\n- insert:\n    - id: mcp-next\n      name: next\n"
	data, err := updateDSH([]byte(input), "", nil, true)
	if err != nil || data == nil {
		t.Fatalf("expected managed block to be removed: %v", err)
	}
	out := string(data)
	if strings.Contains(out, "mcp-oslogs") || !strings.Contains(out, "mcp-other") || !strings.Contains(out, "mcp-next") {
		t.Fatalf("unexpected DSH output: %s", out)
	}
}

func TestCodexQuotedSubtableDetected(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte("[mcp_servers.\"oslogs\".env]\nTOKEN = \"x\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if found, err := codexState(path); err != nil || !found {
		t.Fatalf("expected quoted MCP subtable to count: %v", err)
	}
}

func TestManagerScanInstallUninstall(t *testing.T) {
	base := t.TempDir()
	home := filepath.Join(base, "home")
	appdata := filepath.Join(base, "appdata")
	project := filepath.Join(base, "project")
	for _, p := range []string{home, appdata, project, filepath.Join(home, ".cursor")} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	m := &Manager{Home: home, AppData: appdata, LookPath: func(string) (string, error) { return "", os.ErrNotExist }}
	agents, err := m.Scan(project, filepath.Join(base, "oslogs-mcp.exe"), nil)
	if err != nil {
		t.Fatal(err)
	}
	var cursor *Agent
	for i := range agents {
		if agents[i].ID == "cursor" {
			cursor = &agents[i]
			break
		}
	}
	if cursor == nil || !cursor.Installed || cursor.GlobalInstalled {
		t.Fatalf("unexpected cursor state: %+v", cursor)
	}
	command := filepath.Join(base, "oslogs-mcp.exe")
	if err = m.Install("cursor", "global", "", command, nil); err != nil {
		t.Fatal(err)
	}
	if installed, err := jsonHas(filepath.Join(home, ".cursor", "mcp.json"), "mcpServers"); err != nil || !installed {
		t.Fatalf("install state=%t err=%v", installed, err)
	}
	if err = m.Uninstall("cursor", "global", ""); err != nil {
		t.Fatal(err)
	}
	if installed, err := jsonHas(filepath.Join(home, ".cursor", "mcp.json"), "mcpServers"); err != nil || installed {
		t.Fatalf("uninstall state=%t err=%v", installed, err)
	}
}
