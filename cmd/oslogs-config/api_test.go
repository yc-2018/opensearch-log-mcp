package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/yc-2018/opensearch-log-mcp/internal/agents"
	"github.com/yc-2018/opensearch-log-mcp/internal/config"
)

func testApp(t *testing.T) (*application, http.Handler) {
	t.Helper()
	dir := t.TempDir()
	app := &application{token: "test-token", configPath: filepath.Join(dir, "配置.local.json"), command: filepath.Join(dir, "oslogs-mcp.exe"), manager: &agents.Manager{Home: filepath.Join(dir, "home"), AppData: filepath.Join(dir, "roaming")}}
	mux := http.NewServeMux()
	app.routes(mux)
	return app, app.localOnly(mux)
}

func callAPI(t *testing.T, handler http.Handler, path, token string, body any, status int) []byte {
	t.Helper()
	method := http.MethodGet
	var buf bytes.Buffer
	if body != nil {
		method = http.MethodPost
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, "http://127.0.0.1:8000/api/"+path, &buf)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != status {
		t.Fatalf("%s: HTTP %d, expected %d: %s", path, res.Code, status, res.Body.String())
	}
	return res.Body.Bytes()
}

func TestAPIDraftAndSavedPassword(t *testing.T) {
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/auth/login":
			var login map[string]string
			if json.NewDecoder(r.Body).Decode(&login) != nil || login["username"] != "test-user" || login["password"] != "test-password" {
				t.Error("wrong login data")
				w.WriteHeader(401)
			}
		case "/api/console/proxy":
			var payload map[string]any
			if json.NewDecoder(r.Body).Decode(&payload) != nil || payload["size"] != float64(0) {
				t.Error("connection test should not fetch logs")
			}
			_, _ = w.Write([]byte(`{"hits":{"hits":[]}}`))
		default:
			t.Error("unexpected endpoint")
			w.WriteHeader(404)
		}
	}))
	defer mock.Close()
	a, h := testApp(t)
	for _, token := range []string{"", "wrong"} {
		callAPI(t, h, "bootstrap", token, nil, 403)
	}
	callAPI(t, h, "config/save", "", draft{}, 403)
	data := callAPI(t, h, "bootstrap", a.token, nil, 200)
	if !bytes.Contains(data, []byte(`"saved":false`)) || fileExists(a.configPath) {
		t.Fatal("new installation must start with an unsaved draft")
	}
	src := config.DefaultSource()
	src.User, src.Password, src.URL = "test-user", "test-password", mock.URL
	if err := config.Save(a.configPath, config.Config{Sources: []config.Source{src}}); err != nil {
		t.Fatal(err)
	}
	data = callAPI(t, h, "bootstrap", a.token, nil, 200)
	var d draft
	if err := json.Unmarshal(data, &d); err != nil || len(d.Keep) != 1 || d.Keep[0] == nil || *d.Keep[0] != 0 || bytes.Contains(data, []byte(src.Password)) {
		t.Fatal("the saved password must remain on the server")
	}
	s := &d.Config.Sources[0]
	s.URL = "https://changed.invalid"
	callAPI(t, h, "config/test", a.token, d, 400)
	s.URL = src.URL
	s.User = "another-user"
	callAPI(t, h, "config/save", a.token, d, 400)
	s.User = src.User
	s.Name = "新的名称"
	callAPI(t, h, "config/test", a.token, d, 200)
	saved := callAPI(t, h, "config/save", a.token, d, 200)
	if bytes.Contains(saved, []byte(src.Password)) {
		t.Fatal("password sent to client")
	}
	callAPI(t, h, "config/save", a.token, d, 400)
	cfg, err := config.ReadFile(a.configPath)
	if err != nil || cfg.Sources[0].Name != s.Name || cfg.Sources[0].Password != src.Password {
		t.Fatal("renaming source lost its saved password")
	}
	if err = json.Unmarshal(saved, &d); err != nil {
		t.Fatal(err)
	}
	d.Keep[0] = nil
	callAPI(t, h, "config/save", a.token, d, 200)
	cfg, err = config.ReadFile(a.configPath)
	if err != nil || cfg.Sources[0].Password != "" {
		t.Fatal("explicit password removal failed")
	}
}

func TestInvalidConfigurationIsPreserved(t *testing.T) {
	a, h := testApp(t)
	original := []byte(`{"sources":[`)
	if err := os.WriteFile(a.configPath, original, 0600); err != nil {
		t.Fatal(err)
	}
	callAPI(t, h, "bootstrap", a.token, nil, 400)
	callAPI(t, h, "config/save", a.token, draft{}, 400)
	data, err := os.ReadFile(a.configPath)
	if err != nil || !bytes.Equal(data, original) {
		t.Fatal("invalid user file was modified")
	}
}
