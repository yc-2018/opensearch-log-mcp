package main

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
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
	executable := filepath.Join(base, "配置中心.exe")
	if isMCPInvocation(executable, nil) {
		t.Fatal("double-clicking the unified executable should open the configurator")
	}
	if !isMCPInvocation(executable, []string{"--mcp"}) {
		t.Fatal("the --mcp argument did not start the server")
	}
	legacy := filepath.Join(base, "server", "oslogs-mcp.exe")
	if !isMCPInvocation(legacy, nil) {
		t.Fatal("the legacy Agent executable path should keep working")
	}
	if got := mcpArguments([]string{"--mcp", "--config", "custom.json"}); len(got) != 2 || got[0] != "--config" {
		t.Fatalf("MCP dispatch arguments = %v", got)
	}
}
