// Package arbeitnow fetches vacancies from the arbeitnow.com job board API
// (mostly Germany and remote roles in Europe).
package arbeitnow

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"jobs_scanner/internal/model"
	"jobs_scanner/internal/source"
)

var _ source.Fetcher = (*Parser)(nil)

const (
	DefaultBaseURL = "https://www.arbeitnow.com"
	DefaultPages   = 3
	sourceName     = "arbeitnow"
)

// Parser pages through the board; the API has no search, so Query filters locally.
type Parser struct {
	source.Transport
	// Query keeps only vacancies whose title or tags match it.
	Query string
	// Remote keeps only remote vacancies.
	Remote bool
	// MaxPages is the number of pages read; zero uses DefaultPages.
	MaxPages int
}

type response struct {
	Data []struct {
		Title     string   `json:"title"`
		Company   string   `json:"company_name"`
		Desc      string   `json:"description"`
		Remote    bool     `json:"remote"`
		URL       string   `json:"url"`
		Tags      []string `json:"tags"`
		JobTypes  []string `json:"job_types"`
		Location  string   `json:"location"`
		CreatedAt int64    `json:"created_at"`
	} `json:"data"`
}

func (p *Parser) Fetch(ctx context.Context) ([]model.Vacancy, error) {
	pages := p.MaxPages
	if pages <= 0 {
		pages = DefaultPages
	}
	client := p.HTTP(DefaultBaseURL, source.JSONHeaders())
	matcher := source.NewMatcher(p.Query)

	var out []model.Vacancy
	for page := 1; page <= pages; page++ {
		body, err := client.Get(ctx, "/api/job-board-api", url.Values{"page": {strconv.Itoa(page)}})
		if err != nil {
			if page == 1 {
				return nil, err
			}
			break
		}
		var resp response
		if err := json.Unmarshal(body, &resp); err != nil {
			return nil, fmt.Errorf("arbeitnow: decode jobs: %w", err)
		}
		if len(resp.Data) == 0 {
			break
		}
		for _, j := range resp.Data {
			if (p.Remote && !j.Remote) || !source.MatchAny(matcher, j.Title, strings.Join(j.Tags, " ")) {
				continue
			}
			v := model.Vacancy{
				Title:       source.CleanText(j.Title),
				Company:     source.CleanText(j.Company),
				Location:    source.CleanText(j.Location),
				URL:         strings.TrimSpace(j.URL),
				Source:      sourceName,
				Skills:      j.Tags,
				Description: source.HTMLToText(j.Desc),
			}
			if j.Remote {
				v.Schedule = "remote"
			}
			if j.CreatedAt > 0 {
				v.NormalizedAt = time.Unix(j.CreatedAt, 0).UTC()
				v.RawDate = v.NormalizedAt.Format(time.RFC3339)
			}
			out = append(out, v)
		}
	}
	return out, nil
}
