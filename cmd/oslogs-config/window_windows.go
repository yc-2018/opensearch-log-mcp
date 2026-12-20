//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	webview2 "github.com/jchv/go-webview2"
)

// webWindow is the configuration center's real window. WebView2 is built into
// Windows 10/11 and embedded in this process; no external browser, registry
// value, address file, local port discovery or single-instance lock is used.
type webWindow struct {
	view webview2.WebView
	once sync.Once
}

func startWebWindow(address string) (*webWindow, error) {
	// A Low-integrity copy of the executable can write LocalLow but not the
	// usual LocalAppData folder. Keeping the embedded browser profile here
	// lets double-click work wherever the executable was unpacked.
	profile := filepath.Join(os.Getenv("USERPROFILE"), "AppData", "LocalLow", "opensearch-log-mcp", "webview2")
	if !filepath.IsAbs(os.Getenv("USERPROFILE")) {
		return nil, errors.New("无法定位用户的应用数据目录")
	}
	if err := os.MkdirAll(profile, 0700); err != nil {
		return nil, fmt.Errorf("无法准备配置窗口数据目录：%w", err)
	}
	view := webview2.NewWithOptions(webview2.WebViewOptions{
		DataPath:  profile,
		AutoFocus: true,
		WindowOptions: webview2.WindowOptions{
			Title:  "OpenSearch 日志 MCP · 配置中心",
			Width:  1100,
			Height: 800,
			IconId: 1,
			Center: true,
		},
	})
	if view == nil {
		return nil, errors.New("无法创建配置窗口。请确认系统已安装 Microsoft Edge WebView2 Runtime")
	}
	view.SetSize(1100, 800, webview2.HintNone)
	view.Navigate(address)
	return &webWindow{view: view}, nil
}

// Run must be called on the goroutine that created the window. WebView2's
// COM objects belong to that STA thread, so main locks the thread before
// calling it.
func (w *webWindow) Run() error {
	w.view.Run()
	w.view.Destroy()
	return nil
}

// Close is safe to call from any goroutine. Posting WM_QUIT directly from a
// different thread can hang the WebView2 message loop; Dispatch runs the
// termination on the window thread instead.
func (w *webWindow) Close() {
	if w == nil || w.view == nil {
		return
	}
	w.once.Do(func() {
		w.view.Dispatch(func() { w.view.Terminate() })
	})
}
