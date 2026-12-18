package agents

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"

	"github.com/pelletier/go-toml/v2"
	"github.com/pelletier/go-toml/v2/unstable"
)

// Remove the target from the parsed copy to make it easy to compare the
// remaining settings before and after a text edit.
func parseCodex(data []byte) (map[string]any, bool, error) {
	var root map[string]any
	if err := toml.Unmarshal(data, &root); err != nil {
		return nil, false, errors.New("Codex 配置文件不是有效 TOML")
	}
	if root == nil {
		root = map[string]any{}
	}
	raw, ok := root["mcp_servers"]
	if !ok {
		return root, false, nil
	}
	servers, ok := raw.(map[string]any)
	if !ok {
		return nil, false, errors.New("Codex 的 mcp_servers 必须是表")
	}
	entry, found := servers[ServerName]
	if found {
		if _, ok := entry.(map[string]any); !ok {
			return nil, false, errors.New("Codex 的 oslogs 配置必须是表")
		}
		delete(servers, ServerName)
	}
	if len(servers) == 0 {
		delete(root, "mcp_servers")
	}
	return root, found, nil
}

func codexState(path string) (bool, error) {
	f, err := readAgentFile(path)
	if err != nil {
		return false, err
	}
	_, found, err := parseCodex(f.data)
	return found, err
}

// Use expression boundaries from the TOML parser. A line resembling a table
// header can also appear inside a multi-line string or an array.
func removeCodex(data []byte) ([]byte, error) {
	p := unstable.Parser{KeepComments: true}
	p.Reset(data)
	var out bytes.Buffer
	var table []string
	prev, skip := 0, false
	for p.NextExpression() {
		n := p.Expression()
		offset := int(n.Raw.Offset)
		target := false
		if n.Kind != unstable.Comment {
			it := n.Key()
			var key []string
			for it.Next() {
				if len(key) == 0 {
					offset = int(it.Node().Raw.Offset)
				}
				key = append(key, string(it.Node().Data))
			}
			if n.Kind == unstable.KeyValue {
				key = append(table, key...)
			} else {
				table = key
			}
			target = len(key) >= 2 && key[0] == "mcp_servers" && key[1] == ServerName
		}
		start := bytes.LastIndexByte(data[:offset], '\n') + 1
		if !skip {
			out.Write(data[prev:start])
		}
		prev, skip = start, target
	}
	if p.Error() != nil {
		return nil, errors.New("无法解析 Codex 配置")
	}
	if !skip {
		out.Write(data[prev:])
	}
	return out.Bytes(), nil
}

func editCodex(path, command string, args []string, remove bool) error {
	f, err := readAgentFile(path)
	if err != nil {
		return err
	}
	before, found, err := parseCodex(f.data)
	if err != nil || found != remove {
		return err
	}
	var data []byte
	if remove {
		data, err = removeCodex(f.data)
		if err != nil {
			return err
		}
	} else {
		cmd, _ := json.Marshal(command)
		argv, _ := json.Marshal(append([]string{}, args...))
		data = bytes.Clone(f.data)
		if len(data) > 0 {
			if data[len(data)-1] != '\n' {
				data = append(data, '\n')
			}
			data = append(data, '\n')
		}
		data = append(data, "[mcp_servers."+ServerName+"]\ncommand = "...)
		data = append(data, cmd...)
		data = append(data, "\nargs = "...)
		data = append(data, argv...)
		data = append(data, '\n')
	}
	after, present, err := parseCodex(data)
	if err != nil || present == remove || !reflect.DeepEqual(before, after) {
		return errors.New("无法安全修改 Codex 配置，请检查 mcp_servers 是否使用了内联表")
	}
	return f.write(data)
}
