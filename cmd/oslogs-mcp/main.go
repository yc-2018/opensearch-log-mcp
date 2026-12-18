package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/yc-2018/opensearch-log-mcp/internal/config"
	"github.com/yc-2018/opensearch-log-mcp/internal/logsearch"
)

func main() { os.Exit(run(os.Args[1:])) }

func run(args []string) int {
	flags := flag.NewFlagSet("oslogs-mcp", flag.ContinueOnError)
	path := flags.String("config", "", "指定配置文件路径，优先于 OSB_CONFIG")
	version := flags.Bool("version", false, "打印版本并退出")
	list := flags.Bool("list-tools", false, "打印 MCP 工具定义并退出")
	test := flags.Bool("selftest", false, "使用默认数据源执行一次只读查询")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if flags.NArg() > 0 {
		flags.Usage()
		return 2
	}
	if *version {
		fmt.Println(logsearch.Version)
		return 0
	}
	if *list {
		if err := writeIndented(os.Stdout, logsearch.ToolDefinitions()); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return 0
	}
	cfg := config.Load(*path, os.Getenv, func(format string, args ...any) { fmt.Fprintf(os.Stderr, "[opensearch-logs] "+format+"\n", args...) })
	if *test {
		return selftest(cfg)
	}
	if err := logsearch.Serve(os.Stdin, os.Stdout, os.Stderr, cfg); err != nil {
		fmt.Fprintf(os.Stderr, "[opensearch-logs] fatal: %v\n", err)
		return 1
	}
	return 0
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
	fmt.Fprintf(os.Stderr, "[opensearch-logs] selftest: source=%s index=%s\n", source.Name, source.Index)
	err = logsearch.NewClient(source).TestConnection()
	if err != nil {
		fmt.Fprintf(os.Stderr, "selftest failed: %v\n", err)
		return 1
	}
	if err = writeIndented(os.Stdout, map[string]any{"ok": true, "source": source.Name}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}
