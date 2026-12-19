//go:build windows

package main

import (
	"os"
	"syscall"
)

// clearDownloadMark removes the Zone.Identifier stream that Windows attaches
// to files that arrive from the internet. SmartScreen stops unsigned
// programs that still carry the mark, so clearing it lets the next launch
// start without the "Windows protected your PC" prompt.
func clearDownloadMark(path string) error {
	if path == "" {
		return nil
	}
	name, err := syscall.UTF16PtrFromString(path + ":Zone.Identifier")
	if err != nil {
		return err
	}
	err = syscall.DeleteFile(name)
	if err == nil {
		return nil
	}
	if errno, ok := err.(syscall.Errno); ok {
		switch errno {
		case syscall.ERROR_FILE_NOT_FOUND, syscall.ERROR_PATH_NOT_FOUND:
			return nil
		}
	}
	return err
}

// clearDownloadMarkQuietly is best effort. A file that cannot be changed is
// not a reason to stop the configurator.
func clearDownloadMarkQuietly(path string) {
	if path == "" {
		return
	}
	if _, err := os.Stat(path); err != nil {
		return
	}
	_ = clearDownloadMark(path)
}
