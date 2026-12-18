package agents

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"unicode/utf8"

	"github.com/tailscale/hujson"
)

var utf8BOM = []byte{0xef, 0xbb, 0xbf}

type agentFile struct {
	path     string
	original []byte
	data     []byte
}

func readAgentFile(path string) (agentFile, error) {
	f := agentFile{path: path}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return f, nil
	}
	if err != nil {
		return f, fmt.Errorf("无法读取配置文件：%w", err)
	}
	if !utf8.Valid(b) {
		return f, errors.New("配置文件不是 UTF-8 编码，未修改原文件")
	}
	f.original = b
	f.data = bytes.TrimPrefix(b, utf8BOM)
	return f, nil
}

func (f agentFile) write(data []byte) error {
	if bytes.Contains(f.original, []byte("\r\n")) {
		data = bytes.ReplaceAll(bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n")), []byte("\n"), []byte("\r\n"))
	}
	if bytes.HasPrefix(f.original, utf8BOM) {
		data = append(utf8BOM, data...)
	}
	if err := os.MkdirAll(filepath.Dir(f.path), 0700); err != nil {
		return fmt.Errorf("创建配置目录失败：%w", err)
	}
	file, err := os.CreateTemp(filepath.Dir(f.path), ".oslogs-*.tmp")
	if err != nil {
		return fmt.Errorf("创建临时配置失败：%w", err)
	}
	tmp := file.Name()
	defer os.Remove(tmp)
	if _, err = file.Write(data); err == nil {
		err = file.Sync()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("写入临时配置失败：%w", err)
	}
	if old, err := os.Lstat(f.path); err == nil {
		if !old.Mode().IsRegular() {
			return errors.New("配置文件不是普通文件，请手动配置")
		}
		if err := os.Chmod(tmp, old.Mode().Perm()); err != nil {
			return err
		}
	}
	// An agent may save its settings while the configuration center is editing.
	latest, err := readAgentFile(f.path)
	if err != nil {
		return err
	}
	if (latest.original == nil) != (f.original == nil) || !bytes.Equal(f.original, latest.original) {
		return errors.New("配置文件已被其他程序修改，请刷新后重试")
	}
	if err := replaceFile(tmp, f.path); err != nil {
		return fmt.Errorf("替换配置文件失败：%w", err)
	}
	return nil
}

// JSONC is used by OpenCode and VS Code. Keep comments and member order, and
// reject ambiguous duplicate names on the path we are going to edit.
func jsonObjectMember(parent *hujson.Object, name string) (*hujson.Object, error) {
	var result *hujson.Object
	for _, m := range parent.Members {
		if m.Name.Value.(hujson.Literal).String() != name {
			continue
		}
		if result != nil {
			return nil, fmt.Errorf("配置中的 %s 键重复", name)
		}
		obj, ok := m.Value.Value.(*hujson.Object)
		if !ok {
			return nil, fmt.Errorf("配置中的 %s 字段必须是对象", name)
		}
		result = obj
	}
	return result, nil
}

func parseAgentJSON(data []byte, section string) (hujson.Value, *hujson.Object, bool, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		data = []byte("{}")
	}
	v, err := hujson.Parse(data)
	if err != nil {
		return v, nil, false, errors.New("配置文件不是有效 JSON 或 JSONC")
	}
	root, ok := v.Value.(*hujson.Object)
	if !ok || section == "" {
		return v, nil, false, errors.New("配置文件顶层必须是对象且需要指定 MCP 配置字段")
	}
	servers, err := jsonObjectMember(root, section)
	if err != nil || servers == nil {
		return v, servers, false, err
	}
	entry, err := jsonObjectMember(servers, ServerName)
	return v, servers, entry != nil, err
}

func jsonHas(path, section string) (bool, error) {
	f, err := readAgentFile(path)
	if err != nil {
		return false, err
	}
	_, _, found, err := parseAgentJSON(f.data, section)
	return found, err
}

func editJSON(path, section string, entry map[string]any, remove bool) error {
	f, err := readAgentFile(path)
	if err != nil {
		return err
	}
	v, servers, found, err := parseAgentJSON(f.data, section)
	if err != nil || found != remove {
		return err
	}
	standard := v.IsStandard()
	pointer := "/" + section + "/" + ServerName
	patch := map[string]any{"op": "add", "path": pointer, "value": entry}
	if remove {
		patch = map[string]any{"op": "remove", "path": pointer}
		if len(servers.Members) == 1 && standard {
			patch["path"] = "/" + section
		}
	} else if servers == nil {
		patch["path"] = "/" + section
		patch["value"] = map[string]any{ServerName: entry}
	}
	op, err := json.Marshal([]any{patch})
	if err != nil {
		return err
	}
	if err = v.Patch(op); err != nil {
		return fmt.Errorf("无法修改 JSON 配置：%w", err)
	}
	var data []byte
	if standard {
		v.Standardize()
		var buf bytes.Buffer
		if err := json.Indent(&buf, bytes.TrimSpace(v.Pack()), "", "  "); err != nil {
			return err
		}
		data = append(buf.Bytes(), '\n')
	} else {
		data = v.Pack()
	}
	if _, _, present, err := parseAgentJSON(data, section); err != nil || present == remove {
		return errors.New("修改后 JSON 配置校验失败，未修改原文件")
	}
	return f.write(data)
}
