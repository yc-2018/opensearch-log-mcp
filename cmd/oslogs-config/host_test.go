package main

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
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
	if got := resolveConfigPath(base); !strings.HasSuffix(got, "config.local.json") {
		t.Fatalf("config path=%q", got)
	}
	if !fs.ValidPath("ui/web/index.html") {
		t.Fatal("asset path should be valid")
	}
	serverDir := filepath.Join(base, "server")
	if err := os.MkdirAll(serverDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(serverDir, "oslogs-mcp.exe"), []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	command, args := resolveRuntime(base)
	if command != filepath.Join(serverDir, "oslogs-mcp.exe") || len(args) != 0 {
		t.Fatalf("runtime=%q %v", command, args)
	}
}
