// Package server is Fish's HTTP layer: routing, middleware and handlers.
//
// Handlers return ordinary HTML pages. Turbo Drive (in browsers) and Hotwire
// Native (in the iOS shell) turn those pages into fast, app-like navigation
// without the server doing anything special. Two things here are
// Hotwire-specific:
//
//   - Form posts that can update the current page in place answer with a
//     Turbo Stream when the client asks for one (see acceptsTurboStream), and
//     fall back to a redirect otherwise.
//   - Requests from the native shell are detected by User-Agent (see
//     isNative) so pages can leave out chrome the shell provides natively.
package server

import (
	"log/slog"
	"net/http"
	"strings"

	"github.com/sunny-side-tech/fish/internal/store"
	"github.com/sunny-side-tech/fish/internal/views"
	"github.com/sunny-side-tech/fish/pathconfig"
)

// Server wires the store and views to HTTP.
type Server struct {
	store store.Store
	views *views.Renderer
	log   *slog.Logger
}

// New returns a Server. Call Handler to get its http.Handler.
func New(st store.Store, v *views.Renderer, log *slog.Logger) *Server {
	return &Server{store: st, views: v, log: log}
}

// Handler returns the routes wrapped in middleware.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// Pages.
	mux.HandleFunc("GET /{$}", s.handleTop)
	mux.HandleFunc("GET /newest", s.handleNewest)
	mux.HandleFunc("GET /submit", s.handleSubmitForm)
	mux.HandleFunc("GET /stories/{id}", s.handleStory)

	// Form posts.
	mux.HandleFunc("POST /stories", s.handleCreateStory)
	mux.HandleFunc("POST /stories/{id}/upvote", s.handleUpvote)
	mux.HandleFunc("POST /stories/{id}/comments", s.handleCreateComment)

	// Support.
	mux.HandleFunc("GET "+pathconfig.RemotePath, s.handlePathConfiguration)
	mux.Handle("GET /static/", http.StripPrefix("/static/", s.views.Static()))
	mux.HandleFunc("GET /healthz", s.handleHealthz)

	// Everything else.
	mux.HandleFunc("/", s.handleNotFound)

	return s.recoverPanics(s.logRequests(secureHeaders(mux)))
}

// isNative reports whether the request comes from the Hotwire Native shell.
// The shell's web view appends "Hotwire Native iOS; Turbo Native iOS;" (or the
// Android equivalent) to its User-Agent.
func isNative(r *http.Request) bool {
	ua := r.UserAgent()
	return strings.Contains(ua, "Hotwire Native") || strings.Contains(ua, "Turbo Native")
}

// acceptsTurboStream reports whether the client can apply a Turbo Stream
// response. Turbo adds the stream MIME type to the Accept header of the form
// submissions it makes; a browser without JavaScript does not.
func acceptsTurboStream(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept"), views.TurboStreamMIME)
}
