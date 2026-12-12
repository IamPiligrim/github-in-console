package main

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type Event struct {
	Type      string    `json:"type"`
	CreatedAt time.Time `json:"created_at"`
	Repo      struct {
		Name string `json:"name"`
	} `json:"repo"`
	Payload struct {
		Action  string `json:"action"`
		Ref     string `json:"ref"`
		RefType string `json:"ref_type"`
		Number  int    `json:"number"`
		Issue   struct {
			Number      int       `json:"number"`
			Title       string    `json:"title"`
			PullRequest *struct{} `json:"pull_request"`
		} `json:"issue"`
		PullRequest struct {
			Number int `json:"number"`
		} `json:"pull_request"`
		Forkee struct {
			FullName string `json:"full_name"`
		} `json:"forkee"`
		Release struct {
			TagName string `json:"tag_name"`
		} `json:"release"`
	} `json:"payload"`
}

func describe(e Event, lang language) string {
	return clean(summary(e, lang))
}

func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
}

func summary(e Event, lang language) string {
	repo, p := e.Repo.Name, e.Payload
	switch e.Type {
	case "PushEvent":
		return fmt.Sprintf(lang.pick("pushed to %s (%s)", "пуш в %s (%s)"), repo, strings.TrimPrefix(p.Ref, "refs/heads/"))
	case "CreateEvent":
		switch p.RefType {
		case "repository":
			return lang.pick("created repository ", "создан репозиторий ") + repo
		case "tag":
			return fmt.Sprintf(lang.pick("created tag %s in %s", "создан тег %s в %s"), p.Ref, repo)
		}
		return fmt.Sprintf(lang.pick("created branch %s in %s", "создана ветка %s в %s"), p.Ref, repo)
	case "DeleteEvent":
		if p.RefType == "tag" {
			return fmt.Sprintf(lang.pick("deleted tag %s in %s", "удалён тег %s в %s"), p.Ref, repo)
		}
		return fmt.Sprintf(lang.pick("deleted branch %s in %s", "удалена ветка %s в %s"), p.Ref, repo)
	case "PullRequestEvent":
		return fmt.Sprintf(lang.pick("%s PR #%d in %s", "%s PR #%d в %s"), actionName(p.Action, lang), p.Number, repo)
	case "PullRequestReviewEvent":
		return fmt.Sprintf(lang.pick("reviewed PR #%d in %s", "ревью PR #%d в %s"), p.PullRequest.Number, repo)
	case "PullRequestReviewCommentEvent":
		return fmt.Sprintf(lang.pick("commented on PR #%d diff in %s", "комментарий к диффу PR #%d в %s"), p.PullRequest.Number, repo)
	case "IssuesEvent":
		return fmt.Sprintf(lang.pick("%s issue #%d in %s: %s", "%s issue #%d в %s: %s"), actionName(p.Action, lang), p.Issue.Number, repo, p.Issue.Title)
	case "IssueCommentEvent":
		kind := "issue"
		if p.Issue.PullRequest != nil {
			kind = "PR"
		}
		return fmt.Sprintf(lang.pick("commented on %s #%d in %s: %s", "комментарий к %s #%d в %s: %s"), kind, p.Issue.Number, repo, p.Issue.Title)
	case "CommitCommentEvent":
		return lang.pick("commented on a commit in ", "комментарий к коммиту в ") + repo
	case "WatchEvent":
		return lang.pick("starred ", "звезда репозиторию ") + repo
	case "ForkEvent":
		return fmt.Sprintf(lang.pick("forked %s → %s", "форк %s → %s"), repo, p.Forkee.FullName)
	case "ReleaseEvent":
		return fmt.Sprintf(lang.pick("released %s in %s", "выпущен релиз %s в %s"), p.Release.TagName, repo)
	case "PublicEvent":
		return fmt.Sprintf(lang.pick("made %s public", "репозиторий %s стал публичным"), repo)
	case "MemberEvent":
		return lang.pick("added a collaborator to ", "добавлен соавтор в ") + repo
	case "GollumEvent":
		return lang.pick("edited the wiki in ", "изменена вики в ") + repo
	}
	return e.Type + lang.pick(" in ", " в ") + repo
}

func actionName(action string, lang language) string {
	switch action {
	case "opened":
		return lang.pick(action, "открыт")
	case "closed":
		return lang.pick(action, "закрыт")
	case "reopened":
		return lang.pick(action, "переоткрыт")
	case "merged":
		return lang.pick(action, "влит")
	}
	return lang.pick("updated", "обновлён")
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func ago(t, now time.Time, lang language) string {
	format := func(n int, unit, one, few, many string) string {
		if lang == russian {
			return fmt.Sprintf("%d %s назад", n, pluralRu(n, one, few, many))
		}
		return fmt.Sprintf("%d %s ago", n, plural(n, unit, unit+"s"))
	}
	switch d := now.Sub(t); {
	case d < time.Minute:
		return lang.pick("just now", "только что")
	case d < time.Hour:
		return format(int(d/time.Minute), "minute", "минуту", "минуты", "минут")
	case d < 24*time.Hour:
		return format(int(d/time.Hour), "hour", "час", "часа", "часов")
	default:
		return format(int(d/(24*time.Hour)), "day", "день", "дня", "дней")
	}
}

func renderActivity(events []Event, now time.Time, limit, width int, lang language) string {
	type entry struct {
		when, what string
		count      int
	}
	events = slices.Clone(events)
	slices.SortStableFunc(events, func(a, b Event) int { return b.CreatedAt.Compare(a.CreatedAt) })

	var entries []entry
	for _, e := range events {
		what := describe(e, lang)
		if n := len(entries); n > 0 && entries[n-1].what == what {
			entries[n-1].count++
			continue
		}
		if len(entries) == limit {
			break
		}
		entries = append(entries, entry{ago(e.CreatedAt, now, lang), what, 1})
	}

	var b strings.Builder
	b.WriteString(lang.pick("Recent activity\n", "Последние действия\n"))
	if len(entries) == 0 {
		b.WriteString(lang.pick("  No recent activity.\n", "  Недавних действий нет.\n"))
		return b.String()
	}

	column := 0
	for _, e := range entries {
		column = max(column, utf8.RuneCountInString(e.when))
	}
	for _, e := range entries {
		prefix := fmt.Sprintf("  %-*s   ", column, e.when)
		suffix := ""
		if e.count > 1 {
			suffix = fmt.Sprintf(" ×%d", e.count)
		}
		what := e.what
		if width > 0 {
			what = truncate(what, width-utf8.RuneCountInString(prefix+suffix))
		}
		b.WriteString(prefix + what + suffix + "\n")
	}
	return b.String()
}

func truncate(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:max(n-1, 0)]) + "…"
}
