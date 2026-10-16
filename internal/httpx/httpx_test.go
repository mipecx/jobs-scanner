package httpx

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"
)

func TestNewClient(t *testing.T) {
	if c, err := NewClient(""); err != nil || c == nil {
		t.Errorf("empty: got client=%v err=%v", c, err)
	}
	if _, err := NewClient("socks5://127.0.0.1:1080"); err != nil {
		t.Errorf("socks5: unexpected error %v", err)
	}
	if _, err := NewClient("http://user:pass@127.0.0.1:3128"); err != nil {
		t.Errorf("http: unexpected error %v", err)
	}
	if _, err := NewClient("ftp://127.0.0.1"); err == nil {
		t.Error("ftp: expected error, got nil")
	}
}

func TestClientRetriesTransientFailure(t *testing.T) {
	var calls atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	c := &Client{BaseURL: srv.URL, MinInterval: -1, MaxRetries: 3}
	body, err := c.Get(context.Background(), "/x", nil)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if string(body) != "ok" {
		t.Errorf("body = %q, want ok", body)
	}
	if n := calls.Load(); n != 2 {
		t.Errorf("calls = %d, want 2", n)
	}
}

func TestClientDoesNotRetryClientError(t *testing.T) {
	var calls atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte("nope"))
	}))
	defer srv.Close()

	c := &Client{BaseURL: srv.URL, MinInterval: -1, MaxRetries: 3}
	_, err := c.Get(context.Background(), "/x", nil)
	if err == nil {
		t.Fatal("Get() on 403: expected error, got nil")
	}
	var status *StatusError
	if !errors.As(err, &status) {
		t.Fatalf("error type = %T, want *StatusError", err)
	}
	if status.Code != http.StatusForbidden {
		t.Errorf("status code = %d, want 403", status.Code)
	}
	if n := calls.Load(); n != 1 {
		t.Errorf("calls = %d, want 1", n)
	}
}

func TestClientSendsParamsAndHeaders(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("text"); got != "go" {
			t.Errorf("text = %q", got)
		}
		if got := r.Header.Get("Cookie"); got != "a=b" {
			t.Errorf("Cookie = %q", got)
		}
	}))
	defer srv.Close()

	c := &Client{BaseURL: srv.URL, MinInterval: -1, Headers: http.Header{"Cookie": {"a=b"}}}
	if _, err := c.Get(context.Background(), "/x", url.Values{"text": {"go"}}); err != nil {
		t.Fatalf("Get() error = %v", err)
	}
}

func TestParseRetryAfter(t *testing.T) {
	tests := []struct {
		in   string
		want time.Duration
	}{
		{"", 0},
		{"7", 7 * time.Second},
		{"0", 0},
		{"garbage", 0},
	}
	for _, tt := range tests {
		if got := parseRetryAfter(tt.in); got != tt.want {
			t.Errorf("parseRetryAfter(%q) = %v, want %v", tt.in, got, tt.want)
		}
	}
}
