// Package httpx provides the HTTP client used by the source parsers, with
// throttling, retries for transient failures and optional proxy support.
package httpx

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/proxy"
)

const (
	DefaultUserAgent = "jobs-scanner/0.1"
	// BrowserUserAgent is a desktop Chrome UA; some sites reject non-browser clients.
	BrowserUserAgent   = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36"
	DefaultMinInterval = 200 * time.Millisecond
	DefaultMaxRetries  = 2
	maxBackoff         = 10 * time.Second
	maxResponseBytes   = 10 << 20 // 10 MiB

	// defaultAccept avoids application/json because hh.ru answers 406 for it.
	defaultAccept = "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8"
)

// Client is a net/http client wrapper that is safe for concurrent use.
type Client struct {
	BaseURL   string
	UserAgent string
	Headers   http.Header
	// ProxyURL routes requests through a proxy.
	ProxyURL string
	// MinInterval: zero uses DefaultMinInterval, negative disables throttling.
	MinInterval time.Duration
	// MaxRetries: zero uses DefaultMaxRetries, negative disables retries.
	MaxRetries int
	// HTTPClient overrides the underlying client and disables ProxyURL.
	HTTPClient *http.Client

	mu        sync.Mutex
	next      time.Time
	client    *http.Client
	clientErr error
}

// Get performs a GET request for path (joined with BaseURL and params) and
// returns the response body. Non-2xx responses are reported as *StatusError.
func (c *Client) Get(ctx context.Context, path string, params url.Values) ([]byte, error) {
	u, err := c.buildURL(path, params)
	if err != nil {
		return nil, err
	}
	return c.do(ctx, u)
}

func (c *Client) buildURL(path string, params url.Values) (*url.URL, error) {
	base := strings.TrimRight(c.BaseURL, "/")
	u, err := url.Parse(base + path)
	if err != nil {
		return nil, fmt.Errorf("httpx: build url: %w", err)
	}
	if u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("httpx: BaseURL is not set, cannot request %q", path)
	}
	if len(params) > 0 {
		u.RawQuery = params.Encode()
	}
	return u, nil
}

func (c *Client) do(ctx context.Context, u *url.URL) ([]byte, error) {
	retries := c.maxRetries()
	for attempt := 0; ; attempt++ {
		body, err := c.attempt(ctx, u)
		if err == nil {
			return body, nil
		}

		var retryable *retryableError
		if attempt >= retries || !errors.As(err, &retryable) {
			return nil, err
		}

		delay := backoff(attempt)
		if retryable.retryAfter > delay {
			delay = retryable.retryAfter
		}
		if delay > maxBackoff {
			delay = maxBackoff
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
}

func (c *Client) attempt(ctx context.Context, u *url.URL) ([]byte, error) {
	if err := c.wait(ctx); err != nil {
		return nil, err
	}

	client, err := c.httpClient()
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("httpx: build request: %w", err)
	}
	req.Header.Set("User-Agent", c.userAgent())
	for key, values := range c.Headers {
		for _, value := range values {
			req.Header.Add(key, value)
		}
	}
	if req.Header.Get("Accept") == "" {
		req.Header.Set("Accept", defaultAccept)
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, &retryableError{err: fmt.Errorf("httpx: %s: %w", u.Redacted(), err)}
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, &retryableError{err: fmt.Errorf("httpx: read response: %w", err)}
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return body, nil
	}

	statusErr := &StatusError{Code: resp.StatusCode, Body: body, Header: resp.Header}
	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= http.StatusInternalServerError {
		return nil, &retryableError{
			err:        statusErr,
			retryAfter: parseRetryAfter(resp.Header.Get("Retry-After")),
		}
	}
	return nil, statusErr
}

func (c *Client) wait(ctx context.Context) error {
	interval := c.minInterval()
	if interval <= 0 {
		return nil
	}

	c.mu.Lock()
	now := time.Now()
	delay := c.next.Sub(now)
	if delay < 0 {
		delay = 0
	}
	c.next = now.Add(delay + interval)
	c.mu.Unlock()

	if delay <= 0 {
		return nil
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (c *Client) httpClient() (*http.Client, error) {
	if c.HTTPClient != nil {
		return c.HTTPClient, nil
	}
	if c.ProxyURL == "" {
		return http.DefaultClient, nil
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if c.client != nil || c.clientErr != nil {
		return c.client, c.clientErr
	}
	c.client, c.clientErr = NewClient(c.ProxyURL)
	return c.client, c.clientErr
}

func (c *Client) userAgent() string {
	if c.UserAgent != "" {
		return c.UserAgent
	}
	return DefaultUserAgent
}

func (c *Client) minInterval() time.Duration {
	switch {
	case c.MinInterval < 0:
		return 0
	case c.MinInterval == 0:
		return DefaultMinInterval
	default:
		return c.MinInterval
	}
}

func (c *Client) maxRetries() int {
	switch {
	case c.MaxRetries < 0:
		return 0
	case c.MaxRetries == 0:
		return DefaultMaxRetries
	default:
		return c.MaxRetries
	}
}

// NewClient builds an *http.Client that dials through proxyURL; empty returns
// http.DefaultClient. HTTP(S) and SOCKS5 ("socks5://", "socks5h://") are supported.
func NewClient(proxyURL string) (*http.Client, error) {
	if strings.TrimSpace(proxyURL) == "" {
		return http.DefaultClient, nil
	}
	u, err := url.Parse(strings.TrimSpace(proxyURL))
	if err != nil {
		return nil, fmt.Errorf("httpx: parse proxy url: %w", err)
	}

	switch u.Scheme {
	case "socks5", "socks5h":
		dialer, err := proxy.FromURL(u, proxy.Direct)
		if err != nil {
			return nil, fmt.Errorf("httpx: build socks5 proxy: %w", err)
		}
		return &http.Client{Transport: &http.Transport{
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				if dctx, ok := dialer.(interface {
					DialContext(context.Context, string, string) (net.Conn, error)
				}); ok {
					return dctx.DialContext(ctx, network, addr)
				}
				return dialer.Dial(network, addr)
			},
		}}, nil
	case "http", "https":
		return &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(u)}}, nil
	default:
		return nil, fmt.Errorf("httpx: unsupported proxy scheme %q", u.Scheme)
	}
}

// StatusError is returned for non-2xx responses.
type StatusError struct {
	Code   int
	Body   []byte
	Header http.Header
}

func (e *StatusError) Error() string {
	msg := strings.TrimSpace(string(e.Body))
	if msg == "" {
		msg = http.StatusText(e.Code)
	}
	if len(msg) > 200 {
		msg = msg[:200] + "…"
	}
	return fmt.Sprintf("http %d: %s", e.Code, msg)
}

type retryableError struct {
	err        error
	retryAfter time.Duration
}

func (e *retryableError) Error() string { return e.err.Error() }
func (e *retryableError) Unwrap() error { return e.err }

func backoff(attempt int) time.Duration {
	const base = 250 * time.Millisecond
	delay := base << attempt
	if delay <= 0 || delay > maxBackoff {
		return maxBackoff
	}
	return delay
}

func parseRetryAfter(value string) time.Duration {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	if seconds, err := strconv.Atoi(value); err == nil {
		return time.Duration(seconds) * time.Second
	}
	if t, err := http.ParseTime(value); err == nil {
		if d := time.Until(t); d > 0 {
			return d
		}
	}
	return 0
}
