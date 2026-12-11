// Package remoteok fetches vacancies from the remoteok.com JSON API.
package remoteok

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"jobs_scanner/internal/model"
	"jobs_scanner/internal/source"
)

var _ source.Fetcher = (*Parser)(nil)

const (
	DefaultBaseURL = "https://remoteok.com"
	sourceName     = "remoteok"
)

// Parser fetches the current RemoteOK listing (about 100 jobs, all remote).
type Parser struct {
	source.Transport
	// Query keeps only vacancies whose title, company or tags match it.
	Query string
}

type job struct {
	Position  string   `json:"position"`
	Company   string   `json:"company"`
	Location  string   `json:"location"`
	Tags      []string `json:"tags"`
	SalaryMin int      `json:"salary_min"`
	SalaryMax int      `json:"salary_max"`
	Date      string   `json:"date"`
	URL       string   `json:"url"`
	Desc      string   `json:"description"`
}

func (p *Parser) Fetch(ctx context.Context) ([]model.Vacancy, error) {
	body, err := p.HTTP(DefaultBaseURL, source.JSONHeaders()).Get(ctx, "/api", nil)
	if err != nil {
		return nil, err
	}
	// The first element is a legal notice, not a job; unmarshalling it into
	// job leaves Position empty, which is skipped below.
	var jobs []job
	if err := json.Unmarshal(body, &jobs); err != nil {
		return nil, fmt.Errorf("remoteok: decode jobs: %w", err)
	}
	matcher := source.NewMatcher(p.Query)
	var out []model.Vacancy
	for _, j := range jobs {
		if j.Position == "" || !source.MatchAny(matcher, j.Position, j.Company, strings.Join(j.Tags, " ")) {
			continue
		}
		v := model.Vacancy{
			Title:       source.CleanText(j.Position),
			Company:     source.CleanText(j.Company),
			Location:    source.FirstNonEmpty(source.CleanText(j.Location), "Worldwide"),
			Schedule:    "remote",
			Salary:      salary(j.SalaryMin, j.SalaryMax),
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

func salary(lo, hi int) string {
	switch {
	case lo > 0 && hi > 0:
		return fmt.Sprintf("$%d – $%d", lo, hi)
	case lo > 0:
		return fmt.Sprintf("from $%d", lo)
	case hi > 0:
		return fmt.Sprintf("up to $%d", hi)
	}
	return ""
}
