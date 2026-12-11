// Package getmatch fetches vacancies from getmatch.ru, an IT job board with
// salary shown for most offers.
package getmatch

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"jobs_scanner/internal/model"
	"jobs_scanner/internal/source"
)

var _ source.Fetcher = (*Parser)(nil)

const (
	DefaultBaseURL = "https://getmatch.ru"
	DefaultPages   = 8
	pageSize       = 100
	sourceName     = "getmatch"
)

// Parser pages through all offers; the API search does not narrow results, so
// Query filters locally on the position and skills.
type Parser struct {
	source.Transport
	Query string
	// Remote keeps only offers with a remote location.
	Remote bool
	// MaxPages is the number of 100-offer pages read; zero uses DefaultPages.
	MaxPages int
}

type response struct {
	Meta struct {
		Total int `json:"total"`
	} `json:"meta"`
	Offers []struct {
		Published string `json:"published_at"`
		Active    bool   `json:"is_active"`
		Position  string `json:"position"`
		URL       string `json:"url"`
		Desc      string `json:"offer_description"`
		From      *int   `json:"salary_display_from"`
		To        *int   `json:"salary_display_to"`
		Currency  string `json:"salary_currency"`
		Skills    []struct {
			Name string `json:"name"`
		} `json:"skills_objects"`
		Locations []struct {
			Label  string `json:"label"`
			Format string `json:"format"`
		} `json:"location_items"`
		Company struct {
			Name string `json:"name"`
		} `json:"company"`
	} `json:"offers"`
}

func (p *Parser) Fetch(ctx context.Context) ([]model.Vacancy, error) {
	pages := p.MaxPages
	if pages <= 0 {
		pages = DefaultPages
	}
	client := p.HTTP(DefaultBaseURL, source.JSONHeaders())
	matcher := source.NewMatcher(p.Query)

	var out []model.Vacancy
	for page := 0; page < pages; page++ {
		params := url.Values{"limit": {strconv.Itoa(pageSize)}, "offset": {strconv.Itoa(page * pageSize)}}
		body, err := client.Get(ctx, "/api/offers", params)
		if err != nil {
			if page == 0 {
				return nil, err
			}
			break
		}
		var resp response
		if err := json.Unmarshal(body, &resp); err != nil {
			return nil, fmt.Errorf("getmatch: decode offers: %w", err)
		}
		if len(resp.Offers) == 0 {
			break
		}
		for _, o := range resp.Offers {
			var skills, places []string
			remote := false
			for _, s := range o.Skills {
				skills = append(skills, s.Name)
			}
			for _, l := range o.Locations {
				places = append(places, l.Label)
				remote = remote || l.Format == "remote"
			}
			if !o.Active || (p.Remote && !remote) || !source.MatchAny(matcher, o.Position, strings.Join(skills, " ")) {
				continue
			}
			v := model.Vacancy{
				Title:       source.CleanText(o.Position),
				Company:     source.CleanText(o.Company.Name),
				Location:    strings.Join(places, ", "),
				Salary:      salary(o.From, o.To, o.Currency),
				URL:         DefaultBaseURL + o.URL,
				Source:      sourceName,
				Skills:      skills,
				Description: source.HTMLToText(o.Desc),
				RawDate:     o.Published,
			}
			if p.BaseURL != "" {
				v.URL = strings.TrimRight(p.BaseURL, "/") + o.URL
			}
			if remote {
				v.Schedule = "удалённо (remote)"
			}
			v.NormalizedAt = source.ParseTime(o.Published)
			out = append(out, v)
		}
		if (page+1)*pageSize >= resp.Meta.Total {
			break
		}
	}
	return out, nil
}

func salary(from, to *int, cur string) string {
	if cur == "" {
		cur = "₽"
	}
	switch {
	case from != nil && to != nil && *from != *to:
		return fmt.Sprintf("%d – %d %s", *from, *to, cur)
	case from != nil:
		return fmt.Sprintf("от %d %s", *from, cur)
	case to != nil:
		return fmt.Sprintf("до %d %s", *to, cur)
	}
	return ""
}
