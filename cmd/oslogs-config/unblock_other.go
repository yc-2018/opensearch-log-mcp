//go:build !windows

package main

// clearDownloadMarkQuietly does nothing outside Windows, where downloaded
// files carry no mark of the web.
func clearDownloadMarkQuietly(string) {}
