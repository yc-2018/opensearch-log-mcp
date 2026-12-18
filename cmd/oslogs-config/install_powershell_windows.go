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

func launchInstallPowerShell(sourceExe, destination string, arguments []string) error {
	systemRoot := os.Getenv("SystemRoot")
	if !filepath.IsAbs(systemRoot) {
		return fmt.Errorf("无法定位 Windows PowerShell")
	}
	powershell := filepath.Join(systemRoot, "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	if !fileExists(powershell) {
		return fmt.Errorf("找不到 Windows PowerShell")
	}

	sourceDir := filepath.Dir(sourceExe)
	files := []string{
		filepath.Join("server", "oslogs-mcp.exe"),
		"配置中心.exe",
		"使用说明.txt",
		"config.example.json",
		"LICENSE",
		"THIRD_PARTY_NOTICES.txt",
	}
	var script strings.Builder
	script.WriteString("[Console]::OutputEncoding=[System.Text.UTF8Encoding]::new($false)\n")
	script.WriteString("$ErrorActionPreference='Stop'\n")
	script.WriteString("trap{[Console]::Error.WriteLine($_.Exception.Message);exit 1}\n")
	script.WriteString("$sourceDir=" + psLiteral(sourceDir) + "\n")
	script.WriteString("$installDir=" + psLiteral(destination) + "\n")
	script.WriteString("$files=@(\n")
	quotedFiles := make([]string, len(files))
	for index, file := range files {
		quotedFiles[index] = psLiteral(filepath.ToSlash(file))
	}
	script.WriteString(strings.Join(quotedFiles, ",\n") + "\n")
	script.WriteString(")\n")
	script.WriteString("[IO.Directory]::CreateDirectory($installDir) | Out-Null\n")
	script.WriteString("foreach($relative in $files){\n")
	script.WriteString("  $source=Join-Path $sourceDir $relative\n")
	script.WriteString("  if(!(Test-Path -LiteralPath $source -PathType Leaf)){throw ('发行文件缺失：'+$relative)}\n")
	script.WriteString("  $target=Join-Path $installDir $relative\n")
	script.WriteString("  [IO.Directory]::CreateDirectory((Split-Path -Parent $target)) | Out-Null\n")
	script.WriteString("  $temporary=$target+'.new-'+[guid]::NewGuid().ToString('N')\n")
	script.WriteString("  [IO.File]::Copy($source,$temporary,$true)\n")
	script.WriteString("  if(Test-Path -LiteralPath $target){\n")
	script.WriteString("    $previous=$target+'.old-'+[guid]::NewGuid().ToString('N')\n")
	script.WriteString("    [IO.File]::Move($target,$previous)\n")
	script.WriteString("    try{[IO.File]::Move($temporary,$target)}catch{[IO.File]::Move($previous,$target);throw}\n")
	script.WriteString("    try{Remove-Item -LiteralPath $previous -Force}catch{}\n")
	script.WriteString("  }else{[IO.File]::Move($temporary,$target)}\n")
	script.WriteString("}\n")
	script.WriteString("[IO.File]::WriteAllText((Join-Path $installDir 'version.txt'),")
	script.WriteString(psLiteral(strings.TrimPrefix(logsearch.Version, "v")))
	script.WriteString("+[Environment]::NewLine,[Text.UTF8Encoding]::new($false))\n")
	script.WriteString("$start=New-Object Diagnostics.ProcessStartInfo\n")
	script.WriteString("$start.FileName=Join-Path $installDir '配置中心.exe'\n")
	script.WriteString("$start.Arguments=" + psLiteral(quoteWindowsArguments(arguments)) + "\n")
	script.WriteString("$start.UseShellExecute=$false\n")
	script.WriteString("[Diagnostics.Process]::Start($start) | Out-Null\n")

	encoded := base64.StdEncoding.EncodeToString([]byte(utf16LE(script.String())))
	command := exec.Command(powershell, "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-EncodedCommand", encoded)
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

func quoteWindowsArguments(arguments []string) string {
	quoted := make([]string, len(arguments))
	for i, argument := range arguments {
		quoted[i] = quoteWindowsArgument(argument)
	}
	return strings.Join(quoted, " ")
}

func quoteWindowsArgument(argument string) string {
	if argument != "" && !strings.ContainsAny(argument, " \t\n\v\"") {
		return argument
	}
	var result strings.Builder
	result.WriteByte('"')
	backslashes := 0
	for _, character := range argument {
		if character == '\\' {
			backslashes++
			continue
		}
		if character == '"' {
			result.WriteString(strings.Repeat("\\", backslashes*2+1))
			result.WriteByte('"')
			backslashes = 0
			continue
		}
		result.WriteString(strings.Repeat("\\", backslashes))
		backslashes = 0
		result.WriteRune(character)
	}
	result.WriteString(strings.Repeat("\\", backslashes*2))
	result.WriteByte('"')
	return result.String()
}

func utf16LE(value string) []byte {
	encoded := syscall.StringToUTF16(value)
	bytes := make([]byte, 0, len(encoded)*2)
	for _, character := range encoded {
		bytes = append(bytes, byte(character), byte(character>>8))
	}
	return bytes
}
