// Package telegram reads vacancies from public Telegram channels through their
// web preview (https://t.me/s/<channel>). It needs no API key or login; it
// works only for channels that have the preview enabled.
package telegram

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/net/html"

	"jobs_scanner/internal/model"
	"jobs_scanner/internal/source"
)

var _ source.Fetcher = (*Parser)(nil)

const (
	DefaultBaseURL = "https://t.me"
	// DefaultMaxPages is how many preview pages (about 20 posts each) are read
	// per channel when MaxPages is not set.
	DefaultMaxPages = 3

	sourceName = "telegram"
)

// Parser fetches posts from one or more public channels.
type Parser struct {
	source.Transport

	// Channels are channel usernames, with or without a leading "@" or "t.me/".
	Channels []string
	// Query, when set, keeps only posts matching it (see source.NewMatcher).
	Query string
	// MaxPages limits the preview pages read per channel; zero uses DefaultMaxPages.
	MaxPages int
	// MaxAge stops paging once posts are older than this and drops them; zero keeps everything.
	MaxAge time.Duration
}

// Post is one channel message.
type Post struct {
	Channel string
	ID      int
	Time    time.Time
	Text    string
	Links   []string
}

// Fetch reads every channel. A channel that fails is reported on stderr and
// skipped; the error is returned only when no channel could be read at all.
func (p *Parser) Fetch(ctx context.Context) ([]model.Vacancy, error) {
	channels := normalizeChannels(p.Channels)
	if len(channels) == 0 {
		return nil, fmt.Errorf("telegram: no channels configured")
	}
	matcher := source.NewMatcher(p.Query)

	var (
		vacancies []model.Vacancy
		failures  []string
		ok        int
	)
	for _, ch := range channels {
		posts, err := p.fetchChannel(ctx, ch)
		if err != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", ch, err))
			fmt.Fprintf(os.Stderr, "telegram %s: %v\n", ch, err)
			continue
		}
		ok++
		for _, post := range posts {
			if !matcher(post.Text) {
				continue
			}
			if v, keep := ToVacancy(post); keep {
				vacancies = append(vacancies, v)
			}
		}
	}
	if ok == 0 {
		return nil, fmt.Errorf("telegram: no channel could be read (%s)", strings.Join(failures, "; "))
	}
	return vacancies, nil
}

func (p *Parser) fetchChannel(ctx context.Context, channel string) ([]Post, error) {
	client := p.HTTP(DefaultBaseURL, nil)
	pages := p.MaxPages
	if pages <= 0 {
		pages = DefaultMaxPages
	}

	var all []Post
	seenIDs := map[int]bool{}
	before := 0
	for i := 0; i < pages; i++ {
		params := url.Values{}
		if before > 0 {
			params.Set("before", strconv.Itoa(before))
		}
		body, err := client.Get(ctx, "/s/"+channel, params)
		if err != nil {
			if i == 0 {
				return nil, err
			}
			break // keep what was read so far
		}
		posts, err := ParsePage(string(body), channel)
		if err != nil {
			return nil, err
		}
		if len(posts) == 0 {
			if i == 0 {
				return nil, fmt.Errorf("no posts: the channel does not exist or has no web preview")
			}
			break
		}

		oldest := posts[0]
		fresh := 0
		for _, post := range posts {
			if post.ID < oldest.ID {
				oldest = post
			}
			if seenIDs[post.ID] {
				continue
			}
			seenIDs[post.ID] = true
			fresh++
			if p.MaxAge > 0 && !post.Time.IsZero() && time.Since(post.Time) > p.MaxAge {
				continue
			}
			all = append(all, post)
		}
		if fresh == 0 || oldest.ID <= 1 || (p.MaxAge > 0 && !oldest.Time.IsZero() && time.Since(oldest.Time) > p.MaxAge) {
			break
		}
		before = oldest.ID
	}
	return all, nil
}

func normalizeChannels(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, c := range in {
		c = strings.TrimSpace(c)
		c = strings.TrimPrefix(c, "https://")
		c = strings.TrimPrefix(c, "http://")
		c = strings.TrimPrefix(c, "t.me/s/")
		c = strings.TrimPrefix(c, "t.me/")
		c = strings.TrimPrefix(c, "@")
		c = strings.Trim(c, "/")
		if c != "" && !seen[strings.ToLower(c)] {
			seen[strings.ToLower(c)] = true
			out = append(out, c)
		}
	}
	return out
}

// ParsePage extracts the posts from one t.me/s/<channel> page. Service
// messages and posts without text (photos, joins) are skipped.
func ParsePage(page, channel string) ([]Post, error) {
	doc, err := html.Parse(strings.NewReader(page))
	if err != nil {
		return nil, fmt.Errorf("telegram: parse page: %w", err)
	}
	var posts []Post
	for _, n := range source.Walk(doc, func(n *html.Node) bool {
		return n.Type == html.ElementNode && n.Data == "div" && attr(n, "data-post") != "" && hasClass(n, "tgme_widget_message")
	}) {
		ref := attr(n, "data-post") // "channel/123"
		slash := strings.LastIndex(ref, "/")
		if slash < 0 {
			continue
		}
		id, err := strconv.Atoi(ref[slash+1:])
		if err != nil {
			continue
		}
		post := Post{Channel: firstNonEmpty(ref[:slash], channel), ID: id}

		if body := findFirst(n, func(c *html.Node) bool { return hasClass(c, "tgme_widget_message_text") }); body != nil {
			var sb strings.Builder
			renderText(body, &sb, &post.Links)
			post.Text = tidy(sb.String())
		}
		if t := findFirst(n, func(c *html.Node) bool { return c.Data == "time" && attr(c, "datetime") != "" }); t != nil {
			post.Time = source.ParseTime(attr(t, "datetime"))
		}
		if post.Text != "" {
			posts = append(posts, post)
		}
	}
	return posts, nil
}

func renderText(n *html.Node, sb *strings.Builder, links *[]string) {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		switch {
		case c.Type == html.TextNode:
			sb.WriteString(c.Data)
		case c.Type == html.ElementNode && c.Data == "br":
			sb.WriteString("\n")
		case c.Type == html.ElementNode:
			if c.Data == "a" {
				if href := attr(c, "href"); strings.HasPrefix(href, "http") && !strings.Contains(href, "t.me/") {
					*links = append(*links, href)
				}
			}
			renderText(c, sb, links)
		}
	}
}

func tidy(s string) string {
	s = strings.ReplaceAll(s, " ", " ")
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	blank := false
	for _, l := range lines {
		l = strings.TrimSpace(l)
		if l == "" {
			if !blank && len(out) > 0 {
				out = append(out, "")
			}
			blank = true
			continue
		}
		blank = false
		out = append(out, l)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

// label builds a regexp for a "Label: value" line. A text label must be
// followed by a separator so "Город" does not match "Городская"; emoji labels
// stand on their own.
func label(words, emoji string) *regexp.Regexp {
	pattern := `(?i)^\W*(?:(?:` + words + `)(?:\s*[:\-–—]\s*|\s+)`
	if emoji != "" {
		pattern += `|[` + emoji + `]\s*`
	}
	return regexp.MustCompile(pattern + `)(.+)$`)
}

var (
	hashtagRe   = regexp.MustCompile(`#[\p{L}\p{N}_+#.]+`)
	salaryRe    = label(`зарплата|зп|доход|оклад|вилка|сколько|salary|компенсация`, `💰💵💸`)
	locationRe  = label(`где|локация|локации|location|город|страна`, `📍🌍📌`)
	companyRe   = label(`компания|company|работодатель`, ``)
	experienceR = label(`опыт|experience|уровень|grade`, ``)
	digitRe     = regexp.MustCompile(`\d`)
	remoteRe    = regexp.MustCompile(`(?i)#remote|удал[её]н|дистанцион|remote|work from home`)
	officeRe    = regexp.MustCompile(`(?i)#office|#офис|офис\b|\boffice\b|on-?site`)
	hybridRe    = regexp.MustCompile(`(?i)#hybrid|гибрид|hybrid`)
	gradeRe     = regexp.MustCompile(`(?i)#(intern|junior|middle|senior|lead|principal|стаж[её]р|джун|мидл|сеньор)\b`)
	vacancyRe   = regexp.MustCompile(`(?i)ваканс|ищем|hiring|looking for|требовани|обязанност|условия|requirements|responsibilit|зарплат|salary|#job|#вакансия|#vacancy`)
	jobTitleRe  = regexp.MustCompile(`(?i)developer|разработчик|engineer|инженер|программист|backend|бэкенд|бекенд|devops|sre|architect|архитектор|tech ?lead|тимлид|\bqa\b|аналитик`)
	techRe      = regexp.MustCompile(`(?i)\b(go|golang|python|java|rust|php|node|js|ruby|kotlin|c\+\+|c#|typescript)\b`)
	noiseTags   = map[string]bool{"remote": true, "office": true, "hybrid": true, "fulltime": true, "parttime": true, "vacancy": true, "вакансия": true, "удалённо": true, "удаленно": true, "удаленка": true, "офис": true, "job": true, "jobs": true, "hiring": true, "intern": true, "junior": true, "middle": true, "senior": true, "lead": true}
	rest        = regexp.MustCompile(`\s+`)
)

// ToVacancy turns a post into a vacancy. It reports false for posts that are
// not a vacancy (no usable title).
func ToVacancy(p Post) (model.Vacancy, bool) {
	title, company := splitTitle(findTitle(p.Text))
	if title == "" || (!vacancyRe.MatchString(p.Text) && !jobTitleRe.MatchString(title)) {
		return model.Vacancy{}, false
	}
	v := model.Vacancy{
		Title:        title,
		Company:      company,
		URL:          fmt.Sprintf("https://t.me/%s/%d", p.Channel, p.ID),
		Source:       sourceName,
		Description:  p.Text,
		RawText:      p.Text,
		NormalizedAt: p.Time,
	}
	if !p.Time.IsZero() {
		v.RawDate = p.Time.Format(time.RFC3339)
	}
	if len(p.Links) > 0 {
		v.Description += "\n\n" + strings.Join(dedupe(p.Links), "\n")
	}

	for _, line := range strings.Split(p.Text, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case v.Company == "" && companyRe.MatchString(line):
			v.Company = clip(companyRe.FindStringSubmatch(line)[1], 80)
		case v.Salary == "" && salaryRe.MatchString(line) && digitRe.MatchString(line):
			v.Salary = clip(salaryRe.FindStringSubmatch(line)[1], 80)
		case v.Location == "" && locationRe.MatchString(line):
			// Footers like "📍 Навигация: A • B • C" are not a location.
			if loc := locationRe.FindStringSubmatch(line)[1]; !strings.Contains(loc, "•") && len(strings.Fields(loc)) <= 12 {
				v.Location = clip(loc, 80)
			}
		case v.Experience == "" && experienceR.MatchString(line):
			v.Experience = clip(experienceR.FindStringSubmatch(line)[1], 60)
		}
	}
	if v.Experience == "" {
		if m := gradeRe.FindStringSubmatch(p.Text); m != nil {
			v.Experience = strings.ToLower(m[1])
		}
	}

	var modes []string
	if remoteRe.MatchString(p.Text) {
		modes = append(modes, "удалённо (remote)")
	}
	if hybridRe.MatchString(p.Text) {
		modes = append(modes, "гибрид (hybrid)")
	}
	if len(modes) == 0 && officeRe.MatchString(p.Text) {
		modes = append(modes, "офис (office)")
	}
	v.Schedule = strings.Join(modes, ", ")

	for _, tag := range hashtagRe.FindAllString(p.Text, -1) {
		t := strings.TrimLeft(tag, "#")
		if !noiseTags[strings.ToLower(t)] && !digitRe.MatchString(t) && len(t) <= 24 && len(v.Skills) < 12 {
			v.Skills = append(v.Skills, t)
		}
	}
	v.Skills = dedupe(v.Skills)
	return v, true
}

// findTitle returns the first line that is not just hashtags or decoration.
func findTitle(text string) string {
	for _, line := range strings.Split(text, "\n") {
		stripped := strings.TrimSpace(hashtagRe.ReplaceAllString(line, ""))
		stripped = strings.TrimLeftFunc(stripped, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
		stripped = strings.TrimRightFunc(stripped, func(r rune) bool {
			return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != ')' && r != ']' && r != '+'
		})
		if len([]rune(stripped)) >= 4 {
			return clip(rest.ReplaceAllString(stripped, " "), 140)
		}
	}
	return ""
}

var companySplit = regexp.MustCompile(`^(.+?)\s+(?:—|–|-|\||@|в компании|at)\s+([^—–|@]{2,45})$`)

func splitTitle(s string) (title, company string) {
	m := companySplit.FindStringSubmatch(s)
	if m == nil {
		return s, ""
	}
	right := strings.TrimSpace(m[2])
	if techRe.MatchString(right) || len(strings.Fields(right)) > 5 || strings.HasSuffix(right, ".") {
		return s, ""
	}
	low := strings.ToLower(right)
	for _, w := range []string{"remote", "удал", "офис", "office", "hybrid", "гибрид", "relocat", "релокац", "full", "part", "senior", "junior", "middle", "lead"} {
		if strings.Contains(low, w) {
			return s, ""
		}
	}
	return strings.TrimSpace(m[1]), right
}

func clip(s string, n int) string {
	s = strings.TrimSpace(rest.ReplaceAllString(s, " "))
	r := []rune(s)
	if len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

func dedupe(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if k := strings.ToLower(s); !seen[k] {
			seen[k] = true
			out = append(out, s)
		}
	}
	return out
}

func firstNonEmpty(values ...string) string { return source.FirstNonEmpty(values...) }

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func hasClass(n *html.Node, class string) bool {
	if n.Type != html.ElementNode {
		return false
	}
	for _, c := range strings.Fields(attr(n, "class")) {
		if c == class {
			return true
		}
	}
	return false
}

func findFirst(n *html.Node, pred func(*html.Node) bool) *html.Node {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode && pred(c) {
			return c
		}
		if found := findFirst(c, pred); found != nil {
			return found
		}
	}
	return nil
}
