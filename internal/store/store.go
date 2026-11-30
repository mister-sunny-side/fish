// Package store holds the domain types for Fish and the Store interface the
// HTTP layer depends on. The only implementation today is the in-memory one in
// memory.go; a database-backed store can be added without touching handlers.
package store

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// ErrNotFound is returned when a story does not exist.
var ErrNotFound = errors.New("store: not found")

// Limits on user-supplied fields, counted in characters.
const (
	MaxTitleLen = 80
	MaxURLLen   = 2048
	MaxTextLen  = 5000
	MaxByLen    = 15

	// DefaultBy is the author recorded when the form leaves the name blank.
	// There are no accounts yet, so names are free text.
	DefaultBy = "anon"
)

// Story is a submitted link or text post.
type Story struct {
	ID           int64
	Title        string
	URL          string // empty for text posts
	Text         string
	By           string
	Points       int
	CommentCount int
	CreatedAt    time.Time
}

// Path is the story's own page on Fish.
func (s Story) Path() string {
	return "/stories/" + strconv.FormatInt(s.ID, 10)
}

// Link is where the story title points: the submitted URL, or the story's own
// page for text posts.
func (s Story) Link() string {
	if s.URL != "" {
		return s.URL
	}
	return s.Path()
}

// Comment is a reply on a story. Comments are flat for now; threading is on
// the roadmap.
type Comment struct {
	ID        int64
	StoryID   int64
	By        string
	Text      string
	CreatedAt time.Time
}

// Store is everything the HTTP layer needs from persistence.
type Store interface {
	// TopStories returns stories ordered by rank (points decayed by age).
	TopStories(ctx context.Context, limit int) ([]Story, error)
	// NewStories returns stories ordered newest first.
	NewStories(ctx context.Context, limit int) ([]Story, error)
	// Story returns one story or ErrNotFound.
	Story(ctx context.Context, id int64) (Story, error)
	// CreateStory stores a story that has already been validated.
	CreateStory(ctx context.Context, in NewStory) (Story, error)
	// Upvote adds a point and returns the updated story, or ErrNotFound.
	Upvote(ctx context.Context, id int64) (Story, error)
	// Comments returns a story's comments, oldest first, or ErrNotFound.
	Comments(ctx context.Context, storyID int64) ([]Comment, error)
	// CreateComment stores a validated comment and returns it together with
	// the updated story, or ErrNotFound.
	CreateComment(ctx context.Context, storyID int64, in NewComment) (Comment, Story, error)
}

// Errors maps a form field name to a message for the person filling it in.
type Errors map[string]string

// NewStory is the input for submitting a story.
type NewStory struct {
	Title string
	URL   string
	Text  string
	By    string
}

// Normalize trims whitespace and applies defaults. Call it before Validate.
func (n NewStory) Normalize() NewStory {
	n.Title = strings.TrimSpace(n.Title)
	n.URL = strings.TrimSpace(n.URL)
	n.Text = strings.TrimSpace(n.Text)
	n.By = normalizeBy(n.By)
	return n
}

// Validate reports problems with a normalized NewStory. An empty result means
// the input is acceptable.
func (n NewStory) Validate() Errors {
	errs := Errors{}

	switch {
	case n.Title == "":
		errs["title"] = "Give the story a title."
	case utf8.RuneCountInString(n.Title) > MaxTitleLen:
		errs["title"] = "Keep the title to " + strconv.Itoa(MaxTitleLen) + " characters or fewer."
	}

	if n.URL != "" {
		if msg := validateURL(n.URL); msg != "" {
			errs["url"] = msg
		}
	}

	if n.URL == "" && n.Text == "" {
		errs["text"] = "Add a URL or some text."
	} else if utf8.RuneCountInString(n.Text) > MaxTextLen {
		errs["text"] = "Keep the text to " + strconv.Itoa(MaxTextLen) + " characters or fewer."
	}

	if msg := validateBy(n.By); msg != "" {
		errs["by"] = msg
	}
	return errs
}

// NewComment is the input for adding a comment.
type NewComment struct {
	By   string
	Text string
}

// Normalize trims whitespace and applies defaults. Call it before Validate.
func (n NewComment) Normalize() NewComment {
	n.Text = strings.TrimSpace(n.Text)
	n.By = normalizeBy(n.By)
	return n
}

// Validate reports problems with a normalized NewComment.
func (n NewComment) Validate() Errors {
	errs := Errors{}
	switch {
	case n.Text == "":
		errs["text"] = "Write a comment first."
	case utf8.RuneCountInString(n.Text) > MaxTextLen:
		errs["text"] = "Keep the comment to " + strconv.Itoa(MaxTextLen) + " characters or fewer."
	}
	if msg := validateBy(n.By); msg != "" {
		errs["by"] = msg
	}
	return errs
}

func normalizeBy(by string) string {
	by = strings.TrimSpace(by)
	if by == "" {
		return DefaultBy
	}
	return by
}

func validateBy(by string) string {
	if utf8.RuneCountInString(by) > MaxByLen {
		return "Keep the name to " + strconv.Itoa(MaxByLen) + " characters or fewer."
	}
	for _, r := range by {
		ok := r == '_' || r == '-' ||
			(r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
		if !ok {
			return "Use only letters, numbers, dashes and underscores in the name."
		}
	}
	return ""
}

func validateURL(raw string) string {
	if utf8.RuneCountInString(raw) > MaxURLLen {
		return "That URL is too long."
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "Enter a full URL starting with http:// or https://."
	}
	return ""
}
