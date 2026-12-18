package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"github.com/yc-2018/opensearch-log-mcp/internal/agents"
	"github.com/yc-2018/opensearch-log-mcp/internal/config"
	"github.com/yc-2018/opensearch-log-mcp/internal/logsearch"
)

//go:embed all:web
var assets embed.FS

const appVersion = "1.0.0"

type application struct {
	configPath string
	command    string
	args       []string
	manager    *agents.Manager
	quit       context.CancelFunc
	lastUsed   atomic.Int64
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "mcp" {
		cfg := config.Load("", os.Getenv, func(format string, args ...any) {
			fmt.Fprintf(os.Stderr, "[opensearch-logs] "+format+"\n", args...)
		})
		if err := logsearch.Serve(os.Stdin, os.Stdout, os.Stderr, cfg); err != nil {
			log.Printf("opensearch-logs: %v", err)
			os.Exit(1)
		}
		return
	}
	if err := run(); err != nil {
		log.Printf("oslogs-config: %v", err)
		os.Exit(1)
	}
}

func run() error {
	base, err := executableDir()
	if err != nil {
		return err
	}
	if installed, err := installOrUpdate(base); err != nil {
		log.Printf("oslogs-config: install: %v", err)
	} else if installed {
		return nil
	}
	base, err = executableDir()
	if err != nil {
		return err
	}
	app := &application{configPath: resolveConfigPath(base), manager: agents.NewManager()}
	app.command, app.args = resolveRuntime(base)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("无法启动本地配置服务：%w", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	app.quit = cancel
	defer cancel()
	mux := http.NewServeMux()
	app.routes(mux)
	server := &http.Server{Handler: app.localOnly(mux), ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("oslogs-config: %v", err)
			cancel()
		}
	}()
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if time.Since(time.Unix(app.lastUsed.Load(), 0)) > 30*time.Minute {
					cancel()
					return
				}
			}
		}
	}()
	app.lastUsed.Store(time.Now().Unix())
	address := "http://" + listener.Addr().String() + "/"
	if err := openBrowser(address); err != nil {
		log.Printf("请在浏览器打开 %s", address)
	}
	<-ctx.Done()
	shutdown, stop := context.WithTimeout(context.Background(), 3*time.Second)
	defer stop()
	return server.Shutdown(shutdown)
}

// installOrUpdate copies a release package into a stable per-user directory.
// Existing credentials are preserved across upgrades.
func installOrUpdate(sourceDir string) (bool, error) {
	if runtime.GOOS != "windows" {
		return false, nil
	}
	serverSource := filepath.Join(sourceDir, "server", "oslogs-mcp.exe")
	if !fileExists(serverSource) {
		return false, nil
	}
	local := os.Getenv("LOCALAPPDATA")
	if local == "" {
		return false, nil
	}
	installDir := filepath.Join(local, "opensearch-log-mcp")
	exe, err := os.Executable()
	if err != nil {
		return false, err
	}
	currentDir, _ := filepath.Abs(filepath.Dir(exe))
	absInstall, _ := filepath.Abs(installDir)
	if strings.EqualFold(filepath.Clean(currentDir), filepath.Clean(absInstall)) {
		return false, nil
	}
	if err := os.MkdirAll(filepath.Join(installDir, "server"), 0700); err != nil {
		return false, err
	}
	if err := copyFile(exe, filepath.Join(installDir, "配置中心.exe")); err != nil {
		return false, err
	}
	if err := copyFile(serverSource, filepath.Join(installDir, "server", "oslogs-mcp.exe")); err != nil {
		return false, err
	}
	for _, name := range []string{"config.example.json", "使用说明.txt"} {
		from := filepath.Join(sourceDir, name)
		if fileExists(from) {
			if err := copyFile(from, filepath.Join(installDir, name)); err != nil {
				return false, err
			}
		}
	}
	configPath := filepath.Join(installDir, "server", "config.local.json")
	if !fileExists(configPath) {
		example := filepath.Join(installDir, "config.example.json")
		if fileExists(example) {
			if err := copyFile(example, configPath); err != nil {
				return false, err
			}
		} else if err := config.Save(configPath, config.Config{Sources: []config.Source{config.DefaultSource()}}); err != nil {
			return false, err
		}
	}
	if err := os.WriteFile(filepath.Join(installDir, "version.txt"), []byte(appVersion+"\n"), 0600); err != nil {
		return false, err
	}
	cmd := exec.Command(filepath.Join(installDir, "配置中心.exe"))
	if err := cmd.Start(); err != nil {
		return false, err
	}
	return true, nil
}

func fileExists(path string) bool { fi, err := os.Stat(path); return err == nil && !fi.IsDir() }
func copyFile(source, destination string) error {
	if err := os.MkdirAll(filepath.Dir(destination), 0700); err != nil {
		return err
	}
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(destination), ".oslogs-copy-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	_, err = io.Copy(tmp, in)
	if err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err := os.Chmod(tmpName, info.Mode().Perm()); err != nil {
		return err
	}
	return os.Rename(tmpName, destination)
}

func executableDir() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.Dir(exe), nil
}
func resolveConfigPath(base string) string {
	for _, path := range []string{filepath.Join(base, "server", "config.local.json"), filepath.Join(base, "config.local.json")} {
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	if _, err := os.Stat(filepath.Join(base, "server")); err == nil {
		return filepath.Join(base, "server", "config.local.json")
	}
	return filepath.Join(base, "config.local.json")
}
func resolveRuntime(base string) (string, []string) {
	for _, path := range []string{filepath.Join(base, "server", "oslogs-mcp.exe"), filepath.Join(base, "server", "oslogs-mcp"), filepath.Join(base, "oslogs-mcp.exe"), filepath.Join(base, "oslogs-mcp")} {
		if fi, err := os.Stat(path); err == nil && !fi.IsDir() {
			return path, nil
		}
	}
	if source, err := os.Executable(); err == nil {
		return source, []string{"mcp"}
	}
	return "oslogs-mcp.exe", nil
}
func openBrowser(address string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", address)
	case "darwin":
		cmd = exec.Command("open", address)
	default:
		cmd = exec.Command("xdg-open", address)
	}
	return cmd.Start()
}

func (a *application) localOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if host, _, err := net.SplitHostPort(r.Host); err != nil || host != "127.0.0.1" {
			http.Error(w, "local access only", http.StatusForbidden)
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" {
			u, err := url.Parse(origin)
			if err != nil || u.Host != r.Host || (u.Scheme != "http" && u.Scheme != "https") {
				http.Error(w, "origin rejected", http.StatusForbidden)
				return
			}
		}
		a.lastUsed.Store(time.Now().Unix())
		next.ServeHTTP(w, r)
	})
}
func (a *application) routes(mux *http.ServeMux) {
	web, err := fs.Sub(assets, "web")
	if err != nil {
		panic(err)
	}
	mux.Handle("/", http.FileServer(http.FS(web)))
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"ok": true, "status": "ready"})
	})
	mux.HandleFunc("GET /api/bootstrap", a.bootstrap)
	mux.HandleFunc("GET /api/agents", a.scanAgents)
	mux.HandleFunc("POST /api/config/save", a.saveConfig)
	mux.HandleFunc("POST /api/config/test", a.testConfig)
	mux.HandleFunc("POST /api/agents/install", a.installAgent)
	mux.HandleFunc("POST /api/agents/uninstall", a.uninstallAgent)
	mux.HandleFunc("POST /api/quit", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, map[string]any{"ok": true}); go a.quit() })
	mux.HandleFunc("/icons/", func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/icons/")
		if strings.Contains(name, "/") || name == "" {
			http.NotFound(w, r)
			return
		}
		data, err := fs.ReadFile(assets, "web/icons/"+name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/svg+xml")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		_, _ = w.Write(data)
	})
}
func (a *application) bootstrap(w http.ResponseWriter, r *http.Request) {
	cfg, err := config.ReadFile(a.configPath)
	if err != nil {
		fail(w, err)
		return
	}
	items, err := a.manager.Scan("", a.command, a.args)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, map[string]any{"ok": true, "version": appVersion, "config_path": a.configPath, "config": cfg, "runtime": map[string]any{"command": a.command, "args": a.args}, "agents": items})
}
func (a *application) scanAgents(w http.ResponseWriter, r *http.Request) {
	items, err := a.manager.Scan(r.URL.Query().Get("project"), a.command, a.args)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, map[string]any{"ok": true, "agents": items})
}
func (a *application) saveConfig(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Config config.Config `json:"config"`
	}
	if err := readBody(w, r, &body); err != nil {
		fail(w, err)
		return
	}
	if err := config.Save(a.configPath, body.Config); err != nil {
		fail(w, err)
		return
	}
	cfg, err := config.ReadFile(a.configPath)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, map[string]any{"ok": true, "msg": "数据源已保存", "config": cfg})
}
func (a *application) testConfig(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Source config.Source `json:"source"`
	}
	if err := readBody(w, r, &body); err != nil {
		fail(w, err)
		return
	}
	if !strings.HasPrefix(strings.ToLower(body.Source.URL), "http://") && !strings.HasPrefix(strings.ToLower(body.Source.URL), "https://") {
		fail(w, errors.New("Dashboards 地址必须以 http:// 或 https:// 开头"))
		return
	}
	total, millis, err := config.TestConnection(body.Source)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, map[string]any{"ok": true, "total": total, "ms": millis, "msg": fmt.Sprintf("连接成功 · %d ms · 索引文档 %d 条", millis, total)})
}

type agentAction struct {
	ID      string `json:"id"`
	Scope   string `json:"scope"`
	Project string `json:"project"`
}

func (a *application) installAgent(w http.ResponseWriter, r *http.Request) {
	var body agentAction
	if err := readBody(w, r, &body); err != nil {
		fail(w, err)
		return
	}
	if err := a.manager.Install(body.ID, body.Scope, body.Project, a.command, a.args); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, map[string]any{"ok": true, "msg": "MCP 配置已安装"})
}
func (a *application) uninstallAgent(w http.ResponseWriter, r *http.Request) {
	var body agentAction
	if err := readBody(w, r, &body); err != nil {
		fail(w, err)
		return
	}
	if err := a.manager.Uninstall(body.ID, body.Scope, body.Project); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, map[string]any{"ok": true, "msg": "MCP 配置已移除"})
}
func readBody(w http.ResponseWriter, r *http.Request, target any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	defer r.Body.Close()
	if err := json.NewDecoder(r.Body).Decode(target); err != nil {
		return fmt.Errorf("请求内容格式错误：%w", err)
	}
	return nil
}
func fail(w http.ResponseWriter, err error) {
	writeJSON(w, map[string]any{"ok": false, "msg": err.Error()})
}
func writeJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("oslogs-config: response encode: %v", err)
	}
}
