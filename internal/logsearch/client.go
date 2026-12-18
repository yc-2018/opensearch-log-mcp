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
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12}
	if !source.VerifyTLS {
		tlsConfig.InsecureSkipVerify = true // matches OSB_VERIFY_TLS=false behavior
	}
	transport := &http.Transport{TLSClientConfig: tlsConfig}
	timeout := time.Duration(source.Timeout) * time.Second
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return &Client{
		config: source,
		http:   &http.Client{Jar: jar, Transport: transport, Timeout: timeout},
	}
}

func (c *Client) post(ctxRequest func(string, []byte) (*http.Request, error), endpoint string, payload any) (int, []byte, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return 0, nil, err
	}
	req, err := ctxRequest(endpoint, data)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("osd-xsrf", "true")
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp.StatusCode, nil, err
	}
	return resp.StatusCode, body, nil
}

func requestFactory(endpoint string, data []byte) (*http.Request, error) {
	return http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(data))
}

func (c *Client) login() error {
	if c.config.User == "" || c.config.Password == "" {
		return fmt.Errorf("OpenSearch credentials missing: set OSB_USER/OSB_PASS or config.local.json")
	}
	status, body, err := c.post(requestFactory, strings.TrimRight(c.config.URL, "/")+"/auth/login", map[string]string{
		"username": c.config.User,
		"password": c.config.Password,
	})
	if err != nil {
		return fmt.Errorf("login failed: %w", err)
	}
	if status != http.StatusOK {
		return fmt.Errorf("login failed HTTP %d: %s", status, truncateBytes(body, 200))
	}
	c.loggedIn = true
	return nil
}

func (c *Client) Search(index string, dsl map[string]any) (map[string]any, error) {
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
		status, body, err := c.post(requestFactory, endpoint, dsl)
		if err != nil {
			return nil, fmt.Errorf("search request failed: %w", err)
		}
		if (status == http.StatusUnauthorized || status == http.StatusForbidden) && attempt == 1 {
			c.loggedIn = false
			if err := c.login(); err != nil {
				return nil, err
			}
			continue
		}
		if status != http.StatusOK {
			return nil, fmt.Errorf("search failed HTTP %d: %s", status, truncateBytes(body, 400))
		}
		var response map[string]any
		if err := json.Unmarshal(body, &response); err != nil {
			return nil, fmt.Errorf("invalid search response JSON: %w", err)
		}
		return response, nil
	}
	return nil, fmt.Errorf("search failed after re-auth")
}

func truncateBytes(text []byte, max int) string {
	if len(text) <= max {
		return string(text)
	}
	return string(text[:max])
}
