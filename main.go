// Command jobs-scanner collects vacancies from job boards, scores them and
// writes JSON Lines, JSON or an HTML review page.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"jobs_scanner/internal/config"
	"jobs_scanner/internal/output"
	"jobs_scanner/internal/report"
	"jobs_scanner/internal/score"
)

func main() {
	configPath := flag.String("config", "config.yaml", "path to the YAML config file")
	outPath := flag.String("out", "", "write JSON to this file instead of stdout")
	htmlPath := flag.String("html", "", "write a static HTML review page to this file")
	only := flag.String("only", "", "comma-separated source types to run (default: all enabled)")
	serve := flag.Bool("serve", false, "serve the review page on a local web server")
	addr := flag.String("addr", "", "listen address for --serve (default 127.0.0.1:8080)")
	open := flag.Bool("open", false, "open the review page in the browser")
	headless := flag.Bool("headless", false, "only write results: no web server, no browser (for scheduled runs)")
	flag.Parse()
	if *headless {
		*serve, *open = false, false
	}

	err := run(*configPath, *outPath, *htmlPath, *only, *serve, *addr, *open, *headless)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(configPath, outPath, htmlPath, only string, serve bool, addr string, openPage, headless bool) error {
	cfg, err := config.Load(configPath)
	if err != nil {
		return err
	}
	if headless {
		cfg.Output.Serve, cfg.Output.Open = false, false
	}

	runners, err := config.Build(cfg)
	if err != nil {
		return err
	}
	runners = filterRunners(runners, only)
	if len(runners) == 0 {
		return fmt.Errorf("no sources selected")
	}

	scorer, err := score.New(cfg.Scoring)
	if err != nil {
		return err
	}

	records := collect(context.Background(), runners, scorer)
	sort.SliceStable(records, func(i, j int) bool {
		if records[i].Score != records[j].Score {
			return records[i].Score > records[j].Score
		}
		return records[i].PublishedAt > records[j].PublishedAt
	})

	path := cfg.Output.Path
	if outPath != "" {
		path = outPath
	}
	if path == "" {
		if err := write(os.Stdout, cfg.Output.Format, records); err != nil {
			return err
		}
	} else {
		f, err := os.Create(path)
		if err != nil {
			return fmt.Errorf("open output file: %w", err)
		}
		if err := write(f, cfg.Output.Format, records); err != nil {
			_ = f.Close()
			return err
		}
		if err := f.Close(); err != nil {
			return fmt.Errorf("close output file: %w", err)
		}
	}

	// An explicit --html takes precedence over --serve.
	if htmlPath == "" && (serve || cfg.Output.Serve) {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		return report.New(records, cfg.Output.Marks).Run(ctx, listenAddr(cfg.Output.Addr, addr), openPage || cfg.Output.Open)
	}

	page := htmlPath
	if page == "" {
		page = cfg.Output.HTML
	}
	if openPage && page == "" {
		page = "vacancies.html"
	}
	if page != "" {
		if err := writeHTML(page, records, report.LoadMarks(cfg.Output.Marks)); err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "html: %s (%d vacancies)\n", page, len(records))
		if openPage || cfg.Output.Open {
			abs, err := filepath.Abs(page)
			if err == nil {
				if err := report.OpenBrowser(abs); err != nil {
					fmt.Fprintf(os.Stderr, "could not open browser: %v\n", err)
				}
			}
		}
	}
	return nil
}

func collect(ctx context.Context, runners []config.Runner, scorer *score.Scorer) []output.Record {
	var records []output.Record
	seen := newSeen()
	for _, r := range runners {
		vacancies, err := r.Fetcher.Fetch(ctx)
		if err != nil {
			fmt.Fprintf(os.Stderr, "source %s: %v\n", r.Name, err)
			continue
		}
		kept, old, dups := 0, 0, 0
		for _, v := range vacancies {
			if r.MaxAge > 0 && !v.NormalizedAt.IsZero() && time.Since(v.NormalizedAt) > r.MaxAge {
				old++
				continue
			}
			if seen.dup(v) {
				dups++
				continue
			}
			rec := output.New(v)
			rec.Score = scorer.Score(v)
			records = append(records, rec)
			kept++
		}
		fmt.Fprintf(os.Stderr, "source %s: %d vacancies", r.Name, kept)
		if old > 0 || dups > 0 {
			fmt.Fprintf(os.Stderr, " (%d too old, %d duplicates dropped)", old, dups)
		}
		fmt.Fprintln(os.Stderr)
	}
	return records
}

func write(out *os.File, format string, records []output.Record) error {
	enc := json.NewEncoder(out)
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "json", "array":
		enc.SetIndent("", "  ")
		if err := enc.Encode(records); err != nil {
			return fmt.Errorf("write output: %w", err)
		}
	default: // JSONL / NDJSON
		for _, r := range records {
			if err := enc.Encode(r); err != nil {
				return fmt.Errorf("write output: %w", err)
			}
		}
	}
	return nil
}

func writeHTML(path string, records []output.Record, marks report.Marks) error {
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("open html file: %w", err)
	}
	if err := output.WriteHTML(f, records, marks); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close html file: %w", err)
	}
	return nil
}

func listenAddr(configAddr, flagAddr string) string {
	for _, a := range []string{flagAddr, configAddr} {
		if strings.TrimSpace(a) != "" {
			return a
		}
	}
	return "127.0.0.1:8080"
}

func filterRunners(runners []config.Runner, only string) []config.Runner {
	if strings.TrimSpace(only) == "" {
		return runners
	}
	want := make(map[string]bool)
	for name := range strings.SplitSeq(only, ",") {
		if name = strings.ToLower(strings.TrimSpace(name)); name != "" {
			want[name] = true
		}
	}
	var filtered []config.Runner
	for _, r := range runners {
		if want[strings.ToLower(r.Name)] {
			filtered = append(filtered, r)
		}
	}
	return filtered
}
