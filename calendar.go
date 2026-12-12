package main

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
)

type Day struct {
	Date    time.Time
	Weekday int
	Level   int
}

type colorMode int

const (
	colorNone colorMode = iota
	color256
	colorTrue
)

const labelWidth = 4

var (
	monthNames = [...][12]string{
		english: {"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"},
		russian: {"янв", "фев", "мар", "апр", "май", "июн", "июл", "авг", "сен", "окт", "ноя", "дек"},
	}
	weekdayLabels = [...][7]string{
		english: {1: "Mon", 3: "Wed", 5: "Fri"},
		russian: {1: "Пн", 3: "Ср", 5: "Пт"},
	}

	plainCells   = [5]string{"·", "░", "▒", "▓", "█"}
	rgbCells     = [5]string{"48;54;61", "14;68;41", "0;109;50", "38;166;65", "57;211;83"}
	indexedCells = [5]int{237, 22, 28, 34, 46}
)

func cell(level int, mode colorMode) string {
	level = max(0, min(level, 4))
	switch mode {
	case colorTrue:
		return "\x1b[38;2;" + rgbCells[level] + "m■\x1b[0m"
	case color256:
		return fmt.Sprintf("\x1b[38;5;%dm■\x1b[0m", indexedCells[level])
	default:
		return plainCells[level]
	}
}

func renderCalendar(weeks [][]Day, width int, mode colorMode, lang language) string {
	room := math.MaxInt
	if width > 0 {
		room = width - labelWidth
		fit := max(1, (room+1)/2)
		if len(weeks) > fit {
			weeks = weeks[len(weeks)-fit:]
		}
	}

	var b strings.Builder
	b.WriteString(strings.Repeat(" ", labelWidth) + monthRow(weeks, room, lang) + "\n")

	for weekday := range 7 {
		var line strings.Builder
		fmt.Fprintf(&line, "%-*s", labelWidth, weekdayLabels[lang][weekday])
		for _, week := range weeks {
			line.WriteString(weekdayMark(week, weekday, mode) + " ")
		}
		b.WriteString(strings.TrimRight(line.String(), " ") + "\n")
	}

	b.WriteString("\n" + strings.Repeat(" ", labelWidth) + lang.pick("Less", "Меньше"))
	for level := range 5 {
		b.WriteString(" " + cell(level, mode))
	}
	b.WriteString(lang.pick(" More\n", " Больше\n"))

	return b.String()
}

func weekdayMark(week []Day, weekday int, mode colorMode) string {
	i := slices.IndexFunc(week, func(d Day) bool { return d.Weekday == weekday })
	if i < 0 {
		return " "
	}
	return cell(week[i].Level, mode)
}

func monthRow(weeks [][]Day, room int, lang language) string {
	var starts []int
	var previous time.Month
	for i, week := range weeks {
		if len(week) > 0 && week[0].Date.Month() != previous {
			previous = week[0].Date.Month()
			starts = append(starts, i)
		}
	}
	if len(starts) > 1 && starts[1]-starts[0] < 2 {
		starts = starts[1:]
	}

	var row []rune
	for _, i := range starts {
		name := []rune(monthNames[lang][weeks[i][0].Date.Month()-1])
		if i*2+len(name) > room {
			break
		}
		for len(row) < i*2 {
			row = append(row, ' ')
		}
		row = append(row, name...)
	}
	return string(row)
}
