package agents

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func configFixture(t *testing.T, initial string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "agent-config")
	if err := os.WriteFile(path, []byte(initial), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func configContents(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestJSONCCommentsAndEncoding(t *testing.T) {
	initial := "\ufeff{\r\n  // 配置\r\n  \"mcp\": {\r\n    \"fs\": {\"type\":\"local\"}, // 不要删除\r\n  },\r\n}\r\n"
	path := configFixture(t, initial)
	for _, remove := range []bool{false, true} {
		if err := editJSON(path, "mcp", map[string]any{"command": []string{"oslogs.exe"}}, remove); err != nil {
			t.Fatal(err)
		}
		data := configContents(t, path)
		if !strings.HasPrefix(data, "\ufeff") || strings.Contains(strings.ReplaceAll(data, "\r\n", ""), "\n") {
			t.Fatalf("changed encoding: %q", data)
		}
		for _, want := range []string{"// 配置", "\"fs\"", "// 不要删除"} {
			if !strings.Contains(data, want) {
				t.Fatalf("lost %q in %q", want, data)
			}
		}
		if found, err := jsonHas(path, "mcp"); err != nil || found == remove {
			t.Fatalf("remove=%v found=%v err=%v: %s", remove, found, err, data)
		}
	}
}

func TestCodexOnlyChangesMatchingExpressions(t *testing.T) {
	preamble := "description = '''\n[mcp_servers.oslogs]\n# Example\n'''\n"
	keep := "# Keep me\n[projects.\"C:/a.b\"]\ntrust_level = 'trusted'\n"
	path := configFixture(t, preamble+keep)
	if found, err := codexState(path); found || err != nil {
		t.Fatalf("false positive: found=%v err=%v", found, err)
	}
	initial := preamble + "[mcp_servers.'oslogs']\ncommand='oslogs'\nargs=[\n  '[other]',\n  '# not a comment',\n]\n[mcp_servers.\"oslogs\".env]\nTOKEN = 'x'\n" + keep
	path = configFixture(t, initial)
	if err := editCodex(path, "new", nil, false); err != nil {
		t.Fatal(err)
	}
	if data := configContents(t, path); data != initial {
		t.Fatalf("overwrote existing entry: %s", data)
	}
	if err := editCodex(path, "", nil, true); err != nil {
		t.Fatal(err)
	}
	if data := configContents(t, path); data != preamble+keep {
		t.Fatalf("unexpected contents: %s", data)
	}
}

func TestDSHRoundTrip(t *testing.T) {
	for _, input := range []string{"", "[]", "# keep\n- insert:\n    - name: other\n      config:\n        serverName: oslogs\n        cwd: !!js process.cwd()\n"} {
		path := configFixture(t, input)
		if err := editDSH(path, "C:\\例子\\oslogs-mcp.exe", nil, false); err != nil {
			t.Fatal(err)
		}
		if present, err := dshState(path); err != nil || !present {
			t.Fatalf("missing DSH plugin: %v", err)
		}
		data := configContents(t, path)
		if !strings.Contains(data, "args: []") || !strings.Contains(data, "例子") {
			t.Fatalf("bad DSH configuration: %s", data)
		}
		if err := editDSH(path, "changed", nil, false); err != nil {
			t.Fatal(err)
		}
		if data != configContents(t, path) {
			t.Fatal("DSH reinstalled an existing plugin")
		}
		if err := editDSH(path, "", nil, true); err != nil {
			t.Fatal(err)
		}
		if present, err := dshState(path); err != nil || present {
			t.Fatalf("DSH plugin still present: %v", err)
		}
		out := configContents(t, path)
		if strings.Contains(input, "other") {
			for _, want := range []string{"# keep", "name: other", "!!js process.cwd()", "serverName: oslogs"} {
				if !strings.Contains(out, want) {
					t.Fatalf("lost %q in %s", want, out)
				}
			}
		} else if strings.TrimSpace(out) != "[]" {
			t.Fatalf("empty list expected: %s", out)
		}
	}
}

func TestAgentFormatValidation(t *testing.T) {
	for _, format := range []struct {
		name     string
		fixtures []string
		edit     func(string, string, []string, bool) error
	}{
		{"TOML", []string{"[bad", "mcp_servers = []", "mcp_servers={oslogs={command='x'},other={command='y'}}"}, editCodex},
		{"YAML", []string{"- insert: [", "a: 1", "- insert: []\n  insert: []", "[]\n---\n[]"}, editDSH},
		{"JSON", []string{"null", "[]", "{\"mcp\":[]}", "{\"mcp\":{},\"mcp\":{}}", "{\"mcp\":{\"oslogs\":{},\"oslogs\":{}}}"}, func(path, cmd string, _ []string, remove bool) error {
			return editJSON(path, "mcp", map[string]any{"command": cmd}, remove)
		}},
	} {
		t.Run(format.name, func(t *testing.T) {
			for _, input := range append(format.fixtures, "\xff") {
				path := configFixture(t, input)
				for _, remove := range []bool{false, true} {
					err := format.edit(path, "oslogs", nil, remove)
					// Existing inline tables are readable but cannot be removed safely.
					if err == nil && (remove || !strings.Contains(input, "mcp_servers={")) {
						t.Fatalf("expected error for %q", input)
					}
					if configContents(t, path) != input {
						t.Fatalf("config changed: %s", input)
					}
				}
			}
		})
	}
}

func TestDetectConcurrentAgentSave(t *testing.T) {
	path := configFixture(t, "{}")
	f, err := readAgentFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("saved by agent"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := f.write([]byte("{}")); err == nil {
		t.Fatal("expected concurrent edit error")
	}
	if configContents(t, path) != "saved by agent" {
		t.Fatal("lost concurrent change")
	}
}
