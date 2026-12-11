// Package weworkremotely fetches vacancies from We Work Remotely category RSS feeds.
package weworkremotely

import (
	"context"
	"encoding/xml"
	"fmt"
	"os"
	"strings"

	"jobs_scanner/internal/model"
	"jobs_scanner/internal/source"
)

var _ source.Fetcher = (*Parser)(nil)

const (
	DefaultBaseURL = "https://weworkremotely.com"
	sourceName     = "weworkremotely"
)

// DefaultCategories are the engineering feeds read when none are configured.
var DefaultCategories = []string{
	"remote-back-end-programming-jobs",
	"remote-full-stack-programming-jobs",
	"remote-devops-sysadmin-jobs",
}

// Parser reads one RSS feed per category.
type Parser struct {
	source.Transport
	// Query keeps only vacancies whose title or skills match it.
	Query string
	// Categories are feed slugs under /categories/<slug>.rss.
	Categories []string
}

type rss struct {
	Channel struct {
		Items []struct {
			Title   string `xml:"title"`
			Region  string `xml:"region"`
			Country string `xml:"country"`
			Skills  string `xml:"skills"`
			Type    string `xml:"type"`
			Desc    string `xml:"description"`
			PubDate string `xml:"pubDate"`
			Link    string `xml:"link"`
		} `xml:"item"`
	} `xml:"channel"`
}

func (p *Parser) Fetch(ctx context.Context) ([]model.Vacancy, error) {
	cats := p.Categories
	if len(cats) == 0 {
		cats = DefaultCategories
	}
	client := p.HTTP(DefaultBaseURL, nil)
	matcher := source.NewMatcher(p.Query)

	var (
		out []model.Vacancy
		ok  int
		err error
	)
	for _, cat := range cats {
		body, e := client.Get(ctx, "/categories/"+strings.Trim(cat, "/")+".rss", nil)
		if e != nil {
			err = e
			fmt.Fprintf(os.Stderr, "weworkremotely %s: %v\n", cat, e)
			continue
		}
		var feed rss
		if e := xml.Unmarshal(body, &feed); e != nil {
			err = fmt.Errorf("weworkremotely: decode %s: %w", cat, e)
			continue
		}
		ok++
		for _, it := range feed.Channel.Items {
			company, title := splitTitle(source.CleanText(it.Title))
			if !source.MatchAny(matcher, title, it.Skills) {
				continue
			}
			v := model.Vacancy{
				Title:       title,
				Company:     company,
				Location:    source.CleanText(strings.Join(nonEmpty(it.Region, it.Country), ", ")),
				Schedule:    "remote " + strings.ToLower(source.CleanText(it.Type)),
				URL:         strings.TrimSpace(it.Link),
				Source:      sourceName,
				Description: source.HTMLToText(it.Desc),
				RawDate:     strings.TrimSpace(it.PubDate),
			}
			for _, s := range strings.Split(it.Skills, ",") {
				if s = strings.TrimSpace(s); s != "" {
					v.Skills = append(v.Skills, s)
				}
			}
			v.NormalizedAt = source.ParseTime(it.PubDate)
			out = append(out, v)
		}
	}
	if ok == 0 {
		return nil, err
	}
	return out, nil
}

// splitTitle splits "Company: Job title".
func splitTitle(s string) (company, title string) {
	if i := strings.Index(s, ": "); i > 0 {
		return strings.TrimSpace(s[:i]), strings.TrimSpace(s[i+2:])
	}
	return "", s
}

func nonEmpty(in ...string) []string {
	var out []string
	for _, s := range in {
		if strings.TrimSpace(s) != "" {
			out = append(out, strings.TrimSpace(s))
		}
	}
	return out
}
