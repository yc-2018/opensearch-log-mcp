package agents

import (
	"encoding/json"
	"slices"

	"github.com/pelletier/go-toml/v2"
	"github.com/tailscale/hujson"
)

// Distinguish a working registration from an earlier source checkout or an
// unrelated entry named oslogs. Do not send command lines or env to the UI.
type launch struct {
	Command string   `json:"command" toml:"command" yaml:"command"`
	Args    []string `json:"args" toml:"args" yaml:"args"`
}

func (d definition) matches(path, command string, args []string) bool {
	if d.format == "dsh" {
		for _, file := range dshFiles(d.detect) {
			f, err := readAgentFile(file)
			if err != nil {
				return false
			}
			root, err := parseDSH(f.data)
			if err != nil {
				return false
			}
			i, j := findDSH(root)
			if i < 0 {
				return false
			}
			item := yamlField(root.Content[i], "insert").Content[j]
			var entry launch
			if yamlField(item, "config").Decode(&entry) != nil || entry.Command != command || !slices.Equal(entry.Args, args) {
				return false
			}
		}
		return true
	}
	f, err := readAgentFile(path)
	if err != nil {
		return false
	}
	var entry launch
	if d.format == "toml" {
		var doc struct {
			Servers map[string]launch `toml:"mcp_servers"`
		}
		if toml.Unmarshal(f.data, &doc) != nil {
			return false
		}
		entry = doc.Servers[ServerName]
	} else {
		doc, err := hujson.Standardize(f.data)
		if err != nil {
			return false
		}
		var root map[string]json.RawMessage
		var servers map[string]json.RawMessage
		if json.Unmarshal(doc, &root) != nil || json.Unmarshal(root[d.section()], &servers) != nil {
			return false
		}
		if d.format == "opencode" {
			var local struct{ Command []string }
			return json.Unmarshal(servers[ServerName], &local) == nil && slices.Equal(local.Command, append([]string{command}, args...))
		}
		if json.Unmarshal(servers[ServerName], &entry) != nil {
			return false
		}
	}
	return entry.Command == command && slices.Equal(entry.Args, args)
}
