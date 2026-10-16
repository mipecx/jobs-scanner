// Package golangprojects fetches Go vacancies from the golangprojects.com RSS
// feed, whose item titles follow "<position> @ <company>".
package golangprojects

import (
	"context"
	"encoding/xml"
	"fmt"
	"net/http"
	"strings"
	"time"

	"jobs_scanner/internal/httpx"
	"jobs_scanner/internal/model"
	"jobs_scanner/internal/source"
)

var _ source.Fetcher = (*Parser)(nil)

const (
	DefaultBaseURL = "https://www.golangprojects.com"
	feedPath       = "/rss.xml"

	sourceName = "golangprojects"
)

// Parser fetches vacancies from the golangprojects.com RSS feed.
type Parser struct {
	// Query, when set, keeps only vacancies matching it (see source.NewMatcher).
	Query string

	BaseURL   string
	UserAgent string
	Client    *http.Client

	ProxyURL string
	// MinInterval zero uses httpx.DefaultMinInterval; negative disables throttling.
	MinInterval time.Duration
	// MaxRetries zero uses httpx.DefaultMaxRetries; negative disables retries.
	MaxRetries int
}

// Fetch returns the vacancies currently listed in the RSS feed.
func (p *Parser) Fetch(ctx context.Context) ([]model.Vacancy, error) {
	body, err := p.client().Get(ctx, feedPath, nil)
	if err != nil {
		return nil, err
	}
	var feed rss
	if err := xml.Unmarshal(body, &feed); err != nil {
		return nil, fmt.Errorf("golangprojects: decode feed: %w", err)
	}

	matcher := source.NewMatcher(p.Query)
	vacancies := make([]model.Vacancy, 0, len(feed.Channel.Items))
	for _, item := range feed.Channel.Items {
		title, company := splitTitle(source.CleanText(item.Title))
		if title == "" || !matcher(title) {
			continue
		}
		v := model.Vacancy{
			Title:       title,
			Company:     company,
			URL:         strings.TrimSpace(source.FirstNonEmpty(item.Link, item.GUID)),
			Source:      sourceName,
			Description: source.HTMLToText(item.Description),
			RawDate:     strings.TrimSpace(item.PubDate),
		}
		v.NormalizedAt = source.ParseTime(item.PubDate)
		vacancies = append(vacancies, v)
	}
	return vacancies, nil
}

func (p *Parser) client() *httpx.Client {
	return &httpx.Client{
		BaseURL:     source.FirstNonEmpty(p.BaseURL, DefaultBaseURL),
		UserAgent:   source.FirstNonEmpty(p.UserAgent, httpx.BrowserUserAgent),
		ProxyURL:    p.ProxyURL,
		MinInterval: p.MinInterval,
		MaxRetries:  p.MaxRetries,
		HTTPClient:  p.Client,
	}
}

func splitTitle(s string) (title, company string) {
	if i := strings.LastIndex(s, " @ "); i >= 0 {
		return strings.TrimSpace(s[:i]), strings.TrimSpace(s[i+3:])
	}
	return strings.TrimSpace(s), ""
}

type rss struct {
	Channel struct {
		Items []struct {
			Title       string `xml:"title"`
			Link        string `xml:"link"`
			GUID        string `xml:"guid"`
			Description string `xml:"description"`
			PubDate     string `xml:"pubDate"`
		} `xml:"item"`
	} `xml:"channel"`
}
