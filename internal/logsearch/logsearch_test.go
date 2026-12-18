package logsearch

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/yc-2018/opensearch-log-mcp/internal/config"
)

func TestParseBoundCalendarDaysAndOffsets(t *testing.T) {
	loc := time.FixedZone("UTC+8", 8*60*60)
	now := time.Date(2026, 12, 19, 2, 30, 0, 0, time.UTC)
	tests := []struct {
		name, input, want string
		end               bool
	}{
		{"today local start", "today", "2026-12-18T16:00:00Z", false},
		{"today local end", "today", "2026-12-19T16:00:00Z", true},
		{"yesterday end", "yesterday", "2026-12-18T16:00:00Z", true},
		{"relative", "now-3h", "2026-12-18T23:30:00Z", false},
		{"date end", "2026-12-18", "2026-12-18T16:00:00Z", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseBound(tt.input, 3, tt.end, now, loc)
			if err != nil || got != tt.want {
				t.Fatalf("ParseBound(%q) = %q, %v, want %q", tt.input, got, err, tt.want)
			}
		})
	}
}

func TestShapeTruncatesUnicodeAndRetainsNonStringMessage(t *testing.T) {
	response := map[string]any{"hits": map[string]any{"total": map[string]any{"value": 2}, "hits": []any{
		map[string]any{"_source": map[string]any{"message": "错误消息长"}},
		map[string]any{"_source": map[string]any{"message": 42}},
	}}}
	got := Shape(response, "logs-*", 2)
	hits := got["hits"].([]map[string]any)
	if hits[0]["message"] != "错误 ...[truncated 3 chars]" {
		t.Fatalf("unexpected truncation: %#v", hits[0]["message"])
	}
	if hits[1]["message"] != 42 {
		t.Fatalf("non-string message changed: %#v", hits[1]["message"])
	}
	if got["note"] != nil {
		t.Fatalf("unexpected partial result note for non numeric JSON total: %#v", got["note"])
	}
}

func TestClientLogsInAndReauthenticatesOnce(t *testing.T) {
	loginCount, searchCount := 0, 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/auth/login":
			loginCount++
			cookie := fmt.Sprintf("sid-%d", loginCount)
			http.SetCookie(w, &http.Cookie{Name: "sid", Value: cookie, Path: "/"})
			w.WriteHeader(http.StatusOK)
		case "/api/console/proxy":
			searchCount++
			if searchCount == 1 && loginCount == 1 {
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte("expired"))
				return
			}
			cookie, err := r.Cookie("sid")
			if err != nil || cookie.Value != "sid-2" {
				t.Errorf("wrong refreshed cookie: %v", err)
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"hits":{"total":{"value":0},"hits":[]}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client := NewClient(config.Source{URL: server.URL, User: "reader", Password: "secret", Timeout: 5, VerifyTLS: true})
	_, err := client.Search("logs-*", map[string]any{"size": 1})
	if err != nil {
		t.Fatal(err)
	}
	if loginCount != 2 || searchCount != 2 {
		t.Fatalf("login/search counts = %d/%d", loginCount, searchCount)
	}
}

func TestServerPreservesRequestIDInteger(t *testing.T) {
	body := []byte(`{"jsonrpc":"2.0","id":9007199254740993,"method":"ping"}`)
	var message map[string]any
	if err := decodeObject(body, &message); err != nil {
		t.Fatal(err)
	}
	if message["id"].(json.Number).String() != "9007199254740993" {
		t.Fatalf("request id lost precision: %#v", message["id"])
	}
	response, _ := Handle(message, NewClientCache(), config.Config{})
	encoded, err := marshalJSON(response)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(encoded, `"id":9007199254740993`) {
		t.Fatalf("response lost exact id: %s", encoded)
	}
}

func TestDisplayTextCountsUnicodeCharacters(t *testing.T) {
	got := Shape(map[string]any{"hits": map[string]any{
		"total": map[string]any{"value": json.Number("1")},
		"hits":  []any{map[string]any{"_source": map[string]any{"message": "🪷中文"}}},
	}}, "logs-*", 1)
	hits := got["hits"].([]map[string]any)
	if hits[0]["message"] != "🪷 ...[truncated 2 chars]" {
		t.Fatalf("truncation didn't count runes: %#v", hits[0]["message"])
	}
}

func TestHTTP5xxSummaryStableTopCounts(t *testing.T) {
	response := map[string]any{"hits": map[string]any{
		"total": json.Number("8"),
		"hits": []any{
			testHTTP500("URL=/alpha", "alpha"),
			testHTTP500("URL=/beta", "beta"),
			testHTTP500("URL=/gamma", "gamma"),
			testHTTP500("URL=/gamma", "gamma"),
			testHTTP500("URL=/alpha", "alpha"),
			testHTTP500("URL=/delta", "delta"),
			testHTTP500("URL=/beta", "beta"),
			testHTTP500("URL=/epsilon", "epsilon"),
		},
	}}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/auth/login" {
			w.WriteHeader(http.StatusOK)
			return
		}
		if r.URL.Path != "/api/console/proxy" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(response)
	}))
	defer s.Close()
	src := config.Source{Name: "logs", URL: s.URL, User: "u", Password: "p", Index: "logs-*", DefaultWindow: "3h", Timeout: 2, VerifyTLS: true}
	result, err := RunHTTP5xx(NewClient(src), src, map[string]any{"from": "now-1h"})
	if err != nil {
		t.Fatal(err)
	}
	assertCounts := func(key string, want []string) {
		t.Helper()
		items := result[key].([]map[string]any)
		got := make([]string, 0, len(items))
		for _, item := range items {
			got = append(got, item[keyField(key)].(string))
		}
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("%s=%v want=%v", key, got, want)
		}
	}
	assertCounts("top_urls", []string{"/alpha", "/beta", "/gamma", "/delta", "/epsilon"})
	assertCounts("top_apps", []string{"alpha", "beta", "gamma", "delta", "epsilon"})
	if fmt.Sprint(result["total_5xx"]) != "8" || result["sampled"] != 8 || result["note"] != nil {
		t.Fatalf("summary metadata differs: %#v", result)
	}
}

func testHTTP500(message, app string) any {
	return map[string]any{"_source": map[string]any{"message": message, "appname": app, "@timestamp": "2026-12-19T00:00:00Z"}}
}

func keyField(key string) string {
	if key == "top_apps" {
		return "app"
	}
	return "url"
}

func TestMCPToolsAndNotifications(t *testing.T) {
	definitions := ToolDefinitions()
	if len(definitions) != 7 {
		t.Fatalf("got %d tool definitions", len(definitions))
	}
	for _, tool := range definitions {
		if tool["name"] == "list_sources" {
			props := tool["inputSchema"].(map[string]any)["properties"].(map[string]any)
			if len(props) != 0 {
				t.Fatalf("list_sources has unexpected properties: %#v", props)
			}
		}
	}
	cfg := config.Config{Sources: []config.Source{config.DefaultSource()}}
	response, _ := Handle(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]any{"protocolVersion": "2025-03-26"}}, NewClientCache(), cfg)
	if response["result"].(map[string]any)["protocolVersion"] != "2025-03-26" {
		t.Fatalf("initialize response: %#v", response)
	}
	response, _ = Handle(map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"}, NewClientCache(), cfg)
	if response != nil {
		t.Fatalf("notification received a response: %#v", response)
	}
}

func TestServeUsesOnlyStdoutForProtocol(t *testing.T) {
	cfg := config.Config{Sources: []config.Source{config.DefaultSource()}}
	var stdout, stderr strings.Builder
	input := "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"ping\"}\n"
	if err := Serve(strings.NewReader(input), &stdout, &stderr, cfg); err != nil {
		t.Fatal(err)
	}
	var response map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(stdout.String())), &response); err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(response["id"]) != "1" {
		t.Fatalf("unexpected response: %#v", response)
	}
	if strings.Contains(stdout.String(), "ready") || !strings.Contains(stderr.String(), "ready (") {
		t.Fatalf("stdout/stderr separation failed: %q / %q", stdout.String(), stderr.String())
	}
}

func TestReadOnlyDispatchAndSessionIsolation(t *testing.T) {
	var loginCount, searchCount int
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.Header.Get("osd-xsrf") != "true" {
			t.Error("unexpected request")
		}
		switch r.URL.Path {
		case "/auth/login":
			loginCount++
			http.SetCookie(w, &http.Cookie{Name: "session", Value: "test", Path: "/"})
			_, _ = w.Write([]byte("{}"))
		case "/api/console/proxy":
			searchCount++
			if r.URL.Query().Get("path") != "logs-*/_search" || r.URL.Query().Get("method") != "POST" {
				t.Error("expected search on configured index")
			}
			if _, err := r.Cookie("session"); err != nil {
				t.Error("missing session cookie")
			}
			var dsl map[string]any
			if err := json.NewDecoder(r.Body).Decode(&dsl); err != nil || dsl["query"] == nil {
				t.Error("missing query")
			}
			_, _ = w.Write([]byte(`{"hits":{"total":{"value":1},"hits":[{"_source":{"message":"中文测试","mdc_rqid":"ABC"}}]}}`))
		default:
			t.Error("unexpected request path")
		}
	}))
	defer mock.Close()
	a := config.DefaultSource()
	a.User, a.Password, a.Index, a.URL = "reader-a", "test", "logs-*", mock.URL
	b := a
	b.Name, b.User = "other", "reader-b"
	cfg := config.Config{DefaultSource: a.Name, Sources: []config.Source{a, b}}
	clients := NewClientCache()
	for _, tc := range []struct {
		name string
		args map[string]any
	}{
		{"search_logs", map[string]any{"query": "*"}},
		{"by_request_id", map[string]any{"request_id": "ABC"}},
		{"by_bill_no", map[string]any{"bill_no": "A123"}},
		{"by_product_bin", map[string]any{"bin_code": "001"}},
		{"recent_errors", map[string]any{"min_level": "WARN"}},
		{"http_5xx_summary", map[string]any{"source": "other"}},
	} {
		if _, err := Dispatch(clients, cfg, tc.name, tc.args); err != nil {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
	if _, err := Dispatch(clients, cfg, "search_logs", map[string]any{"query": "*", "index_pattern": "../bad"}); err == nil {
		t.Error("accepted invalid index")
	}
	if loginCount != 2 || searchCount != 6 {
		t.Errorf("logins %d, searches %d", loginCount, searchCount)
	}
}

func TestErrorsDoNotEchoLoginResponse(t *testing.T) {
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(401)
		_, _ = w.Write([]byte("private-data"))
	}))
	defer mock.Close()
	s := config.DefaultSource()
	s.User, s.Password, s.URL = "test", "private-data", mock.URL
	_, err := NewClient(s).Search("logs-*", nil)
	if err == nil || strings.Contains(err.Error(), s.Password) {
		t.Fatalf("unsafe login error: %v", err)
	}
}
