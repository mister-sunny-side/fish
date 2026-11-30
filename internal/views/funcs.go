package views

import (
	"net/url"
	"strconv"
	"strings"
	"time"
)

// TimeAgo describes how long before now t happened, in the terse style of
// link aggregators: "just now", "5 minutes ago", "3 days ago".
func TimeAgo(t, now time.Time) string {
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return ago(int(d/time.Minute), "minute")
	case d < 24*time.Hour:
		return ago(int(d/time.Hour), "hour")
	case d < 30*24*time.Hour:
		return ago(int(d/(24*time.Hour)), "day")
	case d < 365*24*time.Hour:
		return ago(int(d/(30*24*time.Hour)), "month")
	default:
		return ago(int(d/(365*24*time.Hour)), "year")
	}
}

func ago(n int, unit string) string {
	return strconv.Itoa(n) + " " + Plural(n, unit) + " ago"
}

// Plural returns word, with an "s" appended unless n is exactly 1.
func Plural(n int, word string) string {
	if n == 1 {
		return word
	}
	return word + "s"
}

// Host returns the host of rawURL for display next to a story title, without
// a leading "www.". It returns "" when rawURL is empty or has no host.
func Host(rawURL string) string {
	if rawURL == "" {
		return ""
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(u.Hostname(), "www.")
}
