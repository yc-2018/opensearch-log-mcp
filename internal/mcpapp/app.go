package mcpapp

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/yc-2018/opensearch-log-mcp/internal/config"
	"github.com/yc-2018/opensearch-log-mcp/internal/logsearch"
)

// Run starts the stdio MCP server or runs one of its diagnostic commands.
func Run(args []string) int {
	flags := flag.NewFlagSet("oslogs-mcp", flag.ContinueOnError)
	path := flags.String("config", "", "specify a configuration file, higher priority than OSB_CONFIG")
	version := flags.Bool("version", false, "print the MCP protocol version")
	mcpVersion := flags.Bool("mcp-version", false, "print the MCP protocol version")
	list := flags.Bool("list-tools", false, "print the MCP tool definitions")
	test := flags.Bool("selftest", false, "test read-only access to the default data source")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 {
		flags.Usage()
		return 2
	}
	if *version || *mcpVersion {
		fmt.Println(logsearch.Version)
		return 0
	}
	if *list {
		if err := writeJSON(os.Stdout, logsearch.ToolDefinitions()); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return 0
	}

	cfg := config.Load(*path, os.Getenv, func(format string, args ...any) {
		fmt.Fprintf(os.Stderr, "[opensearch-logs] "+format+"\n", args...)
	})
	if *test {
		return selftest(cfg)
	}
	if err := logsearch.Serve(os.Stdin, os.Stdout, os.Stderr, cfg); err != nil {
		fmt.Fprintf(os.Stderr, "[opensearch-logs] fatal: %v\n", err)
		return 1
	}
	return 0
}

func writeJSON(w io.Writer, value any) error {
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", " ")
	return encoder.Encode(value)
}

func selftest(cfg config.Config) int {
	source, err := cfg.GetSource("")
	if err != nil {
		fmt.Fprintf(os.Stderr, "selftest: %v\n", err)
		return 1
	}
	fmt.Fprintf(os.Stderr, "[opensearch-logs] selftest: source=%s index=%s\n", source.Name, source.Index)
	if err := logsearch.NewClient(source).TestConnection(); err != nil {
		fmt.Fprintf(os.Stderr, "selftest failed: %v\n", err)
		return 1
	}
	if err := writeJSON(os.Stdout, map[string]any{"ok": true, "source": source.Name}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}
