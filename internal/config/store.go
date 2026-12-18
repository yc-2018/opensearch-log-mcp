package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ReadFile reads configuration for the configurator without applying process
// environment overrides. Legacy flat single-source files are normalized.
func ReadFile(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return Config{}, err
	}
	root := map[string]any{}
	if len(bytes.TrimSpace(data)) != 0 {
		if err := json.Unmarshal(data, &root); err != nil {
			return Config{}, fmt.Errorf("配置文件不是有效 JSON：%w", err)
		}
	}
	result := Config{}
	if v, ok := root["default_source"].(string); ok {
		result.DefaultSource = v
	}
	if sources, ok := root["sources"].([]any); ok && len(sources) > 0 {
		for i, raw := range sources {
			obj, _ := raw.(map[string]any)
			result.Sources = append(result.Sources, normalizeSource(obj, fmt.Sprintf("source%d", i+1)))
		}
	} else {
		flat := make(map[string]any)
		for _, key := range []string{"url", "user", "password", "index", "default_window", "timeout", "verify_tls", "enabled"} {
			if v, ok := root[key]; ok {
				flat[key] = v
			}
		}
		name, _ := root["name"].(string)
		if name == "" {
			name = DefaultSourceName
		}
		result.Sources = []Source{normalizeSource(flat, name)}
	}
	if len(result.Sources) == 0 {
		result.Sources = []Source{DefaultSource()}
	}
	return result, nil
}

// Save writes the current multi-source format with an atomic UTF-8 replacement.
func Save(path string, cfg Config) error {
	if len(cfg.Sources) == 0 {
		return fmt.Errorf("至少需要一个数据源")
	}
	seen := map[string]bool{}
	for i := range cfg.Sources {
		s := &cfg.Sources[i]
		s.Name = strings.TrimSpace(s.Name)
		if s.Name == "" {
			return fmt.Errorf("第 %d 个数据源缺少名称", i+1)
		}
		key := strings.ToLower(s.Name)
		if seen[key] {
			return fmt.Errorf("数据源名称重复：%s", s.Name)
		}
		seen[key] = true
		s.URL = strings.TrimRight(strings.TrimSpace(s.URL), "/")
		if s.URL == "" {
			s.URL = DefaultURL
		}
		if s.Index == "" {
			s.Index = DefaultIndex
		}
		if s.DefaultWindow == "" {
			s.DefaultWindow = DefaultWindow
		}
		if s.Timeout <= 0 {
			s.Timeout = DefaultTimeout
		}
	}
	if cfg.DefaultSource != "" && !seen[strings.ToLower(strings.TrimSpace(cfg.DefaultSource))] {
		return fmt.Errorf("默认数据源不存在：%s", cfg.DefaultSource)
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".oslogs-config-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if _, err = tmp.Write(data); err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("写入临时配置失败：%w", err)
	}
	if old, e := os.Stat(path); e == nil {
		_ = os.Chmod(tmpPath, old.Mode().Perm())
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("替换配置失败：%w", err)
	}
	return nil
}
