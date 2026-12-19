package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/yc-2018/opensearch-log-mcp/internal/logsearch"
)

// serverFileName is the name the MCP service keeps inside the install
// directory. The unified executable is copied under this name so an Agent
// can start it without knowing about the configurator.
const serverFileName = "oslogs-mcp.exe"

// prepareMCPRuntime keeps the installed MCP service in step with the
// executable the user launched. The service is replaced only when its
// version actually changed, so a configurator-only update leaves the
// running service untouched. A service that is still in use is updated on
// the next launch instead of interrupting the running Agent.
func prepareMCPRuntime(exe string, portable bool) (string, []string, error, error) {
	if portable || runtime.GOOS != "windows" {
		return exe, []string{"--mcp"}, nil, nil
	}
	local := os.Getenv("LOCALAPPDATA")
	if !filepath.IsAbs(local) {
		return "", nil, nil, fmt.Errorf("无法定位本机应用数据目录")
	}
	dir := filepath.Join(local, "opensearch-log-mcp")
	target := filepath.Join(dir, "server", serverFileName)
	// The installed service is a copy of a downloaded program, so it can
	// still carry the mark that makes SmartScreen ask about it.
	clearDownloadMarkQuietly(target)
	if sameWindowsPath(exe, target) {
		warning := applyPendingUpdate(dir)
		return target, nil, warning, nil
	}
	sourceVersion, err := queryMCPVersion(exe)
	if err != nil {
		return "", nil, nil, fmt.Errorf("无法读取发行包内 MCP 版本：%w", err)
	}
	installedVersion, installErr := queryMCPVersion(target)
	if installErr == nil && !newerVersion(sourceVersion, installedVersion) {
		// The installed service is the same or a newer build, so it keeps
		// running and the release copy is not installed again.
		return target, nil, applyPendingUpdate(dir), nil
	}
	if err := stageInstallPowerShell(exe, target); err != nil {
		warning := fmt.Errorf("MCP 更新未完成，配置中心将继续使用已安装的服务：%w", cleanInstallError(err))
		if fileExists(target) {
			return target, nil, warning, nil
		}
		return exe, []string{"--mcp"}, warning, nil
	}
	// The copy keeps the mark of the download, so drop it before the file
	// takes the place of the installed service.
	clearDownloadMarkQuietly(target + ".pending")
	if warning := applyPendingUpdate(dir); warning != nil {
		if fileExists(target) {
			return target, nil, warning, nil
		}
		return exe, []string{"--mcp"}, warning, nil
	}
	return target, nil, nil, nil
}

// runtimeInstallDirectory is the folder that holds the single instance
// state. A portable copy keeps that state next to the executable instead of
// inside the user profile.
func runtimeInstallDirectory(executable string, portable bool) string {
	if portable {
		return filepath.Dir(executable)
	}
	if runtime.GOOS == "windows" {
		if local := os.Getenv("LOCALAPPDATA"); filepath.IsAbs(local) {
			return filepath.Join(local, "opensearch-log-mcp")
		}
	}
	return filepath.Dir(executable)
}

func sameWindowsPath(first, second string) bool {
	return strings.EqualFold(filepath.Clean(first), filepath.Clean(second))
}

// queryMCPVersion reads the MCP version of an executable. The unified
// executable reports it through --mcp-version; older service builds only
// understand --version.
func queryMCPVersion(executable string) (string, error) {
	attempts := [][]string{{"--mcp-version"}}
	if strings.EqualFold(filepath.Base(executable), serverFileName) {
		attempts = append(attempts, []string{"--version"})
	}
	for _, args := range attempts {
		command := exec.Command(executable, args...)
		output, err := command.Output()
		if err == nil {
			version := strings.TrimSpace(string(output))
			if version != "" {
				return version, nil
			}
		}
	}
	return "", fmt.Errorf("无法启动 %s", executable)
}

// newerVersion reports whether candidate is a newer build than current.
// Versions that cannot be compared are treated as different builds.
func newerVersion(candidate, current string) bool {
	if candidate == current {
		return false
	}
	left, leftOK := versionParts(candidate)
	right, rightOK := versionParts(current)
	if !leftOK || !rightOK {
		return true
	}
	for index := 0; index < len(left) || index < len(right); index++ {
		a, b := 0, 0
		if index < len(left) {
			a = left[index]
		}
		if index < len(right) {
			b = right[index]
		}
		if a != b {
			return a > b
		}
	}
	return false
}

func versionParts(version string) ([]int, bool) {
	fields := strings.Split(strings.TrimSpace(version), ".")
	parts := make([]int, 0, len(fields))
	for _, field := range fields {
		number, err := strconv.Atoi(strings.TrimSpace(field))
		if err != nil {
			return nil, false
		}
		parts = append(parts, number)
	}
	return parts, len(parts) > 0
}

func cleanInstallError(err error) error {
	message := err.Error()
	if strings.Contains(message, "CLIXML") || strings.Contains(message, "Access is denied") || strings.Contains(message, "访问被拒绝") {
		return errors.New("Windows 阻止了更新文件写入。关闭使用 oslogs 的 Agent 后，可再次运行新版本")
	}
	return err
}

// Run after the old MCP process exits. Windows can then replace the binary
// without interrupting active Codex requests.
func applyPendingUpdate(base string) error {
	pending := filepath.Join(base, "server", serverFileName+".pending")
	if !fileExists(pending) {
		// A leftover marker without a pending file means an earlier update
		// was already installed.
		_ = os.Remove(pending + ".version")
		return nil
	}
	marker := pending + ".version"
	version, err := os.ReadFile(marker)
	if err != nil || strings.TrimSpace(string(version)) != logsearch.Version {
		_ = os.Remove(pending)
		_ = os.Remove(marker)
		return nil
	}
	target := filepath.Join(base, "server", serverFileName)
	if err := replacePendingFile(pending, target); err != nil {
		return fmt.Errorf("新版 oslogs 已暂存。当前 Agent 仍在使用旧服务，本次配置中心将继续使用旧版本。退出 Codex 等使用 oslogs 的 Agent 后，再次打开配置中心即可完成更新。原因：%w", err)
	}
	if err := os.Remove(filepath.Join(base, "server", serverFileName+".pending.version")); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("新版 oslogs 服务已替换，但清理更新标记失败：%w", err)
	}
	return nil
}

func replacePendingFile(source, target string) error {
	if runtime.GOOS == "windows" {
		return windowsReplacePendingFile(source, target)
	}
	return os.Rename(source, target)
}

func fileExists(path string) bool { fi, err := os.Stat(path); return err == nil && !fi.IsDir() }
