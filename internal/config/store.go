package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// ReadFile reads configuration for the configurator without applying process
// environment overrides. Legacy flat single-source files are normalized.
func ReadFile(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return Config{}, err
	}
	return Decode(data)
}

// Decode accepts the old flat layout, optional UTF-8 BOM and numeric string timeouts.
func Decode(data []byte) (Config, error) {
	data = bytes.TrimSpace(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")))
	if len(data) == 0 {
		return Config{Sources: []Source{DefaultSource()}}, nil
	}
	if !utf8.Valid(data) || data[0] != '{' {
		return Config{}, fmt.Errorf("需要 UTF-8 编码的 JSON 对象")
	}
	var root struct {
		Default string            `json:"default_source"`
		Sources []json.RawMessage `json:"sources"`
	}
	if err := json.Unmarshal(data, &root); err != nil {
		return Config{}, fmt.Errorf("无法读取数据源配置：%w", err)
	}
	flat := root.Sources == nil
	if flat {
		var keys map[string]json.RawMessage
		if err := json.Unmarshal(data, &keys); err != nil {
			return Config{}, err
		}
		for k := range keys {
			if strings.EqualFold(k, "sources") {
				return Config{}, fmt.Errorf("数据源列表不能为空")
			}
		}
		root.Sources = []json.RawMessage{data}
	}
	if len(root.Sources) == 0 {
		return Config{}, fmt.Errorf("数据源列表不能为空")
	}
	cfg := Config{DefaultSource: root.Default}
	for i, raw := range root.Sources {
		s := DefaultSource()
		if !flat {
			s.Name = fmt.Sprintf("source%d", i+1)
		}
		fallback := s.Name
		if err := json.Unmarshal(raw, &s); err != nil || string(raw) == "null" {
			return Config{}, fmt.Errorf("第 %d 个数据源格式错误", i+1)
		}
		if s.Name == "" {
			s.Name = fallback
		}
		s.URL = strings.TrimRight(s.URL, "/")
		if s.Timeout <= 0 {
			s.Timeout = DefaultTimeout
		}
		cfg.Sources = append(cfg.Sources, s)
	}
	return cfg, nil
}

// Use safe defaults even when the UI or an older file omits a boolean.
func (s *Source) UnmarshalJSON(data []byte) error {
	type fields Source
	v := fields(DefaultSource())
	if s.Name != "" {
		v.Name = s.Name
	}
	aux := struct {
		*fields
		Timeout json.RawMessage `json:"timeout"`
	}{fields: &v}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	if n, err := strconv.Atoi(strings.Trim(string(aux.Timeout), "\"")); err == nil && n > 0 {
		v.Timeout = n
	}
	*s = Source(v)
	return nil
}

var window = regexp.MustCompile(`^[1-9][0-9]{0,6}[smhdw]$`)

func ValidateSource(s Source) error {
	u, err := url.Parse(s.URL)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "http" && u.Scheme != "https") {
		return fmt.Errorf("请填写完整的 HTTP 或 HTTPS 地址，账号和密码请单独填写")
	}
	if !window.MatchString(s.DefaultWindow) {
		return fmt.Errorf("默认时间窗格式无效，例如 30m、3h 或 1d")
	}
	if s.Timeout < 1 || s.Timeout > 3600 {
		return fmt.Errorf("超时应为 1 至 3600 秒")
	}
	return ValidateIndex(s.Index)
}

func ValidateIndex(index string) error {
	if strings.TrimSpace(index) == "" || strings.ContainsAny(index, "/\\?#\n\r") || index == "." || index == ".." {
		return fmt.Errorf("请检查索引模式")
	}
	return nil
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
		if _, ok := seen[key]; ok {
			return fmt.Errorf("数据源名称重复：%s", s.Name)
		}
		seen[key] = s.Enabled
		s.URL = strings.TrimRight(strings.TrimSpace(s.URL), "/")
		s.Index = strings.TrimSpace(s.Index)
		if err := ValidateSource(*s); err != nil {
			return fmt.Errorf("%s：%w", s.Name, err)
		}
		if strings.EqualFold(strings.TrimSpace(cfg.DefaultSource), s.Name) {
			cfg.DefaultSource = s.Name
		}
	}
	if cfg.DefaultSource != "" && !seen[strings.ToLower(strings.TrimSpace(cfg.DefaultSource))] {
		return fmt.Errorf("默认数据源不存在或已停用：%s", cfg.DefaultSource)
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
