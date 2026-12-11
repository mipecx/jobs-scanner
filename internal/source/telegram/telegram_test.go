package telegram

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// message renders a post the way t.me/s/<channel> does.
func message(channel string, id int, date, text string) string {
	return fmt.Sprintf(`<div class="tgme_widget_message_wrap"><div class="tgme_widget_message text_not_supported_wrap js-widget_message" data-post="%s/%d">
<div class="tgme_widget_message_text js-message_text" dir="auto">%s</div>
<div class="tgme_widget_message_footer"><a class="tgme_widget_message_date" href="https://t.me/%s/%d"><time datetime="%s" class="time">12:00</time></a></div></div></div>`,
		channel, id, text, channel, id, date)
}

const goPost = `🟢 Go Developer — Эшелон<br/>💰 320000–450000 RUB<br/>📍 Москва, Россия<br/>🛠 Go · PostgreSQL<br/><a href="https://t.me/x?hashtag">#golang</a> #remote<br/>Ищем разработчика. <a href="https://example.com/apply?id=1">Откликнуться</a>`

func TestToVacancy_MapsFields(t *testing.T) {
	page := "<html><body>" + message("go_vacancies", 975, "2026-12-10T08:51:20+00:00", goPost) + "</body></html>"
	posts, err := ParsePage(page, "go_vacancies")
	if err != nil || len(posts) != 1 {
		t.Fatalf("ParsePage() = %d posts, %v", len(posts), err)
	}
	if posts[0].ID != 975 || posts[0].Time.IsZero() || len(posts[0].Links) != 1 {
		t.Fatalf("post = %+v", posts[0])
	}

	v, ok := ToVacancy(posts[0])
	if !ok {
		t.Fatal("ToVacancy() rejected a vacancy")
	}
	checks := map[string][2]string{
		"title":    {v.Title, "Go Developer"},
		"company":  {v.Company, "Эшелон"},
		"salary":   {v.Salary, "320000–450000 RUB"},
		"location": {v.Location, "Москва, Россия"},
		"url":      {v.URL, "https://t.me/go_vacancies/975"},
		"source":   {v.Source, "telegram"},
	}
	for name, c := range checks {
		if c[0] != c[1] {
			t.Errorf("%s = %q, want %q", name, c[0], c[1])
		}
	}
	if !strings.Contains(v.Schedule, "remote") {
		t.Errorf("Schedule = %q, want remote", v.Schedule)
	}
	if !strings.Contains(v.Description, "https://example.com/apply?id=1") {
		t.Error("the apply link was lost from the description")
	}
}

func TestToVacancy_SkipsNonVacancies(t *testing.T) {
	for name, text := range map[string]string{
		"hashtags only":  "#go #remote #fulltime",
		"promo":          "Бесплатно покажем как пройти все этапы найма за неделю",
		"too short":      "Hi",
		"no vacancy cue": "Новый выпуск подкаста про горутины и каналы",
	} {
		if v, ok := ToVacancy(Post{Channel: "c", ID: 1, Text: text}); ok {
			t.Errorf("%s: accepted as %q", name, v.Title)
		}
	}
}

func TestToVacancy_TitleAfterHashtagLine(t *testing.T) {
	v, ok := ToVacancy(Post{Channel: "golang_job", ID: 7, Text: "#Go #Fulltime #Remote #Senior\n\nTeam Lead Go - Red SMS\n\nRed SMS — платформа. Требования: опыт"})
	if !ok || v.Title != "Team Lead Go" || v.Company != "Red SMS" || v.Experience != "senior" {
		t.Fatalf("got %+v, ok=%v", v, ok)
	}
}

func TestSplitTitle_KeepsNonCompanySuffixes(t *testing.T) {
	for _, s := range []string{"Go Developer - Remote", "Senior Software Developer | Python/Go", "Backend (Go) - Middle"} {
		if title, company := splitTitle(s); company != "" || title != s {
			t.Errorf("splitTitle(%q) = %q, %q; want no company", s, title, company)
		}
	}
}

func TestFetch_PaginatesWithBeforeAndStopsAtMaxAge(t *testing.T) {
	var requests []string
	old := time.Now().Add(-90 * 24 * time.Hour).Format(time.RFC3339)
	recent := time.Now().Add(-1 * time.Hour).Format(time.RFC3339)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.URL.RequestURI())
		if r.URL.Path != "/s/gojobs" {
			http.NotFound(w, r)
			return
		}
		switch r.URL.Query().Get("before") {
		case "":
			_, _ = fmt.Fprint(w, "<html>"+message("gojobs", 10, recent, "Go Developer — Acme<br/>Требования: Go")+message("gojobs", 11, recent, "Backend Engineer — Beta<br/>Требования: SQL")+"</html>")
		case "10":
			_, _ = fmt.Fprint(w, "<html>"+message("gojobs", 8, old, "Go Developer — Stale<br/>Требования: Go")+"</html>")
		default:
			t.Errorf("unexpected before=%q", r.URL.Query().Get("before"))
		}
	}))
	t.Cleanup(srv.Close)

	p := &Parser{Channels: []string{"@gojobs"}, MaxPages: 5, MaxAge: 30 * 24 * time.Hour}
	p.BaseURL, p.MinInterval = srv.URL, -1
	got, err := p.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Fetch() error = %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d vacancies (%v), want the 2 recent ones", len(got), got)
	}
	if len(requests) != 2 {
		t.Errorf("requests = %v, want the second page read once and then stop at the old post", requests)
	}
}

func TestFetch_QueryAndFailingChannel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/s/mixed" {
			now := time.Now().Format(time.RFC3339)
			_, _ = fmt.Fprint(w, "<html>"+message("mixed", 2, now, "Go Developer — Acme<br/>Требования: опыт")+message("mixed", 3, now, "Java Developer — Beta<br/>Требования: опыт")+"</html>")
			return
		}
		_, _ = fmt.Fprint(w, "<html>no preview here</html>")
	}))
	t.Cleanup(srv.Close)

	p := &Parser{Channels: []string{"t.me/mixed", "dead"}, Query: "go"}
	p.BaseURL, p.MinInterval = srv.URL, -1
	got, err := p.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Fetch() error = %v, want success: one channel is readable", err)
	}
	if len(got) != 1 || got[0].Title != "Go Developer" {
		t.Fatalf("got %+v, want only the Go post", got)
	}

	onlyDead := &Parser{Channels: []string{"dead"}}
	onlyDead.BaseURL, onlyDead.MinInterval = srv.URL, -1
	if _, err := onlyDead.Fetch(context.Background()); err == nil {
		t.Error("Fetch() with no readable channel returned no error")
	}
}
