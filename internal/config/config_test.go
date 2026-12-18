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
