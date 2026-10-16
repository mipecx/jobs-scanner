// Package score assigns a 0-100 relevance score to a vacancy from configurable
// keyword rules.
package score

import (
	"fmt"
	"math"
	"strings"
	"time"

	"jobs_scanner/internal/model"
	"jobs_scanner/internal/source"
)

// Options is the scoring configuration.
type Options struct {
	Enabled     bool    `yaml:"enabled"`
	SalaryBonus int     `yaml:"salary_bonus"`
	Recency     Recency `yaml:"recency"`
	// Rules are applied in order; a rule adds its Weight when any of its
	// keywords matches the chosen Field.
	Rules []Rule `yaml:"rules"`
}

// Rule adds Weight to the score when one of Contains matches Field (and none of
// Absent does).
type Rule struct {
	// Field is what to inspect: title, company, salary, location, experience,
	// schedule, description, raw_text, source or any (all of them, the default).
	Field string `yaml:"field"`
	// Contains is a list of keywords; the rule matches if any of them is found.
	Contains []string `yaml:"contains"`
	// Absent: the rule matches only when none of these keywords is present.
	Absent []string `yaml:"absent"`
	// Weight may be negative to penalize (e.g. "senior").
	Weight int `yaml:"weight"`
}

// Recency configures the freshness bonus.
type Recency struct {
	// Weight is the bonus for a vacancy published right now; it decays linearly
	// to zero at Days.
	Weight int `yaml:"weight"`
	Days   int `yaml:"days"`
}

type Scorer struct {
	enabled bool
	rules   []compiledRule
	salary  int
	recW    int
	recDays int
}

type compiledRule struct {
	field    func(model.Vacancy) string
	weight   int
	matchers []source.Matcher
	absent   []source.Matcher
}

// New builds a Scorer from opts, returning an error for an unknown field name.
func New(opts Options) (*Scorer, error) {
	s := &Scorer{
		enabled: opts.Enabled,
		salary:  opts.SalaryBonus,
		recW:    opts.Recency.Weight,
		recDays: opts.Recency.Days,
	}
	for _, r := range opts.Rules {
		get := fieldGetter(r.Field)
		if get == nil {
			return nil, fmt.Errorf("score: unknown field %q", r.Field)
		}
		rule := compiledRule{field: get, weight: r.Weight}
		for _, kw := range r.Contains {
			if strings.TrimSpace(kw) != "" {
				rule.matchers = append(rule.matchers, source.NewMatcher(kw))
			}
		}
		for _, kw := range r.Absent {
			if strings.TrimSpace(kw) != "" {
				rule.absent = append(rule.absent, source.NewMatcher(kw))
			}
		}
		s.rules = append(s.rules, rule)
	}
	return s, nil
}

// Score returns the total clamped to 0..100. A nil or disabled scorer returns 0.
func (s *Scorer) Score(v model.Vacancy) int {
	if s == nil || !s.enabled {
		return 0
	}
	total := 0
	for _, r := range s.rules {
		value := r.field(v)
		if len(r.matchers) > 0 && !matchAny(r.matchers, value) {
			continue
		}
		if len(r.absent) > 0 && matchAny(r.absent, value) {
			continue
		}
		total += r.weight
	}
	if s.salary != 0 && strings.TrimSpace(v.Salary) != "" {
		total += s.salary
	}
	total += s.recencyBonus(v.NormalizedAt)
	return clamp(total, 0, 100)
}

func (s *Scorer) recencyBonus(t time.Time) int {
	if s.recW <= 0 || s.recDays <= 0 || t.IsZero() {
		return 0
	}
	days := time.Since(t).Hours() / 24
	if days < 0 {
		days = 0
	}
	if days >= float64(s.recDays) {
		return 0
	}
	return int(math.Round(float64(s.recW) * (1 - days/float64(s.recDays))))
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func matchAny(matchers []source.Matcher, value string) bool {
	for _, m := range matchers {
		if m(value) {
			return true
		}
	}
	return false
}

func fieldGetter(field string) func(model.Vacancy) string {
	switch strings.ToLower(strings.TrimSpace(field)) {
	case "", "any", "all":
		return allFields
	case "title":
		return func(v model.Vacancy) string { return v.Title }
	case "company":
		return func(v model.Vacancy) string { return v.Company }
	case "salary":
		return func(v model.Vacancy) string { return v.Salary }
	case "location":
		return func(v model.Vacancy) string { return v.Location }
	case "experience":
		return func(v model.Vacancy) string { return v.Experience }
	case "schedule":
		return func(v model.Vacancy) string { return v.Schedule }
	case "description":
		return func(v model.Vacancy) string { return v.Description }
	case "raw_text":
		return func(v model.Vacancy) string { return v.RawText }
	case "source":
		return func(v model.Vacancy) string { return v.Source }
	default:
		return nil
	}
}

func allFields(v model.Vacancy) string {
	return strings.Join([]string{
		v.Title, v.Company, v.Salary, v.Location, v.Experience,
		v.Schedule, v.Description, v.RawText, v.Source,
	}, "\n")
}
