package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	DefaultURL           = "http://localhost:5601"
	DefaultIndex         = "ucien-wms-server-prod2-*"
	DefaultWindow        = "3h"
	DefaultTimeout       = 30
	DefaultSourceName    = "default"
	EnvironmentConfig    = "OSB_CONFIG"
	EnvironmentURL       = "OSB_URL"
	EnvironmentUser      = "OSB_USER"
	EnvironmentUsername  = "OSB_USERNAME"
	EnvironmentPassword  = "OSB_PASS"
	EnvironmentPassword2 = "OSB_PASSWORD"
	EnvironmentIndex     = "OSB_INDEX"
	EnvironmentWindow    = "OSB_DEFAULT_WINDOW"
	EnvironmentTimeout   = "OSB_TIMEOUT"
	EnvironmentVerifyTLS = "OSB_VERIFY_TLS"
)

type Source struct {
	Name          string `json:"name"`
	URL           string `json:"url"`
	User          string `json:"user"`
	Password      string `json:"password"`
	Index         string `json:"index"`
	DefaultWindow string `json:"default_window"`
	Timeout       int    `json:"timeout"`
	VerifyTLS     bool   `json:"verify_tls"`
	Enabled       bool   `json:"enabled"`
}

type Config struct {
	DefaultSource string   `json:"default_source"`
	Sources       []Source `json:"sources"`
}

func DefaultSource() Source {
	return Source{
		Name:          DefaultSourceName,
		URL:           DefaultURL,
		Index:         DefaultIndex,
		DefaultWindow: DefaultWindow,
		Timeout:       DefaultTimeout,
		VerifyTLS:     true,
		Enabled:       true,
	}
}

// DefaultPath matches the Python server behavior by resolving the config file
// next to the executable. Passing an explicit OSB_CONFIG path takes priority.
func DefaultPath() string {
	if path := os.Getenv(EnvironmentConfig); path != "" {
		return path
	}
	workingPath := filepath.Join(".", "config.local.json")
	exe, err := os.Executable()
	if err == nil {
		executablePath := filepath.Join(filepath.Dir(exe), "config.local.json")
		if _, statErr := os.Stat(executablePath); statErr == nil {
			return executablePath
		}
		if _, statErr := os.Stat(workingPath); statErr == nil {
			return workingPath
		}
		return executablePath
	}
	return workingPath
}

// Load reads the legacy flat or multi-source JSON format, then applies
// environment overrides to the configured default source (or first source).
// Invalid or unreadable files are ignored after calling warn, as in server.py.
func Load(path string, getenv func(string) string, warn func(string, ...any)) Config {
	if getenv == nil {
		getenv = os.Getenv
	}
	if warn == nil {
		warn = func(string, ...any) {}
	}
	if path == "" {
		path = getenv(EnvironmentConfig)
		if path == "" {
			path = DefaultPath()
		}
	}

	data := map[string]any{}
	if content, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(content, &data); err != nil {
			warn("warn: failed to read config file %s: %s", path, err)
			data = map[string]any{}
		}
	} else if !os.IsNotExist(err) {
		warn("warn: failed to read config file %s: %s", path, err)
	}

	result := Config{}
	if value, ok := data["default_source"]; ok && value != nil {
		result.DefaultSource = pythonString(value)
	}
	if raw, ok := data["sources"].([]any); ok && len(raw) > 0 {
		result.Sources = make([]Source, 0, len(raw))
		for i, item := range raw {
			obj, _ := item.(map[string]any)
			result.Sources = append(result.Sources, normalizeSource(obj, fmt.Sprintf("source%d", i+1)))
		}
	} else {
		flat := make(map[string]any)
		for _, key := range []string{"url", "user", "password", "index", "default_window", "timeout", "verify_tls"} {
			if value, ok := data[key]; ok {
				flat[key] = value
			}
		}
		hint := DefaultSourceName
		if value, ok := data["name"]; ok && pythonTruthy(value) {
			hint = pythonString(value)
		}
		result.Sources = []Source{normalizeSource(flat, hint)}
	}
	if len(result.Sources) == 0 {
		result.Sources = []Source{DefaultSource()}
	}

	target := 0
	if result.DefaultSource != "" {
		for i := range result.Sources {
			if strings.EqualFold(result.Sources[i].Name, result.DefaultSource) {
				target = i
				break
			}
		}
	}
	s := &result.Sources[target]
	if value := getenv(EnvironmentURL); value != "" {
		s.URL = strings.TrimRight(value, "/")
	}
	user := getenv(EnvironmentUser)
	if user == "" {
		user = getenv(EnvironmentUsername)
	}
	if user != "" {
		s.User = user
	}
	password := getenv(EnvironmentPassword)
	if password == "" {
		password = getenv(EnvironmentPassword2)
	}
	if password != "" {
		s.Password = password
	}
	if value := getenv(EnvironmentIndex); value != "" {
		s.Index = value
	}
	if value := getenv(EnvironmentWindow); value != "" {
		s.DefaultWindow = value
	}
	if value := getenv(EnvironmentTimeout); value != "" {
		if parsed, err := strconv.Atoi(value); err == nil {
			s.Timeout = parsed
		}
	}
	if value := getenv(EnvironmentVerifyTLS); value != "" {
		v := strings.ToLower(value)
		s.VerifyTLS = v != "0" && v != "false" && v != "no" && v != "off"
	}
	return result
}

func normalizeSource(raw map[string]any, hint string) Source {
	s := DefaultSource()
	if raw == nil {
		raw = map[string]any{}
	}
	if value, ok := raw["name"]; ok && pythonTruthy(value) {
		s.Name = pythonString(value)
	} else {
		s.Name = hint
	}
	if value, ok := raw["enabled"]; ok {
		s.Enabled = pythonTruthy(value)
	}
	if value, ok := raw["url"]; ok && value != nil {
		s.URL = pythonString(value)
	}
	if s.URL == "" {
		s.URL = DefaultURL
	}
	s.URL = strings.TrimRight(s.URL, "/")
	if value, ok := raw["user"]; ok && value != nil {
		s.User = pythonString(value)
	}
	if value, ok := raw["password"]; ok && value != nil {
		s.Password = pythonString(value)
	}
	if value, ok := raw["index"]; ok && value != nil {
		s.Index = pythonString(value)
	}
	if value, ok := raw["default_window"]; ok && value != nil {
		s.DefaultWindow = pythonString(value)
	}
	if value, ok := raw["timeout"]; ok && value != nil {
		if parsed, ok := pythonInt(value); ok && parsed != 0 {
			s.Timeout = parsed
		} else if !ok {
			s.Timeout = DefaultTimeout
		}
	}
	if value, ok := raw["verify_tls"]; ok {
		s.VerifyTLS = pythonTruthy(value)
	}
	return s
}

func pythonInt(value any) (int, bool) {
	switch v := value.(type) {
	case float64:
		return int(v), true
	case json.Number:
		n, err := v.Int64()
		return int(n), err == nil
	case string:
		n, err := strconv.Atoi(v)
		return n, err == nil
	case bool:
		if v {
			return 1, true
		}
		return 0, true
	default:
		return 0, false
	}
}

func pythonTruthy(value any) bool {
	switch v := value.(type) {
	case nil:
		return false
	case bool:
		return v
	case string:
		return v != ""
	case float64:
		return v != 0
	case json.Number:
		n, _ := v.Float64()
		return n != 0
	case []any:
		return len(v) != 0
	case map[string]any:
		return len(v) != 0
	default:
		return true
	}
}

func pythonString(value any) string {
	switch v := value.(type) {
	case string:
		return v
	case nil:
		return "None"
	case bool:
		if v {
			return "True"
		}
		return "False"
	default:
		return fmt.Sprint(v)
	}
}

func (c Config) EnabledSources() []Source {
	enabled := make([]Source, 0, len(c.Sources))
	for _, source := range c.Sources {
		if source.Enabled {
			enabled = append(enabled, source)
		}
	}
	return enabled
}

func (c Config) GetSource(name string) (Source, error) {
	enabled := c.EnabledSources()
	if strings.TrimSpace(name) != "" {
		for _, source := range enabled {
			if strings.EqualFold(source.Name, strings.TrimSpace(name)) {
				return source, nil
			}
		}
		return Source{}, fmt.Errorf("未找到启用的数据源 '%s'；可选：%s", name, sourceNames(enabled, true))
	}
	if c.DefaultSource != "" {
		for _, source := range enabled {
			if strings.EqualFold(source.Name, strings.TrimSpace(c.DefaultSource)) {
				return source, nil
			}
		}
	}
	if len(enabled) == 1 {
		return enabled[0], nil
	}
	if len(enabled) == 0 {
		return Source{}, fmt.Errorf("没有启用的数据源，请在配置中心启用至少一个。")
	}
	return Source{}, fmt.Errorf("存在多个启用的数据源，请用 source 参数指定；可选：%s", sourceNames(enabled, false))
}

func (c Config) ListSources() map[string]any {
	items := make([]map[string]any, 0)
	for _, source := range c.EnabledSources() {
		items = append(items, map[string]any{
			"name":    source.Name,
			"index":   source.Index,
			"url":     source.URL,
			"default": c.DefaultSource != "" && strings.EqualFold(source.Name, strings.TrimSpace(c.DefaultSource)),
		})
	}
	var defaultSource any
	if c.DefaultSource != "" {
		defaultSource = c.DefaultSource
	}
	return map[string]any{"default_source": defaultSource, "sources": items}
}

func sourceNames(sources []Source, emptyMarker bool) string {
	if len(sources) == 0 && emptyMarker {
		return "(无)"
	}
	names := make([]string, 0, len(sources))
	for _, source := range sources {
		names = append(names, source.Name)
	}
	return strings.Join(names, ", ")
}
