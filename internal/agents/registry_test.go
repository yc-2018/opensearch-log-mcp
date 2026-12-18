package agents

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func isolatedManager(t *testing.T, env map[string]string) (*Manager, string) {
	t.Helper()
	root := t.TempDir()
	project := filepath.Join(root, "示例项目")
	if err := os.Mkdir(project, 0700); err != nil {
		t.Fatal(err)
	}
	return &Manager{
		Home: filepath.Join(root, "home"), AppData: filepath.Join(root, "roaming"),
		Getenv:   func(key string) string { return env[key] },
		LookPath: func(string) (string, error) { return "", os.ErrNotExist },
	}, project
}

func registryScan(t *testing.T, m *Manager, project string) map[string]Agent {
	t.Helper()
	agents, err := m.Scan(project, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	result := map[string]Agent{}
	for _, a := range agents {
		if _, ok := result[a.ID]; ok || a.Name == "" {
			t.Fatalf("invalid or duplicate client: %+v", a)
		}
		result[a.ID] = a
	}
	return result
}

func TestRegistryInstallScopes(t *testing.T) {
	m, project := isolatedManager(t, nil)
	home := func(p string) string { return filepath.Join(m.Home, p) }
	roaming := func(p string) string { return filepath.Join(m.AppData, p) }
	clients := []struct{ id, global, local string }{
		{"codex", home(".codex/config.toml"), ".codex/config.toml"},
		{"claude", home(".claude.json"), ".mcp.json"},
		{"claude-desktop", roaming("Claude/claude_desktop_config.json"), ""},
		{"cursor", home(".cursor/mcp.json"), ".cursor/mcp.json"},
		{"vscode", roaming("Code/User/mcp.json"), ".vscode/mcp.json"},
		{"copilot", home(".copilot/mcp-config.json"), ""},
		{"opencode", home(".config/opencode/opencode.json"), "opencode.json"},
		{"gemini", home(".gemini/settings.json"), ".gemini/settings.json"},
		{"antigravity", home(".gemini/config/mcp_config.json"), ".agents/mcp_config.json"},
		{"kiro", home(".kiro/settings/mcp.json"), ""},
		{"qwen", home(".qwen/settings.json"), ".qwen/settings.json"},
		{"qoder", home(".qoder/settings.json"), ".qoder/settings.json"},
		{"qodercn", home(".qoder-cn/settings.json"), ".qoder/settings.json"},
		{"codebuddy", home(".codebuddy/.mcp.json"), ".mcp.json"},
		{"workbuddy", home(".workbuddy/mcp.json"), ""},
		{"workbuddy-ai", home(".workbuddy-ai/mcp.json"), ""},
		{"trae", roaming("Trae CN/User/mcp.json"), ".trae/mcp.json"},
		{"pi", home(".pi/agent/mcp.json"), ".pi/mcp.json"},
		{"dsh", home(".dsh/config.yaml"), ""},
	}
	initial := registryScan(t, m, project)
	if len(initial) != len(clients) {
		t.Fatalf("got %d clients, expected %d", len(initial), len(clients))
	}
	command := home("工具 目录/oslogs-mcp.exe")
	args := []string{"--flag", "中文"}
	for _, tc := range clients {
		t.Run(tc.id, func(t *testing.T) {
			a := initial[tc.id]
			local := ""
			if tc.local != "" {
				local = filepath.Join(project, tc.local)
			}
			if a.Installed || a.GlobalInstalled || a.ProjectInstalled || a.Error != "" || a.GlobalConfig != tc.global || a.ProjectSupported != (local != "") || a.ProjectConfig != local {
				t.Fatalf("wrong default registration: %+v", a)
			}
			if err := m.Install(tc.id, "global", "", command, args); err != nil {
				t.Fatal(err)
			}
			checkRegistryEntry(t, tc.id, tc.global, command, args)
			for _, d := range m.definitions(project) {
				if d.id == tc.id && (!d.matches(tc.global, command, args) || d.matches(tc.global, command, nil) || d.matches(tc.global, "old.exe", args)) {
					t.Fatal("could not distinguish this executable from a different command or arguments")
				}
			}
			if err := m.Install(tc.id, "project", project, command, args); err == nil {
				t.Fatal("project install allowed despite global entry")
			}
			if err := m.Uninstall(tc.id, "global", ""); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(configContents(t, tc.global), ServerName) {
				t.Fatal("global entry still present")
			}
			err := m.Install(tc.id, "project", project, command, args)
			if local == "" {
				if err == nil || m.Uninstall(tc.id, "project", project) == nil {
					t.Fatal("global-only client accepted project operation")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			checkRegistryEntry(t, tc.id, local, command, args)
			if err := m.Uninstall(tc.id, "project", project); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(configContents(t, local), ServerName) {
				t.Fatal("project entry still present")
			}
		})
	}
}

func checkRegistryEntry(t *testing.T, id, path, command string, args []string) {
	t.Helper()
	data := configContents(t, path)
	if id == "codex" || id == "dsh" {
		if !strings.Contains(data, "oslogs-mcp.exe") || !strings.Contains(data, ServerName) || !strings.Contains(data, args[1]) {
			t.Fatalf("wrong entry: %s", data)
		}
		return
	}
	section := "mcpServers"
	entry := map[string]any{"command": command, "args": []any{args[0], args[1]}}
	switch id {
	case "vscode":
		section = "servers"
		entry["type"] = "stdio"
	case "claude", "codebuddy", "workbuddy", "workbuddy-ai":
		entry["type"] = "stdio"
	case "opencode":
		section = "mcp"
		entry = map[string]any{"type": "local", "command": []any{command, args[0], args[1]}, "enabled": true}
	case "copilot":
		entry["type"] = "local"
		entry["tools"] = []any{"*"}
	}
	var root map[string]map[string]any
	if err := json.Unmarshal([]byte(data), &root); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(root[section][ServerName], entry) {
		t.Fatalf("wrong %s entry: %s", section, data)
	}
}

func registryFixture(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestRegistryOverridesAndFallbacks(t *testing.T) {
	env := map[string]string{}
	m, project := isolatedManager(t, env)
	paths := []struct{ id, env, file string }{
		{"codex", "CODEX_HOME", "config.toml"},
		{"claude", "CLAUDE_CONFIG_DIR", ".claude.json"},
		{"copilot", "COPILOT_HOME", "mcp-config.json"},
		{"qwen", "QWEN_HOME", "settings.json"},
		{"qoder", "QODER_CONFIG_DIR", "settings.json"},
		{"qodercn", "QODERCN_CONFIG_DIR", "settings.json"},
		{"pi", "PI_CODING_AGENT_DIR", "mcp.json"},
		{"workbuddy", "WORKBUDDY_CONFIG_DIR", "mcp.json"},
		{"codebuddy", "CODEBUDDY_CONFIG_DIR", ".mcp.json"},
		{"dsh", "DSH_HOME", "config.yaml"},
		{"opencode", "XDG_CONFIG_HOME", "opencode/opencode.json"},
	}
	for _, p := range paths {
		env[p.env] = filepath.Join(m.Home, "custom", p.env)
	}
	first := registryScan(t, m, project)
	for _, p := range paths {
		if want, got := filepath.Join(env[p.env], p.file), first[p.id].GlobalConfig; got != want {
			t.Errorf("%s: got %s want %s", p.env, got, want)
		}
	}
	env["OPENCODE_CONFIG_DIR"] = filepath.Join(m.Home, "Open Code")
	oc := filepath.Join(env["OPENCODE_CONFIG_DIR"], "opencode.jsonc")
	registryFixture(t, oc, "{}")
	registryFixture(t, filepath.Join(env["OPENCODE_CONFIG_DIR"], "opencode.json"), "{}")
	registryFixture(t, filepath.Join(project, "opencode.jsonc"), "{}")
	registryFixture(t, filepath.Join(project, "mcp.json"), "{}")
	registryFixture(t, filepath.Join(m.AppData, "Code - Insiders", "User", "mcp.json"), "{}")
	registryFixture(t, filepath.Join(m.AppData, "Trae", "User", "mcp.json"), "{}")
	second := registryScan(t, m, project)
	if a := second["opencode"]; a.GlobalConfig != oc || a.ProjectConfig != filepath.Join(project, "opencode.jsonc") {
		t.Errorf("OpenCode preferences: %+v", a)
	}
	if second["codebuddy"].ProjectConfig != filepath.Join(project, "mcp.json") || second["vscode"].GlobalConfig != filepath.Join(m.AppData, "Code - Insiders", "User", "mcp.json") || second["trae"].GlobalConfig != filepath.Join(m.AppData, "Trae", "User", "mcp.json") {
		t.Fatal("client-specific fallback ignored")
	}
}

func TestRegistryInvalidConfigIsIsolated(t *testing.T) {
	m, project := isolatedManager(t, nil)
	bad := filepath.Join(m.Home, ".cursor", "mcp.json")
	registryFixture(t, bad, "{")
	registryFixture(t, filepath.Join(project, ".cursor", "mcp.json"), "[]")
	if err := m.Install("cursor", "global", "", "cmd", nil); err == nil || configContents(t, bad) != "{" {
		t.Fatal("invalid settings overwritten")
	}
	if err := m.Install("vscode", "project", project, "cmd", nil); err != nil {
		t.Fatal(err)
	}
	if err := m.Install("codex", "global", "", "cmd", nil); err != nil {
		t.Fatal(err)
	}
	state := registryScan(t, m, project)
	if a := state["cursor"]; !a.Installed || !strings.Contains(a.Error, "全局") || !strings.Contains(a.ProjectError, "项目") {
		t.Errorf("missing diagnostic: %+v", a)
	}
	if a := state["codex"]; !a.GlobalInstalled || a.ProjectInstalled || a.Error != "" {
		t.Errorf("unexpected Codex state: %+v", a)
	}
	if a := state["vscode"]; a.GlobalInstalled || !a.ProjectInstalled || a.Error != "" {
		t.Errorf("unexpected VS Code state: %+v", a)
	}
	if _, err := m.Scan(".", "", nil); err == nil {
		t.Error("relative path accepted")
	}
	if m.Install("unknown", "global", "", "cmd", nil) == nil || m.Install("cursor", "project", "", "cmd", nil) == nil || m.Uninstall("cursor", "invalid", "") == nil {
		t.Error("invalid operation accepted")
	}
}
func TestDifferentCommandIsNotOverwritten(t *testing.T) {
	m, project := isolatedManager(t, nil)
	path := filepath.Join(m.Home, ".cursor", "mcp.json")
	original := `{"mcpServers":{"oslogs":{"command":"custom","args":["other"]}}}`
	registryFixture(t, path, original)
	items, err := m.Scan(project, "new", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range items {
		if item.ID == "cursor" && (!item.GlobalInstalled || !item.GlobalMismatch) {
			t.Errorf("unexpected state %+v", item)
		}
	}
	if err = m.Install("cursor", "global", "", "new", nil); err != nil || configContents(t, path) != original {
		t.Fatal("pre-existing entry changed")
	}
}
