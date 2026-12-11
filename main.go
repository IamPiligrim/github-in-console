package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"
)

const usage = `Usage: gitcon <user> [-n count]

Shows a GitHub user's contribution calendar and recent activity.

  -n count   how many recent actions to show (default 10)
  -h         show this help

The token is read from GH_TOKEN, GITHUB_TOKEN or gh auth login.
`

type app struct {
	stdout, stderr io.Writer
	getenv         func(string) string
	ghToken        func() (string, error)
	apiURL         string
	now            func() time.Time
	terminal       bool // output goes to a terminal
	width          int  // terminal width, 0 if unknown
}

func main() {
	width, terminal := terminalSize(os.Stdout)
	a := app{
		stdout: os.Stdout,
		stderr: os.Stderr,
		getenv: os.Getenv,
		ghToken: func() (string, error) {
			output, err := exec.Command("gh", "auth", "token").Output()
			return string(output), err
		},
		apiURL:   "https://api.github.com",
		now:      time.Now,
		terminal: terminal,
		width:    width,
	}
	os.Exit(a.run(os.Args[1:]))
}

func (a app) run(args []string) int {
	login, limit, err := parseArgs(args)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprint(a.stdout, usage)
		return 0
	}
	if err != nil {
		fmt.Fprintf(a.stderr, "gitcon: %v\n\n%s", err, usage)
		return 2
	}

	token, err := findToken(a.getenv, a.ghToken)
	if err != nil {
		return a.fail(err)
	}
	client := &Client{BaseURL: a.apiURL, Token: token, HTTP: &http.Client{Timeout: 15 * time.Second}}

	var (
		calendar               Calendar
		events                 []Event
		calendarErr, eventsErr error
		requests               sync.WaitGroup
	)
	ctx := context.Background()
	requests.Go(func() { calendar, calendarErr = client.Calendar(ctx, login) })
	requests.Go(func() { events, eventsErr = client.Events(ctx, login) })
	requests.Wait()

	if errors.Is(calendarErr, ErrUserNotFound) {
		return a.fail(fmt.Errorf("user %s not found (organizations are not supported)", login))
	}
	if calendarErr != nil {
		return a.fail(calendarErr)
	}
	fmt.Fprintf(a.stdout, "\n%s\n\n%s\n", header(calendar),
		renderCalendar(calendar.Weeks, a.width, detectColor(a.getenv, a.terminal)))

	if eventsErr != nil {
		return a.fail(fmt.Errorf("could not fetch recent activity: %w", eventsErr))
	}
	fmt.Fprintf(a.stdout, "%s\n", renderActivity(events, a.now(), limit, a.width))
	return 0
}

func (a app) fail(err error) int {
	fmt.Fprintf(a.stderr, "gitcon: %v\n", err)
	return 1
}

func header(c Calendar) string {
	who := "@" + c.Login
	if c.Name != "" {
		who = fmt.Sprintf("%s (@%s)", clean(c.Name), c.Login)
	}
	return fmt.Sprintf("%s · %d %s in the last year", who, c.Total, plural(c.Total, "contribution", "contributions"))
}

var loginPattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func parseArgs(args []string) (login string, limit int, err error) {
	flags := flag.NewFlagSet("gitcon", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.IntVar(&limit, "n", 10, "")

	var names []string
	for {
		if err := flags.Parse(args); err != nil {
			return "", 0, fmt.Errorf("invalid options: %w", err)
		}
		if flags.NArg() == 0 {
			break
		}
		names = append(names, flags.Arg(0))
		args = flags.Args()[1:]
	}

	if len(names) != 1 {
		return "", 0, errors.New("specify exactly one user")
	}
	login = strings.TrimPrefix(names[0], "@")
	if !loginPattern.MatchString(login) {
		return "", 0, fmt.Errorf("%q does not look like a GitHub username", names[0])
	}
	if limit < 1 {
		return "", 0, errors.New("-n must be greater than zero")
	}
	return login, limit, nil
}

func detectColor(getenv func(string) string, terminal bool) colorMode {
	if !terminal || getenv("NO_COLOR") != "" || getenv("TERM") == "dumb" {
		return colorNone
	}
	if t := getenv("COLORTERM"); t == "truecolor" || t == "24bit" {
		return colorTrue
	}
	return color256
}
