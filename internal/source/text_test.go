package source

import "testing"

func TestNewMatcher(t *testing.T) {
	tests := []struct {
		query string
		text  string
		want  bool
	}{
		{"", "anything", true},
		{"go", "Senior Go Engineer", true},
		{"go", "Golang Developer", true},
		{"go", "Google Engineer", false},
		{"go", "Django Developer", false},
		{"go", "Marketing Manager", false},
		{"backend go", "Backend Go Developer", true},
		{"backend go", "Backend Developer", false},
		{"c++", "C++ Developer", true},
	}
	for _, c := range tests {
		if got := NewMatcher(c.query)(c.text); got != c.want {
			t.Errorf("NewMatcher(%q)(%q) = %v, want %v", c.query, c.text, got, c.want)
		}
	}
}

func TestMatchAny(t *testing.T) {
	m := NewMatcher("go")
	if !MatchAny(m, "Product Manager", "Golang") {
		t.Error("MatchAny should match the second field")
	}
	if MatchAny(m, "Product Manager", "Designer") {
		t.Error("MatchAny should not match")
	}
}

func TestHTMLToText(t *testing.T) {
	got := HTMLToText("<p>First</p><ul><li>One</li><li>Two</li></ul>")
	if want := "First\nOne\nTwo"; got != want {
		t.Errorf("HTMLToText = %q, want %q", got, want)
	}
}

func TestCleanText(t *testing.T) {
	got := CleanText("  Senior&nbsp;<b>Go</b>\ndeveloper  ")
	if want := "Senior Go developer"; got != want {
		t.Errorf("CleanText = %q, want %q", got, want)
	}
}
