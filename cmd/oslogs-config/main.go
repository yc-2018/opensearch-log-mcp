package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/yc-2018/opensearch-log-mcp/internal/agents"
	"github.com/yc-2018/opensearch-log-mcp/internal/config"
	"github.com/yc-2018/opensearch-log-mcp/internal/logsearch"
	"github.com/yc-2018/opensearch-log-mcp/internal/mcpapp"
)

var ConfiguratorVersion = "1.1.0"

type application struct {
	configPath, command, token string
	args                       []string
	manager                    *agents.Manager
	quit                       context.CancelFunc
	writeMu                    sync.Mutex
	cleanupMu                  sync.Mutex
	dataRoots                  []string
	cleanupAfterExit           []string
}

func main() {
	executable, err := os.Executable()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	clearDownloadMarkQuietly(executable)
	if len(os.Args) > 1 && os.Args[1] == "--cleanup-after-exit" {
		if err := removeAfterExit(mcpDataRoots(), 30*time.Second); err != nil {
			showError("清除剩余 MCP 数据失败：" + err.Error())
			os.Exit(1)
		}
		return
	}
	mcpMode := isMCPInvocation(executable, os.Args[1:])
	if len(os.Args) == 2 && os.Args[1] == "--mcp-version" {
		fmt.Println(logsearch.Version)
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println(versionOutput(mcpMode))
		return
	}
	if mcpMode {
		os.Exit(mcpapp.Run(mcpArguments(os.Args[1:])))
	}
	portable := flag.Bool("portable", false, "run without installing the MCP service")
	flag.Parse()
	if err := run(*portable); err != nil {
		fmt.Fprintln(os.Stderr, err)
		showError(err.Error())
		os.Exit(1)
	}
}

func run(portable bool) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	command, args, updateWarning, err := prepareMCPRuntime(exe, portable)
	if err != nil {
		return err
	}
	if updateWarning != nil {
		fmt.Fprintln(os.Stderr, updateWarning)
	}
	path := config.DefaultPath()
	if override := os.Getenv(config.EnvironmentConfig); override != "" {
		path, err = filepath.Abs(override)
		if err != nil {
			return err
		}
		args = append(args, "--config", path)
	}
	if !portable && os.Getenv(config.EnvironmentConfig) == "" {
		if err := config.MigrateLegacyWindows(path); err != nil {
			fmt.Fprintln(os.Stderr, "迁移旧配置失败，原文件已保留：", err)
		}
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer listener.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var token [32]byte
	if _, err := rand.Read(token[:]); err != nil {
		return err
	}
	app := &application{configPath: path, command: command, args: args, manager: agents.NewManager(), quit: cancel, token: hex.EncodeToString(token[:]), dataRoots: mcpDataRoots()}
	mux := http.NewServeMux()
	app.routes(mux)
	srv := &http.Server{Handler: app.localOnly(mux), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, IdleTimeout: time.Minute}
	stopped := make(chan error, 1)
	go func() { stopped <- srv.Serve(listener) }()
	address := "http://" + listener.Addr().String() + "/#" + app.token
	// The WebView2 controller is COM-bound to the thread that created it.
	// Create and run the window on this same locked OS thread for its whole
	// lifetime; only the HTTP server uses other goroutines.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	editor, err := startWebWindow(address)
	if err != nil {
		_ = srv.Close()
		return fmt.Errorf("打开配置中心失败：%w", err)
	}
	defer editor.Close()
	if updateWarning != nil {
		showError(updateWarning.Error())
	}
	defer srv.Close()
	// Quit requests and server failures wake the window's message loop from
	// another goroutine via Dispatch. Run itself stays on the locked thread.
	go func() {
		select {
		case <-ctx.Done():
		case <-stopped:
		}
		editor.Close()
	}()
	runErr := editor.Run()
	cleanupPaths := app.takeCleanupAfterExit()
	cleanupErr := error(nil)
	if len(cleanupPaths) > 0 {
		if err := startCleanupHelper(exe); err != nil {
			cleanupErr = removeAfterExit(cleanupPaths, 15*time.Second)
			if cleanupErr != nil {
				cleanupErr = fmt.Errorf("%w（启动清理进程失败：%v）", cleanupErr, err)
			}
		}
	}
	if runErr != nil {
		return fmt.Errorf("配置窗口异常退出：%w", runErr)
	}
	if cleanupErr != nil {
		return fmt.Errorf("清除剩余 MCP 数据失败：%w", cleanupErr)
	}
	return nil
}

func versionOutput(mcpMode bool) string {
	if mcpMode {
		return logsearch.Version
	}
	return ConfiguratorVersion
}

func isMCPInvocation(executable string, args []string) bool {
	if filepath.Base(executable) == "oslogs-mcp.exe" || filepath.Base(executable) == "oslogs-mcp" {
		return true
	}
	return len(args) > 0 && args[0] == "--mcp"
}

func mcpArguments(args []string) []string {
	if len(args) > 0 && args[0] == "--mcp" {
		return args[1:]
	}
	return args
}

func (a *application) localOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		host, _, err := net.SplitHostPort(r.Host)
		origin := r.Header.Get("Origin")
		if err != nil || host != "127.0.0.1" || origin != "" && origin != "http://"+r.Host {
			http.Error(w, "local access only", http.StatusForbidden)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			if a.token == "" || r.Header.Get("Authorization") != "Bearer "+a.token {
				http.Error(w, "请重新打开配置中心", http.StatusForbidden)
				return
			}
			if r.Method == "POST" {
				a.writeMu.Lock()
				defer a.writeMu.Unlock()
			}
		}
		next.ServeHTTP(w, r)
	})
}
