// Package trudvsem fetches vacancies from "Работа России" (trudvsem.ru), the
// Russian federal job portal, through its open-data API.
package trudvsem

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"jobs_scanner/internal/model"
	"jobs_scanner/internal/source"
)

var _ source.Fetcher = (*Parser)(nil)

const (
	DefaultBaseURL = "https://opendata.trudvsem.ru"
	DefaultPages   = 3
	pageSize       = 100
	sourceName     = "trudvsem"
)

var remoteRe = regexp.MustCompile(`(?i)удал[её]н|дистанцион|remote`)

// Parser searches the open-data API.
type Parser struct {
	source.Transport
	// Query is the full-text search; the API requires it for useful results.
	Query string
	// Remote keeps only vacancies that mention remote work.
	Remote bool
	// MaxPages is the number of pages read; zero uses DefaultPages.
	MaxPages int
}

type response struct {
	Results struct {
		Vacancies []struct {
			Vacancy struct {
				Name      string `json:"job-name"`
				Salary    string `json:"salary"`
				SalaryMin int    `json:"salary_min"`
				SalaryMax int    `json:"salary_max"`
				Schedule  string `json:"schedule"`
				Created   string `json:"creation-date"`
				URL       string `json:"vac_url"`
				Duty      string `json:"duty"`
				Requires  struct {
					Qualification string `json:"qualification"`
				} `json:"requirement"`
				Company struct {
					Name string `json:"name"`
				} `json:"company"`
				Region struct {
					Name string `json:"name"`
				} `json:"region"`
			} `json:"vacancy"`
		} `json:"vacancies"`
	} `json:"results"`
}

func (p *Parser) Fetch(ctx context.Context) ([]model.Vacancy, error) {
	query := strings.TrimSpace(p.Query)
	if query == "" {
		return nil, fmt.Errorf("trudvsem: query is required")
	}
	pages := p.MaxPages
	if pages <= 0 {
		pages = DefaultPages
	}
	client := p.HTTP(DefaultBaseURL, source.JSONHeaders())
	matcher := source.NewMatcher(query)

	var out []model.Vacancy
	for page := 0; page < pages; page++ {
		params := url.Values{"text": {query}, "limit": {strconv.Itoa(pageSize)}, "offset": {strconv.Itoa(page)}}
		body, err := client.Get(ctx, "/api/v1/vacancies", params)
		if err != nil {
			if page == 0 {
				return nil, err
			}
			break
		}
		var resp response
		if err := json.Unmarshal(body, &resp); err != nil {
			return nil, fmt.Errorf("trudvsem: decode vacancies: %w", err)
		}
		if len(resp.Results.Vacancies) == 0 {
			break
		}
		for _, item := range resp.Results.Vacancies {
			j := item.Vacancy
			text := j.Name + " " + j.Duty
			if !matcher(text) {
				continue
			}
			remote := remoteRe.MatchString(text + " " + j.Schedule)
			if p.Remote && !remote {
				continue
			}
			v := model.Vacancy{
				Title:       source.CleanText(j.Name),
				Company:     source.CleanText(j.Company.Name),
				Location:    source.CleanText(j.Region.Name),
				Experience:  source.CleanText(j.Requires.Qualification),
				Schedule:    source.CleanText(j.Schedule),
				Salary:      salary(j.SalaryMin, j.SalaryMax),
				URL:         strings.TrimSpace(j.URL),
				Source:      sourceName,
				Description: source.HTMLToText(j.Duty),
				RawDate:     j.Created,
			}
			if remote {
				v.Schedule = strings.TrimSpace("удалённо " + v.Schedule)
			}
			v.NormalizedAt = source.ParseTime(j.Created)
			out = append(out, v)
		}
	}
	return out, nil
}

func salary(lo, hi int) string {
	switch {
	case lo > 0 && hi > 0 && lo != hi:
		return fmt.Sprintf("%d – %d ₽", lo, hi)
	case lo > 0:
		return fmt.Sprintf("от %d ₽", lo)
	case hi > 0:
		return fmt.Sprintf("до %d ₽", hi)
	}
	return ""
}
