package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadLegacyFlatAndEnvironmentOverrides(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.local.json")
	if err := os.WriteFile(path, []byte(`{"name":"legacy","url":"http://old/","user":"old-user","password":"old-pass","index":"logs-*","default_window":"6h"}`), 0600); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"OSB_USER": "override-user", "OSB_PASS": "override-pass", "OSB_TIMEOUT": "15", "OSB_VERIFY_TLS": "false"}
	cfg := Load(path, func(k string) string { return env[k] }, nil)
	src := cfg.Sources[0]
	if src.Name != "legacy" || src.URL != "http://old" || src.User != "override-user" || src.Password != "override-pass" || src.Index != "logs-*" || src.DefaultWindow != "6h" || src.Timeout != 15 || src.VerifyTLS {
		t.Fatalf("unexpected source: %#v", src)
	}
}

func TestLoadMultiSourceAndResolve(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	data := `{"default_source":"PROD","sources":[{"name":"prod","url":"http://prod","enabled":true},{"name":"dev","url":"http://dev","enabled":true},{"name":"disabled","enabled":false}]}`
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := Load(path, func(string) string { return "" }, nil)
	src, err := cfg.GetSource("")
	if err != nil || src.Name != "prod" {
		t.Fatalf("default source = %#v, %v", src, err)
	}
	src, err = cfg.GetSource("DEV")
	if err != nil || src.Name != "dev" {
		t.Fatalf("named source = %#v, %v", src, err)
	}
	if _, err = cfg.GetSource("disabled"); err == nil {
		t.Fatal("disabled source was available")
	}
}

func TestReadBOMDefaultsAndDisabledSource(t *testing.T) {
	cfg, err := Decode([]byte("\xef\xbb\xbf" + `{"sources":[{"timeout":"8"},{"name":"自定义","enabled":false,"verify_tls":false}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Sources) != 2 || cfg.Sources[0].Name != "source1" || cfg.Sources[0].Timeout != 8 || !cfg.Sources[0].VerifyTLS || cfg.Sources[1].Enabled || cfg.Sources[1].VerifyTLS {
		t.Fatalf("defaults: %+v", cfg)
	}
}

func TestInvalidSaveLeavesFileUnchanged(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.local.json")
	base := DefaultSource()
	if err := Save(path, Config{Sources: []Source{base}}); err != nil {
		t.Fatal(err)
	}
	other := base
	other.Name = "DEFAULT"
	if Save(path, Config{Sources: []Source{base, other}}) == nil {
		t.Error("duplicate names allowed")
	}
	other.Name = "停用"
	other.Enabled = false
	if Save(path, Config{Sources: []Source{base, other}, DefaultSource: other.Name}) == nil {
		t.Error("disabled default accepted")
	}
	other.URL = "http://example.invalid?token=sample"
	if Save(path, Config{Sources: []Source{other}}) == nil {
		t.Error("query accepted")
	}
	cfg, err := ReadFile(path)
	if err != nil || len(cfg.Sources) != 1 || cfg.Sources[0] != base {
		t.Fatal("original changed after invalid saves")
	}
}
