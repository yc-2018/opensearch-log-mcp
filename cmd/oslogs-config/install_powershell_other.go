//go:build !windows

package main

import "fmt"

func stageInstallPowerShell(string, string, []string, []string) error {
	return fmt.Errorf("当前系统不支持此发行包的自动安装")
}
