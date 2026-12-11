// Package remotive fetches vacancies from the remotive.com JSON API.
package remotive

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"jobs_scanner/internal/model"
	"jobs_scanner/internal/source"
)

var _ source.Fetcher = (*Parser)(nil)

const (
	DefaultBaseURL = "https://remotive.com"
	sourceName     = "remotive"
)

// Parser queries the Remotive API.
type Parser struct {
	source.Transport
	// Query is sent as the server-side search and also filters title and tags.
	Query string
	// Category is a Remotive category slug such as "software-dev".
	Category string
}

type response struct {
	Jobs []struct {
		URL      string   `json:"url"`
		Title    string   `json:"title"`
		Company  string   `json:"company_name"`
		Tags     []string `json:"tags"`
		JobType  string   `json:"job_type"`
		Date     string   `json:"publication_date"`
		Location string   `json:"candidate_required_location"`
		Salary   string   `json:"salary"`
		Desc     string   `json:"description"`
	} `json:"jobs"`
}

func (p *Parser) Fetch(ctx context.Context) ([]model.Vacancy, error) {
	params := url.Values{}
	if q := strings.TrimSpace(p.Query); q != "" {
		params.Set("search", q)
	}
	if p.Category != "" {
		params.Set("category", p.Category)
	}
	body, err := p.HTTP(DefaultBaseURL, source.JSONHeaders()).Get(ctx, "/api/remote-jobs", params)
	if err != nil {
		return nil, err
	}
	var resp response
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("remotive: decode jobs: %w", err)
	}
	matcher := source.NewMatcher(p.Query)
	var out []model.Vacancy
	for _, j := range resp.Jobs {
		if !source.MatchAny(matcher, j.Title, strings.Join(j.Tags, " ")) {
			continue
		}
		v := model.Vacancy{
			Title:       source.CleanText(j.Title),
			Company:     source.CleanText(j.Company),
			Location:    source.CleanText(j.Location),
			Salary:      source.CleanText(j.Salary),
			Schedule:    "remote " + strings.ReplaceAll(j.JobType, "_", " "),
			URL:         strings.TrimSpace(j.URL),
			Source:      sourceName,
			Skills:      j.Tags,
			Description: source.HTMLToText(j.Desc),
			RawDate:     j.Date,
		}
		v.NormalizedAt = source.ParseTime(j.Date)
		out = append(out, v)
	}
	return out, nil
}
