package agents

import (
	"bytes"
	"errors"
	"io"

	"go.yaml.in/yaml/v3"
)

const dshPlugin = "@deepseek-ai/dsh-mcp-client"

func parseDSH(data []byte) (*yaml.Node, error) {
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	var doc yaml.Node
	err := decoder.Decode(&doc)
	if err == io.EOF {
		root := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		// Keep a file that has only user comments.
		root.HeadComment = string(bytes.TrimSpace(data))
		return root, nil
	}
	if err != nil || len(doc.Content) != 1 || doc.Content[0].Kind != yaml.SequenceNode {
		return nil, errors.New("DSH 配置必须是有效的 YAML 列表")
	}
	if decoder.Decode(new(yaml.Node)) != io.EOF {
		return nil, errors.New("DSH 配置只能包含一个 YAML 文档")
	}
	root := doc.Content[0]
	if err := checkDSHKeys(root); err != nil {
		return nil, err
	}
	return root, nil
}

func checkDSHKeys(n *yaml.Node) error {
	if n.Kind == yaml.MappingNode {
		seen := map[string]bool{}
		for i := 0; i < len(n.Content); i += 2 {
			k := n.Content[i]
			if k.Kind != yaml.ScalarNode || seen[k.Value] {
				return errors.New("DSH 配置包含重复或无效的字段名")
			}
			seen[k.Value] = true
		}
	}
	for _, child := range n.Content {
		if err := checkDSHKeys(child); err != nil {
			return err
		}
	}
	return nil
}

func yamlField(n *yaml.Node, key string) *yaml.Node {
	if n != nil && n.Kind == yaml.MappingNode {
		for i := 0; i < len(n.Content); i += 2 {
			if n.Content[i].Value == key {
				return n.Content[i+1]
			}
		}
	}
	return nil
}

func dshTarget(item *yaml.Node) bool {
	server := yamlField(yamlField(item, "config"), "serverName")
	if server == nil || server.Value != ServerName {
		return false
	}
	plugin, id := yamlField(item, "name"), yamlField(item, "id")
	if plugin != nil {
		return plugin.Value == dshPlugin
	}
	return id != nil && id.Value == "mcp-"+ServerName
}

// Only inspect plugins added by top-level insert operations. Other patches
// can mention the same server name as a selector or arbitrary metadata.
func findDSH(root *yaml.Node) (int, int) {
	for i, patch := range root.Content {
		items := yamlField(patch, "insert")
		if items == nil || items.Kind != yaml.SequenceNode {
			continue
		}
		for j, item := range items.Content {
			if dshTarget(item) {
				return i, j
			}
		}
	}
	return -1, -1
}

func dshState(path string) (bool, error) {
	f, err := readAgentFile(path)
	if err != nil {
		return false, err
	}
	root, err := parseDSH(f.data)
	if err != nil {
		return false, err
	}
	i, _ := findDSH(root)
	return i >= 0, nil
}

func updateDSH(data []byte, command string, args []string, remove bool) ([]byte, error) {
	root, err := parseDSH(data)
	if err != nil {
		return nil, err
	}
	i, j := findDSH(root)
	if (i >= 0) != remove {
		return nil, nil
	}
	if remove {
		for i >= 0 {
			patch := root.Content[i]
			list := yamlField(patch, "insert")
			list.Content = append(list.Content[:j], list.Content[j+1:]...)
			if len(list.Content) == 0 && len(patch.Content) == 2 {
				root.Content = append(root.Content[:i], root.Content[i+1:]...)
			}
			i, j = findDSH(root)
		}
	} else {
		var patch yaml.Node
		entry := map[string]any{
			"id": "mcp-" + ServerName, "name": dshPlugin,
			"config": map[string]any{
				"serverName": ServerName, "transport": "stdio", "command": command, "args": append([]string{}, args...),
			},
		}
		if err := patch.Encode(map[string]any{"insert": []any{entry}}); err != nil {
			return nil, err
		}
		root.Content = append(root.Content, &patch)
		root.Style &^= yaml.FlowStyle
	}
	out, err := yaml.Marshal(root)
	if err != nil {
		return nil, err
	}
	check, err := parseDSH(out)
	if err != nil {
		return nil, err
	}
	if pos, _ := findDSH(check); (pos >= 0) == remove {
		return nil, errors.New("DSH 修改后校验失败，未修改原文件")
	}
	return out, nil
}

func editDSH(path, command string, args []string, remove bool) error {
	f, err := readAgentFile(path)
	if err != nil {
		return err
	}
	out, err := updateDSH(f.data, command, args, remove)
	if err != nil || out == nil {
		return err
	}
	return f.write(out)
}
