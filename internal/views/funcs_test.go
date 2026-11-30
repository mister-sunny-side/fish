package views

import (
	"testing"
	"time"
)

func TestTimeAgo(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		ago  time.Duration
		want string
	}{
		{0, "just now"},
		{59 * time.Second, "just now"},
		{time.Minute, "1 minute ago"},
		{45 * time.Minute, "45 minutes ago"},
		{time.Hour, "1 hour ago"},
		{23 * time.Hour, "23 hours ago"},
		{24 * time.Hour, "1 day ago"},
		{29 * 24 * time.Hour, "29 days ago"},
		{45 * 24 * time.Hour, "1 month ago"},
		{400 * 24 * time.Hour, "1 year ago"},
		{-5 * time.Minute, "just now"}, // clock skew: never "in the future"
	}
	for _, tt := range tests {
		if got := TimeAgo(now.Add(-tt.ago), now); got != tt.want {
			t.Errorf("TimeAgo(%v ago) = %q, want %q", tt.ago, got, tt.want)
		}
	}
}

func TestHost(t *testing.T) {
	tests := map[string]string{
		"":                               "",
		"https://www.example.com/a/b":    "example.com",
		"https://go.dev/blog/routing":    "go.dev",
		"http://localhost:8080/x":        "localhost",
		"https://sub.example.co.uk/?q=1": "sub.example.co.uk",
		"/relative/path":                 "",
		"://bad":                         "",
	}
	for in, want := range tests {
		if got := Host(in); got != want {
			t.Errorf("Host(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPlural(t *testing.T) {
	tests := []struct {
		n    int
		want string
	}{{0, "points"}, {1, "point"}, {2, "points"}}
	for _, tt := range tests {
		if got := Plural(tt.n, "point"); got != tt.want {
			t.Errorf("Plural(%d) = %q, want %q", tt.n, got, tt.want)
		}
	}
}

func TestDevModeRendersFromDisk(t *testing.T) {
	// Tests run in the package directory, so "." is this package's source.
	r, err := New(Options{Dev: true, Dir: "."})
	if err != nil {
		t.Fatalf("New in dev mode: %v", err)
	}
	if r.set != nil {
		t.Error("dev mode should not cache parsed templates")
	}
	if _, err := r.templates(); err != nil {
		t.Errorf("templates(): %v", err)
	}
}
