package score

import (
	"testing"
	"time"

	"jobs_scanner/internal/model"
)

func TestScoreRules(t *testing.T) {
	s, err := New(Options{
		Enabled:     true,
		SalaryBonus: 5,
		Rules: []Rule{
			{Field: "title", Contains: []string{"go"}, Weight: 50},
			{Field: "title", Contains: []string{"senior", "lead"}, Weight: -40},
			{Field: "schedule", Contains: []string{"remote"}, Weight: 20},
		},
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	tests := []struct {
		name string
		v    model.Vacancy
		want int
	}{
		{"go+remote+salary", model.Vacancy{Title: "Junior Go Developer", Schedule: "Remote", Salary: "100"}, 75},
		{"senior penalized", model.Vacancy{Title: "Senior Go Developer", Schedule: "Remote"}, 30},
		{"no match", model.Vacancy{Title: "Product Manager"}, 0},
		{"golang matches go", model.Vacancy{Title: "Golang Developer"}, 50},
		{"google does not match", model.Vacancy{Title: "Google Engineer"}, 0},
	}
	for _, c := range tests {
		if got := s.Score(c.v); got != c.want {
			t.Errorf("%s: Score() = %d, want %d", c.name, got, c.want)
		}
	}
}

func TestScoreClampsTo100(t *testing.T) {
	s, err := New(Options{
		Enabled: true,
		Rules: []Rule{
			{Field: "title", Contains: []string{"go"}, Weight: 80},
			{Field: "title", Contains: []string{"junior"}, Weight: 80},
		},
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if got := s.Score(model.Vacancy{Title: "Junior Go"}); got != 100 {
		t.Errorf("Score() = %d, want 100 (clamped)", got)
	}
}

func TestScoreDisabled(t *testing.T) {
	s, err := New(Options{Rules: []Rule{{Field: "title", Contains: []string{"go"}, Weight: 80}}})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if got := s.Score(model.Vacancy{Title: "Go"}); got != 0 {
		t.Errorf("disabled Score() = %d, want 0", got)
	}
}

func TestRecencyBonus(t *testing.T) {
	s, err := New(Options{
		Enabled: true,
		Recency: Recency{Weight: 20, Days: 30},
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	fresh := model.Vacancy{Title: "x", NormalizedAt: time.Now()}
	stale := model.Vacancy{Title: "x", NormalizedAt: time.Now().Add(-90 * 24 * time.Hour)}
	if got := s.Score(fresh); got < 18 || got > 20 {
		t.Errorf("fresh Score() = %d, want ~20", got)
	}
	if got := s.Score(stale); got != 0 {
		t.Errorf("stale Score() = %d, want 0", got)
	}
}

func TestRuleAbsent(t *testing.T) {
	s, err := New(Options{
		Enabled: true,
		Rules: []Rule{
			{Field: "title", Contains: []string{"go"}, Weight: 50},
			{Field: "title", Absent: []string{"go", "backend"}, Weight: -30},
		},
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if got := s.Score(model.Vacancy{Title: "Go Developer"}); got != 50 {
		t.Errorf("Score() = %d, want 50", got)
	}
	if got := s.Score(model.Vacancy{Title: "Sales Manager"}); got != 0 {
		t.Errorf("Score() = %d, want 0 (clamped)", got)
	}
}

func TestUnknownField(t *testing.T) {
	if _, err := New(Options{Enabled: true, Rules: []Rule{{Field: "nope", Weight: 1}}}); err == nil {
		t.Fatal("New() with an unknown field: expected error, got nil")
	}
}
