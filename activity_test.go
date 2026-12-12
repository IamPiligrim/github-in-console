package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"
)

var testNow = time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)

func event(t *testing.T, kind, payload string, age time.Duration) Event {
	t.Helper()
	raw := fmt.Sprintf(`{"type":%q,"repo":{"name":"o/r"},"created_at":%q,"payload":%s}`,
		kind, testNow.Add(-age).Format(time.RFC3339), payload)
	var e Event
	if err := json.Unmarshal([]byte(raw), &e); err != nil {
		t.Fatal(err)
	}
	return e
}

func TestDescribe(t *testing.T) {
	cases := []struct{ kind, payload, want string }{
		{"PushEvent", `{"ref":"refs/heads/main"}`, "pushed to o/r (main)"},
		{"CreateEvent", `{"ref_type":"repository","ref":null}`, "created repository o/r"},
		{"CreateEvent", `{"ref_type":"branch","ref":"dev"}`, "created branch dev in o/r"},
		{"CreateEvent", `{"ref_type":"tag","ref":"v1"}`, "created tag v1 in o/r"},
		{"DeleteEvent", `{"ref_type":"branch","ref":"dev"}`, "deleted branch dev in o/r"},
		{"DeleteEvent", `{"ref_type":"tag","ref":"v1"}`, "deleted tag v1 in o/r"},
		{"PullRequestEvent", `{"action":"opened","number":3}`, "opened PR #3 in o/r"},
		{"PullRequestEvent", `{"action":"merged","number":3}`, "merged PR #3 in o/r"},
		{"PullRequestEvent", `{"action":"closed","number":3}`, "closed PR #3 in o/r"},
		{"PullRequestEvent", `{"action":"reopened","number":3}`, "reopened PR #3 in o/r"},
		{"PullRequestEvent", `{"action":"assigned","number":3}`, "updated PR #3 in o/r"},
		{"PullRequestReviewEvent", `{"pull_request":{"number":4}}`, "reviewed PR #4 in o/r"},
		{"PullRequestReviewCommentEvent", `{"pull_request":{"number":4}}`, "commented on PR #4 diff in o/r"},
		{"IssuesEvent", `{"action":"opened","issue":{"number":7,"title":"Bug"}}`, "opened issue #7 in o/r: Bug"},
		{"IssuesEvent", `{"action":"closed","issue":{"number":7,"title":"Bug"}}`, "closed issue #7 in o/r: Bug"},
		{"IssueCommentEvent", `{"issue":{"number":7,"title":"Bug"}}`, "commented on issue #7 in o/r: Bug"},
		{"IssueCommentEvent", `{"issue":{"number":8,"title":"Fix","pull_request":{"url":"x"}}}`, "commented on PR #8 in o/r: Fix"},
		{"CommitCommentEvent", `{}`, "commented on a commit in o/r"},
		{"WatchEvent", `{"action":"started"}`, "starred o/r"},
		{"ForkEvent", `{"forkee":{"full_name":"me/r"}}`, "forked o/r → me/r"},
		{"ReleaseEvent", `{"release":{"tag_name":"v2.0"}}`, "released v2.0 in o/r"},
		{"PublicEvent", `{}`, "made o/r public"},
		{"MemberEvent", `{}`, "added a collaborator to o/r"},
		{"GollumEvent", `{}`, "edited the wiki in o/r"},
		{"SomethingNewEvent", `{}`, "SomethingNewEvent in o/r"},
	}
	for _, c := range cases {
		if got := describe(event(t, c.kind, c.payload, 0), english); got != c.want {
			t.Errorf("%s %s: got %q, want %q", c.kind, c.payload, got, c.want)
		}
	}
}

func TestDescribeStripsTerminalControlCharacters(t *testing.T) {
	e := event(t, "IssuesEvent", `{"action":"opened","issue":{"number":1,"title":"a\u001b]0;pwned\u0007\nb\u009bc"}}`, 0)

	got := describe(e, english)

	if want := "opened issue #1 in o/r: a]0;pwnedbc"; got != want || strings.ContainsFunc(got, unicode.IsControl) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestPlural(t *testing.T) {
	cases := map[int]string{0: "days", 1: "day", 2: "days", 11: "days", 21: "days", 101: "days"}
	for n, want := range cases {
		if got := plural(n, "day", "days"); got != want {
			t.Errorf("plural(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestAgo(t *testing.T) {
	cases := map[time.Duration]string{
		10 * time.Second:   "just now",
		time.Minute:        "1 minute ago",
		45 * time.Minute:   "45 minutes ago",
		time.Hour:          "1 hour ago",
		2 * time.Hour:      "2 hours ago",
		23 * time.Hour:     "23 hours ago",
		24 * time.Hour:     "1 day ago",
		5 * 24 * time.Hour: "5 days ago",
	}
	for age, want := range cases {
		if got := ago(testNow.Add(-age), testNow, english); got != want {
			t.Errorf("ago(%v) = %q, want %q", age, got, want)
		}
	}
}

func TestRenderActivityGroupsRepeatsAndLimitsLines(t *testing.T) {
	push := `{"ref":"refs/heads/main"}`
	events := []Event{
		event(t, "PushEvent", push, 2*time.Hour),
		event(t, "PushEvent", push, 3*time.Hour),
		event(t, "PushEvent", push, 4*time.Hour),
		event(t, "WatchEvent", `{}`, 5*24*time.Hour),
		event(t, "PublicEvent", `{}`, 6*24*time.Hour),
	}

	got := renderActivity(events, testNow, 2, 0, english)

	want := "Recent activity\n" +
		"  2 hours ago   pushed to o/r (main) ×3\n" +
		"  5 days ago    starred o/r\n"
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestRenderActivityTruncatesToTerminalWidth(t *testing.T) {
	long := fmt.Sprintf(`{"action":"opened","issue":{"number":1,"title":%q}}`, strings.Repeat("long ", 20))
	events := []Event{event(t, "IssuesEvent", long, time.Hour), event(t, "IssuesEvent", long, time.Hour)}

	lines := strings.Split(strings.TrimSuffix(renderActivity(events, testNow, 5, 50, english), "\n"), "\n")

	if n := utf8.RuneCountInString(lines[1]); n != 50 {
		t.Errorf("line width %d, want 50: %q", n, lines[1])
	}
	if !strings.HasSuffix(lines[1], "… ×2") {
		t.Errorf("expected an ellipsis and a counter: %q", lines[1])
	}
}

func TestRenderActivityWithoutEvents(t *testing.T) {
	got := renderActivity(nil, testNow, 10, 0, english)

	if want := "Recent activity\n  No recent activity.\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestRenderActivityOrdersNewestFirst(t *testing.T) {
	events := []Event{
		event(t, "PublicEvent", `{}`, 24*time.Hour),
		event(t, "WatchEvent", `{}`, 16*time.Hour),
	}

	got := renderActivity(events, testNow, 10, 0, english)

	want := "Recent activity\n" +
		"  16 hours ago   starred o/r\n" +
		"  1 day ago      made o/r public\n"
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestDescribeInRussian(t *testing.T) {
	cases := []struct{ kind, payload, want string }{
		{"PushEvent", `{"ref":"refs/heads/main"}`, "пуш в o/r (main)"},
		{"CreateEvent", `{"ref_type":"repository","ref":null}`, "создан репозиторий o/r"},
		{"CreateEvent", `{"ref_type":"branch","ref":"dev"}`, "создана ветка dev в o/r"},
		{"CreateEvent", `{"ref_type":"tag","ref":"v1"}`, "создан тег v1 в o/r"},
		{"DeleteEvent", `{"ref_type":"branch","ref":"dev"}`, "удалена ветка dev в o/r"},
		{"DeleteEvent", `{"ref_type":"tag","ref":"v1"}`, "удалён тег v1 в o/r"},
		{"PullRequestEvent", `{"action":"opened","number":3}`, "открыт PR #3 в o/r"},
		{"PullRequestEvent", `{"action":"merged","number":3}`, "влит PR #3 в o/r"},
		{"PullRequestEvent", `{"action":"closed","number":3}`, "закрыт PR #3 в o/r"},
		{"PullRequestEvent", `{"action":"reopened","number":3}`, "переоткрыт PR #3 в o/r"},
		{"PullRequestEvent", `{"action":"assigned","number":3}`, "обновлён PR #3 в o/r"},
		{"PullRequestReviewEvent", `{"pull_request":{"number":4}}`, "ревью PR #4 в o/r"},
		{"PullRequestReviewCommentEvent", `{"pull_request":{"number":4}}`, "комментарий к диффу PR #4 в o/r"},
		{"IssuesEvent", `{"action":"opened","issue":{"number":7,"title":"Bug"}}`, "открыт issue #7 в o/r: Bug"},
		{"IssueCommentEvent", `{"issue":{"number":7,"title":"Bug"}}`, "комментарий к issue #7 в o/r: Bug"},
		{"IssueCommentEvent", `{"issue":{"number":8,"title":"Fix","pull_request":{"url":"x"}}}`, "комментарий к PR #8 в o/r: Fix"},
		{"CommitCommentEvent", `{}`, "комментарий к коммиту в o/r"},
		{"WatchEvent", `{"action":"started"}`, "звезда репозиторию o/r"},
		{"ForkEvent", `{"forkee":{"full_name":"me/r"}}`, "форк o/r → me/r"},
		{"ReleaseEvent", `{"release":{"tag_name":"v2.0"}}`, "выпущен релиз v2.0 в o/r"},
		{"PublicEvent", `{}`, "репозиторий o/r стал публичным"},
		{"MemberEvent", `{}`, "добавлен соавтор в o/r"},
		{"GollumEvent", `{}`, "изменена вики в o/r"},
		{"SomethingNewEvent", `{}`, "SomethingNewEvent в o/r"},
	}
	for _, c := range cases {
		if got := describe(event(t, c.kind, c.payload, 0), russian); got != c.want {
			t.Errorf("%s %s: got %q, want %q", c.kind, c.payload, got, c.want)
		}
	}
}

func TestAgoInRussian(t *testing.T) {
	const day = 24 * time.Hour
	cases := map[time.Duration]string{
		10 * time.Second: "только что",
		time.Minute:      "1 минуту назад",
		2 * time.Minute:  "2 минуты назад",
		5 * time.Minute:  "5 минут назад",
		11 * time.Minute: "11 минут назад",
		21 * time.Minute: "21 минуту назад",
		time.Hour:        "1 час назад",
		3 * time.Hour:    "3 часа назад",
		12 * time.Hour:   "12 часов назад",
		22 * time.Hour:   "22 часа назад",
		day:              "1 день назад",
		4 * day:          "4 дня назад",
		14 * day:         "14 дней назад",
		25 * day:         "25 дней назад",
		101 * day:        "101 день назад",
		111 * day:        "111 дней назад",
	}
	for age, want := range cases {
		if got := ago(testNow.Add(-age), testNow, russian); got != want {
			t.Errorf("ago(%v) = %q, want %q", age, got, want)
		}
	}
}

func TestRenderActivityWithoutEventsInRussian(t *testing.T) {
	got := renderActivity(nil, testNow, 10, 0, russian)

	if want := "Последние действия\n  Недавних действий нет.\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
