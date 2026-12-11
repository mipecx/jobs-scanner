// Package jobicy fetches vacancies from the jobicy.com remote jobs API.
package jobicy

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
	DefaultBaseURL = "https://jobicy.com"
	sourceName     = "jobicy"
)

// Parser queries the Jobicy API.
type Parser struct {
	source.Transport
	// Query is used as the server-side tag search and filters titles locally.
	Query string
	// Geo optionally restricts the region (e.g. "europe", "usa"); empty is worldwide.
	Geo string
}

type response struct {
	Jobs []struct {
		URL       string   `json:"url"`
		Title     string   `json:"jobTitle"`
		Company   string   `json:"companyName"`
		Industry  []string `json:"jobIndustry"`
		Types     []string `json:"jobType"`
		Geo       string   `json:"jobGeo"`
		Level     string   `json:"jobLevel"`
		Excerpt   string   `json:"jobExcerpt"`
		Desc      string   `json:"jobDescription"`
		PubDate   string   `json:"pubDate"`
		SalaryMin float64  `json:"salaryMin"`
		SalaryMax float64  `json:"salaryMax"`
		Currency  string   `json:"salaryCurrency"`
		Period    string   `json:"salaryPeriod"`
	} `json:"jobs"`
}

func (p *Parser) Fetch(ctx context.Context) ([]model.Vacancy, error) {
	params := url.Values{"count": {"50"}}
	if q := strings.TrimSpace(p.Query); q != "" {
		params.Set("tag", strings.ToLower(q))
	}
	if p.Geo != "" {
		params.Set("geo", p.Geo)
	}
	body, err := p.HTTP(DefaultBaseURL, source.JSONHeaders()).Get(ctx, "/api/v2/remote-jobs", params)
	if err != nil {
		return nil, err
	}
	var resp response
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("jobicy: decode jobs: %w", err)
	}
	matcher := source.NewMatcher(p.Query)
	var out []model.Vacancy
	for _, j := range resp.Jobs {
		if !source.MatchAny(matcher, j.Title, j.Excerpt, strings.Join(j.Industry, " ")) {
			continue
		}
		v := model.Vacancy{
			Title:       source.CleanText(j.Title),
			Company:     source.CleanText(j.Company),
			Location:    source.CleanText(j.Geo),
			Experience:  source.CleanText(j.Level),
			Schedule:    "remote " + strings.ToLower(strings.Join(j.Types, ", ")),
			Salary:      salary(j.SalaryMin, j.SalaryMax, j.Currency, j.Period),
			URL:         strings.TrimSpace(j.URL),
			Source:      sourceName,
			Description: source.HTMLToText(source.FirstNonEmpty(j.Desc, j.Excerpt)),
			RawDate:     j.PubDate,
			Skills:      j.Industry,
		}
		v.NormalizedAt = source.ParseTime(j.PubDate)
		out = append(out, v)
	}
	return out, nil
}

func salary(lo, hi float64, cur, period string) string {
	if lo <= 0 && hi <= 0 {
		return ""
	}
	s := fmt.Sprintf("%.0f – %.0f %s", lo, hi, cur)
	if hi <= 0 {
		s = fmt.Sprintf("from %.0f %s", lo, cur)
	}
	if period != "" {
		s += "/" + strings.ToLower(period)
	}
	return strings.TrimSpace(s)
}
