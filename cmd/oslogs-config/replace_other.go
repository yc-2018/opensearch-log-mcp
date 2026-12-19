//go:build !windows

package main

import "os"

func windowsReplacePendingFile(source, target string) error {
	return os.Rename(source, target)
}
