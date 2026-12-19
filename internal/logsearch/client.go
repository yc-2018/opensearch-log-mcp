package logsearch

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/yc-2018/opensearch-log-mcp/internal/config"
)

type Client struct {
	config   config.Source
	http     *http.Client
	mu       sync.Mutex
	loggedIn bool
}

func NewClient(source config.Source) *Client {
	jar, _ := cookiejar.New(nil)
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12, InsecureSkipVerify: !source.VerifyTLS}
	timeout := time.Duration(source.Timeout) * time.Second
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return &Client{
		config: source,
		http: &http.Client{
			Jar: jar, Transport: transport, Timeout: timeout,
			// A 307/308 redirect would otherwise forward the login payload.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

func (c *Client) post(endpoint string, payload any) (int, []byte, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return 0, nil, err
	}
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(data))
	if err != nil {
		return 0, nil, fmt.Errorf("invalid Dashboards URL")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("osd-xsrf", "true")
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	// Error bodies can include echoed requests, credentials and internal data.
	if resp.StatusCode != http.StatusOK {
		return resp.StatusCode, nil, nil
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp.StatusCode, nil, err
	}
	return resp.StatusCode, body, nil
}

func (c *Client) login() error {
	if c.config.User == "" || c.config.Password == "" {
		return fmt.Errorf("OpenSearch credentials missing: set OSB_USER/OSB_PASS or config.local.json")
	}
	base, err := url.Parse(c.config.URL)
	if err != nil || (base.Scheme != "http" && base.Scheme != "https") || base.Hostname() == "" || base.User != nil || base.RawQuery != "" || base.Fragment != "" {
		return fmt.Errorf("invalid Dashboards URL: expected an HTTP(S) base address without credentials, query or fragment")
	}
	status, _, err := c.post(strings.TrimRight(c.config.URL, "/")+"/auth/login", map[string]string{
		"username": c.config.User,
		"password": c.config.Password,
	})
	if err != nil {
		return fmt.Errorf("login failed: %w", err)
	}
	if status != http.StatusOK {
		return fmt.Errorf("login failed HTTP %d", status)
	}
	c.loggedIn = true
	return nil
}

// TestConnection checks index access without returning any log content.
func (c *Client) TestConnection() error {
	result, err := c.Search(c.config.Index, map[string]any{"size": 0, "track_total_hits": false, "query": map[string]any{"match_all": map[string]any{}}})
	if err != nil {
		return err
	}
	if _, ok := result["hits"].(map[string]any); !ok {
		return fmt.Errorf("未收到有效的 OpenSearch 查询结果")
	}
	return nil
}

// ListIndices returns the index names the account is allowed to read, so the
// configurator can offer them for selection instead of asking for a pattern.
func (c *Client) ListIndices() ([]string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.loggedIn {
		if err := c.login(); err != nil {
			return nil, err
		}
	}
	status, body, err := c.get("_cat/indices?format=json&h=index")
	if err != nil {
		return nil, fmt.Errorf("读取索引列表失败: %w", err)
	}
	if status == http.StatusOK {
		return parseIndexList(body)
	}
	// Some clusters block the _cat API for the console proxy user.
	status, body, err = c.get("_aliases")
	if err != nil {
		return nil, fmt.Errorf("读取索引列表失败: %w", err)
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("读取索引列表失败 HTTP %d", status)
	}
	return parseAliasList(body)
}

func parseIndexList(body []byte) ([]string, error) {
	var rows []struct {
		Index string `json:"index"`
	}
	if err := json.Unmarshal(body, &rows); err != nil {
		return nil, fmt.Errorf("索引列表响应无效: %w", err)
	}
	names := make([]string, 0, len(rows))
	for _, row := range rows {
		if row.Index != "" {
			names = append(names, row.Index)
		}
	}
	return sortedNames(names), nil
}

func parseAliasList(body []byte) ([]string, error) {
	var aliases map[string]struct {
		Indices []struct {
			Index string `json:"index"`
		} `json:"indices"`
	}
	if err := json.Unmarshal(body, &aliases); err != nil {
		return nil, fmt.Errorf("索引列表响应无效: %w", err)
	}
	names := make([]string, 0, len(aliases))
	for alias := range aliases {
		names = append(names, alias)
	}
	return sortedNames(names), nil
}

// sortedNames removes duplicates and keeps system indices, which start with a
// dot, at the end of the list.
func sortedNames(names []string) []string {
	sort.Strings(names)
	unique := make([]string, 0, len(names))
	for i, name := range names {
		if i == 0 || name != names[i-1] {
			unique = append(unique, name)
		}
	}
	regular := make([]string, 0, len(unique))
	system := make([]string, 0, len(unique))
	for _, name := range unique {
		if strings.HasPrefix(name, ".") {
			system = append(system, name)
			continue
		}
		regular = append(regular, name)
	}
	return append(regular, system...)
}

// get reads a cluster endpoint through the Dashboards console proxy. The
// proxy only accepts POST requests and carries the real method in the query.
func (c *Client) get(path string) (int, []byte, error) {
	encoded := strings.ReplaceAll(url.QueryEscape(path), "+", "%20")
	endpoint := strings.TrimRight(c.config.URL, "/") + "/api/console/proxy?path=" + encoded + "&method=GET"
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader([]byte("{}")))
	if err != nil {
		return 0, nil, fmt.Errorf("invalid Dashboards URL")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("osd-xsrf", "true")
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return resp.StatusCode, nil, nil
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp.StatusCode, nil, err
	}
	return resp.StatusCode, body, nil
}

func (c *Client) Search(index string, dsl map[string]any) (map[string]any, error) {
	if err := config.ValidateIndex(index); err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.loggedIn {
		if err := c.login(); err != nil {
			return nil, err
		}
	}
	encodedIndex := strings.ReplaceAll(url.QueryEscape(index+"/_search"), "+", "%20")
	endpoint := strings.TrimRight(c.config.URL, "/") + "/api/console/proxy?path=" + encodedIndex + "&method=POST"
	for attempt := 1; attempt <= 2; attempt++ {
		status, body, err := c.post(endpoint, dsl)
		if err != nil {
			return nil, fmt.Errorf("search request failed: %w", err)
		}
		if status == http.StatusUnauthorized || status == http.StatusForbidden {
			c.loggedIn = false
			if attempt == 1 {
				if err := c.login(); err != nil {
					return nil, err
				}
				continue
			}
		}
		if status != http.StatusOK {
			return nil, fmt.Errorf("search failed HTTP %d", status)
		}
		var response map[string]any
		if err := decodeObject(body, &response); err != nil {
			return nil, fmt.Errorf("invalid search response JSON: %w", err)
		}
		return response, nil
	}
	return nil, fmt.Errorf("search failed after re-auth")
}
