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

func describe(e Event) string {
	return clean(summary(e))
}

func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
}

func summary(e Event) string {
	repo, p := e.Repo.Name, e.Payload
	switch e.Type {
	case "PushEvent":
		return fmt.Sprintf("pushed to %s (%s)", repo, strings.TrimPrefix(p.Ref, "refs/heads/"))
	case "CreateEvent":
		switch p.RefType {
		case "repository":
			return "created repository " + repo
		case "tag":
			return fmt.Sprintf("created tag %s in %s", p.Ref, repo)
		}
		return fmt.Sprintf("created branch %s in %s", p.Ref, repo)
	case "DeleteEvent":
		if p.RefType == "tag" {
			return fmt.Sprintf("deleted tag %s in %s", p.Ref, repo)
		}
		return fmt.Sprintf("deleted branch %s in %s", p.Ref, repo)
	case "PullRequestEvent":
		return fmt.Sprintf("%s PR #%d in %s", actionName(p.Action), p.Number, repo)
	case "PullRequestReviewEvent":
		return fmt.Sprintf("reviewed PR #%d in %s", p.PullRequest.Number, repo)
	case "PullRequestReviewCommentEvent":
		return fmt.Sprintf("commented on PR #%d diff in %s", p.PullRequest.Number, repo)
	case "IssuesEvent":
		return fmt.Sprintf("%s issue #%d in %s: %s", actionName(p.Action), p.Issue.Number, repo, p.Issue.Title)
	case "IssueCommentEvent":
		kind := "issue"
		if p.Issue.PullRequest != nil {
			kind = "PR"
		}
		return fmt.Sprintf("commented on %s #%d in %s: %s", kind, p.Issue.Number, repo, p.Issue.Title)
	case "CommitCommentEvent":
		return "commented on a commit in " + repo
	case "WatchEvent":
		return "starred " + repo
	case "ForkEvent":
		return fmt.Sprintf("forked %s → %s", repo, p.Forkee.FullName)
	case "ReleaseEvent":
		return fmt.Sprintf("released %s in %s", p.Release.TagName, repo)
	case "PublicEvent":
		return fmt.Sprintf("made %s public", repo)
	case "MemberEvent":
		return "added a collaborator to " + repo
	case "GollumEvent":
		return "edited the wiki in " + repo
	}
	return e.Type + " in " + repo
}

func actionName(action string) string {
	switch action {
	case "opened", "closed", "reopened", "merged":
		return action
	}
	return "updated"
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func ago(t, now time.Time) string {
	format := func(n int, unit string) string {
		return fmt.Sprintf("%d %s ago", n, plural(n, unit, unit+"s"))
	}
	switch d := now.Sub(t); {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return format(int(d/time.Minute), "minute")
	case d < 24*time.Hour:
		return format(int(d/time.Hour), "hour")
	default:
		return format(int(d/(24*time.Hour)), "day")
	}
}

func renderActivity(events []Event, now time.Time, limit, width int) string {
	type entry struct {
		when, what string
		count      int
	}
	events = slices.Clone(events)
	slices.SortStableFunc(events, func(a, b Event) int { return b.CreatedAt.Compare(a.CreatedAt) })

	var entries []entry
	for _, e := range events {
		what := describe(e)
		if n := len(entries); n > 0 && entries[n-1].what == what {
			entries[n-1].count++
			continue
		}
		if len(entries) == limit {
			break
		}
		entries = append(entries, entry{ago(e.CreatedAt, now), what, 1})
	}

	var b strings.Builder
	b.WriteString("Recent activity\n")
	if len(entries) == 0 {
		b.WriteString("  No recent activity.\n")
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
