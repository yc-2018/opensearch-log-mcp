package config

import (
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

// Never pick up credentials or a new endpoint from an Agent's project directory.
func DefaultPath() string {
	if path := os.Getenv(EnvironmentConfig); path != "" {
		return path
	}
	exe, err := os.Executable()
	if err != nil {
		return "config.local.json"
	}
	return filepath.Join(filepath.Dir(exe), "config.local.json")
}

// Load applies process overrides only to the MCP runtime, never the editor.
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

	result, err := ReadFile(path)
	if err != nil {
		warn("warn: failed to read config file %s: %s", path, err)
		result = Config{Sources: []Source{DefaultSource()}}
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
