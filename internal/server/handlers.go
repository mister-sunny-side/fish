package server

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/sunny-side-tech/fish/internal/store"
	"github.com/sunny-side-tech/fish/internal/views"
	"github.com/sunny-side-tech/fish/pathconfig"
)

const (
	// listLimit is how many stories a list page shows. There is no
	// pagination yet.
	listLimit = 30
	// maxFormBytes caps the size of a posted form.
	maxFormBytes = 64 << 10
)

func (s *Server) handleTop(w http.ResponseWriter, r *http.Request) {
	stories, err := s.store.TopStories(r.Context(), listLimit)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.page(w, r, http.StatusOK, "stories", views.Page{
		Title: "Top",
		Nav:   "top",
		Data:  views.StoriesData{Heading: "Top stories", Stories: stories},
	})
}

func (s *Server) handleNewest(w http.ResponseWriter, r *http.Request) {
	stories, err := s.store.NewStories(r.Context(), listLimit)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.page(w, r, http.StatusOK, "stories", views.Page{
		Title: "New",
		Nav:   "new",
		Data:  views.StoriesData{Heading: "New stories", Stories: stories},
	})
}

func (s *Server) handleStory(w http.ResponseWriter, r *http.Request) {
	id, ok := storyID(r)
	if !ok {
		s.handleNotFound(w, r)
		return
	}
	s.renderStory(w, r, http.StatusOK, id, views.CommentForm{StoryID: id})
}

// renderStory renders a story's page with the given comment form state.
func (s *Server) renderStory(w http.ResponseWriter, r *http.Request, status int, id int64, form views.CommentForm) {
	story, err := s.store.Story(r.Context(), id)
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	comments, err := s.store.Comments(r.Context(), id)
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	s.page(w, r, status, "story", views.Page{
		Title: story.Title,
		Data:  views.StoryData{Story: story, Comments: comments, Form: form},
	})
}

func (s *Server) handleSubmitForm(w http.ResponseWriter, r *http.Request) {
	s.page(w, r, http.StatusOK, "submit", views.Page{
		Title: "Submit",
		Nav:   "submit",
		Data:  views.SubmitData{},
	})
}

func (s *Server) handleCreateStory(w http.ResponseWriter, r *http.Request) {
	if !s.parseForm(w, r) {
		return
	}
	in := store.NewStory{
		Title: r.PostFormValue("title"),
		URL:   r.PostFormValue("url"),
		Text:  r.PostFormValue("text"),
		By:    r.PostFormValue("by"),
	}.Normalize()

	if errs := in.Validate(); len(errs) > 0 {
		form := in
		form.By = strings.TrimSpace(r.PostFormValue("by")) // show what was typed, not the default
		// Turbo renders a form response in place only when the status is
		// 4xx or 5xx, so validation failures must not be 200.
		s.page(w, r, http.StatusUnprocessableEntity, "submit", views.Page{
			Title: "Submit",
			Nav:   "submit",
			Data:  views.SubmitData{Form: form, Errors: errs},
		})
		return
	}

	story, err := s.store.CreateStory(r.Context(), in)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	// 303 makes the client follow up with a GET. In the native shell the
	// submit form is a modal; redirecting to a non-modal path dismisses it
	// and pushes the new story onto the stack underneath.
	http.Redirect(w, r, story.Path(), http.StatusSeeOther)
}

func (s *Server) handleUpvote(w http.ResponseWriter, r *http.Request) {
	id, ok := storyID(r)
	if !ok {
		s.handleNotFound(w, r)
		return
	}
	story, err := s.store.Upvote(r.Context(), id)
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	if acceptsTurboStream(r) {
		s.stream(w, r, http.StatusOK, "upvoted", story)
		return
	}
	http.Redirect(w, r, story.Path(), http.StatusSeeOther)
}

func (s *Server) handleCreateComment(w http.ResponseWriter, r *http.Request) {
	id, ok := storyID(r)
	if !ok {
		s.handleNotFound(w, r)
		return
	}
	if _, err := s.store.Story(r.Context(), id); err != nil {
		s.storeError(w, r, err)
		return
	}
	if !s.parseForm(w, r) {
		return
	}
	typedBy := strings.TrimSpace(r.PostFormValue("by"))
	in := store.NewComment{
		By:   typedBy,
		Text: r.PostFormValue("text"),
	}.Normalize()

	if errs := in.Validate(); len(errs) > 0 {
		form := views.CommentForm{StoryID: id, By: typedBy, Text: in.Text, Errors: errs}
		if acceptsTurboStream(r) {
			s.stream(w, r, http.StatusUnprocessableEntity, "comment_invalid", form)
			return
		}
		s.renderStory(w, r, http.StatusUnprocessableEntity, id, form)
		return
	}

	comment, story, err := s.store.CreateComment(r.Context(), id, in)
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	if acceptsTurboStream(r) {
		s.stream(w, r, http.StatusOK, "comment_created", views.CommentCreated{
			Story:   story,
			Comment: comment,
			// A fresh form, keeping the name so it needn't be retyped.
			Form: views.CommentForm{StoryID: id, By: typedBy},
		})
		return
	}
	http.Redirect(w, r, story.Path()+"#comment_"+strconv.FormatInt(comment.ID, 10), http.StatusSeeOther)
}

// handlePathConfiguration serves the navigation rules the iOS shell fetches
// on launch. See package pathconfig.
func (s *Server) handlePathConfiguration(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(pathconfig.IOSv1)
}

func (s *Server) handleHealthz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("ok\n"))
}

func (s *Server) handleNotFound(w http.ResponseWriter, r *http.Request) {
	s.errorPage(w, r, http.StatusNotFound, "That page doesn't exist.")
}

// Helpers.

// storyID reads the {id} path value. ok is false when it isn't a positive
// integer, which callers treat as not found.
func storyID(r *http.Request) (id int64, ok bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id, err == nil && id > 0
}

// parseForm parses a size-limited form body. It writes the error response
// and returns false when the body is too large or malformed.
func (s *Server) parseForm(w http.ResponseWriter, r *http.Request) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
	if err := r.ParseForm(); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			s.errorPage(w, r, http.StatusRequestEntityTooLarge, "That's too much text.")
			return false
		}
		s.errorPage(w, r, http.StatusBadRequest, "That form couldn't be read.")
		return false
	}
	return true
}

// page renders a full page, filling in the per-request fields.
func (s *Server) page(w http.ResponseWriter, r *http.Request, status int, name string, p views.Page) {
	p.Native = isNative(r)
	// The HTML differs for the native shell, so caches must key on it.
	w.Header().Add("Vary", "User-Agent")
	if err := s.views.Page(w, status, name, p); err != nil {
		s.renderFailed(w, r, err)
	}
}

// stream renders a Turbo Stream response.
func (s *Server) stream(w http.ResponseWriter, r *http.Request, status int, name string, data any) {
	if err := s.views.Stream(w, status, name, data); err != nil {
		s.renderFailed(w, r, err)
	}
}

func (s *Server) errorPage(w http.ResponseWriter, r *http.Request, status int, message string) {
	s.page(w, r, status, "error", views.Page{
		Title: http.StatusText(status),
		Data:  views.ErrorData{Status: status, Message: message},
	})
}

// storeError maps a store error to a response.
func (s *Server) storeError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, store.ErrNotFound) {
		s.handleNotFound(w, r)
		return
	}
	s.serverError(w, r, err)
}

func (s *Server) serverError(w http.ResponseWriter, r *http.Request, err error) {
	s.log.Error("request failed", "method", r.Method, "path", r.URL.Path, "err", err)
	s.errorPage(w, r, http.StatusInternalServerError, "Something went wrong on our side.")
}

// renderFailed handles a template that failed to execute. Views buffer their
// output, so nothing has been written yet and a plain 500 is still possible.
func (s *Server) renderFailed(w http.ResponseWriter, r *http.Request, err error) {
	s.log.Error("render failed", "method", r.Method, "path", r.URL.Path, "err", err)
	http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
}
