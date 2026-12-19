package main

import (
	"path/filepath"
	"runtime"
	"testing"

	"github.com/yc-2018/opensearch-log-mcp/internal/logsearch"
)

func TestVersionOutputFollowsTheRoleOfTheExecutable(t *testing.T) {
	if got := versionOutput(false); got != ConfiguratorVersion {
		t.Fatalf("configurator version = %q, want %q", got, ConfiguratorVersion)
	}
	if got := versionOutput(true); got != logsearch.Version {
		t.Fatalf("service version = %q, want %q", got, logsearch.Version)
	}
}

func TestNewerVersionComparesBuilds(t *testing.T) {
	for _, tc := range []struct {
		candidate, current string
		want               bool
	}{
		{"1.0.4", "1.0.3", true},
		{"1.0.3", "1.0.3", false},
		{"1.0.2", "1.0.3", false},
		{"1.1.0", "1.0.9", true},
		{"2.0.0", "1.99.99", true},
		{"1.0.10", "1.0.9", true},
		{"1.0", "1.0.0", false},
	} {
		if got := newerVersion(tc.candidate, tc.current); got != tc.want {
			t.Fatalf("newerVersion(%q, %q) = %v, want %v", tc.candidate, tc.current, got, tc.want)
		}
	}
}

func TestPortableRuntimeStaysNextToTheExecutable(t *testing.T) {
	base := t.TempDir()
	executable := filepath.Join(base, "配置中心.exe")
	if got := runtimeInstallDirectory(executable, true); got != base {
		t.Fatalf("portable directory = %q, want %q", got, base)
	}
	if runtime.GOOS != "windows" {
		return
	}
	t.Setenv("LOCALAPPDATA", base)
	want := filepath.Join(base, "opensearch-log-mcp")
	if got := runtimeInstallDirectory(executable, false); got != want {
		t.Fatalf("installed directory = %q, want %q", got, want)
	}
}
