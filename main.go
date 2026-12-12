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

const usageEn = `Usage: gitcon <user> [-n count] [-en | -ru]

Shows a GitHub user's contribution calendar and recent activity.

  -n count   how many recent actions to show (default 10)
  -en        output in English (default)
  -ru        output in Russian
  -h         show this help

The token is read from GH_TOKEN, GITHUB_TOKEN or gh auth login.
`

const usageRu = `Использование: gitcon <пользователь> [-n число] [-en | -ru]

Показывает календарь вкладов и последние действия пользователя GitHub.

  -n число   сколько последних действий показать (по умолчанию 10)
  -en        вывод на английском (по умолчанию)
  -ru        вывод на русском
  -h         показать эту справку

Токен берётся из GH_TOKEN, GITHUB_TOKEN или gh auth login.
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
	lang, args := takeLanguage(args)
	usage := lang.pick(usageEn, usageRu)

	login, limit, err := parseArgs(args, lang)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprint(a.stdout, usage)
		return 0
	}
	if err != nil {
		fmt.Fprintf(a.stderr, "gitcon: %v\n\n%s", err, usage)
		return 2
	}

	token, err := findToken(a.getenv, a.ghToken, lang)
	if err != nil {
		return a.fail(err)
	}
	client := &Client{BaseURL: a.apiURL, Token: token, HTTP: &http.Client{Timeout: 15 * time.Second}, Lang: lang}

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
		return a.fail(fmt.Errorf(lang.pick("user %s not found (organizations are not supported)",
			"пользователь %s не найден (организации не поддерживаются)"), login))
	}
	if calendarErr != nil {
		return a.fail(calendarErr)
	}
	fmt.Fprintf(a.stdout, "\n%s\n\n%s\n", header(calendar, lang),
		renderCalendar(calendar.Weeks, a.width, detectColor(a.getenv, a.terminal), lang))

	if errors.Is(eventsErr, ErrUserNotFound) {
		eventsErr = errors.New(lang.pick("user not found", "пользователь не найден"))
	}
	if eventsErr != nil {
		return a.fail(fmt.Errorf(lang.pick("could not fetch recent activity: %w",
			"не удалось получить последние действия: %w"), eventsErr))
	}
	fmt.Fprintf(a.stdout, "%s\n", renderActivity(events, a.now(), limit, a.width, lang))
	return 0
}

func (a app) fail(err error) int {
	fmt.Fprintf(a.stderr, "gitcon: %v\n", err)
	return 1
}

func header(c Calendar, lang language) string {
	who := "@" + c.Login
	if c.Name != "" {
		who = fmt.Sprintf("%s (@%s)", clean(c.Name), c.Login)
	}
	noun := plural(c.Total, "contribution", "contributions")
	if lang == russian {
		noun = pluralRu(c.Total, "вклад", "вклада", "вкладов")
	}
	return fmt.Sprintf(lang.pick("%s · %d %s in the last year", "%s · %d %s за последний год"), who, c.Total, noun)
}

var loginPattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func parseArgs(args []string, lang language) (login string, limit int, err error) {
	flags := flag.NewFlagSet("gitcon", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.IntVar(&limit, "n", 10, "")

	var names []string
	for {
		if err := flags.Parse(args); err != nil {
			return "", 0, fmt.Errorf(lang.pick("invalid options: %w", "неверные параметры: %w"), err)
		}
		if flags.NArg() == 0 {
			break
		}
		names = append(names, flags.Arg(0))
		args = flags.Args()[1:]
	}

	if len(names) != 1 {
		return "", 0, errors.New(lang.pick("specify exactly one user", "укажите ровно одного пользователя"))
	}
	login = strings.TrimPrefix(names[0], "@")
	if !loginPattern.MatchString(login) {
		return "", 0, fmt.Errorf(lang.pick("%q does not look like a GitHub username",
			"%q не похоже на имя пользователя GitHub"), names[0])
	}
	if limit < 1 {
		return "", 0, errors.New(lang.pick("-n must be greater than zero", "-n должно быть больше нуля"))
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
