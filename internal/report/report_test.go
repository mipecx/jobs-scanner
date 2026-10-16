package report

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"jobs_scanner/internal/output"
)

func TestMarksSaveAndLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "marks.json")
	marks := Marks{"https://x/1": "shortlist", "https://x/2": "hidden"}
	if err := marks.Save(path); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	got := LoadMarks(path)
	if len(got) != 2 || got["https://x/1"] != "shortlist" || got["https://x/2"] != "hidden" {
		t.Fatalf("LoadMarks() = %v", got)
	}
}

func TestLoadMarksMissingFile(t *testing.T) {
	if got := LoadMarks(filepath.Join(t.TempDir(), "nope.json")); len(got) != 0 {
		t.Errorf("LoadMarks() = %v, want empty", got)
	}
}

func TestServerPageAndMarksAPI(t *testing.T) {
	path := filepath.Join(t.TempDir(), "marks.json")
	srv := httptest.NewServer(New([]output.Record{
		{Score: 50, Title: "Go Dev", URL: "https://x/1", Source: "hh"},
	}, path).Handler())
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/")
	if err != nil {
		t.Fatalf("GET /: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET / status = %d", resp.StatusCode)
	}

	body := `{"https://x/1":"shortlist"}`
	resp, err = http.Post(srv.URL+"/api/marks", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST /api/marks: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/marks status = %d", resp.StatusCode)
	}

	if got := LoadMarks(path); got["https://x/1"] != "shortlist" {
		t.Errorf("persisted marks = %v", got)
	}

	resp, err = http.Get(srv.URL + "/api/marks")
	if err != nil {
		t.Fatalf("GET /api/marks: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	var got Marks
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatalf("decode marks: %v", err)
	}
	if got["https://x/1"] != "shortlist" {
		t.Errorf("GET marks = %v", got)
	}
}

func TestServerMarksMethodNotAllowed(t *testing.T) {
	srv := httptest.NewServer(New(nil, "").Handler())
	defer srv.Close()
	req, _ := http.NewRequest(http.MethodDelete, srv.URL+"/api/marks", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("DELETE: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("status = %d, want 405", resp.StatusCode)
	}
}
