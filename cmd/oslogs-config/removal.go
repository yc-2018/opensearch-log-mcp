package main

import (
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const removeQuitDelay = 1800 * time.Millisecond

// mcpDataRoots lists the locations owned by oslogs. Removing these removes
// all saved sources and credentials, the installed MCP service, its backups
// and the embedded browser profile. The configurator executable itself is
// intentionally not part of this list.
func mcpDataRoots() []string {
	var roots []string
	if runtime.GOOS == "windows" {
		if local := os.Getenv("LOCALAPPDATA"); filepath.IsAbs(local) {
			roots = append(roots,
				filepath.Join(local, "opensearch-log-mcp"),
				filepath.Join(filepath.Dir(local), "LocalLow", "opensearch-log-mcp"),
			)
		} else if home, err := os.UserHomeDir(); err == nil && filepath.IsAbs(home) {
			roots = append(roots,
				filepath.Join(home, "AppData", "Local", "opensearch-log-mcp"),
				filepath.Join(home, "AppData", "LocalLow", "opensearch-log-mcp"),
			)
		}
	}
	if exe, err := os.Executable(); err == nil {
		// Older portable builds kept the config beside the executable.
		roots = append(roots, filepath.Join(filepath.Dir(exe), "config.local.json"))
	}
	return roots
}

func (a *application) addCleanupAfterExit(paths ...string) {
	a.cleanupMu.Lock()
	defer a.cleanupMu.Unlock()
	for _, path := range paths {
		if path != "" {
			a.cleanupAfterExit = append(a.cleanupAfterExit, path)
		}
	}
}

func (a *application) takeCleanupAfterExit() []string {
	a.cleanupMu.Lock()
	defer a.cleanupMu.Unlock()
	paths := append([]string(nil), a.cleanupAfterExit...)
	a.cleanupAfterExit = nil
	return paths
}

// removeAll is the destructive action behind the two confirmations in the
// configurator. Agent config edits happen first; local data is only removed
// after every detected oslogs entry was removed successfully.
func (a *application) removeAll(r *http.Request) (response, error) {
	var req struct{ Project string }
	if err := body(r, &req); err != nil {
		return nil, err
	}
	project := strings.TrimSpace(req.Project)
	if project != "" && !filepath.IsAbs(project) {
		return nil, errors.New("项目目录无效")
	}
	items, err := a.manager.Scan(project, "", nil)
	if err != nil {
		return nil, err
	}
	var removed []string
	var failures []string
	for _, agent := range items {
		if agent.GlobalInstalled {
			if err := a.manager.Uninstall(agent.ID, "global", ""); err != nil {
				failures = append(failures, fmt.Sprintf("%s（全局）：%v", agent.Name, err))
			} else {
				removed = append(removed, agent.Name+"（全局）")
			}
		}
		if project != "" && agent.ProjectInstalled {
			if err := a.manager.Uninstall(agent.ID, "project", project); err != nil {
				failures = append(failures, fmt.Sprintf("%s（当前项目）：%v", agent.Name, err))
			} else {
				removed = append(removed, agent.Name+"（当前项目）")
			}
		}
	}
	if len(failures) > 0 {
		return nil, fmt.Errorf("以下 Agent 配置未能移除，已停止清除本机数据：%s", strings.Join(failures, "；"))
	}
	if a.configPath != "" {
		if err := os.Remove(a.configPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("删除 MCP 配置文件失败：%w", err)
		}
	}
	a.addCleanupAfterExit(a.dataRoots...)
	// Let the success state paint before closing the window. The main loop
	// removes the remaining files (including the WebView2 profile) after the
	// window and its browser child processes have exited.
	if a.quit != nil {
		time.AfterFunc(removeQuitDelay, a.quit)
	}
	return response{"removed_agents": removed}, nil
}

// removeAfterExit removes what cannot be removed while the window is open.
// WebView2 keeps profile files locked until its process exits, so retry for a
// short while after the message loop returns.
func removeAfterExit(paths []string, timeout time.Duration) error {
	var failures []string
	seen := make(map[string]bool)
	for _, path := range paths {
		path = filepath.Clean(path)
		if path == "" || path == "." {
			continue
		}
		key := strings.ToLower(path)
		if seen[key] {
			continue
		}
		seen[key] = true
		if err := removePathWithRetry(path, timeout); err != nil {
			failures = append(failures, fmt.Sprintf("%s：%v", path, err))
		}
	}
	if len(failures) > 0 {
		return errors.New(strings.Join(failures, "；"))
	}
	return nil
}

func removePathWithRetry(path string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		err := os.RemoveAll(path)
		if err == nil {
			return nil
		}
		if _, statErr := os.Lstat(path); errors.Is(statErr, os.ErrNotExist) {
			return nil
		}
		_ = clearReadOnly(path)
		if time.Now().After(deadline) {
			return err
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func clearReadOnly(root string) error {
	return filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err == nil {
			_ = os.Chmod(path, 0o666)
		}
		return nil
	})
}
