//go:build !windows

package main

func startCleanupHelper(string) error {
	return nil
}
