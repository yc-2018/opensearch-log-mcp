//go:build !windows

package main

import "errors"

type webWindow struct{}

func startWebWindow(string) (*webWindow, error) {
	return nil, errors.New("当前系统不支持嵌入式配置窗口")
}
func (w *webWindow) Run() error { return nil }
func (w *webWindow) Close()     {}
