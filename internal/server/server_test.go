package server

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/sunny-side-tech/fish/internal/store"
	"github.com/sunny-side-tech/fish/internal/views"
	"github.com/sunny-side-tech/fish/pathconfig"
)

const (
	turboAccept = "text/vnd.turbo-stream.html, text/html, application/xhtml+xml"
	nativeUA    = "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Fish; Hotwire Native iOS; Turbo Native iOS; bridge-components: []"
	browserUA   = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Safari/605.1.15"
)

var testNow = time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)

// newTestServer returns a handler backed by a seeded in-memory store, and
// the ID of a seeded story that has comments.
func newTestServer(t *testing.T) (http.Handler, *store.Memory, store.Story) {
	t.Helper()
	clock := func() time.Time { return testNow }

	st := store.NewMemory(clock)
	st.Seed()

	v, err := views.New(views.Options{Now: clock})
	if err != nil {
		t.Fatalf("views.New: %v", err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	top, err := st.TopStories(context.Background(), 1)
	if err != nil || len(top) == 0 {
		t.Fatalf("no seeded stories: %v", err)
	}
	return New(st, v, log).Handler(), st, top[0]
}

type request struct {
	method string
	path   string
	form   url.Values
	accept string
	ua     string
}

func do(t *testing.T, h http.Handler, req request) (*http.Response, string) {
	t.Helper()
	var body io.Reader
	if req.form != nil {
		body = strings.NewReader(req.form.Encode())
	}
	r := httptest.NewRequest(req.method, req.path, body)
	if req.form != nil {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if req.accept != "" {
		r.Header.Set("Accept", req.accept)
	}
	ua := req.ua
	if ua == "" {
		ua = browserUA
	}
	r.Header.Set("User-Agent", ua)

	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	res := w.Result()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return res, string(b)
}

func wantStatus(t *testing.T, res *http.Response, want int) {
	t.Helper()
	if res.StatusCode != want {
		t.Fatalf("status = %d, want %d", res.StatusCode, want)
	}
}

func wantContains(t *testing.T, body string, subs ...string) {
	t.Helper()
	for _, sub := range subs {
		if !strings.Contains(body, sub) {
			t.Errorf("body does not contain %q\n---\n%s", sub, body)
		}
	}
}

func wantNotContains(t *testing.T, body string, subs ...string) {
	t.Helper()
	for _, sub := range subs {
		if strings.Contains(body, sub) {
			t.Errorf("body unexpectedly contains %q", sub)
		}
	}
}

func isTurboStream(res *http.Response) bool {
	return strings.HasPrefix(res.Header.Get("Content-Type"), views.TurboStreamMIME)
}

func TestListPages(t *testing.T) {
	h, _, top := newTestServer(t)

	for path, title := range map[string]string{"/": "Top · Fish", "/newest": "New · Fish"} {
		res, body := do(t, h, request{method: "GET", path: path})
		wantStatus(t, res, http.StatusOK)
		wantContains(t, body,
			"<title>"+title+"</title>",
			`class="site-header"`,
			top.Title,
			`action="`+top.Path()+`/upvote"`,
			"turbo.es2017-esm.js",
		)
	}
}

func TestStoryPageShowsCommentsAndForm(t *testing.T) {
	h, st, top := newTestServer(t)
	comments, _ := st.Comments(context.Background(), top.ID)
	if len(comments) == 0 {
		t.Fatal("expected the top seeded story to have comments")
	}

	res, body := do(t, h, request{method: "GET", path: top.Path()})
	wantStatus(t, res, http.StatusOK)
	wantContains(t, body,
		top.Title,
		`id="comments"`,
		`id="comment_form"`,
		`action="`+top.Path()+`/comments"`,
		"3 hours ago",
	)
	wantNotContains(t, body, `id="comments_empty"`)
}

func TestNativeShellGetsPagesWithoutSiteChrome(t *testing.T) {
	h, _, _ := newTestServer(t)

	res, body := do(t, h, request{method: "GET", path: "/", ua: nativeUA})
	wantStatus(t, res, http.StatusOK)
	wantContains(t, body,
		"<title>Top</title>", // bare title for the native navigation bar
		`<body class="native">`,
		`class="native-actions"`,
		"turbo.es2017-esm.js", // the shell still needs Turbo in the page
	)
	wantNotContains(t, body, `class="site-header"`)

	if vary := res.Header.Get("Vary"); !strings.Contains(vary, "User-Agent") {
		t.Errorf("Vary = %q, want it to include User-Agent", vary)
	}
}

func TestCreateStoryRedirectsToTheNewStory(t *testing.T) {
	h, _, _ := newTestServer(t)

	res, _ := do(t, h, request{method: "POST", path: "/stories", form: url.Values{
		"title": {"A new story"},
		"url":   {"https://example.com/post"},
		"by":    {"koi"},
	}})
	wantStatus(t, res, http.StatusSeeOther)

	loc := res.Header.Get("Location")
	if !strings.HasPrefix(loc, "/stories/") {
		t.Fatalf("Location = %q, want /stories/<id>", loc)
	}

	res, body := do(t, h, request{method: "GET", path: loc})
	wantStatus(t, res, http.StatusOK)
	wantContains(t, body, "A new story", "(example.com)", "1 point</span>", `id="comments_empty"`)

	// It also leads the "new" page.
	_, body = do(t, h, request{method: "GET", path: "/newest"})
	first := strings.Index(body, `class="story"`)
	if first < 0 || !strings.Contains(body[first:first+600], "A new story") {
		t.Errorf("new story is not first on /newest")
	}
}

func TestCreateStoryRejectsInvalidInputWith422(t *testing.T) {
	h, _, _ := newTestServer(t)

	res, body := do(t, h, request{method: "POST", path: "/stories", form: url.Values{
		"title": {""},
		"url":   {"not a url"},
		"text":  {"kept text"},
	}})
	// Turbo only re-renders a form response when the status is 4xx/5xx.
	wantStatus(t, res, http.StatusUnprocessableEntity)
	wantContains(t, body,
		"Give the story a title.",
		"Enter a full URL",
		`value="not a url"`, // input is preserved
		"kept text",
		`aria-invalid="true"`,
	)
	wantNotContains(t, body, `value="anon"`) // the default name isn't echoed into the form
}

func TestUpvoteAnswersTurboWithAStream(t *testing.T) {
	h, _, top := newTestServer(t)

	res, body := do(t, h, request{method: "POST", path: top.Path() + "/upvote", accept: turboAccept})
	wantStatus(t, res, http.StatusOK)
	if !isTurboStream(res) {
		t.Fatalf("Content-Type = %q, want a Turbo Stream", res.Header.Get("Content-Type"))
	}
	scoreID := strings.TrimPrefix(top.Path(), "/stories/")
	wantContains(t, body,
		`<turbo-stream action="replace" target="story_`+scoreID+`_score">`,
		"<template>",
		"43 points",
	)
}

func TestUpvoteFallsBackToARedirectWithoutTurbo(t *testing.T) {
	h, st, top := newTestServer(t)

	res, _ := do(t, h, request{method: "POST", path: top.Path() + "/upvote", accept: "text/html"})
	wantStatus(t, res, http.StatusSeeOther)
	if loc := res.Header.Get("Location"); loc != top.Path() {
		t.Errorf("Location = %q, want %q", loc, top.Path())
	}

	got, _ := st.Story(context.Background(), top.ID)
	if got.Points != top.Points+1 {
		t.Errorf("Points = %d, want %d", got.Points, top.Points+1)
	}
}

func TestCreateCommentAnswersTurboWithStreams(t *testing.T) {
	h, _, top := newTestServer(t)

	res, body := do(t, h, request{method: "POST", path: top.Path() + "/comments", accept: turboAccept, form: url.Values{
		"text": {"Great <b>work</b>"},
		"by":   {"minnow"},
	}})
	wantStatus(t, res, http.StatusOK)
	if !isTurboStream(res) {
		t.Fatalf("Content-Type = %q, want a Turbo Stream", res.Header.Get("Content-Type"))
	}
	wantContains(t, body,
		`<turbo-stream action="append" target="comments">`,
		"Great &lt;b&gt;work&lt;/b&gt;", // user text is escaped
		`<turbo-stream action="remove" target="comments_empty">`,
		"4 comments",
		`<turbo-stream action="replace" target="comment_form">`,
		`value="minnow"`, // the fresh form keeps the name
	)
	wantNotContains(t, body, "<b>work</b>")
}

func TestCreateCommentFallsBackToARedirectWithoutTurbo(t *testing.T) {
	h, _, top := newTestServer(t)

	res, _ := do(t, h, request{method: "POST", path: top.Path() + "/comments", form: url.Values{
		"text": {"Plain form post"},
	}})
	wantStatus(t, res, http.StatusSeeOther)
	loc := res.Header.Get("Location")
	if !strings.HasPrefix(loc, top.Path()+"#comment_") {
		t.Fatalf("Location = %q, want %s#comment_<id>", loc, top.Path())
	}

	_, body := do(t, h, request{method: "GET", path: top.Path()})
	wantContains(t, body, "Plain form post", "anon")
}

func TestCreateCommentRejectsBlankText(t *testing.T) {
	h, _, top := newTestServer(t)
	form := url.Values{"text": {"   "}, "by": {"minnow"}}

	// With Turbo: a 422 stream that swaps in the form with its error.
	res, body := do(t, h, request{method: "POST", path: top.Path() + "/comments", accept: turboAccept, form: form})
	wantStatus(t, res, http.StatusUnprocessableEntity)
	if !isTurboStream(res) {
		t.Fatalf("Content-Type = %q, want a Turbo Stream", res.Header.Get("Content-Type"))
	}
	wantContains(t, body, `<turbo-stream action="replace" target="comment_form">`, "Write a comment first.", `value="minnow"`)
	wantNotContains(t, body, `action="append"`)

	// Without Turbo: the whole story page, re-rendered with the error.
	res, body = do(t, h, request{method: "POST", path: top.Path() + "/comments", form: form})
	wantStatus(t, res, http.StatusUnprocessableEntity)
	wantContains(t, body, "<!doctype html>", top.Title, "Write a comment first.")
}

func TestNotFound(t *testing.T) {
	h, _, _ := newTestServer(t)

	paths := []request{
		{method: "GET", path: "/nope"},
		{method: "GET", path: "/stories/999999"},
		{method: "GET", path: "/stories/abc"},
		{method: "POST", path: "/stories/999999/upvote", accept: turboAccept},
		{method: "POST", path: "/stories/999999/comments", form: url.Values{"text": {"hi"}}},
	}
	for _, req := range paths {
		res, body := do(t, h, req)
		if res.StatusCode != http.StatusNotFound {
			t.Errorf("%s %s: status = %d, want 404", req.method, req.path, res.StatusCode)
		}
		wantContains(t, body, "That page doesn&#39;t exist.")
	}
}

func TestOversizedFormIsRejected(t *testing.T) {
	h, _, _ := newTestServer(t)

	res, _ := do(t, h, request{method: "POST", path: "/stories", form: url.Values{
		"title": {"Big"},
		"text":  {strings.Repeat("a", maxFormBytes+1)},
	}})
	wantStatus(t, res, http.StatusRequestEntityTooLarge)
}

func TestPathConfigurationIsServedVerbatim(t *testing.T) {
	h, _, _ := newTestServer(t)

	res, body := do(t, h, request{method: "GET", path: pathconfig.RemotePath})
	wantStatus(t, res, http.StatusOK)
	if ct := res.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	if !bytes.Equal([]byte(body), pathconfig.IOSv1) {
		t.Error("served path configuration differs from pathconfig.IOSv1")
	}
}

func TestStaticAndHealthz(t *testing.T) {
	h, _, _ := newTestServer(t)

	res, body := do(t, h, request{method: "GET", path: "/static/app.css"})
	wantStatus(t, res, http.StatusOK)
	if ct := res.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/css") {
		t.Errorf("Content-Type = %q, want text/css", ct)
	}
	wantContains(t, body, ".site-header")

	// No directory listings.
	res, _ = do(t, h, request{method: "GET", path: "/static/"})
	wantStatus(t, res, http.StatusNotFound)

	res, body = do(t, h, request{method: "GET", path: "/healthz"})
	wantStatus(t, res, http.StatusOK)
	wantContains(t, body, "ok")
}

func TestSecurityHeaders(t *testing.T) {
	h, _, _ := newTestServer(t)

	res, _ := do(t, h, request{method: "GET", path: "/"})
	for header, want := range map[string]string{
		"X-Content-Type-Options": "nosniff",
		"X-Frame-Options":        "DENY",
	} {
		if got := res.Header.Get(header); got != want {
			t.Errorf("%s = %q, want %q", header, got, want)
		}
	}
}
