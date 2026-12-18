package agents

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const ServerName = "oslogs"

// Agent describes the user's and selected project's independent MCP entries.
type Agent struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	Installed        bool   `json:"installed"`
	Binary           string `json:"binary"`
	GlobalInstalled  bool   `json:"global_installed"`
	ProjectInstalled bool   `json:"project_installed"`
	ProjectSupported bool   `json:"project_supported"`
	GlobalConfig     string `json:"global_config"`
	ProjectConfig    string `json:"project_config"`
	Error            string `json:"error,omitempty"`
	ProjectError     string `json:"project_error,omitempty"`
	GlobalMismatch   bool   `json:"global_mismatch,omitempty"`
	ProjectMismatch  bool   `json:"project_mismatch,omitempty"`
	Managed          bool   `json:"managed,omitempty"`
}

type Manager struct {
	Home, AppData string
	Getenv        func(string) string
	LookPath      func(string) (string, error)
}

func NewManager() *Manager {
	h, _ := os.UserHomeDir()
	a := os.Getenv("APPDATA")
	if a == "" {
		a = filepath.Join(h, "AppData", "Roaming")
	}
	return &Manager{Home: h, AppData: a, Getenv: os.Getenv, LookPath: exec.LookPath}
}

func (m *Manager) dir(key, fallback string) string {
	if m.Getenv != nil {
		if value := strings.TrimSpace(m.Getenv(key)); value != "" {
			if abs, err := filepath.Abs(value); err == nil {
				return abs
			}
		}
	}
	return fallback
}

type definition struct {
	id, name, commands      string
	global, project, detect string
	format                  string
}

func firstFile(fallback string, candidates ...string) string {
	for _, p := range candidates {
		if fileExists(p) {
			return p
		}
	}
	return fallback
}

// definitions resolves paths each time. A project may gain a JSONC file or
// change its preferred MCP file while the window is open.
func (m *Manager) definitions(project string) []definition {
	j := filepath.Join
	h, a := m.Home, m.AppData
	codex := m.dir("CODEX_HOME", j(h, ".codex"))
	claude := m.dir("CLAUDE_CONFIG_DIR", "")
	claudeFile, claudeDir := j(h, ".claude.json"), j(h, ".claude")
	if claude != "" {
		claudeFile, claudeDir = j(claude, ".claude.json"), claude
	}
	desktop := j(a, "Claude")
	cursor := j(h, ".cursor")
	qoder := m.dir("QODER_CONFIG_DIR", j(h, ".qoder"))
	qoderCN := m.dir("QODERCN_CONFIG_DIR", j(h, ".qoder-cn"))
	qwen := m.dir("QWEN_HOME", j(h, ".qwen"))
	pi := m.dir("PI_CODING_AGENT_DIR", j(h, ".pi", "agent"))
	gemini := j(h, ".gemini")
	agy := j(gemini, "config")
	kiro := j(h, ".kiro")
	copilot := m.dir("COPILOT_HOME", j(h, ".copilot"))
	work := m.dir("WORKBUDDY_CONFIG_DIR", j(h, ".workbuddy"))
	workAI := j(h, ".workbuddy-ai")
	buddy := m.dir("CODEBUDDY_CONFIG_DIR", j(h, ".codebuddy"))
	buddyDefault := j(buddy, ".mcp.json")
	buddyFile := firstFile(buddyDefault, buddyDefault, j(buddy, "mcp.json"), j(m.dir("CODEBUDDY_CONFIG_DIR", h), ".codebuddy.json"))

	// OpenCode's global priority differs from its project lookup.
	xdg := m.dir("XDG_CONFIG_HOME", j(h, ".config"))
	oc := m.dir("OPENCODE_CONFIG_DIR", j(xdg, "opencode"))
	ocFile := firstFile(j(oc, "opencode.json"), j(oc, "opencode.jsonc"), j(oc, "opencode.json"), j(oc, "config.json"))
	if !dirExists(oc) && m.dir("OPENCODE_CONFIG_DIR", "") == "" && m.dir("XDG_CONFIG_HOME", "") == "" {
		legacy := j(a, "opencode")
		if fileExists(j(legacy, "opencode.json")) || fileExists(j(legacy, "opencode.jsonc")) {
			oc = legacy
			ocFile = firstFile(j(oc, "opencode.json"), j(oc, "opencode.jsonc"))
		}
	}
	ocProject, buddyProject := "opencode.json", ".mcp.json"
	if project != "" {
		if !fileExists(j(project, ocProject)) && fileExists(j(project, "opencode.jsonc")) {
			ocProject = "opencode.jsonc"
		}
		if !fileExists(j(project, buddyProject)) && fileExists(j(project, "mcp.json")) {
			buddyProject = "mcp.json"
		}
	}
	code := j(a, "Code")
	if !dirExists(code) && dirExists(j(a, "Code - Insiders")) {
		code = j(a, "Code - Insiders")
	}
	trae := j(a, "Trae CN")
	if !dirExists(trae) && dirExists(j(a, "Trae")) {
		trae = j(a, "Trae")
	}
	dsh := m.dir("DSH_HOME", j(h, ".dsh"))
	return []definition{
		{"codex", "Codex", "codex", j(codex, "config.toml"), ".codex/config.toml", codex, "toml"},
		{"claude", "Claude Code", "claude", claudeFile, ".mcp.json", claudeDir, "stdio"},
		{"claude-desktop", "Claude Desktop", "", j(desktop, "claude_desktop_config.json"), "", desktop, "json"},
		{"cursor", "Cursor", "cursor cursor-agent", j(cursor, "mcp.json"), ".cursor/mcp.json", cursor, "json"},
		{"vscode", "VS Code", "code code-insiders", j(code, "User", "mcp.json"), ".vscode/mcp.json", code, "vscode"},
		{"copilot", "GitHub Copilot CLI", "copilot", j(copilot, "mcp-config.json"), "", copilot, "copilot"},
		{"opencode", "OpenCode", "opencode", ocFile, ocProject, oc, "opencode"},
		{"gemini", "Gemini CLI", "gemini", j(gemini, "settings.json"), ".gemini/settings.json", gemini, "json"},
		{"antigravity", "Antigravity", "agy antigravity", j(agy, "mcp_config.json"), ".agents/mcp_config.json", agy, "json"},
		{"kiro", "Kiro CLI", "kiro-cli kiro", j(kiro, "settings", "mcp.json"), "", kiro, "json"},
		{"qwen", "Qwen Code", "qwen", j(qwen, "settings.json"), ".qwen/settings.json", qwen, "json"},
		{"qoder", "Qoder", "qodercli qoder", j(qoder, "settings.json"), ".qoder/settings.json", qoder, "json"},
		{"qodercn", "Qoder CN", "qoderclicn qodercn", j(qoderCN, "settings.json"), ".qoder/settings.json", qoderCN, "json"},
		{"codebuddy", "CodeBuddy Code", "codebuddy", buddyFile, buddyProject, buddy, "stdio"},
		{"workbuddy", "WorkBuddy", "workbuddy work-buddy", j(work, "mcp.json"), "", work, "stdio"},
		{"workbuddy-ai", "WorkBuddy AI", "workbuddyai workbuddy-intl", j(workAI, "mcp.json"), "", workAI, "stdio"},
		{"trae", "Trae", "trae", j(trae, "User", "mcp.json"), ".trae/mcp.json", trae, "json"},
		{"pi", "Pi", "pi", j(pi, "mcp.json"), ".pi/mcp.json", pi, "json"},
		{"dsh", "DeepSeek Harness", "dsh", dshFiles(dsh)[0], "", dsh, "dsh"},
	}
}

func (m *Manager) findCommand(commands string) string {
	for _, name := range strings.Fields(commands) {
		if m.LookPath != nil {
			if path, err := m.LookPath(name); err == nil {
				return path
			}
		}
		for _, ext := range []string{".exe", ".cmd", ".bat"} {
			if p := filepath.Join(m.AppData, "npm", name+ext); fileExists(p) {
				return p
			}
		}
		if name == "codex" {
			local := m.dir("LOCALAPPDATA", filepath.Join(m.Home, "AppData", "Local"))
			if p := filepath.Join(local, "OpenAI", "Codex", "bin", "codex.exe"); fileExists(p) {
				return p
			}
		}
	}
	return ""
}

func projectPath(project string) (string, error) {
	p := strings.TrimSpace(project)
	if p == "" {
		return "", nil
	}
	if !filepath.IsAbs(p) || !dirExists(p) {
		return "", errors.New("请选择存在的项目目录或输入绝对路径")
	}
	return filepath.Clean(p), nil
}

func (d definition) section() string {
	switch d.format {
	case "opencode":
		return "mcp"
	case "vscode":
		return "servers"
	default:
		return "mcpServers"
	}
}

func (d definition) state(path string) (bool, error) {
	switch d.format {
	case "toml":
		return codexState(path)
	case "dsh":
		if dshBundleInstalled(d.detect) {
			return true, nil
		}
		found := false
		for _, p := range dshFiles(d.detect) {
			present, err := dshState(p)
			if err != nil {
				return false, err
			}
			found = found || present
		}
		return found, nil
	default:
		return jsonHas(path, d.section())
	}
}

func (m *Manager) Scan(project, command string, args []string) ([]Agent, error) {
	project, err := projectPath(project)
	if err != nil {
		return nil, err
	}
	var result []Agent
	for _, d := range m.definitions(project) {
		a := Agent{ID: d.id, Name: d.name, GlobalConfig: d.global, ProjectSupported: d.project != "", Binary: m.findCommand(d.commands)}
		a.GlobalInstalled, err = d.state(d.global)
		if err != nil {
			a.Error = "全局配置：" + err.Error()
		} else if a.GlobalInstalled {
			a.Managed = d.format == "dsh" && dshBundleInstalled(d.detect)
			a.GlobalMismatch = !a.Managed && command != "" && !d.matches(d.global, command, args)
		}
		if project != "" && a.ProjectSupported {
			a.ProjectConfig = filepath.Join(project, d.project)
			a.ProjectInstalled, err = d.state(a.ProjectConfig)
			if err != nil {
				a.ProjectError = "项目配置：" + err.Error()
			} else if a.ProjectInstalled {
				a.ProjectMismatch = command != "" && !d.matches(a.ProjectConfig, command, args)
			}
		}
		a.Installed = a.Binary != "" || dirExists(d.detect) || fileExists(d.global)
		result = append(result, a)
	}
	return result, nil
}

func (m *Manager) Install(id, scope, project, command string, args []string) error {
	if command == "" {
		return errors.New("MCP 服务命令为空")
	}
	return m.change(id, scope, project, command, args, false)
}
func (m *Manager) Uninstall(id, scope, project string) error {
	return m.change(id, scope, project, "", nil, true)
}

func (m *Manager) change(id, scope, project, command string, args []string, remove bool) error {
	switch scope {
	case "global":
		project = ""
	case "project":
		path, err := projectPath(project)
		if err != nil {
			return err
		}
		if path == "" {
			return errors.New("请先选择项目目录")
		}
		project = path
	default:
		return errors.New("安装范围无效")
	}
	for _, d := range m.definitions(project) {
		if d.id != id {
			continue
		}
		path := d.global
		if scope == "project" {
			if d.project == "" {
				return fmt.Errorf("%s 仅支持全局安装", d.name)
			}
			path = filepath.Join(project, d.project)
			if !remove {
				installed, err := d.state(d.global)
				if err != nil {
					return err
				}
				if installed {
					return fmt.Errorf("%s 已全局安装，无需再写入项目配置", d.name)
				}
			}
		}
		if d.format == "dsh" && dshBundleInstalled(d.detect) {
			return errors.New("DSH 由插件管理，请在 DSH 的 Plugins 中操作")
		}
		present, err := d.state(path)
		if err != nil {
			return err
		}
		if present != remove && d.format != "dsh" {
			return nil
		}
		switch d.format {
		case "toml":
			return editCodex(path, command, args, remove)
		case "dsh":
			for _, file := range dshFiles(d.detect) {
				if err := editDSH(file, command, args, remove); err != nil {
					return err
				}
			}
			return nil
		}
		entry := map[string]any{"command": command, "args": append([]string{}, args...)}
		switch d.format {
		case "opencode":
			entry = map[string]any{"type": "local", "command": append([]string{command}, args...), "enabled": true}
		case "stdio", "vscode":
			entry["type"] = "stdio"
		case "copilot":
			entry["type"] = "local"
			entry["tools"] = []string{"*"}
		}
		return editJSON(path, d.section(), entry, remove)
	}
	return fmt.Errorf("未知 Agent：%s", id)
}

func dshFiles(root string) []string {
	files, _ := filepath.Glob(filepath.Join(root, "profiles", "*", "cordis.patch.yml"))
	if len(files) > 0 {
		for i, p := range files {
			if filepath.Base(filepath.Dir(p)) == "web" {
				files[0], files[i] = files[i], files[0]
				break
			}
		}
		return files
	}
	return []string{firstFile(filepath.Join(root, "config.yaml"), filepath.Join(root, "cordis.patch.yml"))}
}

func dshBundleInstalled(root string) bool {
	files, _ := filepath.Glob(filepath.Join(root, "profiles", "*", "package.json"))
	for _, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var v struct {
			DSH struct{ Profile struct{ Bundles []string } }
		}
		if json.Unmarshal(data, &v) == nil {
			for _, id := range v.DSH.Profile.Bundles {
				if id == "@local/opensearch-log-mcp" {
					return true
				}
			}
		}
	}
	return false
}

func fileExists(p string) bool { info, err := os.Stat(p); return err == nil && info.Mode().IsRegular() }
func dirExists(p string) bool  { info, err := os.Stat(p); return err == nil && info.IsDir() }
