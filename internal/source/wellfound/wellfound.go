// Package wellfound extracts vacancies from wellfound.com role pages.
//
// Results are read from the __NEXT_DATA__ Apollo cache instead of the rendered DOM.
package wellfound

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"jobs_scanner/internal/httpx"
	"jobs_scanner/internal/model"
	"jobs_scanner/internal/source"
)

// Compile-time check that Parser satisfies source.Fetcher.
var _ source.Fetcher = (*Parser)(nil)

const (
	DefaultBaseURL = "https://wellfound.com"
	DefaultRole    = "backend-engineer"

	sourceName = "wellfound"
)

var nextDataRe = regexp.MustCompile(`(?s)<script id="__NEXT_DATA__"[^>]*>(.*?)</script>`)

// Parser fetches vacancies from a wellfound.com role page.
type Parser struct {
	// Role is the role slug; empty uses DefaultRole.
	Role  string
	Query string

	BaseURL   string
	UserAgent string
	Client    *http.Client

	ProxyURL string
	// MinInterval is the minimum delay between requests. Zero uses
	// httpx.DefaultMinInterval; a negative value disables throttling.
	MinInterval time.Duration
	// MaxRetries is how many times transient failures are retried. Zero uses
	// httpx.DefaultMaxRetries; a negative value disables retries.
	MaxRetries int
}

// Fetch returns the vacancies listed on the configured role page.
func (p *Parser) Fetch(ctx context.Context) ([]model.Vacancy, error) {
	role := strings.TrimSpace(p.Role)
	if role == "" {
		role = DefaultRole
	}

	body, err := p.client().Get(ctx, "/role/"+url.PathEscape(role), nil)
	if err != nil {
		return nil, err
	}
	match := nextDataRe.FindSubmatch(body)
	if match == nil {
		return nil, fmt.Errorf("wellfound: __NEXT_DATA__ not found (bot-check page?)")
	}
	var data nextData
	if err := json.Unmarshal(match[1], &data); err != nil {
		return nil, fmt.Errorf("wellfound: decode next data: %w", err)
	}

	companies := make(map[string]string)
	var listings []listing
	for _, raw := range data.Props.PageProps.ApolloState.Data {
		var probe struct {
			Typename string `json:"__typename"`
		}
		if err := json.Unmarshal(raw, &probe); err != nil {
			continue
		}
		switch probe.Typename {
		case "StartupResult":
			var s startup
			if err := json.Unmarshal(raw, &s); err == nil {
				for _, ref := range s.HighlightedJobListings {
					if ref.Ref != "" {
						companies[ref.Ref] = s.Name
					}
				}
			}
		case "JobListingSearchResult":
			var l listing
			if err := json.Unmarshal(raw, &l); err == nil {
				listings = append(listings, l)
			}
		}
	}

	// Apollo's cache is a map, so impose a deterministic order (newest first).
	sort.SliceStable(listings, func(i, j int) bool {
		if listings[i].LiveStartAt != listings[j].LiveStartAt {
			return listings[i].LiveStartAt > listings[j].LiveStartAt
		}
		return listings[i].ID < listings[j].ID
	})

	matcher := source.NewMatcher(p.Query)
	vacancies := make([]model.Vacancy, 0, len(listings))
	for _, l := range listings {
		if strings.TrimSpace(l.Title) == "" {
			continue
		}
		if !source.MatchAny(matcher, l.Title, l.PrimaryRoleTitle) {
			continue
		}
		v := model.Vacancy{
			Title:       source.CleanText(l.Title),
			Company:     source.CleanText(companies["JobListingSearchResult:"+l.ID]),
			Salary:      source.CleanText(l.Compensation),
			Location:    source.CleanText(strings.Join(l.LocationNames, ", ")),
			URL:         jobURL(l),
			Source:      sourceName,
			Description: strings.TrimSpace(l.Description),
			RawDate:     strconv.FormatInt(l.LiveStartAt, 10),
			Schedule:    schedule(l),
		}
		if l.LiveStartAt > 0 {
			v.NormalizedAt = time.Unix(l.LiveStartAt, 0).UTC()
		}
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

func schedule(l listing) string {
	switch {
	case l.Remote || strings.EqualFold(l.RemoteConfig.Kind, "REMOTE"):
		return "Remote"
	case l.RemoteConfig.Kind != "":
		return l.RemoteConfig.Kind
	default:
		return ""
	}
}

func jobURL(l listing) string {
	if l.ID == "" {
		return ""
	}
	if l.Slug == "" {
		return DefaultBaseURL + "/jobs/" + l.ID
	}
	return DefaultBaseURL + "/jobs/" + l.ID + "-" + l.Slug
}

type nextData struct {
	Props struct {
		PageProps struct {
			ApolloState struct {
				Data map[string]json.RawMessage `json:"data"`
			} `json:"apolloState"`
		} `json:"pageProps"`
	} `json:"props"`
}

type startup struct {
	Name                   string `json:"name"`
	HighlightedJobListings []struct {
		Ref string `json:"__ref"`
	} `json:"highlightedJobListings"`
}

type listing struct {
	ID               string   `json:"id"`
	Title            string   `json:"title"`
	Slug             string   `json:"slug"`
	Compensation     string   `json:"compensation"`
	LocationNames    []string `json:"locationNames"`
	JobType          string   `json:"jobType"`
	Description      string   `json:"description"`
	LiveStartAt      int64    `json:"liveStartAt"`
	Remote           bool     `json:"remote"`
	PrimaryRoleTitle string   `json:"primaryRoleTitle"`
	RemoteConfig     struct {
		Kind string `json:"kind"`
	} `json:"remoteConfig"`
}
