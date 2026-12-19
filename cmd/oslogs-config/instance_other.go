//go:build !windows

package main

import "os"

type configuratorInstance struct {
	url string
}

func startConfiguratorInstance(installDir string, _, _ bool) (*configuratorInstance, bool, error) {
	return &configuratorInstance{url: ""}, true, nil
}

func (i *configuratorInstance) SetURL(string) error { return nil }

func (i *configuratorInstance) Close() {
	if i != nil && i.url != "" {
		_ = os.Remove(i.url)
	}
}
