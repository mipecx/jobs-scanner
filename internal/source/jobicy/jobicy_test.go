package jobicy

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFetch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/api/v2/remote-jobs" || q.Get("tag") != "golang" || q.Get("geo") != "europe" || q.Get("count") != "50" {
			t.Errorf("request = %s", r.URL.RequestURI())
		}
		_, _ = w.Write([]byte(`{"jobs":[{"url":"https://jobicy.com/1","jobTitle":"Golang Engineer","companyName":"Acme","jobIndustry":["Engineering"],"jobType":["Full-Time"],"jobGeo":"Europe","jobLevel":"Senior","jobExcerpt":"Go","jobDescription":"<p>Go services</p>","pubDate":"2026-12-10T10:00:00+00:00","salaryMin":70000,"salaryMax":90000,"salaryCurrency":"EUR","salaryPeriod":"yearly"}]}`))
	}))
	t.Cleanup(srv.Close)

	p := &Parser{Query: "golang", Geo: "europe"}
	p.BaseURL, p.MinInterval = srv.URL, -1
	got, err := p.Fetch(context.Background())
	if err != nil || len(got) != 1 {
		t.Fatalf("Fetch() = %v, %v", got, err)
	}
	if v := got[0]; v.Salary != "70000 – 90000 EUR/yearly" || v.Experience != "Senior" || v.Schedule != "remote full-time" || v.Description != "Go services" {
		t.Errorf("vacancy = %+v", v)
	}
}
