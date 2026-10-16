// Package config loads the jobs-scanner sources and output settings from YAML.
//
// Unknown YAML fields are rejected so typos fail loudly.
package config

import (
	"fmt"
	"os"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"jobs_scanner/internal/score"
	"jobs_scanner/internal/source"
	"jobs_scanner/internal/source/golangprojects"
	"jobs_scanner/internal/source/habr"
	"jobs_scanner/internal/source/hhweb"
	"jobs_scanner/internal/source/himalayas"
	"jobs_scanner/internal/source/reddit"
	"jobs_scanner/internal/source/wellfound"
	"jobs_scanner/internal/source/workingnomads"
)

// Config is the top-level YAML document.
type Config struct {
	Output  Output        `yaml:"output"`
	Scoring score.Options `yaml:"scoring"`
	Sources []Source      `yaml:"sources"`
}

// Output controls how vacancies are written.
type Output struct {
	// Format is "jsonl" (default) or "json".
	Format string `yaml:"format"`
	// Path is the output file; empty writes to stdout.
	Path string `yaml:"path"`
	// HTML, when set, is a review page to write.
	HTML string `yaml:"html"`
	// Marks persists review marks (shortlist/applied/hidden).
	Marks string `yaml:"marks"`
	Open  bool   `yaml:"open"`
	// Serve runs a local web server instead of writing a static page.
	Serve bool `yaml:"serve"`
	// Addr is the listen address for Serve, e.g. "127.0.0.1:8080".
	Addr string `yaml:"addr"`
}

// Source is a single configured job board; fields that do not apply to its type
// are ignored.
type Source struct {
	// Type selects the parser: hh, golangprojects, habr, workingnomads,
	// wellfound, reddit, himalayas.
	Type string `yaml:"type"`
	// Enabled defaults to true; set false to skip the source.
	Enabled *bool `yaml:"enabled"`

	BaseURL     string `yaml:"base_url"`
	UserAgent   string `yaml:"user_agent"`
	ProxyURL    string `yaml:"proxy_url"`
	MinInterval string `yaml:"min_interval"` // e.g. "200ms"; "-1" disables throttling
	MaxRetries  *int   `yaml:"max_retries"`  // -1 disables retries

	Query            string   `yaml:"query"`
	Area             []string `yaml:"area"`
	Experience       []string `yaml:"experience"`
	Schedule         []string `yaml:"schedule"`
	Employment       []string `yaml:"employment"`
	WorkFormat       []string `yaml:"work_format"`
	ProfessionalRole []string `yaml:"professional_role"`
	SearchField      []string `yaml:"search_field"`
	Label            []string `yaml:"label"`
	Salary           int      `yaml:"salary"`
	OnlyWithSalary   bool     `yaml:"only_with_salary"`
	OrderBy          string   `yaml:"order_by"`
	Page             int      `yaml:"page"`
	MaxPages         int      `yaml:"max_pages"`
	Detailed         bool     `yaml:"detailed"`

	Qid         string   `yaml:"qid"`          // habr qualification id
	VacancyType string   `yaml:"vacancy_type"` // habr vacancy type (all, ...)
	Remote      bool     `yaml:"remote"`
	Role        string   `yaml:"role"` // wellfound role slug
	Subreddit   string   `yaml:"subreddit"`
	Keywords    []string `yaml:"keywords"`
}

// Runner pairs a configured source with the name used in logs.
type Runner struct {
	Name    string
	Fetcher source.Fetcher
}

// Load reads and parses the YAML file at path.
func Load(path string) (*Config, error) {
	body, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("config: read %s: %w", path, err)
	}
	dec := yaml.NewDecoder(strings.NewReader(string(body)))
	dec.KnownFields(true) // reject unknown keys (typos)
	var cfg Config
	if err := dec.Decode(&cfg); err != nil {
		return nil, fmt.Errorf("config: parse %s: %w", path, err)
	}
	return &cfg, nil
}

// Build constructs a Runner for every enabled source.
func Build(cfg *Config) ([]Runner, error) {
	runners := make([]Runner, 0, len(cfg.Sources))
	for i, s := range cfg.Sources {
		if s.Enabled != nil && !*s.Enabled {
			continue
		}
		fetcher, name, err := s.build()
		if err != nil {
			return nil, fmt.Errorf("config: source #%d: %w", i+1, err)
		}
		runners = append(runners, Runner{Name: name, Fetcher: fetcher})
	}
	return runners, nil
}

func (s Source) build() (source.Fetcher, string, error) {
	opts, err := s.transport()
	if err != nil {
		return nil, "", err
	}

	switch strings.ToLower(strings.TrimSpace(s.Type)) {
	case "hh", "hhweb":
		return &hhweb.Parser{
			Query:            s.Query,
			Area:             s.Area,
			Experience:       s.Experience,
			Schedule:         s.Schedule,
			Employment:       s.Employment,
			WorkFormat:       s.WorkFormat,
			ProfessionalRole: s.ProfessionalRole,
			SearchField:      s.SearchField,
			Label:            s.Label,
			Salary:           s.Salary,
			OnlyWithSalary:   s.OnlyWithSalary,
			OrderBy:          s.OrderBy,
			Page:             s.Page,
			MaxPages:         s.MaxPages,
			Detailed:         s.Detailed,
			BaseURL:          s.BaseURL,
			UserAgent:        s.UserAgent,
			ProxyURL:         s.ProxyURL,
			MinInterval:      opts.minInterval,
			MaxRetries:       opts.maxRetries,
		}, "hh", nil

	case "golangprojects":
		return &golangprojects.Parser{
			Query:       s.Query,
			BaseURL:     s.BaseURL,
			UserAgent:   s.UserAgent,
			ProxyURL:    s.ProxyURL,
			MinInterval: opts.minInterval,
			MaxRetries:  opts.maxRetries,
		}, "golangprojects", nil

	case "habr":
		return &habr.Parser{
			Query:       s.Query,
			Qid:         s.Qid,
			Type:        s.VacancyType,
			Remote:      s.Remote,
			Page:        s.Page,
			MaxPages:    s.MaxPages,
			BaseURL:     s.BaseURL,
			UserAgent:   s.UserAgent,
			ProxyURL:    s.ProxyURL,
			MinInterval: opts.minInterval,
			MaxRetries:  opts.maxRetries,
		}, "habr", nil

	case "workingnomads":
		return &workingnomads.Parser{
			Query:       s.Query,
			BaseURL:     s.BaseURL,
			UserAgent:   s.UserAgent,
			ProxyURL:    s.ProxyURL,
			MinInterval: opts.minInterval,
			MaxRetries:  opts.maxRetries,
		}, "workingnomads", nil

	case "wellfound":
		return &wellfound.Parser{
			Role:        s.Role,
			Query:       s.Query,
			BaseURL:     s.BaseURL,
			UserAgent:   s.UserAgent,
			ProxyURL:    s.ProxyURL,
			MinInterval: opts.minInterval,
			MaxRetries:  opts.maxRetries,
		}, "wellfound", nil

	case "reddit":
		return &reddit.Parser{
			Subreddit:   s.Subreddit,
			Query:       s.Query,
			Keywords:    s.Keywords,
			BaseURL:     s.BaseURL,
			UserAgent:   s.UserAgent,
			ProxyURL:    s.ProxyURL,
			MinInterval: opts.minInterval,
			MaxRetries:  opts.maxRetries,
		}, "reddit", nil

	case "himalayas":
		return &himalayas.Parser{
			Query:       s.Query,
			MaxPages:    s.MaxPages,
			BaseURL:     s.BaseURL,
			UserAgent:   s.UserAgent,
			ProxyURL:    s.ProxyURL,
			MinInterval: opts.minInterval,
			MaxRetries:  opts.maxRetries,
		}, "himalayas", nil

	case "":
		return nil, "", fmt.Errorf("missing source type")
	default:
		return nil, "", fmt.Errorf("unknown source type %q", s.Type)
	}
}

type transportOptions struct {
	minInterval time.Duration
	maxRetries  int
}

func (s Source) transport() (transportOptions, error) {
	opts := transportOptions{}
	switch v := strings.TrimSpace(s.MinInterval); v {
	case "":
	case "-1":
		opts.minInterval = -1
	default:
		d, err := time.ParseDuration(v)
		if err != nil {
			return transportOptions{}, fmt.Errorf("invalid min_interval %q: %w", v, err)
		}
		opts.minInterval = d
	}
	if s.MaxRetries != nil {
		opts.maxRetries = *s.MaxRetries
	}
	return opts, nil
}
