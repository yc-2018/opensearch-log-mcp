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

func stageInstallPowerShell(sourceExe, destination string, pending, files []string) error {
	systemRoot := os.Getenv("SystemRoot")
	if !filepath.IsAbs(systemRoot) {
		return fmt.Errorf("无法定位 Windows PowerShell")
	}
	powershell := filepath.Join(systemRoot, "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	if !fileExists(powershell) {
		return fmt.Errorf("找不到 Windows PowerShell")
	}

	sourceDir := filepath.Dir(sourceExe)
	var script strings.Builder
	script.WriteString("[Console]::OutputEncoding=[System.Text.UTF8Encoding]::new($false)\n")
	script.WriteString("$ErrorActionPreference='Stop'\n")
	script.WriteString("$ProgressPreference='SilentlyContinue'\n")
	script.WriteString("trap{[Console]::Error.WriteLine($_.Exception.Message);exit 1}\n")
	script.WriteString("$sourceDir=" + psLiteral(sourceDir) + "\n")
	script.WriteString("$installDir=" + psLiteral(destination) + "\n")
	script.WriteString("[IO.Directory]::CreateDirectory($installDir) | Out-Null\n")
	writeCopyLoop := func(names []string, toPending bool) {
		quoted := make([]string, len(names))
		for i, name := range names {
			quoted[i] = psLiteral(filepath.ToSlash(name))
		}
		script.WriteString("$files=@(" + strings.Join(quoted, ",") + ")\n")
		script.WriteString("foreach($relative in $files){\n")
		script.WriteString("  $source=Join-Path $sourceDir $relative\n")
		script.WriteString("  if(!(Test-Path -LiteralPath $source -PathType Leaf)){throw ('发行文件缺失：'+$relative)}\n")
		script.WriteString("  $target=Join-Path $installDir $relative\n")
		script.WriteString("  [IO.Directory]::CreateDirectory((Split-Path -Parent $target)) | Out-Null\n")
		if toPending {
			script.WriteString("  $target += '.pending'\n")
			script.WriteString("  [IO.File]::Copy($source,$target,$true)\n")
		} else {
			script.WriteString("  $temporary=$target+'.new-'+[guid]::NewGuid().ToString('N')\n")
			script.WriteString("  [IO.File]::Copy($source,$temporary,$true)\n")
			script.WriteString("  if(Test-Path -LiteralPath $target){\n")
			script.WriteString("    $previous=$target+'.old-'+[guid]::NewGuid().ToString('N')\n")
			script.WriteString("    [IO.File]::Move($target,$previous)\n")
			script.WriteString("    try{[IO.File]::Move($temporary,$target)}catch{[IO.File]::Move($previous,$target);throw}\n")
			script.WriteString("    try{Remove-Item -LiteralPath $previous -Force}catch{}\n")
			script.WriteString("  }else{[IO.File]::Move($temporary,$target)}\n")
		}
		script.WriteString("}\n")
	}
	writeCopyLoop(pending, true)
	if len(pending) > 0 {
		script.WriteString("[IO.File]::WriteAllText((Join-Path $installDir 'server/oslogs-mcp.exe.pending.version'),")
		script.WriteString(psLiteral(logsearch.Version))
		script.WriteString("+[Environment]::NewLine,[Text.UTF8Encoding]::new($false))\n")
	}
	writeCopyLoop(files, false)
	script.WriteString("[IO.File]::WriteAllText((Join-Path $installDir 'version.txt'),")
	script.WriteString(psLiteral(strings.TrimPrefix(logsearch.Version, "v")))
	script.WriteString("+[Environment]::NewLine,[Text.UTF8Encoding]::new($false))\n")

	script.WriteString("Write-Output '安装文件已就绪'\n")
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
