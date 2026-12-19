package main

import (
	"os"

	"github.com/yc-2018/opensearch-log-mcp/internal/mcpapp"
)

func main() {
	os.Exit(mcpapp.Run(os.Args[1:]))
}
