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
