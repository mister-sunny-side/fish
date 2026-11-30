package store

import (
	"context"
	"math"
	"sort"
	"sync"
	"time"
)

// Memory is an in-memory Store. Data is lost when the process exits, which is
// fine for a scaffold: it keeps the server dependency-free and the tests fast.
type Memory struct {
	mu       sync.RWMutex
	now      func() time.Time
	nextID   int64
	stories  map[int64]*Story
	comments map[int64][]Comment // keyed by story ID, oldest first
}

var _ Store = (*Memory)(nil)

// NewMemory returns an empty store. now supplies the clock; pass nil to use
// time.Now. Tests pass a fixed clock so ranking is deterministic.
func NewMemory(now func() time.Time) *Memory {
	if now == nil {
		now = time.Now
	}
	return &Memory{
		now:      now,
		stories:  make(map[int64]*Story),
		comments: make(map[int64][]Comment),
	}
}

// TopStories implements Store.
func (m *Memory) TopStories(_ context.Context, limit int) ([]Story, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	now := m.now()
	out := m.snapshot()
	sort.SliceStable(out, func(i, j int) bool {
		ri, rj := Rank(out[i], now), Rank(out[j], now)
		if ri != rj {
			return ri > rj
		}
		return out[i].ID > out[j].ID
	})
	return clip(out, limit), nil
}

// NewStories implements Store.
func (m *Memory) NewStories(_ context.Context, limit int) ([]Story, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	out := m.snapshot()
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.After(out[j].CreatedAt)
		}
		return out[i].ID > out[j].ID
	})
	return clip(out, limit), nil
}

// Story implements Store.
func (m *Memory) Story(_ context.Context, id int64) (Story, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	s, ok := m.stories[id]
	if !ok {
		return Story{}, ErrNotFound
	}
	return *s, nil
}

// CreateStory implements Store. New stories start with one point, as on
// Hacker News, where submitting counts as the author's own upvote.
func (m *Memory) CreateStory(_ context.Context, in NewStory) (Story, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.nextID++
	s := &Story{
		ID:        m.nextID,
		Title:     in.Title,
		URL:       in.URL,
		Text:      in.Text,
		By:        in.By,
		Points:    1,
		CreatedAt: m.now(),
	}
	m.stories[s.ID] = s
	return *s, nil
}

// Upvote implements Store.
func (m *Memory) Upvote(_ context.Context, id int64) (Story, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	s, ok := m.stories[id]
	if !ok {
		return Story{}, ErrNotFound
	}
	s.Points++
	return *s, nil
}

// Comments implements Store.
func (m *Memory) Comments(_ context.Context, storyID int64) ([]Comment, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if _, ok := m.stories[storyID]; !ok {
		return nil, ErrNotFound
	}
	out := make([]Comment, len(m.comments[storyID]))
	copy(out, m.comments[storyID])
	return out, nil
}

// CreateComment implements Store.
func (m *Memory) CreateComment(_ context.Context, storyID int64, in NewComment) (Comment, Story, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	s, ok := m.stories[storyID]
	if !ok {
		return Comment{}, Story{}, ErrNotFound
	}
	m.nextID++
	c := Comment{
		ID:        m.nextID,
		StoryID:   storyID,
		By:        in.By,
		Text:      in.Text,
		CreatedAt: m.now(),
	}
	m.comments[storyID] = append(m.comments[storyID], c)
	s.CommentCount = len(m.comments[storyID])
	return c, *s, nil
}

// snapshot copies every story. Callers must hold the lock.
func (m *Memory) snapshot() []Story {
	out := make([]Story, 0, len(m.stories))
	for _, s := range m.stories {
		out = append(out, *s)
	}
	return out
}

func clip(stories []Story, limit int) []Story {
	if limit > 0 && len(stories) > limit {
		return stories[:limit]
	}
	return stories
}

// Rank scores a story for the front page with the classic Hacker News
// formula: (points - 1) / (age in hours + 2)^1.8. Newer stories with the same
// points rank higher, and every story sinks as it ages.
func Rank(s Story, now time.Time) float64 {
	hours := now.Sub(s.CreatedAt).Hours()
	if hours < 0 {
		hours = 0
	}
	return float64(s.Points-1) / math.Pow(hours+2, 1.8)
}
