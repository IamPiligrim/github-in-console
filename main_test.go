package main

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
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

func testApp(apiURL, token string, stdout, stderr io.Writer) app {
	return app{
		stdout: stdout,
		stderr: stderr,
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
}

func runApp(apiURL, token string, args ...string) (code int, stdout, stderr string) {
	var out, errOut bytes.Buffer
	code = testApp(apiURL, token, &out, &errOut).run(args)
	return code, out.String(), errOut.String()
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

func TestRunShowsCalendarWithoutWaitingForActivity(t *testing.T) {
	printed := make(chan struct{})
	announce := sync.OnceFunc(func() { close(printed) })
	url := fakeGitHub(t, respond(200, calendarJSON), func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-printed:
			respond(200, eventsJSON)(w, r)
		case <-time.After(time.Second):
			w.WriteHeader(http.StatusInternalServerError)
		}
	})
	stdout := writerFunc(func(p []byte) (int, error) {
		announce()
		return len(p), nil
	})
	var stderr bytes.Buffer

	code := testApp(url, "secret", stdout, &stderr).run([]string{"octocat"})

	if code != 0 {
		t.Errorf("the calendar was not printed while activity was still loading: code = %d, stderr = %q", code, stderr.String())
	}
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
		login, limit, err := parseArgs(c.args, english)
		if err != nil || login != c.login || limit != c.limit {
			t.Errorf("%v: got %q, %d, %v", c.args, login, limit, err)
		}
	}

	for _, args := range [][]string{
		{}, {"a", "b"}, {"../etc"}, {"a b"}, {""},
		{"octocat", "-n", "0"}, {"octocat", "-n", "x"}, {"octocat", "--wat"},
	} {
		if _, _, err := parseArgs(args, english); err == nil {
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

func TestRunShowsRussianWithRuFlag(t *testing.T) {
	url := fakeGitHub(t, respond(200, calendarJSON), respond(200, eventsJSON))

	code, stdout, stderr := runApp(url, "secret", "-ru", "octocat")

	if code != 0 || stderr != "" {
		t.Fatalf("code = %d, stderr = %q", code, stderr)
	}
	for _, want := range []string{
		"The Octocat (@Octocat) · 7 вкладов за последний год",
		"янв",
		"Пн  █",
		"Меньше",
		"Больше",
		"Последние действия",
		"2 часа назад   звезда репозиторию o/r",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("output lacks %q:\n%s", want, stdout)
		}
	}
}

func TestRunEnglishIsDefault(t *testing.T) {
	url := fakeGitHub(t, respond(200, calendarJSON), respond(200, eventsJSON))

	_, byDefault, _ := runApp(url, "secret", "octocat")

	for _, args := range [][]string{{"-en", "octocat"}, {"octocat", "-ru", "-en"}} {
		code, stdout, stderr := runApp(url, "secret", args...)
		if code != 0 || stdout != byDefault {
			t.Errorf("%q: code = %d, stderr = %q, stdout:\n%s", args, code, stderr, stdout)
		}
	}
}

func TestRunRussianHelpInAnyOrder(t *testing.T) {
	for _, args := range [][]string{{"-ru", "--help"}, {"--help", "-ru"}, {"-h", "--ru"}} {
		code, stdout, _ := runApp("", "", args...)
		if code != 0 || !strings.Contains(stdout, "Использование: gitcon") {
			t.Errorf("%q: code = %d, stdout = %q", args, code, stdout)
		}
	}
}

func TestRunReportsErrorsInRussian(t *testing.T) {
	unknown := fakeGitHub(t, respond(200, notFoundJSON), respond(404, ""))
	noFeed := fakeGitHub(t, respond(200, calendarJSON), respond(500, ""))
	lostFeed := fakeGitHub(t, respond(200, calendarJSON), respond(404, ""))
	const feed = "не удалось получить последние действия: "

	cases := []struct {
		url, token string
		args       []string
		code       int
		want       string
	}{
		{"", "", []string{"-ru"}, 2, "укажите ровно одного пользователя\n\nИспользование: gitcon"},
		{"", "", []string{"a b", "-ru"}, 2, `"a b" не похоже на имя пользователя GitHub`},
		{"", "", []string{"-n", "0", "octocat", "-ru"}, 2, "-n должно быть больше нуля"},
		{"", "", []string{"-ru", "--wat"}, 2, "неверные параметры: "},
		{"http://unused.invalid", "", []string{"-ru", "octocat"}, 1, "нужен токен GitHub"},
		{unknown, "secret", []string{"-ru", "nobody"}, 1, "пользователь nobody не найден"},
		{noFeed, "secret", []string{"-ru", "octocat"}, 1, feed + "GitHub ответил: 500"},
		{lostFeed, "secret", []string{"-ru", "octocat"}, 1, feed + "пользователь не найден"},
	}
	for _, c := range cases {
		code, _, stderr := runApp(c.url, c.token, c.args...)
		if code != c.code || !strings.Contains(stderr, c.want) {
			t.Errorf("%q: code = %d, stderr = %q, want %q", c.args, code, stderr, c.want)
		}
	}
}

func TestRunRejectsLanguageFlagWithValue(t *testing.T) {
	code, _, stderr := runApp("", "", "-ru=true", "octocat")

	if code != 2 || !strings.Contains(stderr, "-ru") {
		t.Errorf("code = %d, stderr = %q", code, stderr)
	}
}
