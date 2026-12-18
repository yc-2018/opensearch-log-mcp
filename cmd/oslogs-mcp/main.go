package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"

	"github.com/yc-2018/opensearch-log-mcp/internal/config"
	"github.com/yc-2018/opensearch-log-mcp/internal/logsearch"
)

func main() { os.Exit(run(os.Args[1:])) }

func run(args []string) int {
	if hasArg(args, "--version") {
		fmt.Println(logsearch.Version)
		return 0
	}
	if hasArg(args, "--list-tools") {
		if err := writeIndented(os.Stdout, logsearch.ToolDefinitions()); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return 0
	}
	cfg := config.Load("", os.Getenv, func(format string, args ...any) { fmt.Fprintf(os.Stderr, "[opensearch-logs] "+format+"\n", args...) })
	if hasArg(args, "--selftest") {
		return selftest(cfg)
	}
	if err := logsearch.Serve(os.Stdin, os.Stdout, os.Stderr, cfg); err != nil {
		fmt.Fprintf(os.Stderr, "[opensearch-logs] fatal: %v\n", err)
		return 1
	}
	return 0
}

func hasArg(args []string, want string) bool {
	for _, arg := range args {
		if arg == want {
			return true
		}
	}
	return false
}

func writeIndented(w *os.File, value any) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", " ")
	return enc.Encode(value)
}

func selftest(cfg config.Config) int {
	source, err := cfg.GetSource("")
	if err != nil {
		fmt.Fprintf(os.Stderr, "selftest: %v\n", err)
		return 1
	}
	fmt.Fprintf(os.Stderr, "[opensearch-logs] selftest: source=%s url=%s index=%s user=%s\n", source.Name, source.URL, source.Index, empty(source.User, "<empty>"))
	result, err := logsearch.RunSearch(logsearch.NewClient(source), source, map[string]any{"query_string": map[string]any{"query": "28020297", "analyze_wildcard": true}}, map[string]any{"from": "now-6h", "size": 2, "sort": "desc"})
	if err != nil {
		fmt.Fprintf(os.Stderr, "selftest failed: %v\n", err)
		return 1
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", " ")
	if err = enc.Encode(map[string]any{"ok": true, "sample": result}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	_, err = os.Stdout.Write(b.Bytes())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}
func empty(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}
