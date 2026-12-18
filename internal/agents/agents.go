package agents

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"unicode/utf8"
)

const ServerName = "oslogs"

// Agent is the local installation state shown by the configuration center.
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
}

type definition struct {
	id, name      string
	commands      []string
	kind, section string
	global        func(string, string) string
	project       func(string) string
	detect        func(string, string) []string
}

var definitions = []definition{
	{id: "codex", name: "Codex", commands: []string{"codex"}, kind: "codex", global: func(h, a string) string { return filepath.Join(h, ".codex", "config.toml") }, project: func(p string) string { return filepath.Join(p, ".codex", "config.toml") }, detect: func(h, a string) []string { return []string{filepath.Join(h, ".codex")} }},
	{id: "claude", name: "Claude Code", commands: []string{"claude"}, kind: "claude", global: func(h, a string) string { return filepath.Join(h, ".claude.json") }, project: func(p string) string { return filepath.Join(p, ".mcp.json") }, detect: func(h, a string) []string {
		return []string{filepath.Join(h, ".claude.json"), filepath.Join(h, ".claude")}
	}},
	{id: "opencode", name: "OpenCode", commands: []string{"opencode"}, kind: "opencode", global: func(h, a string) string {
		p := filepath.Join(a, "opencode", "opencode.json")
		if fileExists(p) {
			return p
		}
		p = filepath.Join(h, ".config", "opencode", "opencode.json")
		if fileExists(p) {
			return p
		}
		return filepath.Join(a, "opencode", "opencode.json")
	}, project: func(p string) string { return filepath.Join(p, "opencode.json") }, detect: func(h, a string) []string {
		return []string{filepath.Join(a, "opencode"), filepath.Join(h, ".config", "opencode")}
	}},
	{id: "qoder", name: "Qoder", commands: []string{"qoder"}, kind: "json", section: "mcpServers", global: func(h, a string) string { return filepath.Join(h, ".qoder", "settings.json") }, project: func(p string) string { return filepath.Join(p, ".qoder", "settings.json") }, detect: func(h, a string) []string { return []string{filepath.Join(h, ".qoder")} }},
	{id: "qodercn", name: "Qoder CN", commands: []string{"qodercn"}, kind: "json", section: "mcpServers", global: func(h, a string) string { return filepath.Join(h, ".qoder-cn", "settings.json") }, detect: func(h, a string) []string { return []string{filepath.Join(h, ".qoder-cn")} }},
	{id: "codebuddy", name: "WorkBuddy / CodeBuddy", commands: []string{"codebuddy", "workbuddy"}, kind: "json", section: "mcpServers", global: func(h, a string) string { return filepath.Join(h, ".codebuddy", ".mcp.json") }, project: func(p string) string { return filepath.Join(p, ".mcp.json") }, detect: func(h, a string) []string { return []string{filepath.Join(h, ".codebuddy")} }},
	{id: "pi", name: "Pi", commands: []string{"pi"}, kind: "json", section: "mcpServers", global: func(h, a string) string { return filepath.Join(h, ".pi", "agent", "mcp.json") }, project: func(p string) string { return filepath.Join(p, ".pi", "mcp.json") }, detect: func(h, a string) []string { return []string{filepath.Join(h, ".pi")} }},
	{id: "dsh", name: "DeepSeek Harness (dsh)", commands: []string{"dsh"}, kind: "dsh", global: func(h, a string) string { return dshFiles(h)[0] }, detect: func(h, a string) []string {
		d := os.Getenv("DSH_HOME")
		if d == "" {
			d = filepath.Join(h, ".dsh")
		}
		return []string{d}
	}},
	{id: "cursor", name: "Cursor", commands: []string{"cursor"}, kind: "json", section: "mcpServers", global: func(h, a string) string { return filepath.Join(h, ".cursor", "mcp.json") }, project: func(p string) string { return filepath.Join(p, ".cursor", "mcp.json") }, detect: func(h, a string) []string { return []string{filepath.Join(h, ".cursor")} }},
	{id: "trae", name: "Trae", commands: []string{"trae"}, kind: "json", section: "mcpServers", global: traeGlobal, project: func(p string) string { return filepath.Join(p, ".trae", "mcp.json") }, detect: func(h, a string) []string {
		return []string{filepath.Join(a, "Trae CN"), filepath.Join(a, "Trae"), filepath.Join(h, ".trae"), filepath.Join(h, ".trae-cn")}
	}},
	{id: "vscode", name: "VS Code Copilot", commands: []string{"code", "code-insiders"}, kind: "json", section: "mcpServers", global: func(h, a string) string { return filepath.Join(h, ".copilot", "mcp-config.json") }, project: func(p string) string { return filepath.Join(p, ".mcp.json") }, detect: func(h, a string) []string { return []string{filepath.Join(a, "Code"), filepath.Join(h, ".copilot")} }},
	{id: "gemini", name: "Gemini CLI", commands: []string{"gemini"}, kind: "json", section: "mcpServers", global: func(h, a string) string { return filepath.Join(h, ".gemini", "settings.json") }, project: func(p string) string { return filepath.Join(p, ".gemini", "settings.json") }, detect: func(h, a string) []string { return []string{filepath.Join(h, ".gemini")} }},
	{id: "qwen", name: "Qwen Code", commands: []string{"qwen"}, kind: "json", section: "mcpServers", global: func(h, a string) string { return filepath.Join(h, ".qwen", "settings.json") }, project: func(p string) string { return filepath.Join(p, ".qwen", "settings.json") }, detect: func(h, a string) []string { return []string{filepath.Join(h, ".qwen")} }},
}

// Manager makes filesystem and command lookup injectable for callers and tests.
type Manager struct {
	Home     string
	AppData  string
	LookPath func(string) (string, error)
	Run      func(binary string, args []string, dir string) error
}

func NewManager() *Manager {
	h, _ := os.UserHomeDir()
	a := os.Getenv("APPDATA")
	if a == "" {
		a = filepath.Join(h, "AppData", "Roaming")
	}
	return &Manager{Home: h, AppData: a, LookPath: exec.LookPath, Run: runCommand}
}

func Scan(project, command string, args []string) ([]Agent, error) {
	return NewManager().Scan(project, command, args)
}
func Install(id, scope, project, command string, args []string) error {
	return NewManager().Install(id, scope, project, command, args)
}
func Uninstall(id, scope, project string) error { return NewManager().Uninstall(id, scope, project) }

func (m *Manager) Scan(project, command string, args []string) ([]Agent, error) {
	project = validProject(project)
	out := make([]Agent, 0, len(definitions))
	for _, d := range definitions {
		binary := m.findCommand(d.commands)
		global := d.global(m.Home, m.AppData)
		projectConfig := ""
		if d.project != nil && project != "" {
			projectConfig = d.project(project)
		}
		installed := binary != ""
		if d.kind == "dsh" && dshBundleInstalled(m.Home) {
			installed = true
		}
		for _, p := range d.detect(m.Home, m.AppData) {
			if pathExists(p) {
				installed = true
				break
			}
		}
		gInstalled, e := hasInstalled(d, global)
		if d.kind == "dsh" {
			gInstalled = dshConfigInstalled(m.Home) || dshBundleInstalled(m.Home)
			e = nil
		}
		if e != nil {
			// A malformed config remains visible in the UI. Mutations will
			// return the parse error and leave that file unchanged.
			gInstalled = false
		}
		pInstalled := false
		if projectConfig != "" {
			pInstalled, e = hasInstalled(d, projectConfig)
			if e != nil {
				pInstalled = false
			}
		}
		out = append(out, Agent{ID: d.id, Name: d.name, Installed: installed, Binary: binary, GlobalInstalled: gInstalled, ProjectInstalled: pInstalled, ProjectSupported: d.project != nil, GlobalConfig: global, ProjectConfig: projectConfig})
	}
	return out, nil
}

func (m *Manager) Install(id, scope, project, command string, args []string) error {
	d := definitionByID(id)
	if d == nil {
		return fmt.Errorf("未知 agent：%s", id)
	}
	project = validProject(project)
	var path string
	switch scope {
	case "global":
		path = d.global(m.Home, m.AppData)
	case "project":
		if d.project == nil {
			return fmt.Errorf("%s 仅支持全局安装", d.name)
		}
		if project == "" {
			return errors.New("请先选择有效的项目目录")
		}
		path = d.project(project)
	default:
		return errors.New("安装范围无效")
	}
	if command == "" {
		return errors.New("MCP 服务命令为空")
	}
	if d.kind == "dsh" && dshBundleInstalled(m.Home) {
		return errors.New("DSH 已通过插件 bundle 安装，请在 DSH 的 Plugins 中管理")
	}
	if d.kind == "dsh" {
		if dshConfigInstalled(m.Home) || dshBundleInstalled(m.Home) {
			return nil
		}
	}
	if installed, e := hasInstalled(*d, path); e != nil {
		return e
	} else if installed {
		return nil
	}
	switch d.kind {
	case "codex":
		return editCodex(path, command, args, false)
	case "claude":
		binary := m.findCommand(d.commands)
		if binary != "" && m.Run != nil {
			cliScope := "user"
			if scope == "project" {
				cliScope = "project"
			}
			cliArgs := []string{"mcp", "add", "--scope", cliScope, ServerName, "--", command}
			cliArgs = append(cliArgs, args...)
			return m.Run(binary, cliArgs, project)
		}
		entry := map[string]any{"command": command, "args": stringSlice(args)}
		return editJSON(path, "mcpServers", entry, false)
	case "opencode":
		cmd := append([]string{command}, args...)
		return editJSON(path, "mcp", map[string]any{"type": "local", "command": cmd, "enabled": true}, false)
	case "dsh":
		if dshBundleInstalled(m.Home) {
			return errors.New("DSH 由插件 bundle 管理，请在 DSH 的 Plugins 中卸载")
		}
		for _, p := range dshFiles(m.Home) {
			if e := editDSH(p, command, args, false); e != nil {
				return e
			}
		}
		return nil
	default:
		entry := map[string]any{"command": command, "args": stringSlice(args)}
		if id == "codebuddy" || id == "vscode" {
			entry["type"] = "stdio"
		}
		return editJSON(path, d.section, entry, false)
	}
}

func (m *Manager) Uninstall(id, scope, project string) error {
	d := definitionByID(id)
	if d == nil {
		return fmt.Errorf("未知 agent：%s", id)
	}
	if scope != "global" && scope != "project" {
		return errors.New("卸载范围无效")
	}
	var path string
	if scope == "global" {
		path = d.global(m.Home, m.AppData)
	} else {
		project = validProject(project)
		if d.project == nil {
			return fmt.Errorf("%s 不支持项目级配置", d.name)
		}
		if project == "" {
			return errors.New("请先选择有效的项目目录")
		}
		path = d.project(project)
	}
	switch d.kind {
	case "codex":
		return editCodex(path, "", nil, true)
	case "dsh":
		for _, p := range dshFiles(m.Home) {
			if e := editDSH(p, "", nil, true); e != nil {
				return e
			}
		}
		return nil
	default:
		if d.id == "claude" && scope == "global" {
			if b := m.findCommand(d.commands); b != "" && m.Run != nil {
				return m.Run(b, []string{"mcp", "remove", "--scope", "user", ServerName}, "")
			}
		}
		return editJSON(path, d.section, nil, true)
	}
}

func (m *Manager) findCommand(names []string) string {
	lookup := m.LookPath
	if lookup == nil {
		lookup = exec.LookPath
	}
	for _, name := range names {
		if p, e := lookup(name); e == nil {
			return p
		}
	}
	for _, name := range names {
		exts := []string{".exe", ".cmd", ".bat"}
		if runtime.GOOS != "windows" {
			exts = []string{""}
		}
		for _, ext := range exts {
			p := filepath.Join(m.AppData, "npm", name+ext)
			if fileExists(p) {
				return p
			}
		}
		if name == "codex" {
			p := filepath.Join(m.Home, "AppData", "Local", "OpenAI", "Codex", "bin", "codex.exe")
			if fileExists(p) {
				return p
			}
		}
	}
	return ""
}

func definitionByID(id string) *definition {
	for i := range definitions {
		if definitions[i].id == id {
			return &definitions[i]
		}
	}
	return nil
}
func validProject(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	p, e := filepath.Abs(p)
	if e != nil {
		return ""
	}
	if !dirExists(p) {
		return ""
	}
	return p
}
func hasInstalled(d definition, path string) (bool, error) {
	if d.kind == "codex" {
		return codexHas(path), nil
	}
	if d.kind == "dsh" {
		for _, p := range dshFilesFromConfig(path) {
			if text, e := os.ReadFile(p); e == nil && dshHas(string(text)) {
				return true, nil
			}
		}
		return false, nil
	}
	return jsonHas(path, d.section)
}
func dshFilesFromConfig(path string) []string { return []string{path} }
func dshFiles(home string) []string {
	root := os.Getenv("DSH_HOME")
	if root == "" {
		root = filepath.Join(home, ".dsh")
	}
	matches, _ := filepath.Glob(filepath.Join(root, "profiles", "*", "cordis.patch.yml"))
	sort.Strings(matches)
	if len(matches) > 0 {
		return matches
	}
	return []string{filepath.Join(root, "cordis.patch.yml")}
}
func dshConfigInstalled(home string) bool {
	for _, path := range dshFiles(home) {
		data, err := os.ReadFile(path)
		if err == nil && dshHas(string(data)) {
			return true
		}
	}
	return false
}
func dshBundleInstalled(home string) bool {
	root := os.Getenv("DSH_HOME")
	if root == "" {
		root = filepath.Join(home, ".dsh")
	}
	files, _ := filepath.Glob(filepath.Join(root, "profiles", "*", "package.json"))
	for _, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var v struct {
			DSH struct {
				Profile struct {
					Bundles []string `json:"bundles"`
				} `json:"profile"`
			} `json:"dsh"`
		}
		if json.Unmarshal(data, &v) == nil {
			for _, bundle := range v.DSH.Profile.Bundles {
				if bundle == "@local/opensearch-log-mcp" {
					return true
				}
			}
		}
	}
	return false
}
func traeGlobal(h, a string) string {
	for _, p := range []string{filepath.Join(a, "Trae CN", "User", "mcp.json"), filepath.Join(a, "Trae", "User", "mcp.json"), filepath.Join(h, ".trae", "mcp.json"), filepath.Join(h, ".trae-cn", "mcp.json")} {
		if fileExists(p) {
			return p
		}
	}
	return filepath.Join(a, "Trae CN", "User", "mcp.json")
}
func fileExists(p string) bool { fi, e := os.Stat(p); return e == nil && !fi.IsDir() }
func dirExists(p string) bool  { fi, e := os.Stat(p); return e == nil && fi.IsDir() }
func pathExists(p string) bool { return fileExists(p) || dirExists(p) }
func stringSlice(v []string) []string {
	if v == nil {
		return []string{}
	}
	return append([]string{}, v...)
}
func runCommand(binary string, args []string, dir string) error {
	cmd := exec.Command(binary, args...)
	if dir != "" {
		cmd.Dir = dir
	}
	out, e := cmd.CombinedOutput()
	if e != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return fmt.Errorf("客户端命令失败：%s", msg)
		}
		return fmt.Errorf("客户端命令失败：%w", e)
	}
	return nil
}

func jsonHas(path, section string) (bool, error) {
	b, e := os.ReadFile(path)
	if errors.Is(e, os.ErrNotExist) {
		return false, nil
	}
	if e != nil {
		return false, e
	}
	b = trimBOM(b)
	if len(bytes.TrimSpace(b)) == 0 {
		return false, nil
	}
	var root map[string]json.RawMessage
	if e = json.Unmarshal(b, &root); e != nil {
		return false, fmt.Errorf("配置文件不是有效 JSON：%w", e)
	}
	var servers map[string]json.RawMessage
	if raw := root[section]; len(raw) > 0 {
		if e = json.Unmarshal(raw, &servers); e != nil {
			return false, fmt.Errorf("配置中的 %s 字段格式无效", section)
		}
	}
	_, ok := servers[ServerName]
	return ok, nil
}
func editJSON(path, section string, entry map[string]any, remove bool) error {
	b, e := os.ReadFile(path)
	if e != nil && !errors.Is(e, os.ErrNotExist) {
		return fmt.Errorf("无法读取配置文件：%w", e)
	}
	root := map[string]json.RawMessage{}
	b = trimBOM(b)
	if len(bytes.TrimSpace(b)) > 0 {
		if e = json.Unmarshal(b, &root); e != nil {
			return fmt.Errorf("配置文件不是有效 JSON，未修改原文件：%w", e)
		}
	}
	servers := map[string]json.RawMessage{}
	if raw := root[section]; len(raw) > 0 {
		if e = json.Unmarshal(raw, &servers); e != nil || servers == nil {
			return fmt.Errorf("配置中的 %s 字段格式无效，未修改原文件", section)
		}
	}
	if remove {
		if _, ok := servers[ServerName]; !ok {
			return nil
		}
		delete(servers, ServerName)
	} else {
		if _, ok := servers[ServerName]; ok {
			return nil
		}
		raw, e := json.Marshal(entry)
		if e != nil {
			return e
		}
		servers[ServerName] = raw
	}
	if len(servers) == 0 && remove {
		delete(root, section)
	} else {
		raw, e := json.Marshal(servers)
		if e != nil {
			return e
		}
		root[section] = raw
	}
	return writeJSONAtomic(path, root)
}

func trimBOM(b []byte) []byte {
	if utf8.Valid(b) {
		return bytes.TrimPrefix(b, []byte{0xef, 0xbb, 0xbf})
	}
	return b
}
func writeJSONAtomic(path string, root map[string]json.RawMessage) error {
	data, e := json.MarshalIndent(root, "", "  ")
	if e != nil {
		return e
	}
	data = append(data, '\n')
	return atomicWrite(path, data)
}
func atomicWrite(path string, data []byte) error {
	if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		return fmt.Errorf("创建配置目录失败：%w", e)
	}
	f, e := os.CreateTemp(filepath.Dir(path), ".oslogs-*.tmp")
	if e != nil {
		return fmt.Errorf("创建临时配置失败：%w", e)
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, e = f.Write(data); e == nil {
		e = f.Sync()
	}
	closeErr := f.Close()
	if e == nil {
		e = closeErr
	}
	if e != nil {
		return fmt.Errorf("写入临时配置失败：%w", e)
	}
	if old, e := os.Stat(path); e == nil {
		_ = os.Chmod(tmp, old.Mode().Perm())
	}
	if e = replaceFile(tmp, path); e != nil {
		return fmt.Errorf("替换配置文件失败：%w", e)
	}
	return nil
}

var codexHeader = regexp.MustCompile(`^\s*\[\s*mcp_servers\s*\.\s*(?:oslogs|"oslogs"|'oslogs')\s*(?:\.[^\]]*)?\]`)

func codexHas(path string) bool {
	b, e := os.ReadFile(path)
	if e != nil {
		return false
	}
	for _, line := range strings.Split(string(b), "\n") {
		if codexHeader.MatchString(line) {
			return true
		}
	}
	return false
}
func editCodex(path, command string, args []string, remove bool) error {
	b, e := os.ReadFile(path)
	if e != nil && !errors.Is(e, os.ErrNotExist) {
		return fmt.Errorf("无法读取 Codex 配置：%w", e)
	}
	text := string(b)
	lines := strings.SplitAfter(text, "\n")
	var kept []string
	skip := false
	changed := false
	for _, line := range lines {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "[") {
			if codexHeader.MatchString(line) {
				skip = true
				changed = true
				continue
			}
			skip = false
		}
		if !skip {
			kept = append(kept, line)
		}
	}
	text = strings.Join(kept, "")
	if !remove {
		if !changed {
			quoted, _ := json.Marshal(command)
			parts := make([]string, 0, len(args))
			for _, a := range args {
				q, _ := json.Marshal(a)
				parts = append(parts, string(q))
			}
			text = strings.TrimRight(text, "\r\n") + "\n\n[mcp_servers.oslogs]\ncommand = " + string(quoted) + "\nargs = [" + strings.Join(parts, ", ") + "]\n"
		}
	}
	if remove && !changed {
		return nil
	}
	return atomicWrite(path, []byte(text))
}

var dshNameRE = regexp.MustCompile(`(?m)^\s*serverName:\s*["']?oslogs["']?\s*$`)
var dshIDRE = regexp.MustCompile(`(?m)^\s*-\s*id:\s*["']?mcp-oslogs["']?\s*$`)

func dshHas(text string) bool { return dshNameRE.MatchString(text) || dshIDRE.MatchString(text) }
func editDSH(path, command string, args []string, remove bool) error {
	b, e := os.ReadFile(path)
	if e != nil && !errors.Is(e, os.ErrNotExist) {
		return fmt.Errorf("无法读取 DSH 配置：%w", e)
	}
	text := strings.TrimPrefix(string(b), "\ufeff")
	if remove {
		out, changed := removeDSH(text)
		if !changed {
			return nil
		}
		return atomicWrite(path, []byte(out))
	}
	if dshHas(text) {
		return nil
	}
	block := dshBlock(command, args)
	lines := strings.Split(strings.TrimRight(text, "\r\n"), "\n")
	if strings.TrimSpace(text) == "" {
		return atomicWrite(path, []byte("- insert:\n    "+strings.ReplaceAll(block, "\n", "\n    ")+"\n"))
	}
	for i, line := range lines {
		if strings.TrimSpace(line) == "- insert:" {
			pos := i + 1
			for pos < len(lines) && !strings.HasPrefix(lines[pos], "-") {
				pos++
			}
			entry := strings.Split(strings.TrimRight(block, "\n"), "\n")
			ins := make([]string, len(entry))
			for j, v := range entry {
				ins[j] = "    " + v
			}
			lines = append(lines[:pos], append(ins, lines[pos:]...)...)
			return atomicWrite(path, []byte(strings.Join(lines, "\n")+"\n"))
		}
	}
	return atomicWrite(path, []byte(strings.TrimRight(text, "\r\n")+"\n\n- insert:\n    "+strings.ReplaceAll(block, "\n", "\n    ")+"\n"))
}
func dshBlock(command string, args []string) string {
	q, _ := json.Marshal(command)
	lines := []string{"- id: mcp-oslogs", "  name: \"@deepseek-ai/dsh-mcp-client\"", "  config:", "    serverName: oslogs", "    transport: stdio", "    command: " + string(q), "    args:"}
	for _, a := range args {
		v, _ := json.Marshal(a)
		lines = append(lines, "      - "+string(v))
	}
	return strings.Join(lines, "\n") + "\n"
}
func removeDSH(text string) (string, bool) {
	lines := strings.SplitAfter(text, "\n")
	changed := false
	for {
		bestStart, bestEnd, bestIndent := -1, -1, -1
		for start, line := range lines {
			content := strings.TrimRight(line, "\r\n")
			trimmed := strings.TrimSpace(content)
			if !strings.HasPrefix(trimmed, "-") {
				continue
			}
			indent := len(content) - len(strings.TrimLeft(content, " \t"))
			end := start + 1
			var block strings.Builder
			block.WriteString(line)
			for end < len(lines) {
				next := strings.TrimRight(lines[end], "\r\n")
				nextTrimmed := strings.TrimSpace(next)
				if nextTrimmed == "" {
					block.WriteString(lines[end])
					end++
					continue
				}
				nextIndent := len(next) - len(strings.TrimLeft(next, " \t"))
				if (strings.HasPrefix(nextTrimmed, "#") || strings.HasPrefix(nextTrimmed, "-")) && nextIndent <= indent {
					break
				}
				if nextIndent <= indent {
					break
				}
				block.WriteString(lines[end])
				end++
			}
			if dshHas(block.String()) && indent > bestIndent {
				bestStart, bestEnd, bestIndent = start, end, indent
			}
		}
		if bestStart < 0 {
			break
		}
		lines = append(lines[:bestStart], lines[bestEnd:]...)
		changed = true
	}
	if !changed {
		return text, false
	}
	return removeEmptyDSHInserts(strings.Join(lines, "")), true
}

func removeEmptyDSHInserts(text string) string {
	lines := strings.SplitAfter(text, "\n")
	for i := 0; i < len(lines); {
		content := strings.TrimRight(lines[i], "\r\n")
		trimmed := strings.TrimSpace(content)
		if !strings.HasPrefix(trimmed, "-") || !strings.Contains(strings.TrimSpace(strings.TrimPrefix(trimmed, "-")), "insert:") {
			i++
			continue
		}
		indent := len(content) - len(strings.TrimLeft(content, " \t"))
		end, empty := i+1, true
		for end < len(lines) {
			next := strings.TrimRight(lines[end], "\r\n")
			if strings.TrimSpace(next) == "" || strings.HasPrefix(strings.TrimSpace(next), "#") {
				end++
				continue
			}
			nextIndent := len(next) - len(strings.TrimLeft(next, " \t"))
			if nextIndent <= indent {
				break
			}
			empty = false
			break
		}
		if empty {
			lines = append(lines[:i], lines[end:]...)
			continue
		}
		i++
	}
	return strings.Join(lines, "")
}

// Keep JSON output deterministic when the map originally came from a config.
