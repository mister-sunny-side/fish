package store

import "time"

type seedStory struct {
	title, url, text, by string
	points               int
	age                  time.Duration
	comments             []seedComment
}

type seedComment struct {
	by, text string
	age      time.Duration
}

// seedStories is demo content so a fresh server has something to show.
var seedStories = []seedStory{
	{
		title:  "Show Fish: a Hacker News clone in Go, Turbo and Hotwire Native",
		url:    "https://github.com/sunny-side-tech/fish",
		by:     "koi",
		points: 42,
		age:    3 * time.Hour,
		comments: []seedComment{
			{by: "trout", age: 150 * time.Minute, text: "Server-rendered HTML all the way down. How does the upvote update without a page load?"},
			{by: "koi", age: 140 * time.Minute, text: "The form posts as usual and the server answers with a Turbo Stream that replaces just the score. Without JavaScript the same form falls back to a redirect."},
			{by: "pike", age: 45 * time.Minute, text: "Nice that the iOS app is only a shell. Most changes ship by deploying the server."},
		},
	},
	{
		title:  "Hotwire Native: a web-first framework for building native mobile apps",
		url:    "https://native.hotwired.dev/",
		by:     "marlin",
		points: 31,
		age:    5 * time.Hour,
	},
	{
		title:  "Ask Fish: what should the native shell do that a web view can't?",
		text:   "Native tabs and modal sheets are in. Bridge components, push notifications and offline reading are the obvious next steps.\n\nWhat would you build first?",
		by:     "koi",
		points: 15,
		age:    2 * time.Hour,
		comments: []seedComment{
			{by: "minnow", age: 90 * time.Minute, text: "A native submit button in the navigation bar, driven by a bridge component."},
			{by: "gopher", age: 30 * time.Minute, text: "Live comment updates over server-sent events. Turbo Streams already speak that."},
		},
	},
	{
		title:  "Routing Enhancements for Go 1.22",
		url:    "https://go.dev/blog/routing-enhancements",
		by:     "gopher",
		points: 27,
		age:    12 * time.Hour,
	},
	{
		title:  "Come Alive with Turbo Streams",
		url:    "https://turbo.hotwired.dev/handbook/streams",
		by:     "trout",
		points: 18,
		age:    8 * time.Hour,
	},
	{
		title:  "Announcing Hotwire Native",
		url:    "https://dev.37signals.com/announcing-hotwire-native/",
		by:     "marlin",
		points: 22,
		age:    30 * time.Hour,
	},
	{
		title:  "html/template: HTML output that is safe against code injection",
		url:    "https://pkg.go.dev/html/template",
		by:     "minnow",
		points: 12,
		age:    20 * time.Hour,
	},
	{
		title:  "XcodeGen: generate your Xcode project from a spec file",
		url:    "https://github.com/yonaskolb/XcodeGen",
		by:     "pike",
		points: 9,
		age:    26 * time.Hour,
	},
}

// Seed fills an empty store with demo stories and comments, timestamped
// relative to the store's clock.
func (m *Memory) Seed() {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := m.now()
	for _, in := range seedStories {
		m.nextID++
		s := &Story{
			ID:        m.nextID,
			Title:     in.title,
			URL:       in.url,
			Text:      in.text,
			By:        in.by,
			Points:    in.points,
			CreatedAt: now.Add(-in.age),
		}
		m.stories[s.ID] = s

		for _, c := range in.comments {
			m.nextID++
			m.comments[s.ID] = append(m.comments[s.ID], Comment{
				ID:        m.nextID,
				StoryID:   s.ID,
				By:        c.by,
				Text:      c.text,
				CreatedAt: now.Add(-c.age),
			})
		}
		s.CommentCount = len(m.comments[s.ID])
	}
}
