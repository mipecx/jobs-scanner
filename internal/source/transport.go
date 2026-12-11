package source

import (
	"net/http"
	"time"

	"jobs_scanner/internal/httpx"
)

// Transport holds the HTTP settings every source shares. Parsers embed it so a
// new source only declares what is specific to it.
type Transport struct {
	BaseURL   string
	UserAgent string
	Client    *http.Client

	ProxyURL string
	// MinInterval zero uses httpx.DefaultMinInterval; negative disables throttling.
	MinInterval time.Duration
	// MaxRetries zero uses httpx.DefaultMaxRetries; negative disables retries.
	MaxRetries int
}

// HTTP builds the client, falling back to defaultBase when BaseURL is empty.
// headers may be nil.
func (t Transport) HTTP(defaultBase string, headers http.Header) *httpx.Client {
	return &httpx.Client{
		BaseURL:     FirstNonEmpty(t.BaseURL, defaultBase),
		UserAgent:   FirstNonEmpty(t.UserAgent, httpx.BrowserUserAgent),
		Headers:     headers,
		ProxyURL:    t.ProxyURL,
		MinInterval: t.MinInterval,
		MaxRetries:  t.MaxRetries,
		HTTPClient:  t.Client,
	}
}

// JSONHeaders asks the server for JSON.
func JSONHeaders() http.Header {
	return http.Header{"Accept": []string{"application/json"}}
}
