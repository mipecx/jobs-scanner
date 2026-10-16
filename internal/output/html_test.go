package output

import (
	"bytes"
	"strings"
	"testing"
)

func TestWriteHTML(t *testing.T) {
	records := []Record{
		{Score: 80, Title: "Go Developer", Company: "Acme", URL: "https://x/1", Source: "hh"},
	}
	var buf bytes.Buffer
	if err := WriteHTML(&buf, records, nil); err != nil {
		t.Fatalf("WriteHTML() error = %v", err)
	}
	out := buf.String()
	for _, want := range []string{"<table", "id=\"data\"", "id=\"marks\"", "Go Developer", "jobs-scanner"} {
		if !strings.Contains(out, want) {
			t.Errorf("HTML output missing %q", want)
		}
	}
}

func TestWriteHTMLEmbedsMarks(t *testing.T) {
	marks := map[string]string{"https://x/1": "shortlist"}
	var buf bytes.Buffer
	if err := WriteHTML(&buf, nil, marks); err != nil {
		t.Fatalf("WriteHTML() error = %v", err)
	}
	if !strings.Contains(buf.String(), `"https://x/1":"shortlist"`) {
		t.Error("marks were not embedded in the page")
	}
}

func TestWriteHTMLEscapesScriptBreakout(t *testing.T) {
	records := []Record{
		{Title: "Evil", Description: "</script><script>alert(1)</script>", Source: "x"},
	}
	var buf bytes.Buffer
	if err := WriteHTML(&buf, records, nil); err != nil {
		t.Fatalf("WriteHTML() error = %v", err)
	}
	out := buf.String()
	if strings.Contains(out, "</script><script>alert(1)") {
		t.Error("data was not escaped; script breakout is possible")
	}
	if !strings.Contains(out, `\u003c/script`) {
		t.Errorf("expected escaped </script> in the embedded JSON")
	}
}
