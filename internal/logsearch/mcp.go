package logsearch

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"sync"

	"github.com/yc-2018/opensearch-log-mcp/internal/config"
)

const ServerName = "opensearch-logs"

// Version is set by the release build with -ldflags -X.
var Version = "1.0.2"

type ClientCache struct {
	mu      sync.Mutex
	clients map[config.Source]*Client
}

func NewClientCache() *ClientCache { return &ClientCache{clients: make(map[config.Source]*Client)} }

func (c *ClientCache) Get(source config.Source) *Client {
	c.mu.Lock()
	defer c.mu.Unlock()
	// Different credentials or TLS settings must never share a login cookie.
	client := c.clients[source]
	if client == nil {
		client = NewClient(source)
		c.clients[source] = client
	}
	return client
}

func Dispatch(clients *ClientCache, cfg config.Config, name string, rawArgs map[string]any) (any, error) {
	args := make(map[string]any, len(rawArgs))
	for key, value := range rawArgs {
		args[key] = value
	}
	if name == "list_sources" {
		return cfg.ListSources(), nil
	}
	sourceName := ""
	if v, ok := args["source"]; ok && v != nil {
		sourceName = fmt.Sprint(v)
	}
	source, err := cfg.GetSource(sourceName)
	if err != nil {
		return nil, err
	}
	client := clients.Get(source)
	switch name {
	case "search_logs":
		query, err := querySearchLogs(args)
		if err != nil {
			return nil, err
		}
		return RunSearch(client, source, query, args)
	case "by_request_id":
		setDefault(args, "from", "now-24h")
		setDefault(args, "sort", "asc")
		query, err := queryRequest(args)
		if err != nil {
			return nil, err
		}
		return RunSearch(client, source, query, args)
	case "by_bill_no":
		setDefault(args, "from", "now-72h")
		setDefault(args, "sort", "asc")
		query, err := queryBill(args)
		if err != nil {
			return nil, err
		}
		return RunSearch(client, source, query, args)
	case "by_product_bin":
		setDefault(args, "from", "now-24h")
		query, err := queryProductBin(args)
		if err != nil {
			return nil, err
		}
		return RunSearch(client, source, query, args)
	case "recent_errors":
		return RunSearch(client, source, queryRecent(args), args)
	case "http_5xx_summary":
		return RunHTTP5xx(client, source, args)
	default:
		return nil, fmt.Errorf("unknown tool: %s", name)
	}
}

func setDefault(m map[string]any, key string, value any) {
	if _, ok := m[key]; !ok {
		m[key] = value
	}
}

func Handle(message map[string]any, clients *ClientCache, cfg config.Config) (map[string]any, string) {
	method, _ := message["method"].(string)
	id, hasID := message["id"]
	params, _ := message["params"].(map[string]any)
	if params == nil {
		params = map[string]any{}
	}
	result := func(value any) map[string]any { return map[string]any{"jsonrpc": "2.0", "id": id, "result": value} }
	switch method {
	case "initialize":
		version, ok := params["protocolVersion"].(string)
		if !ok || version == "" {
			version = "2024-11-05"
		}
		if !hasID {
			return nil, ""
		}
		return result(map[string]any{"protocolVersion": version, "capabilities": map[string]any{"tools": map[string]any{"listChanged": false}}, "serverInfo": map[string]any{"name": ServerName, "version": Version}}), ""
	case "notifications/initialized", "initialized", "notifications/cancelled":
		return nil, ""
	case "ping":
		if hasID {
			return result(map[string]any{}), ""
		}
		return nil, ""
	case "tools/list":
		if hasID {
			return result(map[string]any{"tools": ToolDefinitions()}), ""
		}
		return nil, ""
	case "tools/call":
		if !hasID {
			return nil, ""
		}
		name, _ := params["name"].(string)
		args, _ := params["arguments"].(map[string]any)
		if args == nil {
			args = map[string]any{}
		}
		data, err := Dispatch(clients, cfg, name, args)
		if err != nil {
			return result(map[string]any{"content": []any{map[string]any{"type": "text", "text": "ERROR: " + err.Error()}}, "isError": true}), fmt.Sprintf("tool error %s: %s", name, err)
		}
		text, err := marshalJSON(data)
		if err != nil {
			return result(map[string]any{"content": []any{map[string]any{"type": "text", "text": "ERROR: " + err.Error()}}, "isError": true}), fmt.Sprintf("tool result marshal error %s: %s", name, err)
		}
		return result(map[string]any{"content": []any{map[string]any{"type": "text", "text": text}}, "isError": false}), ""
	case "resources/list":
		if hasID {
			return result(map[string]any{"resources": []any{}}), ""
		}
		return nil, ""
	case "prompts/list":
		if hasID {
			return result(map[string]any{"prompts": []any{}}), ""
		}
		return nil, ""
	default:
		if hasID {
			return map[string]any{"jsonrpc": "2.0", "id": id, "error": map[string]any{"code": -32601, "message": "Method not found: " + method}}, ""
		}
		return nil, ""
	}
}

func Serve(input io.Reader, output, errors io.Writer, cfg config.Config) error {
	scanner := bufio.NewScanner(input)
	scanner.Buffer(make([]byte, 64*1024), 16*1024*1024)
	out := bufio.NewWriter(output)
	clients := NewClientCache()
	if src, err := cfg.GetSource(""); err != nil {
		logLine(errors, "ready, but source not fully configured: %v", err)
	} else {
		logLine(errors, "ready (default_source=%s index=%s, enabled_sources=%d)", src.Name, src.Index, len(cfg.EnabledSources()))
	}
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		var msg map[string]any
		if err := decodeObject(line, &msg); err != nil {
			logLine(errors, "bad json: %v", err)
			continue
		}
		response, diagnostic := Handle(msg, clients, cfg)
		if diagnostic != "" {
			logLine(errors, "%s", diagnostic)
		}
		if response == nil {
			continue
		}
		encoded, err := marshalJSON(response)
		if err != nil {
			logLine(errors, "encode response: %v", err)
			continue
		}
		if _, err = out.WriteString(encoded + "\n"); err != nil {
			return err
		}
		if err = out.Flush(); err != nil {
			return err
		}
	}
	return scanner.Err()
}

// Keep large numeric request IDs and numeric log values exact on the wire.
func decodeObject(data []byte, target *map[string]any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if *target == nil || len(bytes.TrimSpace(data[decoder.InputOffset():])) > 0 {
		return fmt.Errorf("expected a single JSON object")
	}
	return nil
}

func marshalJSON(value any) (string, error) {
	var b bytes.Buffer
	encoder := json.NewEncoder(&b)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return "", err
	}
	encoded := b.Bytes()
	if len(encoded) > 0 && encoded[len(encoded)-1] == '\n' {
		encoded = encoded[:len(encoded)-1]
	}
	return string(encoded), nil
}
func logLine(w io.Writer, format string, args ...any) {
	if w == nil {
		return
	}
	fmt.Fprintf(w, "[%s] %s\n", ServerName, fmt.Sprintf(format, args...))
}
