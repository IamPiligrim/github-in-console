package main

import (
	"strings"
	"testing"
	"time"
)

func makeWeeks(start string, levels ...[]int) [][]Day {
	date, err := time.Parse(time.DateOnly, start)
	if err != nil {
		panic(err)
	}
	var weeks [][]Day
	for w, week := range levels {
		var days []Day
		for d, level := range week {
			days = append(days, Day{Date: date.AddDate(0, 0, w*7+d), Weekday: d, Level: level})
		}
		weeks = append(weeks, days)
	}
	return weeks
}

func TestRenderCalendarPlacesDaysByWeekdayAndWeek(t *testing.T) {
	weeks := makeWeeks("2026-01-04",
		[]int{0, 1, 2, 3, 4, 0, 1},
		[]int{4, 3, 2}, // the current week isn't over yet
	)

	got := renderCalendar(weeks, 0, colorNone, english)

	want := strings.Join([]string{
		"    Jan",
		"    · █",
		"Mon ░ ▓",
		"    ▒ ▒",
		"Wed ▓",
		"    █",
		"Fri ·",
		"    ░",
		"",
		"    Less · ░ ▒ ▓ █ More",
		"",
	}, "\n")
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestRenderCalendarLabelsMonthsWithoutOverlap(t *testing.T) {
	one := []int{0}
	weeks := makeWeeks("2026-01-25", one, one, one, one, one, one, one)

	got, _, _ := strings.Cut(renderCalendar(weeks, 0, colorNone, english), "\n")

	if want := "      Feb     Mar"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestRenderCalendarKeepsLatestWeeksInNarrowTerminal(t *testing.T) {
	weeks := makeWeeks("2026-01-04", []int{0}, []int{1}, []int{2}, []int{3}, []int{4})

	lines := strings.Split(renderCalendar(weeks, 10, colorNone, english), "\n")

	if want := "    ▒ ▓ █"; lines[1] != want {
		t.Errorf("got %q, want %q", lines[1], want)
	}
}

func TestRenderCalendarColorModes(t *testing.T) {
	weeks := makeWeeks("2026-01-04", []int{4})

	if got := renderCalendar(weeks, 0, colorTrue, english); !strings.Contains(got, "\x1b[38;2;57;211;83m■\x1b[0m") {
		t.Errorf("truecolor: no bright green square:\n%q", got)
	}
	if got := renderCalendar(weeks, 0, color256, english); !strings.Contains(got, "\x1b[38;5;46m■\x1b[0m") {
		t.Errorf("256 colors: no bright green square:\n%q", got)
	}
	if got := renderCalendar(weeks, 0, colorNone, english); strings.Contains(got, "\x1b") {
		t.Errorf("no escape codes expected without color:\n%q", got)
	}
}

func TestRenderCalendarDropsMonthLabelThatWouldOverflow(t *testing.T) {
	one := []int{0}
	weeks := makeWeeks("2026-01-04", one, one, one, one, one)
	const width = 13

	got, _, _ := strings.Cut(renderCalendar(weeks, width, colorNone, english), "\n")

	if want := "    Jan"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
