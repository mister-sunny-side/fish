// Package views renders Fish's HTML: full pages wrapped in the layout, and
// Turbo Stream fragments. It is the only package that knows about templates,
// so swapping the template engine later stays a local change.
package views

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/sunny-side-tech/fish/internal/store"
)

//go:embed templates/*.tmpl static
var embedded embed.FS

// DefaultTurboSrc is the pinned Turbo build every page loads. The native
// shell needs Turbo in the page too: Hotwire Native drives navigation through
// it. Vendoring this file under static/ is on the roadmap.
const DefaultTurboSrc = "https://cdn.jsdelivr.net/npm/@hotwired/turbo@8.0.23/dist/turbo.es2017-esm.js"

// TurboStreamMIME is the content type that makes Turbo apply a response as
// stream actions instead of rendering it as a page.
const TurboStreamMIME = "text/vnd.turbo-stream.html"

// pageNames lists templates/<name>.tmpl files that define a "content" block.
var pageNames = []string{"stories", "story", "submit", "error"}

// Options configures a Renderer. The zero value is ready for production.
type Options struct {
	// Dev reads templates and static files from Dir on every request instead
	// of using the copies embedded in the binary, so edits show on reload.
	Dev bool
	// Dir is the path to this package's directory on disk. Only used when
	// Dev is set. Defaults to "internal/views", which is right when the
	// server is started from the repository root.
	Dir string
	// TurboSrc overrides DefaultTurboSrc.
	TurboSrc string
	// Now supplies the clock for relative timestamps. Defaults to time.Now.
	Now func() time.Time
}

// Renderer executes templates.
type Renderer struct {
	fsys     fs.FS
	dev      bool
	turboSrc string
	now      func() time.Time
	set      *templateSet // nil in dev mode, where templates are parsed per request
}

type templateSet struct {
	pages   map[string]*template.Template
	streams *template.Template
}

// New parses the templates and returns a Renderer.
func New(opts Options) (*Renderer, error) {
	r := &Renderer{
		fsys:     embedded,
		dev:      opts.Dev,
		turboSrc: opts.TurboSrc,
		now:      opts.Now,
	}
	if r.turboSrc == "" {
		r.turboSrc = DefaultTurboSrc
	}
	if r.now == nil {
		r.now = time.Now
	}
	if opts.Dev {
		dir := opts.Dir
		if dir == "" {
			dir = "internal/views"
		}
		r.fsys = os.DirFS(dir)
	}

	// Parse once up front in both modes so a broken template stops the
	// server at startup rather than on the first request.
	set, err := r.parse()
	if err != nil {
		return nil, err
	}
	if !opts.Dev {
		r.set = set
	}
	return r, nil
}

func (r *Renderer) parse() (*templateSet, error) {
	funcs := template.FuncMap{
		"timeAgo":     func(t time.Time) string { return TimeAgo(t, r.now()) },
		"rfc3339":     func(t time.Time) string { return t.UTC().Format(time.RFC3339) },
		"host":        Host,
		"plural":      Plural,
		"maxTitleLen": func() int { return store.MaxTitleLen },
		"maxURLLen":   func() int { return store.MaxURLLen },
		"maxTextLen":  func() int { return store.MaxTextLen },
		"maxByLen":    func() int { return store.MaxByLen },
	}

	set := &templateSet{pages: make(map[string]*template.Template, len(pageNames))}
	for _, name := range pageNames {
		t, err := template.New(name).Funcs(funcs).ParseFS(r.fsys,
			"templates/layout.tmpl",
			"templates/partials.tmpl",
			"templates/"+name+".tmpl",
		)
		if err != nil {
			return nil, fmt.Errorf("views: parse page %q: %w", name, err)
		}
		set.pages[name] = t
	}

	streams, err := template.New("streams").Funcs(funcs).ParseFS(r.fsys,
		"templates/partials.tmpl",
		"templates/streams.tmpl",
	)
	if err != nil {
		return nil, fmt.Errorf("views: parse streams: %w", err)
	}
	set.streams = streams
	return set, nil
}

func (r *Renderer) templates() (*templateSet, error) {
	if r.set != nil {
		return r.set, nil
	}
	return r.parse()
}

// Page is the data every full-page template receives.
type Page struct {
	// Title names the screen. Keep it short: the native shell shows it in
	// the navigation bar.
	Title string
	// Nav is the active item in the site navigation: "top", "new", "submit",
	// or empty.
	Nav string
	// Native is true when the request comes from the Hotwire Native shell,
	// which brings its own navigation bar and tabs.
	Native bool
	// Data is the page-specific view model (StoriesData, StoryData, ...).
	Data any

	// TurboSrc is filled in by the Renderer.
	TurboSrc string
}

// Page renders the named page inside the layout and writes it with the given
// status. Nothing is written if the template fails.
func (r *Renderer) Page(w http.ResponseWriter, status int, name string, p Page) error {
	set, err := r.templates()
	if err != nil {
		return err
	}
	t, ok := set.pages[name]
	if !ok {
		return fmt.Errorf("views: unknown page %q", name)
	}
	p.TurboSrc = r.turboSrc

	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, "layout", p); err != nil {
		return fmt.Errorf("views: render page %q: %w", name, err)
	}
	return write(w, status, "text/html; charset=utf-8", &buf)
}

// Stream renders the named Turbo Stream template and writes it with the
// given status.
func (r *Renderer) Stream(w http.ResponseWriter, status int, name string, data any) error {
	set, err := r.templates()
	if err != nil {
		return err
	}

	var buf bytes.Buffer
	if err := set.streams.ExecuteTemplate(&buf, name, data); err != nil {
		return fmt.Errorf("views: render stream %q: %w", name, err)
	}
	return write(w, status, TurboStreamMIME+"; charset=utf-8", &buf)
}

func write(w http.ResponseWriter, status int, contentType string, body *bytes.Buffer) error {
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(status)
	_, err := body.WriteTo(w)
	return err
}

// Static serves the files under static/. Mount it at /static/.
func (r *Renderer) Static() http.Handler {
	sub, err := fs.Sub(r.fsys, "static")
	if err != nil {
		// Only possible if the directory name is invalid, which is a
		// programming error.
		panic(err)
	}
	files := http.FileServerFS(sub)

	cacheControl := "public, max-age=3600"
	if r.dev {
		cacheControl = "no-store"
	}
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		// Serve files only: the file server would otherwise answer a
		// directory path with a listing of its contents.
		if req.URL.Path == "" || strings.HasSuffix(req.URL.Path, "/") {
			http.NotFound(w, req)
			return
		}
		w.Header().Set("Cache-Control", cacheControl)
		files.ServeHTTP(w, req)
	})
}

// View models. Templates read these through Page.Data, and stream templates
// receive them directly.

// StoriesData backs the story lists (top and new).
type StoriesData struct {
	Heading string
	Stories []store.Story
}

// StoryData backs a story's page.
type StoryData struct {
	Story    store.Story
	Comments []store.Comment
	Form     CommentForm
}

// CommentForm is the state of the comment form: empty for a fresh form, or
// the rejected input plus errors.
type CommentForm struct {
	StoryID int64
	By      string
	Text    string
	Errors  store.Errors
}

// SubmitData backs the submit form.
type SubmitData struct {
	Form   store.NewStory
	Errors store.Errors
}

// ErrorData backs the error page.
type ErrorData struct {
	Status  int
	Message string
}

// CommentCreated backs the stream sent after a comment is added.
type CommentCreated struct {
	Story   store.Story
	Comment store.Comment
	Form    CommentForm
}
