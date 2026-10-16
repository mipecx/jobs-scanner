// Package report serves the review page and persists marks between runs.
package report

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"sync"

	"jobs_scanner/internal/output"
)

// Marks maps a vacancy URL to its status: "shortlist", "applied" or "hidden".
type Marks map[string]string

// Server serves the review page and persists marks to disk.
type Server struct {
	Records []output.Record
	// MarksPath is where marks are stored; empty disables persistence.
	MarksPath string

	mu    sync.Mutex
	marks Marks
}

// New loads existing marks from marksPath.
func New(records []output.Record, marksPath string) *Server {
	return &Server{Records: records, MarksPath: marksPath, marks: LoadMarks(marksPath)}
}

// LoadMarks reads marks from path; a missing or invalid file yields empty marks.
func LoadMarks(path string) Marks {
	marks := Marks{}
	if path == "" {
		return marks
	}
	body, err := os.ReadFile(path)
	if err != nil {
		return marks
	}
	if err := json.Unmarshal(body, &marks); err != nil || marks == nil {
		return Marks{}
	}
	return marks
}

// Save writes marks to path atomically.
func (m Marks) Save(path string) error {
	if path == "" {
		return fmt.Errorf("report: marks path is empty")
	}
	body, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return fmt.Errorf("report: marshal marks: %w", err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, body, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (s *Server) snapshot() Marks {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(Marks, len(s.marks))
	for k, v := range s.marks {
		out[k] = v
	}
	return out
}

// Handler returns the HTTP handler for the review page and marks API.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleIndex)
	mux.HandleFunc("/api/marks", s.handleMarks)
	return mux
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := output.WriteHTML(w, s.Records, s.snapshot()); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s *Server) handleMarks(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, s.snapshot())
	case http.MethodPost, http.MethodPut:
		var marks Marks
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&marks); err != nil {
			http.Error(w, "bad marks payload", http.StatusBadRequest)
			return
		}
		if marks == nil {
			marks = Marks{}
		}
		s.mu.Lock()
		s.marks = marks
		s.mu.Unlock()
		if err := marks.Save(s.MarksPath); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, marks)
	default:
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// Run serves the page on addr until ctx is canceled, opening the browser if
// requested.
func (s *Server) Run(ctx context.Context, addr string, open bool) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("report: listen on %s: %w", addr, err)
	}
	srv := &http.Server{Handler: s.Handler()}
	go func() {
		<-ctx.Done()
		_ = srv.Shutdown(context.Background())
	}()

	url := "http://" + ln.Addr().String() + "/"
	fmt.Fprintf(os.Stderr, "serving: %s (Ctrl+C to stop)\n", url)
	if open {
		if err := OpenBrowser(url); err != nil {
			fmt.Fprintf(os.Stderr, "could not open browser: %v\n", err)
		}
	}
	if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}

// OpenBrowser opens target (a URL or file path) in the platform's default
// browser.
func OpenBrowser(target string) error {
	var cmd string
	var args []string
	switch runtime.GOOS {
	case "darwin":
		cmd = "open"
	case "windows":
		cmd, args = "rundll32", []string{"url.dll,FileProtocolHandler"}
	default:
		cmd = "xdg-open"
	}
	args = append(args, target)
	return exec.Command(cmd, args...).Start()
}
