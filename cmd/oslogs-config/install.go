package main

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/yc-2018/opensearch-log-mcp/internal/logsearch"
)

// Released builds have a server/ subdirectory. Portable builds stay in place.
func installOrUpdate(exe string) (bool, error) {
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
	if err := installFiles(exe, dir); err != nil {
		return false, fmt.Errorf("升级失败，请关闭配置中心和正在使用 oslogs 的 Agent 后重试。%w", err)
	}
	cmd := exec.Command(filepath.Join(dir, "配置中心.exe"), os.Args[1:]...)
	cmd.Stderr, cmd.Stdout = os.Stderr, os.Stdout
	if err := cmd.Start(); err != nil {
		return false, err
	}
	return true, cmd.Process.Release()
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
