package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/yc-2018/opensearch-log-mcp/internal/agents"
)

func TestStaticAssetsAndIcons(t *testing.T) {
	app := &application{manager: agents.NewManager()}
	mux := http.NewServeMux()
	app.routes(mux)
	for _, path := range []string{"/", "/app.css", "/app.js", "/icons/codex.svg"} {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, path, nil)
		request.Host = "127.0.0.1:9000"
		app.localOnly(mux).ServeHTTP(recorder, request)
		if recorder.Code != http.StatusOK {
			t.Fatalf("GET %s returned %d", path, recorder.Code)
		}
	}
}

func TestLocalOnlyRejectsRemoteHostAndOrigin(t *testing.T) {
	app := &application{}
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	for _, tc := range []struct {
		host, origin string
		want         int
	}{
		{"example.com:9000", "", http.StatusForbidden},
		{"127.0.0.1:9000", "http://evil.example", http.StatusForbidden},
		{"127.0.0.1:9000", "http://127.0.0.1:9000", http.StatusNoContent},
	} {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		request.Host = tc.host
		request.Header.Set("Origin", tc.origin)
		app.localOnly(next).ServeHTTP(recorder, request)
		if recorder.Code != tc.want {
			t.Fatalf("host=%s origin=%s got=%d want=%d", tc.host, tc.origin, recorder.Code, tc.want)
		}
	}
}

func TestResolveConfigAndRuntime(t *testing.T) {
	base := t.TempDir()
	name := "oslogs-mcp"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	serverDir := filepath.Join(base, "server")
	if err := os.MkdirAll(serverDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(serverDir, name), []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	command, args := resolveRuntime(base)
	if command != filepath.Join(serverDir, name) || len(args) != 0 {
		t.Fatalf("runtime=%q %v", command, args)
	}
}

func TestUpgradePreservesUserFiles(t *testing.T) {
	root := t.TempDir()
	base, dir := filepath.Join(root, "新版"), filepath.Join(root, "已有 安装")
	binary := filepath.Join("server", "oslogs-mcp.exe")
	local := filepath.Join("server", "config.local.json")
	write := func(base, name, content string) {
		path := filepath.Join(base, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{binary, "配置中心.exe", "使用说明.txt", "config.example.json", local} {
		write(base, name, "release")
		write(dir, name, "existing")
	}
	for i := 0; i < 2; i++ {
		if err := installFiles(filepath.Join(base, "配置中心.exe"), dir); err != nil {
			t.Fatal(err)
		}
		for name, want := range map[string]string{binary: "release", "配置中心.exe": "release", local: "existing"} {
			data, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil || string(data) != want {
				t.Fatalf("%s got=%s err=%v", name, data, err)
			}
		}
	}
}
