//go:build windows

package main

import "testing"

func TestQuoteWindowsArgument(t *testing.T) {
	tests := []struct {
		input, expected string
	}{
		{"", `""`},
		{"--no-open", "--no-open"},
		{`path with spaces\`, `"path with spaces\\"`},
		{`quote"value`, `"quote\"value"`},
		{`ends with \ `, `"ends with \ "`},
	}
	for _, test := range tests {
		if got := quoteWindowsArgument(test.input); got != test.expected {
			t.Errorf("quoteWindowsArgument(%q) = %q, want %q", test.input, got, test.expected)
		}
	}
}
