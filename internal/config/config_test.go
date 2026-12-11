package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"jobs_scanner/internal/model"
	"jobs_scanner/internal/score"
)

func writeTemp(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write temp config: %v", err)
	}
	return path
}

func TestLoadRejectsUnknownField(t *testing.T) {
	path := writeTemp(t, "sources:\n  - type: hh\n    querry: typo\n")
	if _, err := Load(path); err == nil {
		t.Fatal("Load() with an unknown field: expected error, got nil")
	}
}

func TestBuildUnknownType(t *testing.T) {
	cfg, err := Load(writeTemp(t, "sources:\n  - type: nope\n"))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if _, err := Build(cfg); err == nil {
		t.Fatal("Build() with unknown type: expected error, got nil")
	}
}

func TestBuildSkipsDisabledAndKeepsOrder(t *testing.T) {
	cfg, err := Load(writeTemp(t, `
sources:
  - type: hh
    enabled: false
  - type: habr
    query: Go
  - type: reddit
    subreddit: golang
`))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	runners, err := Build(cfg)
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	if len(runners) != 2 || runners[0].Name != "habr" || runners[1].Name != "reddit" {
		t.Fatalf("runners = %+v, want [habr reddit]", runners)
	}
}

func TestBuildAllTypes(t *testing.T) {
	cfg, err := Load(writeTemp(t, `
output:
  format: jsonl
sources:
  - {type: hh, query: Go}
  - {type: golangprojects}
  - {type: habr, query: Go}
  - {type: workingnomads, query: go}
  - {type: wellfound, role: backend-engineer}
  - {type: reddit, subreddit: golang}
  - {type: himalayas, query: go}
`))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	runners, err := Build(cfg)
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	want := []string{"hh", "golangprojects", "habr", "workingnomads", "wellfound", "reddit", "himalayas"}
	if len(runners) != len(want) {
		t.Fatalf("len(runners) = %d, want %d", len(runners), len(want))
	}
	for i, name := range want {
		if runners[i].Name != name {
			t.Errorf("runners[%d].Name = %q, want %q", i, runners[i].Name, name)
		}
	}
}

func TestBuildInvalidMinInterval(t *testing.T) {
	cfg, err := Load(writeTemp(t, "sources:\n  - type: hh\n    query: Go\n    min_interval: nope\n"))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if _, err := Build(cfg); err == nil {
		t.Fatal("Build() with bad min_interval: expected error, got nil")
	}
}

func TestShippedConfig(t *testing.T) {
	cfg, err := Load(filepath.Join("..", "..", "config.yaml"))
	if err != nil {
		t.Fatalf("Load(config.yaml) error = %v", err)
	}
	runners, err := Build(cfg)
	if err != nil {
		t.Fatalf("Build(config.yaml) error = %v", err)
	}
	if len(runners) == 0 {
		t.Fatal("config.yaml produced no sources")
	}
}

func TestBuild_AllSourceTypes(t *testing.T) {
	var sources []Source
	for _, typ := range []string{"hh", "golangprojects", "habr", "workingnomads", "wellfound", "reddit", "himalayas",
		"telegram", "remoteok", "remotive", "weworkremotely", "jobicy", "arbeitnow", "trudvsem", "getmatch",
		"hackernews", "rss"} {
		sources = append(sources, Source{Type: typ, Channels: []string{"go_vacancies"}, MaxAgeDays: 30})
	}
	runners, err := Build(&Config{Sources: sources})
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	if len(runners) != len(sources) {
		t.Fatalf("built %d runners, want %d", len(runners), len(sources))
	}
	for _, r := range runners {
		if r.MaxAge != 30*24*time.Hour {
			t.Errorf("%s: MaxAge = %v, want 30 days", r.Name, r.MaxAge)
		}
	}
}

func TestBuild_RejectsNegativeMaxAge(t *testing.T) {
	if _, err := Build(&Config{Sources: []Source{{Type: "remoteok", MaxAgeDays: -1}}}); err == nil {
		t.Error("Build() accepted a negative max_age_days")
	}
}

func TestShippedConfigBuilds(t *testing.T) {
	cfg, err := Load("../../config.yaml")
	if err != nil {
		t.Fatalf("Load(config.yaml) error = %v", err)
	}
	if _, err := Build(cfg); err != nil {
		t.Fatalf("Build(shipped config) error = %v", err)
	}
}

// The search is for remote work: with the shipped rules an office-only or
// hybrid post must rank below an otherwise identical remote one.
func TestShippedScoring_PrefersRemote(t *testing.T) {
	cfg, err := Load("../../config.yaml")
	if err != nil {
		t.Fatal(err)
	}
	scorer, err := score.New(cfg.Scoring)
	if err != nil {
		t.Fatal(err)
	}
	base := model.Vacancy{Title: "Junior Go Developer", Description: "Go, PostgreSQL, REST API", NormalizedAt: time.Now()}
	score := func(mutate func(*model.Vacancy)) int {
		v := base
		mutate(&v)
		return scorer.Score(v)
	}

	remote := score(func(v *model.Vacancy) { v.Schedule = "удалённо (remote)" })
	hybrid := score(func(v *model.Vacancy) {
		v.Schedule = "гибрид (hybrid)"
		v.Description += " офис в Минске"
	})
	office := score(func(v *model.Vacancy) { v.Schedule = "офис (office)"; v.Description += " офис в Москве" })
	silent := score(func(*model.Vacancy) {}) // never mentions where the work is done

	if remote < 85 {
		t.Errorf("remote junior Go = %d, want a top score", remote)
	}
	for name, got := range map[string]int{"hybrid": hybrid, "office": office, "no remote mention": silent} {
		if got > remote-30 {
			t.Errorf("%s = %d, want at least 30 below remote (%d)", name, got, remote)
		}
	}
}
