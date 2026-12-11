// Package hackernews fetches job posts from the monthly "Ask HN: Who is hiring?"
// threads through the public Algolia HN Search API.
package hackernews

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
	DefaultBaseURL = "https://hn.algolia.com"
	sourceName     = "hackernews"
	itemURL        = "https://news.ycombinator.com/item?id="
	pageSize       = 1000
	defaultPages   = 2
	maxTitle       = 160
)

// Parser reads the newest "Who is hiring?" thread(s) and returns the top-level
// comments, each of which is one job post.
type Parser struct {
	source.Transport
	// Query filters the post text; empty keeps every post.
	Query string
	// MaxPages caps the comment pages (1000 comments each) read per thread.
	MaxPages int
	// Months is how many of the latest monthly threads to read; zero means one.
	Months int
}

type storyResponse struct {
	Hits []struct {
		ObjectID string `json:"objectID"`
		Title    string `json:"title"`
	} `json:"hits"`
}

type commentResponse struct {
	NbPages int `json:"nbPages"`
	Hits    []struct {
		ObjectID    string `json:"objectID"`
		CommentText string `json:"comment_text"`
		CreatedAt   string `json:"created_at"`
		ParentID    int64  `json:"parent_id"`
		StoryID     int64  `json:"story_id"`
	} `json:"hits"`
}

var (
	remoteRe = regexp.MustCompile(`(?i)\bremote\b`)
	onsiteRe = regexp.MustCompile(`(?i)\b(on-?site|hybrid|in[- ]office)\b`)
)

func (p *Parser) Fetch(ctx context.Context) ([]model.Vacancy, error) {
	client := p.HTTP(DefaultBaseURL, source.JSONHeaders())

	stories, err := p.threads(ctx, client)
	if err != nil {
		return nil, err
	}
	matcher := source.NewMatcher(p.Query)
	pages := p.MaxPages
	if pages <= 0 {
		pages = defaultPages
	}

	var out []model.Vacancy
	for _, storyID := range stories {
		for page := 0; page < pages; page++ {
			params := url.Values{}
			params.Set("tags", "comment,story_"+strconv.FormatInt(storyID, 10))
			params.Set("hitsPerPage", strconv.Itoa(pageSize))
			params.Set("page", strconv.Itoa(page))
			body, err := client.Get(ctx, "/api/v1/search_by_date", params)
			if err != nil {
				return out, err
			}
			var resp commentResponse
			if err := json.Unmarshal(body, &resp); err != nil {
				return out, fmt.Errorf("hackernews: decode comments: %w", err)
			}
			for _, h := range resp.Hits {
				// Replies to a post have another comment as their parent.
				if h.ParentID != storyID || strings.TrimSpace(h.CommentText) == "" {
					continue
				}
				text := source.HTMLToText(h.CommentText)
				if !matcher(text) {
					continue
				}
				out = append(out, toVacancy(h.ObjectID, h.CreatedAt, text))
			}
			if page+1 >= resp.NbPages {
				break
			}
		}
	}
	return out, nil
}

// threads returns the ids of the latest "Who is hiring?" stories, newest first.
func (p *Parser) threads(ctx context.Context, client interface {
	Get(context.Context, string, url.Values) ([]byte, error)
}) ([]int64, error) {
	params := url.Values{}
	params.Set("tags", "story,author_whoishiring")
	params.Set("hitsPerPage", "12")
	body, err := client.Get(ctx, "/api/v1/search_by_date", params)
	if err != nil {
		return nil, err
	}
	var resp storyResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("hackernews: decode stories: %w", err)
	}
	months := p.Months
	if months <= 0 {
		months = 1
	}
	var ids []int64
	for _, h := range resp.Hits {
		if !strings.Contains(strings.ToLower(h.Title), "who is hiring") {
			continue
		}
		id, err := strconv.ParseInt(h.ObjectID, 10, 64)
		if err != nil {
			continue
		}
		ids = append(ids, id)
		if len(ids) == months {
			break
		}
	}
	if len(ids) == 0 {
		return nil, fmt.Errorf("hackernews: no \"Who is hiring\" thread found")
	}
	return ids, nil
}

// toVacancy turns a post such as "Acme | Go Engineer | Remote (EU) | $120k"
// into a vacancy; the first line is the title.
func toVacancy(id, createdAt, text string) model.Vacancy {
	first := text
	if i := strings.IndexByte(text, '\n'); i >= 0 {
		first = text[:i]
	}
	first = source.CleanText(first)
	title := first
	if r := []rune(title); len(r) > maxTitle {
		title = string(r[:maxTitle]) + "…"
	}

	company := ""
	if parts := strings.Split(first, "|"); len(parts) > 1 {
		if c := strings.TrimSpace(parts[0]); len([]rune(c)) <= 60 {
			company = c
		}
	}

	// A header that names on-site or hybrid work is not a remote post, even if
	// it also mentions remote ("ONSITE (hybrid: remote most of the week)").
	schedule := ""
	switch {
	case onsiteRe.MatchString(first) && remoteRe.MatchString(first):
		schedule = "hybrid"
	case onsiteRe.MatchString(first):
		schedule = "onsite"
	case remoteRe.MatchString(first):
		schedule = "remote"
	case remoteRe.MatchString(text) && !onsiteRe.MatchString(text):
		schedule = "remote"
	}

	v := model.Vacancy{
		Title:       title,
		Company:     company,
		Schedule:    schedule,
		URL:         itemURL + id,
		Source:      sourceName,
		Description: text,
		RawDate:     createdAt,
	}
	v.NormalizedAt = source.ParseTime(createdAt)
	return v
}
