package main

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func fakeGitHub(t *testing.T, graphql, events http.HandlerFunc) string {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /graphql", graphql)
	mux.HandleFunc("GET /users/{login}/events", events)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server.URL
}

func runApp(apiURL, token string, args ...string) (code int, stdout, stderr string) {
	var out, errOut bytes.Buffer
	a := app{
		stdout: &out,
		stderr: &errOut,
		getenv: func(key string) string {
			if key == "GITHUB_TOKEN" {
				return token
			}
			return ""
		},
		ghToken: func() (string, error) { return "", errors.New("gh: not found") },
		apiURL:  apiURL,
		now:     func() time.Time { return testNow },
	}
	code = a.run(args)
	return code, out.String(), errOut.String()
}

func TestRunShowsCalendarAndActivity(t *testing.T) {
	url := fakeGitHub(t, respond(200, calendarJSON), respond(200, eventsJSON))

	code, stdout, stderr := runApp(url, "secret", "octocat")

	if code != 0 || stderr != "" {
		t.Fatalf("code = %d, stderr = %q", code, stderr)
	}
	for _, want := range []string{
		"The Octocat (@Octocat) · 7 contributions in the last year",
		"Jan",
		"Mon █",
		"Less",
		"Recent activity",
		"2 hours ago   starred o/r",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("output lacks %q:\n%s", want, stdout)
		}
	}
}

func TestRunReportsUnknownUser(t *testing.T) {
	url := fakeGitHub(t, respond(200, notFoundJSON), respond(404, ""))

	code, stdout, stderr := runApp(url, "secret", "nobody")

	if code != 1 || stdout != "" || !strings.Contains(stderr, "user nobody not found") {
		t.Errorf("code = %d, stdout = %q, stderr = %q", code, stdout, stderr)
	}
}

func TestRunStillShowsCalendarWhenActivityFails(t *testing.T) {
	url := fakeGitHub(t, respond(200, calendarJSON), respond(500, ""))

	code, stdout, stderr := runApp(url, "secret", "octocat")

	if code != 1 || !strings.Contains(stdout, "Less") || !strings.Contains(stderr, "500") {
		t.Errorf("code = %d, stdout = %q, stderr = %q", code, stdout, stderr)
	}
}

func TestRunExplainsHowToGetToken(t *testing.T) {
	code, _, stderr := runApp("http://unused.invalid", "", "octocat")

	if code != 1 || !strings.Contains(stderr, "gh auth login") {
		t.Errorf("code = %d, stderr = %q", code, stderr)
	}
}

func TestRunUsage(t *testing.T) {
	code, _, stderr := runApp("", "")
	if code != 2 || !strings.Contains(stderr, "Usage: gitcon") {
		t.Errorf("no arguments: code = %d, stderr = %q", code, stderr)
	}

	code, stdout, _ := runApp("", "", "--help")
	if code != 0 || !strings.Contains(stdout, "Usage: gitcon") {
		t.Errorf("--help: code = %d, stdout = %q", code, stdout)
	}
}

func TestParseArgs(t *testing.T) {
	cases := []struct {
		args  []string
		login string
		limit int
	}{
		{[]string{"octocat"}, "octocat", 10},
		{[]string{"@octocat"}, "octocat", 10},
		{[]string{"-n", "3", "octocat"}, "octocat", 3},
		{[]string{"octocat", "-n", "3"}, "octocat", 3},
		{[]string{"octocat", "-n=25"}, "octocat", 25},
	}
	for _, c := range cases {
		login, limit, err := parseArgs(c.args)
		if err != nil || login != c.login || limit != c.limit {
			t.Errorf("%v: got %q, %d, %v", c.args, login, limit, err)
		}
	}

	for _, args := range [][]string{
		{}, {"a", "b"}, {"../etc"}, {"a b"}, {""},
		{"octocat", "-n", "0"}, {"octocat", "-n", "x"}, {"octocat", "--wat"},
	} {
		if _, _, err := parseArgs(args); err == nil {
			t.Errorf("%q: expected an error", args)
		}
	}
}

func TestDetectColor(t *testing.T) {
	cases := []struct {
		env      map[string]string
		terminal bool
		want     colorMode
	}{
		{nil, true, color256},
		{map[string]string{"COLORTERM": "truecolor"}, true, colorTrue},
		{map[string]string{"COLORTERM": "24bit"}, true, colorTrue},
		{map[string]string{"COLORTERM": "truecolor"}, false, colorNone},
		{map[string]string{"NO_COLOR": "1"}, true, colorNone},
		{map[string]string{"TERM": "dumb"}, true, colorNone},
	}
	for _, c := range cases {
		got := detectColor(func(k string) string { return c.env[k] }, c.terminal)
		if got != c.want {
			t.Errorf("env %v, terminal %v: got %d, want %d", c.env, c.terminal, got, c.want)
		}
	}
}
