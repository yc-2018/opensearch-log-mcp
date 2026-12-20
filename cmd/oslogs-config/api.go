package main

import (
	"crypto/sha256"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/yc-2018/opensearch-log-mcp/internal/config"
	"github.com/yc-2018/opensearch-log-mcp/internal/logsearch"
)

//go:embed web
var assets embed.FS

type response map[string]any
type endpoint func(*http.Request) (response, error)

func api(f endpoint) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
		out, err := f(r)
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			out = response{"ok": false, "msg": err.Error()}
		} else {
			out["ok"] = true
		}
		_ = json.NewEncoder(w).Encode(out)
	}
}

func (a *application) routes(mux *http.ServeMux) {
	web, _ := fs.Sub(assets, "web")
	mux.Handle("GET /", http.FileServer(http.FS(web)))
	mux.HandleFunc("GET /api/bootstrap", api(a.bootstrap))
	mux.HandleFunc("GET /api/agents", api(a.scan))
	mux.HandleFunc("POST /api/config/save", api(a.save))
	mux.HandleFunc("POST /api/config/test", api(a.test))
	mux.HandleFunc("POST /api/config/indices", api(a.indices))
	mux.HandleFunc("POST /api/agents/install", api(a.changeAgent))
	mux.HandleFunc("POST /api/agents/uninstall", api(a.changeAgent))
	mux.HandleFunc("POST /api/remove-all", api(a.removeAll))
	mux.HandleFunc("POST /api/choose", api(func(*http.Request) (response, error) {
		path, err := chooseFolder()
		return response{"path": path}, err
	}))
	mux.HandleFunc("POST /api/quit", api(func(*http.Request) (response, error) { a.quit(); return response{}, nil }))
	mux.HandleFunc("GET /api/update", api(checkUpdate))
}

// The browser gets an index for each saved password. A changed endpoint
// requires the user to supply a new password, even when testing a draft.
type draft struct {
	Config   config.Config `json:"config"`
	Keep     []*int        `json:"keep"`
	Revision string        `json:"revision"`
}

func (a *application) snapshot() (config.Config, string, error) {
	b, err := os.ReadFile(a.configPath)
	if err != nil && !os.IsNotExist(err) {
		return config.Config{}, "", err
	}
	cfg, err := config.Decode(b)
	return cfg, fmt.Sprintf("%x", sha256.Sum256(append([]byte(a.token), b...))), err
}

func (a *application) view() (response, error) {
	cfg, revision, err := a.snapshot()
	if err != nil {
		return nil, err
	}
	saved := fileExists(a.configPath)
	if !saved {
		cfg.Sources[0].Index = "logs-*"
		cfg.DefaultSource = cfg.Sources[0].Name
	}
	keep := make([]*int, len(cfg.Sources))
	for i := range cfg.Sources {
		if cfg.Sources[i].Password != "" {
			id := i
			keep[i] = &id
			cfg.Sources[i].Password = ""
		}
	}
	return response{"config": cfg, "keep": keep, "revision": revision, "saved": saved}, nil
}

func (a *application) scan(r *http.Request) (response, error) {
	project := strings.TrimSpace(r.URL.Query().Get("project"))
	if project != "" {
		info, err := os.Stat(project)
		if !filepath.IsAbs(project) || err != nil || !info.IsDir() {
			return nil, errors.New("请填写已存在的项目文件夹绝对路径")
		}
	}
	items, err := a.manager.Scan(project, a.command, a.args)
	return response{"agents": items}, err
}

func (a *application) bootstrap(r *http.Request) (response, error) {
	data, err := a.view()
	if err != nil {
		return nil, fmt.Errorf("无法打开 %s，原文件已保留。%w", a.configPath, err)
	}
	items, err := a.scan(r)
	if err != nil {
		return nil, err
	}
	data["agents"] = items["agents"]
	data["runtime"] = response{"command": a.command, "args": a.args}
	data["version"] = ConfiguratorVersion
	data["mcp_version"] = logsearch.Version
	data["config_path"] = a.configPath
	return data, nil
}

func body(r *http.Request, v any) error {
	b, err := io.ReadAll(r.Body)
	if err != nil || json.Unmarshal(b, v) != nil {
		return errors.New("请求数据无效或过大")
	}
	return nil
}
func (a *application) readDraft(r *http.Request) (config.Config, error) {
	var d draft
	if err := body(r, &d); err != nil {
		return config.Config{}, err
	}
	old, rev, err := a.snapshot()
	if err != nil {
		return config.Config{}, err
	}
	if rev != d.Revision {
		return config.Config{}, errors.New("配置文件已在其他窗口修改，请刷新后重试")
	}
	if len(d.Keep) != len(d.Config.Sources) {
		return config.Config{}, errors.New("数据源与密码数量不匹配")
	}
	for i, ref := range d.Keep {
		s := &d.Config.Sources[i]
		if ref == nil || s.Password != "" {
			continue
		}
		if *ref < 0 || *ref >= len(old.Sources) {
			return config.Config{}, errors.New("已保存密码无效，请刷新")
		}
		prev := old.Sources[*ref]
		if prev.URL != strings.TrimRight(s.URL, "/") || prev.User != s.User {
			return config.Config{}, errors.New("地址或账号已改变，请重新输入密码")
		}
		s.Password = prev.Password
	}
	return d.Config, nil
}

func (a *application) save(r *http.Request) (response, error) {
	cfg, err := a.readDraft(r)
	if err != nil {
		return nil, err
	}
	if err := config.Save(a.configPath, cfg); err != nil {
		return nil, err
	}
	return a.view()
}

func (a *application) test(r *http.Request) (response, error) {
	cfg, err := a.readDraft(r)
	if err != nil {
		return nil, err
	}
	if len(cfg.Sources) != 1 {
		return nil, errors.New("请选择一个数据源")
	}
	s := cfg.Sources[0]
	if err := config.ValidateSource(s); err != nil {
		return nil, err
	}
	if s.User == "" || s.Password == "" {
		return nil, errors.New("请先填写只读账号和密码")
	}
	start := time.Now()
	if err := logsearch.NewClient(s).TestConnection(); err != nil {
		return nil, fmt.Errorf("连接失败，%w", err)
	}
	return response{"ms": time.Since(start).Milliseconds()}, nil
}

// indices lists the indices the account can read so the user can pick one
// instead of typing an index pattern by hand.
func (a *application) indices(r *http.Request) (response, error) {
	cfg, err := a.readDraft(r)
	if err != nil {
		return nil, err
	}
	if len(cfg.Sources) != 1 {
		return nil, errors.New("请选择一个数据源")
	}
	s := cfg.Sources[0]
	check := s
	if strings.TrimSpace(check.Index) == "" {
		check.Index = "*"
	}
	if err := config.ValidateSource(check); err != nil {
		return nil, err
	}
	if s.User == "" || s.Password == "" {
		return nil, errors.New("请先填写只读账号和密码")
	}
	names, err := logsearch.NewClient(s).ListIndices()
	if err != nil {
		return nil, err
	}
	return response{"indices": names}, nil
}

func (a *application) changeAgent(r *http.Request) (response, error) {
	var req struct{ ID, Scope, Project string }
	if err := body(r, &req); err != nil {
		return nil, err
	}
	if req.Scope == "project" && !filepath.IsAbs(req.Project) {
		return nil, errors.New("请选择项目目录")
	}
	if r.URL.Path == "/api/agents/uninstall" {
		return response{}, a.manager.Uninstall(req.ID, req.Scope, req.Project)
	}
	if !fileExists(a.command) {
		return nil, errors.New("找不到 MCP 程序，请重新解压发行包")
	}
	return response{}, a.manager.Install(req.ID, req.Scope, req.Project, a.command, a.args)
}

func checkUpdate(r *http.Request) (response, error) {
	const repo = "https://github.com/yc-2018/opensearch-log-mcp/releases/"
	client := http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, _ := http.NewRequestWithContext(r.Context(), "GET", repo+"latest", nil)
	resp, err := client.Do(req)
	if err != nil {
		return nil, errors.New("无法连接 GitHub，请稍后重试")
	}
	defer resp.Body.Close()
	u, err := resp.Location()
	if err != nil || !strings.HasPrefix(u.String(), repo+"tag/") {
		return nil, errors.New("未能获取最新版本")
	}
	return response{"latest": strings.TrimPrefix(u.String(), repo+"tag/")}, nil
}
