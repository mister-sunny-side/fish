package store

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

var testNow = time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)

func fixedClock() time.Time { return testNow }

func TestRankPrefersNewerStoriesAtEqualPoints(t *testing.T) {
	older := Story{Points: 10, CreatedAt: testNow.Add(-10 * time.Hour)}
	newer := Story{Points: 10, CreatedAt: testNow.Add(-1 * time.Hour)}

	if Rank(newer, testNow) <= Rank(older, testNow) {
		t.Fatalf("newer story should outrank older one at equal points")
	}
}

func TestRankIsZeroForASinglePoint(t *testing.T) {
	s := Story{Points: 1, CreatedAt: testNow}
	if got := Rank(s, testNow); got != 0 {
		t.Fatalf("Rank = %v, want 0", got)
	}
}

func TestTopStoriesOrdersByRank(t *testing.T) {
	m := NewMemory(fixedClock)
	m.Seed()

	stories, err := m.TopStories(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(stories) != len(seedStories) {
		t.Fatalf("got %d stories, want %d", len(stories), len(seedStories))
	}
	for i := 1; i < len(stories); i++ {
		prev, cur := Rank(stories[i-1], testNow), Rank(stories[i], testNow)
		if prev < cur {
			t.Fatalf("stories out of order at %d: rank %v before %v", i, prev, cur)
		}
	}
}

func TestNewStoriesOrdersNewestFirstAndHonoursLimit(t *testing.T) {
	m := NewMemory(fixedClock)
	m.Seed()

	stories, err := m.NewStories(context.Background(), 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(stories) != 3 {
		t.Fatalf("got %d stories, want 3", len(stories))
	}
	for i := 1; i < len(stories); i++ {
		if stories[i-1].CreatedAt.Before(stories[i].CreatedAt) {
			t.Fatalf("stories not newest-first at %d", i)
		}
	}
}

func TestCreateStoryStartsWithOnePoint(t *testing.T) {
	m := NewMemory(fixedClock)

	in := NewStory{Title: "Hello", URL: "https://example.com"}.Normalize()
	created, err := m.CreateStory(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	if created.Points != 1 || created.By != DefaultBy || !created.CreatedAt.Equal(testNow) {
		t.Fatalf("unexpected story: %+v", created)
	}

	got, err := m.Story(context.Background(), created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got != created {
		t.Fatalf("Story() = %+v, want %+v", got, created)
	}
}

func TestUpvote(t *testing.T) {
	m := NewMemory(fixedClock)
	s, _ := m.CreateStory(context.Background(), NewStory{Title: "Hello", Text: "hi"}.Normalize())

	got, err := m.Upvote(context.Background(), s.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Points != 2 {
		t.Fatalf("Points = %d, want 2", got.Points)
	}
}

func TestCreateCommentUpdatesCount(t *testing.T) {
	m := NewMemory(fixedClock)
	s, _ := m.CreateStory(context.Background(), NewStory{Title: "Hello", Text: "hi"}.Normalize())

	c, updated, err := m.CreateComment(context.Background(), s.ID, NewComment{Text: "First"}.Normalize())
	if err != nil {
		t.Fatal(err)
	}
	if updated.CommentCount != 1 || c.StoryID != s.ID || c.By != DefaultBy {
		t.Fatalf("unexpected result: comment %+v, story %+v", c, updated)
	}

	comments, err := m.Comments(context.Background(), s.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(comments) != 1 || comments[0] != c {
		t.Fatalf("Comments() = %+v, want [%+v]", comments, c)
	}
}

func TestMissingStoryReturnsErrNotFound(t *testing.T) {
	m := NewMemory(fixedClock)
	ctx := context.Background()

	if _, err := m.Story(ctx, 99); !errors.Is(err, ErrNotFound) {
		t.Errorf("Story: err = %v, want ErrNotFound", err)
	}
	if _, err := m.Upvote(ctx, 99); !errors.Is(err, ErrNotFound) {
		t.Errorf("Upvote: err = %v, want ErrNotFound", err)
	}
	if _, err := m.Comments(ctx, 99); !errors.Is(err, ErrNotFound) {
		t.Errorf("Comments: err = %v, want ErrNotFound", err)
	}
	if _, _, err := m.CreateComment(ctx, 99, NewComment{Text: "x"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("CreateComment: err = %v, want ErrNotFound", err)
	}
}

func TestNewStoryValidate(t *testing.T) {
	tests := []struct {
		name      string
		in        NewStory
		wantField string // empty means valid
	}{
		{"link post", NewStory{Title: "Go", URL: "https://go.dev"}, ""},
		{"text post", NewStory{Title: "Ask", Text: "Why?"}, ""},
		{"padded input is trimmed", NewStory{Title: "  Go  ", URL: " https://go.dev ", By: " koi "}, ""},
		{"missing title", NewStory{URL: "https://go.dev"}, "title"},
		{"long title", NewStory{Title: strings.Repeat("a", MaxTitleLen+1), URL: "https://go.dev"}, "title"},
		{"neither url nor text", NewStory{Title: "Empty"}, "text"},
		{"relative url", NewStory{Title: "Bad", URL: "/local"}, "url"},
		{"javascript url", NewStory{Title: "Bad", URL: "javascript:alert(1)"}, "url"},
		{"no host", NewStory{Title: "Bad", URL: "https://"}, "url"},
		{"long name", NewStory{Title: "Go", URL: "https://go.dev", By: strings.Repeat("a", MaxByLen+1)}, "by"},
		{"name with markup", NewStory{Title: "Go", URL: "https://go.dev", By: "<b>koi</b>"}, "by"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errs := tt.in.Normalize().Validate()
			if tt.wantField == "" {
				if len(errs) != 0 {
					t.Fatalf("unexpected errors: %v", errs)
				}
				return
			}
			if _, ok := errs[tt.wantField]; !ok {
				t.Fatalf("errors = %v, want one for %q", errs, tt.wantField)
			}
		})
	}
}

func TestNewCommentValidate(t *testing.T) {
	if errs := (NewComment{Text: "  hello  "}).Normalize().Validate(); len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if errs := (NewComment{Text: "   "}).Normalize().Validate(); errs["text"] == "" {
		t.Fatalf("blank comment should be rejected, got %v", errs)
	}
	long := NewComment{Text: strings.Repeat("a", MaxTextLen+1)}
	if errs := long.Normalize().Validate(); errs["text"] == "" {
		t.Fatalf("overlong comment should be rejected, got %v", errs)
	}
}

func TestSeedStoriesAreValid(t *testing.T) {
	for _, s := range seedStories {
		in := NewStory{Title: s.title, URL: s.url, Text: s.text, By: s.by}.Normalize()
		if errs := in.Validate(); len(errs) != 0 {
			t.Errorf("seed story %q is invalid: %v", s.title, errs)
		}
		for _, c := range s.comments {
			if errs := (NewComment{By: c.by, Text: c.text}).Normalize().Validate(); len(errs) != 0 {
				t.Errorf("seed comment on %q is invalid: %v", s.title, errs)
			}
		}
	}
}
