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
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/yc-2018/opensearch-log-mcp/internal/agents"
	"github.com/yc-2018/opensearch-log-mcp/internal/config"
	"github.com/yc-2018/opensearch-log-mcp/internal/logsearch"
	"github.com/yc-2018/opensearch-log-mcp/internal/mcpapp"
)

var ConfiguratorVersion = "1.0.7"

type application struct {
	configPath, command, token string
	args                       []string
	manager                    *agents.Manager
	quit                       context.CancelFunc
	lastUsed                   atomic.Int64
	writeMu                    sync.Mutex
}

func main() {
	executable, err := os.Executable()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	// Windows marks every downloaded file with a zone identifier, and
	// SmartScreen blocks unsigned programs that still carry it. Clearing the
	// mark keeps the next start of this program free of that prompt.
	clearDownloadMarkQuietly(executable)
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
	noOpen := flag.Bool("no-open", false, "print the private local URL instead of opening a browser")
	portable := flag.Bool("portable", false, "run without installing the MCP service")
	flag.Parse()
	if err := run(*noOpen, *portable); err != nil {
		fmt.Fprintln(os.Stderr, err)
		if !*noOpen {
			showError(err.Error())
		}
		os.Exit(1)
	}
}

func run(noOpen, portable bool) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	command, args, updateWarning, err := prepareMCPRuntime(exe, portable)
	if err != nil {
		return err
	}
	if updateWarning != nil {
		// Report the pending service update before the window opens, so the
		// message survives a browser that fails to start.
		fmt.Fprintln(os.Stderr, updateWarning)
	}
	path := filepath.Join(filepath.Dir(command), "config.local.json")
	if override := os.Getenv(config.EnvironmentConfig); override != "" {
		path, err = filepath.Abs(override)
		if err != nil {
			return err
		}
		args = append(args, "--config", path)
	}
	instance, primary, err := startConfiguratorInstance(runtimeInstallDirectory(exe, portable), noOpen, portable)
	if err != nil {
		return err
	}
	if !primary {
		return nil
	}
	defer instance.Close()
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
	app := &application{configPath: path, command: command, args: args, manager: agents.NewManager(), quit: cancel, token: hex.EncodeToString(token[:])}
	mux := http.NewServeMux()
	app.routes(mux)
	srv := &http.Server{Handler: app.localOnly(mux), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, IdleTimeout: time.Minute}
	stopped := make(chan error, 1)
	go func() { stopped <- srv.Serve(listener) }()
	app.lastUsed.Store(time.Now().Unix())
	address := "http://" + listener.Addr().String() + "/#" + app.token
	if err := instance.SetURL(address); err != nil {
		// The address only helps a second launch find this window. Losing
		// it must not stop the configurator, but the user should know that
		// a second double click will not find the window again.
		fmt.Fprintln(os.Stderr, "无法写入运行状态文件：", err)
		if !noOpen {
			showError("无法记录配置中心窗口地址。\n\n" + err.Error() + "\n\n配置中心仍可正常使用，但再次双击将无法找回这个窗口。")
		}
	}
	if noOpen {
		fmt.Println(address)
	} else if err := openBrowser(address, browserProfileDirectory(runtimeInstallDirectory(exe, portable))); err != nil {
		return fmt.Errorf("打开配置中心失败：%w", err)
	}
	if updateWarning != nil && !noOpen {
		showError(updateWarning.Error())
	}
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case err := <-stopped:
			return err
		case <-ticker.C:
			if time.Since(time.Unix(app.lastUsed.Load(), 0)) > 30*time.Minute {
				cancel()
			}
		case <-ctx.Done():
			shutdown, stop := context.WithTimeout(context.Background(), 3*time.Second)
			defer stop()
			return srv.Shutdown(shutdown)
		}
	}
}

// browserProfileDirectory keeps the browser profile of the configuration
// window beside the other files of the installation.
func browserProfileDirectory(installDir string) string {
	if installDir == "" {
		installDir = os.TempDir()
	}
	return filepath.Join(installDir, "edge-profile")
}

// versionOutput reports the version that matches the role of the running
// executable. The unified executable reports the MCP version when it runs as
// the service, so an installed service never claims to be the configurator.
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

// openBrowser shows the configuration window in a browser profile of its
// own. A separate profile keeps the window apart from the browsing session
// of the user, and it also works when an already running browser was
// started with administrator rights, which would otherwise block the
// window from opening.
func openBrowser(address, profileDir string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		for _, key := range []string{"ProgramFiles(x86)", "ProgramFiles"} {
			root := os.Getenv(key)
			if !filepath.IsAbs(root) {
				continue
			}
			edge := filepath.Join(root, "Microsoft", "Edge", "Application", "msedge.exe")
			if fileExists(edge) {
				app := exec.Command(edge,
					"--app="+address,
					"--window-size=1200,840",
					"--user-data-dir="+profileDir,
					"--no-first-run",
					"--no-default-browser-check",
				)
				if err := app.Start(); err == nil {
					return app.Process.Release()
				}
			}
		}
		cmd = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", address)
	case "darwin":
		cmd = exec.Command("open", address)
	default:
		cmd = exec.Command("xdg-open", address)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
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
			a.lastUsed.Store(time.Now().Unix())
		}
		next.ServeHTTP(w, r)
	})
}
