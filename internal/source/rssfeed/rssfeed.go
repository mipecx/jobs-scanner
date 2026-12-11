// Package rssfeed reads any RSS 2.0 feed of job posts, so a board that publishes
// a feed can be added from the config without new code.
package rssfeed

import (
	"context"
	"encoding/xml"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strings"

	"jobs_scanner/internal/model"
	"jobs_scanner/internal/source"
)

var _ source.Fetcher = (*Parser)(nil)

const sourceName = "rss"

// Parser fetches every configured feed URL and keeps the items matching Query.
type Parser struct {
	source.Transport
	// URLs are absolute feed addresses.
	URLs []string
	// Query keeps only items whose title, tags or text match it.
	Query string
}

type feed struct {
	Channel struct {
		Title string `xml:"title"`
		Items []struct {
			Title      string   `xml:"title"`
			Link       string   `xml:"link"`
			Desc       string   `xml:"description"`
			Content    string   `xml:"encoded"`
			PubDate    string   `xml:"pubDate"`
			Categories []string `xml:"category"`
			Creator    string   `xml:"creator"`
		} `xml:"item"`
	} `xml:"channel"`
}

var atCompanyRe = regexp.MustCompile(`^(.*\S)\s+(?:at|@)\s+([^()]+?)\s*$`)

func (p *Parser) Fetch(ctx context.Context) ([]model.Vacancy, error) {
	matcher := source.NewMatcher(p.Query)
	var (
		out []model.Vacancy
		ok  int
		err error
	)
	for _, raw := range p.URLs {
		u, e := url.Parse(raw)
		if e != nil || u.Scheme == "" || u.Host == "" {
			err = fmt.Errorf("rss: bad feed url %q", raw)
			fmt.Fprintln(os.Stderr, err)
			continue
		}
		base := u.Scheme + "://" + u.Host
		path := u.Path
		if path == "" {
			path = "/"
		}
		body, e := p.HTTP(base, nil).Get(ctx, path, u.Query())
		if e != nil {
			err = e
			fmt.Fprintf(os.Stderr, "rss %s: %v\n", raw, e)
			continue
		}
		var f feed
		if e := xml.Unmarshal(body, &f); e != nil {
			err = fmt.Errorf("rss: decode %s: %w", raw, e)
			fmt.Fprintln(os.Stderr, err)
			continue
		}
		ok++
		for _, it := range f.Channel.Items {
			title := source.CleanText(it.Title)
			desc := source.HTMLToText(source.FirstNonEmpty(it.Content, it.Desc))
			tags := strings.Join(it.Categories, " ")
			if !source.MatchAny(matcher, title, tags, desc) {
				continue
			}
			company := source.CleanText(it.Creator)
			if m := atCompanyRe.FindStringSubmatch(title); m != nil {
				title, company = m[1], source.CleanText(m[2])
			}
			v := model.Vacancy{
				Title:       title,
				Company:     company,
				Schedule:    remoteHint(title + " " + tags + " " + desc),
				URL:         strings.TrimSpace(it.Link),
				Source:      sourceName + ":" + u.Host,
				Skills:      it.Categories,
				Description: desc,
				RawDate:     strings.TrimSpace(it.PubDate),
			}
			v.NormalizedAt = source.ParseTime(it.PubDate)
			out = append(out, v)
		}
	}
	if ok == 0 && err != nil {
		return nil, err
	}
	return out, nil
}

var remoteRe = regexp.MustCompile(`(?i)\bremote\b|удал[её]н`)

func remoteHint(s string) string {
	if remoteRe.MatchString(s) {
		return "remote"
	}
	return ""
}
