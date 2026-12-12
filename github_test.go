package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const calendarJSON = `{"data":{"user":{"login":"Octocat","name":"The Octocat","contributionsCollection":{"contributionCalendar":{
	"totalContributions":7,
	"weeks":[{"contributionDays":[
		{"date":"2026-01-04","weekday":0,"contributionCount":0,"contributionLevel":"NONE"},
		{"date":"2026-01-05","weekday":1,"contributionCount":7,"contributionLevel":"FOURTH_QUARTILE"}
	]}]
}}}}}`

const eventsJSON = `[{"type":"WatchEvent","repo":{"name":"o/r"},"created_at":"2026-12-11T10:00:00Z","payload":{}}]`

const notFoundJSON = `{"data":{"user":null},"errors":[{"type":"NOT_FOUND","message":"Could not resolve to a User"}]}`

func testClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return &Client{BaseURL: server.URL, Token: "secret", HTTP: server.Client()}
}

func respond(status int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		w.Write([]byte(body))
	}
}

func TestClientCalendar(t *testing.T) {
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/graphql" {
			t.Errorf("request %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer secret" {
			t.Errorf("Authorization = %q", got)
		}
		var body struct{ Variables map[string]string }
		json.NewDecoder(r.Body).Decode(&body)
		if got := body.Variables["login"]; got != "octocat" {
			t.Errorf("login = %q", got)
		}
		w.Write([]byte(calendarJSON))
	})

	calendar, err := client.Calendar(context.Background(), "octocat")
	if err != nil {
		t.Fatal(err)
	}

	if calendar.Login != "Octocat" || calendar.Name != "The Octocat" || calendar.Total != 7 {
		t.Errorf("header: %+v", calendar)
	}
	if len(calendar.Weeks) != 1 || len(calendar.Weeks[0]) != 2 {
		t.Fatalf("weeks: %+v", calendar.Weeks)
	}
	day := calendar.Weeks[0][1]
	if day.Date.Format(time.DateOnly) != "2026-01-05" || day.Weekday != 1 || day.Count != 7 || day.Level != 4 {
		t.Errorf("day: %+v", day)
	}
}

func TestClientCalendarUserNotFound(t *testing.T) {
	client := testClient(t, respond(http.StatusOK, notFoundJSON))

	_, err := client.Calendar(context.Background(), "nobody")

	if !errors.Is(err, ErrUserNotFound) {
		t.Errorf("err = %v, want ErrUserNotFound", err)
	}
}

func TestClientCalendarReportsOtherGraphQLErrors(t *testing.T) {
	client := testClient(t, respond(http.StatusOK, `{"errors":[{"type":"RATE_LIMITED","message":"API rate limit exceeded"}]}`))

	_, err := client.Calendar(context.Background(), "octocat")

	if err == nil || !strings.Contains(err.Error(), "API rate limit exceeded") {
		t.Errorf("err = %v", err)
	}
}

func TestClientEvents(t *testing.T) {
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.String(); got != "/users/octocat/events?per_page=100" {
			t.Errorf("URL = %q", got)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer secret" {
			t.Errorf("Authorization = %q", got)
		}
		w.Write([]byte(eventsJSON))
	})

	events, err := client.Events(context.Background(), "octocat")
	if err != nil {
		t.Fatal(err)
	}

	if len(events) != 1 || events[0].Type != "WatchEvent" || events[0].Repo.Name != "o/r" {
		t.Errorf("events = %+v", events)
	}
}

func TestClientExplainsHTTPFailures(t *testing.T) {
	cases := []struct {
		status    int
		remaining string
		want      string
	}{
		{http.StatusUnauthorized, "", "GitHub rejected the token"},
		{http.StatusForbidden, "0", "rate limit exceeded"},
		{http.StatusTooManyRequests, "", "rate limit exceeded"},
		{http.StatusForbidden, "4000", "403 Forbidden"},
		{http.StatusInternalServerError, "", "500 Internal Server Error"},
		{http.StatusNotFound, "", "user not found"},
	}
	for _, c := range cases {
		client := testClient(t, func(w http.ResponseWriter, _ *http.Request) {
			if c.remaining != "" {
				w.Header().Set("X-RateLimit-Remaining", c.remaining)
			}
			w.WriteHeader(c.status)
		})

		_, err := client.Events(context.Background(), "octocat")

		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("status %d: err = %v, want %q", c.status, err, c.want)
		}
	}
}

func TestFindToken(t *testing.T) {
	gh := func() (string, error) { return "from-gh\n", nil }
	noGH := func() (string, error) { return "", errors.New("gh: not found") }
	cases := []struct {
		env  map[string]string
		gh   func() (string, error)
		want string
	}{
		{map[string]string{"GH_TOKEN": "a", "GITHUB_TOKEN": "b"}, gh, "a"},
		{map[string]string{"GITHUB_TOKEN": "b"}, gh, "b"},
		{nil, gh, "from-gh"},
	}
	for _, c := range cases {
		got, err := findToken(func(k string) string { return c.env[k] }, c.gh, english)
		if err != nil || got != c.want {
			t.Errorf("env %v: got %q, %v; want %q", c.env, got, err, c.want)
		}
	}

	_, err := findToken(func(string) string { return "" }, noGH, english)
	if err == nil || !strings.Contains(err.Error(), "gh auth login") {
		t.Errorf("a hint is expected when there is no token, err = %v", err)
	}
}

func TestClientExplainsHTTPFailuresInRussian(t *testing.T) {
	cases := []struct {
		status int
		body   string
		want   string
	}{
		{http.StatusUnauthorized, "", "GitHub отклонил токен"},
		{http.StatusTooManyRequests, "", "превышен лимит запросов GitHub"},
		{http.StatusInternalServerError, "", "GitHub ответил: 500"},
		{http.StatusOK, "not json", "не удалось разобрать ответ GitHub"},
	}
	for _, c := range cases {
		client := testClient(t, respond(c.status, c.body))
		client.Lang = russian

		_, err := client.Events(context.Background(), "octocat")

		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("status %d: err = %v, want %q", c.status, err, c.want)
		}
	}
}
