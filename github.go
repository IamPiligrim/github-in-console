package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Calendar struct {
	Login string
	Name  string
	Total int
	Weeks [][]Day
}

type Client struct {
	BaseURL string
	Token   string
	HTTP    *http.Client
}

var ErrUserNotFound = errors.New("user not found")

const calendarQuery = `query($login: String!) {
  user(login: $login) {
    login
    name
    contributionsCollection {
      contributionCalendar {
        totalContributions
        weeks { contributionDays { date weekday contributionCount contributionLevel } }
      }
    }
  }
}`

var contributionLevels = map[string]int{
	"NONE":            0,
	"FIRST_QUARTILE":  1,
	"SECOND_QUARTILE": 2,
	"THIRD_QUARTILE":  3,
	"FOURTH_QUARTILE": 4,
}

func (c *Client) Calendar(ctx context.Context, login string) (Calendar, error) {
	request, err := json.Marshal(map[string]any{
		"query":     calendarQuery,
		"variables": map[string]string{"login": login},
	})
	if err != nil {
		return Calendar{}, err
	}

	var response struct {
		Data struct {
			User *struct {
				Login                   string
				Name                    string
				ContributionsCollection struct {
					ContributionCalendar struct {
						TotalContributions int
						Weeks              []struct {
							ContributionDays []struct {
								Date              string
								Weekday           int
								ContributionCount int
								ContributionLevel string
							}
						}
					}
				}
			}
		}
		Errors []struct{ Type, Message string }
	}
	if err := c.do(ctx, http.MethodPost, "/graphql", bytes.NewReader(request), &response); err != nil {
		return Calendar{}, err
	}

	user := response.Data.User
	if user == nil {
		if len(response.Errors) > 0 && response.Errors[0].Type != "NOT_FOUND" {
			return Calendar{}, fmt.Errorf("GitHub: %s", response.Errors[0].Message)
		}
		return Calendar{}, ErrUserNotFound
	}

	source := user.ContributionsCollection.ContributionCalendar
	calendar := Calendar{Login: user.Login, Name: user.Name, Total: source.TotalContributions}
	for _, week := range source.Weeks {
		var days []Day
		for _, day := range week.ContributionDays {
			date, err := time.Parse(time.DateOnly, day.Date)
			if err != nil {
				return Calendar{}, fmt.Errorf("could not parse date from GitHub response: %w", err)
			}
			days = append(days, Day{
				Date:    date,
				Weekday: day.Weekday,
				Count:   day.ContributionCount,
				Level:   contributionLevels[day.ContributionLevel],
			})
		}
		calendar.Weeks = append(calendar.Weeks, days)
	}
	return calendar, nil
}

func (c *Client) Events(ctx context.Context, login string) ([]Event, error) {
	var events []Event
	err := c.do(ctx, http.MethodGet, "/users/"+url.PathEscape(login)+"/events?per_page=100", nil, &events)
	return events, err
}

func (c *Client) do(ctx context.Context, method, path string, body io.Reader, out any) error {
	request, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, body)
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+c.Token)
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("User-Agent", "gitcon")

	response, err := c.HTTP.Do(request)
	if err != nil {
		return fmt.Errorf("could not reach GitHub: %w", err)
	}
	defer response.Body.Close()

	switch status := response.StatusCode; {
	case status == http.StatusOK:
		if err := json.NewDecoder(response.Body).Decode(out); err != nil {
			return fmt.Errorf("could not parse GitHub response: %w", err)
		}
		return nil
	case status == http.StatusUnauthorized:
		return errors.New("GitHub rejected the token: sign in again with gh auth login")
	case status == http.StatusTooManyRequests,
		status == http.StatusForbidden && response.Header.Get("X-RateLimit-Remaining") == "0":
		return errors.New("GitHub rate limit exceeded, try again later")
	case status == http.StatusNotFound:
		return ErrUserNotFound
	}
	return fmt.Errorf("GitHub responded: %s", response.Status)
}

func findToken(getenv func(string) string, ghToken func() (string, error)) (string, error) {
	for _, name := range []string{"GH_TOKEN", "GITHUB_TOKEN"} {
		if token := strings.TrimSpace(getenv(name)); token != "" {
			return token, nil
		}
	}
	if output, err := ghToken(); err == nil {
		if token := strings.TrimSpace(output); token != "" {
			return token, nil
		}
	}
	return "", errors.New("a GitHub token is required: run gh auth login or set the GITHUB_TOKEN variable")
}
