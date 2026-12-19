//go:build windows

package main

import (
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/yc-2018/opensearch-log-mcp/internal/logsearch"
)

func stageInstallPowerShell(sourceExe, target string) error {
	systemRoot := os.Getenv("SystemRoot")
	if !filepath.IsAbs(systemRoot) {
		return fmt.Errorf("无法定位 Windows PowerShell")
	}
	powershell := filepath.Join(systemRoot, "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	if !fileExists(powershell) {
		return fmt.Errorf("找不到 Windows PowerShell")
	}
	pending := target + ".pending"
	marker := pending + ".version"
	var script strings.Builder
	script.WriteString("[Console]::OutputEncoding=[System.Text.UTF8Encoding]::new($false)\n")
	script.WriteString("$ErrorActionPreference='Stop'\n")
	script.WriteString("$ProgressPreference='SilentlyContinue'\n")
	script.WriteString("trap{[Console]::Error.WriteLine($_.Exception.Message);exit 1}\n")
	script.WriteString("$source=" + psLiteral(sourceExe) + "\n")
	script.WriteString("$target=" + psLiteral(pending) + "\n")
	script.WriteString("[IO.Directory]::CreateDirectory((Split-Path -Parent $target)) | Out-Null\n")
	script.WriteString("[IO.File]::Copy($source,$target,$true)\n")
	script.WriteString("[IO.File]::WriteAllText(" + psLiteral(marker) + ",")
	script.WriteString(psLiteral(logsearch.Version))
	script.WriteString("+[Environment]::NewLine,[Text.UTF8Encoding]::new($false))\n")
	script.WriteString("Write-Output 'MCP 更新文件已暂存'\n")

	encoded := base64.StdEncoding.EncodeToString([]byte(utf16LE(script.String())))
	command := exec.Command(powershell, "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-OutputFormat", "Text", "-EncodedCommand", encoded)
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	output, err := command.CombinedOutput()
	if err != nil {
		message := strings.TrimSpace(string(output))
		if message == "" {
			message = err.Error()
		}
		return fmt.Errorf("%s", message)
	}
	return nil
}

func psLiteral(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}

func utf16LE(value string) []byte {
	encoded := syscall.StringToUTF16(value)
	encoded = encoded[:len(encoded)-1]
	bytes := make([]byte, 0, len(encoded)*2)
	for _, character := range encoded {
		bytes = append(bytes, byte(character), byte(character>>8))
	}
	return bytes
}
