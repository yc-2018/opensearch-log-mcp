package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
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
)

type application struct {
	configPath, command, token string
	args                       []string
	manager                    *agents.Manager
	quit                       context.CancelFunc
	lastUsed                   atomic.Int64
	writeMu                    sync.Mutex
}

func main() {
	noOpen := flag.Bool("no-open", false, "print the private local URL instead of opening a browser")
	portable := flag.Bool("portable", false, "do not copy the release to the per-user directory")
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
	if !portable {
		if launched, err := installOrUpdate(exe, noOpen); err != nil || launched {
			return err
		}
	}
	base := filepath.Dir(exe)
	updateWarning := applyPendingUpdate(base)
	command, args := resolveRuntime(base)
	if command == "" {
		return errors.New("未找到 oslogs-mcp 服务程序。请完整解压发行包后启动配置中心。")
	}
	path := filepath.Join(filepath.Dir(command), "config.local.json")
	if override := os.Getenv(config.EnvironmentConfig); override != "" {
		path, err = filepath.Abs(override)
		if err != nil {
			return err
		}
		args = []string{"--config", path}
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
	app := &application{configPath: path, command: command, args: args, manager: agents.NewManager(), quit: cancel, token: hex.EncodeToString(token[:])}
	mux := http.NewServeMux()
	app.routes(mux)
	srv := &http.Server{Handler: app.localOnly(mux), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, IdleTimeout: time.Minute}
	stopped := make(chan error, 1)
	go func() { stopped <- srv.Serve(listener) }()
	app.lastUsed.Store(time.Now().Unix())
	address := "http://" + listener.Addr().String() + "/#" + app.token
	if noOpen {
		fmt.Println(address)
	} else if err := openBrowser(address); err != nil {
		return fmt.Errorf("打开配置中心失败：%w", err)
	}
	if updateWarning != nil {
		if noOpen {
			fmt.Fprintln(os.Stderr, updateWarning)
		} else {
			showError(updateWarning.Error())
		}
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

func resolveRuntime(base string) (string, []string) {
	name := "oslogs-mcp"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	for _, path := range []string{filepath.Join(base, "server", name), filepath.Join(base, name)} {
		if fileExists(path) {
			return path, []string{}
		}
	}
	return "", nil
}

func openBrowser(address string) error {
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
				app := exec.Command(edge, "--app="+address, "--window-size=1200,840")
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
