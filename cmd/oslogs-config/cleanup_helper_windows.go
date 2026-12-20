//go:build windows

package main

import (
	"os/exec"
	"syscall"
)

// startCleanupHelper relaunches the executable in a small hidden mode. The
// WebView2 profile remains locked until the GUI process itself has exited, so
// deleting it from the still-running process cannot succeed.
func startCleanupHelper(executable string) error {
	command := exec.Command(executable, "--cleanup-after-exit")
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	command.Stdin = nil
	command.Stdout = nil
	command.Stderr = nil
	if err := command.Start(); err != nil {
		return err
	}
	// The helper is deliberately not waited for. It waits for this process to
	// exit, then removes the profile and the installed service data.
	_ = command.Process.Release()
	return nil
}
