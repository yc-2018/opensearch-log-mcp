package config

import (
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"time"
)

// TestConnection logs into OpenSearch Dashboards and runs a zero-hit count query.
func TestConnection(source Source) (int64, int, error) {
	jar, _ := cookiejar.New(nil)
	timeout := time.Duration(source.Timeout) * time.Second
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	transport := &http.Transport{}
	if !source.VerifyTLS {
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	}
	client := &http.Client{Jar: jar, Timeout: timeout, Transport: transport}
	post := func(endpoint string, value any) (*http.Response, error) {
		body, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}
		req, err := http.NewRequest(http.MethodPost, strings.TrimRight(source.URL, "/")+endpoint, strings.NewReader(string(body)))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("osd-xsrf", "true")
		return client.Do(req)
	}
	started := time.Now()
	resp, err := post("/auth/login", map[string]string{"username": source.User, "password": source.Password})
	if err != nil {
		return 0, 0, err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, 0, fmt.Errorf("登录失败 HTTP %d", resp.StatusCode)
	}
	path := url.QueryEscape(source.Index + "/_search")
	resp, err = post("/api/console/proxy?path="+path+"&method=POST", map[string]any{"size": 0, "track_total_hits": true, "query": map[string]any{"match_all": map[string]any{}}})
	if err != nil {
		return 0, 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, 0, fmt.Errorf("查询失败 HTTP %d", resp.StatusCode)
	}
	var payload struct {
		Hits struct {
			Total any `json:"total"`
		} `json:"hits"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return 0, 0, err
	}
	var total int64
	switch v := payload.Hits.Total.(type) {
	case float64:
		total = int64(v)
	case map[string]any:
		if n, ok := v["value"].(float64); ok {
			total = int64(n)
		}
	}
	return total, int(time.Since(started).Milliseconds()), nil
}
