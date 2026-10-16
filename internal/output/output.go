// Package output renders vacancies in the stable JSON shape used by the CLI,
// decoupled from model.Vacancy so the public schema can stay fixed.
package output

import (
	"time"

	"jobs_scanner/internal/model"
)

// Record is the canonical output shape for one vacancy.
type Record struct {
	Score       int      `json:"score"`
	Title       string   `json:"title"`
	Company     string   `json:"company,omitempty"`
	Salary      string   `json:"salary,omitempty"`
	Location    string   `json:"location,omitempty"`
	Experience  string   `json:"experience,omitempty"`
	Schedule    string   `json:"schedule,omitempty"`
	URL         string   `json:"url"`
	Source      string   `json:"source"`
	PublishedAt string   `json:"published_at,omitempty"`
	RawDate     string   `json:"raw_date,omitempty"`
	Skills      []string `json:"skills,omitempty"`
	Description string   `json:"description,omitempty"`
	RawText     string   `json:"raw_text,omitempty"`
}

func New(v model.Vacancy) Record {
	r := Record{
		Title:       v.Title,
		Company:     v.Company,
		Salary:      v.Salary,
		Location:    v.Location,
		Experience:  v.Experience,
		Schedule:    v.Schedule,
		URL:         v.URL,
		Source:      v.Source,
		RawDate:     v.RawDate,
		Skills:      v.Skills,
		Description: v.Description,
		RawText:     v.RawText,
	}
	if !v.NormalizedAt.IsZero() {
		r.PublishedAt = v.NormalizedAt.UTC().Format(time.RFC3339)
	}
	return r
}
