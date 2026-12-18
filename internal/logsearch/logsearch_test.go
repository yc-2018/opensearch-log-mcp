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
	if response["id"].(float64) != 1 {
		t.Fatalf("unexpected response: %#v", response)
	}
	if strings.Contains(stdout.String(), "ready") || !strings.Contains(stderr.String(), "ready (") {
		t.Fatalf("stdout/stderr separation failed: %q / %q", stdout.String(), stderr.String())
	}
}
