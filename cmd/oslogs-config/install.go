package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/yc-2018/opensearch-log-mcp/internal/logsearch"
)

// Released builds have a server/ subdirectory. Portable builds stay in place.
func installOrUpdate(exe string, noOpen bool) (bool, error) {
	base := filepath.Dir(exe)
	if runtime.GOOS != "windows" || !fileExists(filepath.Join(base, "server", "oslogs-mcp.exe")) {
		return false, nil
	}
	local := os.Getenv("LOCALAPPDATA")
	if !filepath.IsAbs(local) {
		return false, fmt.Errorf("无法定位本机应用数据目录")
	}
	dir := filepath.Join(local, "opensearch-log-mcp")
	if strings.EqualFold(filepath.Clean(base), filepath.Clean(dir)) {
		return false, nil
	}
	installed := filepath.Join(dir, "配置中心.exe")
	if installedVersionMatches(dir) {
		return startInstalledConfigurator(installed, os.Args[1:])
	}
	pending := []string{}
	files := []string{}
	for _, relative := range []string{filepath.Join("server", "oslogs-mcp.exe"), "配置中心.exe", "使用说明.txt", "config.example.json", "LICENSE", "THIRD_PARTY_NOTICES.txt"} {
		source := filepath.Join(base, relative)
		destination := filepath.Join(dir, relative)
		if sameFileContents(source, destination) {
			continue
		}
		if relative == filepath.Join("server", "oslogs-mcp.exe") {
			pending = append(pending, relative)
			continue
		}
		files = append(files, relative)
	}
	if err := stageInstallPowerShell(exe, dir, pending, files); err != nil {
		failure := fmt.Errorf("升级没有完成。将继续打开当前已安装版本。%w", cleanInstallError(err))
		return openExistingOrCurrent(installed, os.Args[1:], failure, noOpen)
	}
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if installedReleaseMatches(exe, dir) {
			return startInstalledConfigurator(installed, os.Args[1:])
		}
		time.Sleep(100 * time.Millisecond)
	}
	return false, errors.New("等待升级文件安装超时")
}

func cleanInstallError(err error) error {
	message := err.Error()
	if strings.Contains(message, "CLIXML") || strings.Contains(message, "Access is denied") || strings.Contains(message, "访问被拒绝") {
		return errors.New("Windows 阻止了更新文件写入。关闭使用 oslogs 的 Agent 后，可再次运行新版本")
	}
	return err
}

func installedVersion(dir string) string {
	data, err := os.ReadFile(filepath.Join(dir, "version.txt"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

func installedVersionMatches(dir string) bool {
	return fileExists(filepath.Join(dir, "配置中心.exe")) &&
		fileExists(filepath.Join(dir, "server", "oslogs-mcp.exe")) &&
		installedVersion(dir) == logsearch.Version
}

func startInstalledConfigurator(executable string, arguments []string) (bool, error) {
	cmd := exec.Command(executable, arguments...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return false, fmt.Errorf("启动已安装的配置中心失败：%w", err)
	}
	return true, cmd.Process.Release()
}

func openExistingOrCurrent(installed string, arguments []string, cause error, noOpen bool) (bool, error) {
	if fileExists(installed) {
		reportInstallIssue(cause, noOpen)
		return startInstalledConfigurator(installed, arguments)
	}
	reportInstallIssue(cause, noOpen)
	return false, nil
}

func reportInstallIssue(cause error, noOpen bool) {
	if noOpen {
		fmt.Fprintln(os.Stderr, cause)
		return
	}
	showError(cause.Error())
}

func sameFileContents(source, destination string) bool {
	sourceHash, err := hashFile(source)
	if err != nil {
		return false
	}
	destinationHash, err := hashFile(destination)
	return err == nil && sourceHash == destinationHash
}

func installedReleaseMatches(sourceExe, destination string) bool {
	if !fileExists(filepath.Join(destination, "server", "oslogs-mcp.exe")) {
		return false
	}
	want, err := hashFile(sourceExe)
	if err != nil {
		return false
	}
	got, err := hashFile(filepath.Join(destination, "配置中心.exe"))
	return err == nil && want == got
}

// Run after the old MCP process exits. Windows can then replace the binary
// without interrupting active Codex requests.
func applyPendingUpdate(base string) error {
	pending := filepath.Join(base, "server", "oslogs-mcp.exe.pending")
	if !fileExists(pending) {
		return nil
	}
	marker := pending + ".version"
	version, err := os.ReadFile(marker)
	if err != nil || strings.TrimSpace(string(version)) != logsearch.Version {
		_ = os.Remove(pending)
		_ = os.Remove(marker)
		return nil
	}
	target := filepath.Join(base, "server", "oslogs-mcp.exe")
	if err := replacePendingFile(pending, target); err != nil {
		return fmt.Errorf("新版 oslogs 已暂存。当前 Agent 仍在使用旧服务，本次配置中心将继续使用旧版本。退出 Codex 等使用 oslogs 的 Agent 后，再次打开配置中心即可完成更新。原因：%w", err)
	}
	if err := os.Remove(filepath.Join(base, "server", "oslogs-mcp.exe.pending.version")); err != nil && !os.IsNotExist(err) {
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

// Replace only shipped binaries. Old data, including server/config.local.json,
// is never part of the copy set. On Windows a running exe can be renamed.
func installFiles(exe, dir string) error {
	base := filepath.Dir(exe)
	for _, name := range []string{filepath.Join("server", "oslogs-mcp.exe"), "配置中心.exe", "使用说明.txt", "config.example.json", "LICENSE", "THIRD_PARTY_NOTICES.txt"} {
		src, dst := filepath.Join(base, name), filepath.Join(dir, name)
		if name == "配置中心.exe" {
			src = exe
		} else if !fileExists(src) && filepath.Ext(name) != ".exe" {
			continue
		}
		if err := copyFile(src, dst); err != nil {
			return err
		}
	}
	return os.WriteFile(filepath.Join(dir, "version.txt"), []byte(logsearch.Version+"\n"), 0600)
}

func hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	_, err = io.Copy(h, f)
	return string(h.Sum(nil)), err
}

func fileExists(path string) bool { fi, err := os.Stat(path); return err == nil && !fi.IsDir() }
func copyFile(source, destination string) error {
	if err := os.MkdirAll(filepath.Dir(destination), 0700); err != nil {
		return err
	}
	if old, err := hashFile(destination); err == nil {
		if next, e := hashFile(source); e == nil && old == next {
			return nil
		}
	}
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(destination), ".oslogs-copy-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	_, err = io.Copy(tmp, in)
	if err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err := os.Chmod(tmpName, info.Mode().Perm()); err != nil {
		return err
	}
	if err := os.Rename(tmpName, destination); err != nil {
		if runtime.GOOS != "windows" || !fileExists(destination) || filepath.Ext(destination) != ".exe" {
			return err
		}
		prev := tmpName + ".old"
		if e := os.Rename(destination, prev); e != nil {
			return err
		}
		if e := os.Rename(tmpName, destination); e != nil {
			if restore := os.Rename(prev, destination); restore != nil {
				return fmt.Errorf("原文件保留在 %s：%w", prev, restore)
			}
			return e
		}
		_ = os.Remove(prev)
	}
	return nil
}
