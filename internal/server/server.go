// Package server is the web app and its JSON API. docs/api.md describes the API.
package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/kenvandine/home-shopping-list/internal/grocery"
	"github.com/kenvandine/home-shopping-list/internal/store"
)

// Server answers HTTP requests.
type Server struct {
	Name    string
	Version string
	Store   *store.Store
	Web     fs.FS
	Log     *slog.Logger
	// Closing ends the event streams, which would otherwise hold up a shutdown.
	Closing <-chan struct{}
}

// Handler routes requests. Pages use relative URLs, so a reverse proxy may
// serve this under any path.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/items", s.list)
	mux.HandleFunc("POST /api/v1/items", s.add)
	mux.HandleFunc("DELETE /api/v1/items", s.clear)
	mux.HandleFunc("GET /api/v1/items/{id}", s.get)
	mux.HandleFunc("PATCH /api/v1/items/{id}", s.update)
	mux.HandleFunc("DELETE /api/v1/items/{id}", s.remove)
	mux.HandleFunc("GET /api/v1/sections", func(w http.ResponseWriter, _ *http.Request) {
		s.reply(w, http.StatusOK, map[string]any{"sections": grocery.Sections})
	})
	mux.HandleFunc("GET /api/v1/suggestions", s.suggest)
	mux.HandleFunc("GET /api/v1/events", s.events)
	mux.HandleFunc("GET /api/v1/about", func(w http.ResponseWriter, _ *http.Request) {
		s.reply(w, http.StatusOK, map[string]string{"name": s.Name, "version": s.Version})
	})
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		s.problem(w, http.StatusNotFound, "there is nothing at this address, or not for this method")
	})
	mux.HandleFunc("GET /manifest.webmanifest", s.manifest)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprintln(w, "ok") })
	files := http.FileServerFS(s.Web)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		files.ServeHTTP(w, r)
	})
	// There is no login, so other websites open in the same browser must not be
	// able to change the list.
	guard := http.NewCrossOriginProtection()
	guard.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		s.problem(w, http.StatusForbidden, "other websites may not change the list")
	}))
	safe := guard.Handler(mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'self'; object-src 'none'; base-uri 'none'")
		safe.ServeHTTP(w, r)
	})
}

func (s *Server) reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		s.Log.Debug("writing a response", "err", err)
	}
}

func (s *Server) problem(w http.ResponseWriter, status int, msg string) {
	s.reply(w, status, map[string]string{"error": msg})
}

func (s *Server) fail(w http.ResponseWriter, err error) {
	var invalid store.Invalid
	var conflict store.Conflict
	var large *http.MaxBytesError
	switch {
	case errors.As(err, &invalid):
		s.problem(w, http.StatusBadRequest, err.Error())
	case errors.As(err, &conflict):
		s.problem(w, http.StatusConflict, err.Error())
	case errors.As(err, &large):
		s.problem(w, http.StatusRequestEntityTooLarge, "the request is too large")
	case errors.Is(err, store.ErrNotFound):
		s.problem(w, http.StatusNotFound, err.Error())
	default:
		s.Log.Error("using the database", "err", err)
		s.problem(w, http.StatusInternalServerError, "could not use the list's database")
	}
}

// read decodes a JSON body.
func read(w http.ResponseWriter, r *http.Request, v any) error {
	if t, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); t != "application/json" {
		return store.Invalid("send JSON, with Content-Type: application/json")
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	d.DisallowUnknownFields()
	err := d.Decode(v)
	if err == nil {
		if _, more := d.Token(); more != io.EOF {
			err = errors.New("there is more after the object")
		}
	}
	var large *http.MaxBytesError
	if err != nil && !errors.As(err, &large) {
		return store.Invalid("the body could not be read: " + err.Error())
	}
	return err
}

// flag reads a true or false query parameter.
func flag(r *http.Request, name string) (val, set bool, err error) {
	q := r.URL.Query()
	if !q.Has(name) {
		return false, false, nil
	}
	switch q.Get(name) {
	case "true":
		return true, true, nil
	case "false":
		return false, true, nil
	}
	return false, false, store.Invalid(name + " must be true or false")
}

func (s *Server) list(w http.ResponseWriter, r *http.Request) {
	checked, set, err := flag(r, "checked")
	if err != nil {
		s.fail(w, err)
		return
	}
	items, rev, err := s.Store.List()
	if err != nil {
		s.fail(w, err)
		return
	}
	if set {
		some := []store.Item{}
		for _, it := range items {
			if it.Checked == checked {
				some = append(some, it)
			}
		}
		items = some
	}
	if r.URL.Query().Has("name") {
		items = store.Match(items, r.URL.Query().Get("name"))
	}
	s.reply(w, http.StatusOK, map[string]any{"revision": rev, "items": items})
}

func (s *Server) add(w http.ResponseWriter, r *http.Request) {
	var n store.New
	if err := read(w, r, &n); err != nil {
		s.fail(w, err)
		return
	}
	it, res, err := s.Store.Add(n)
	if err != nil {
		s.fail(w, err)
		return
	}
	status := http.StatusOK
	if res == store.Added {
		status = http.StatusCreated
	}
	s.reply(w, status, map[string]any{"result": res, "item": it})
}

func (s *Server) get(w http.ResponseWriter, r *http.Request) {
	it, err := s.Store.Get(r.PathValue("id"))
	if err != nil {
		s.fail(w, err)
		return
	}
	s.reply(w, http.StatusOK, map[string]any{"item": it})
}

func (s *Server) update(w http.ResponseWriter, r *http.Request) {
	var c store.Change
	if err := read(w, r, &c); err != nil {
		s.fail(w, err)
		return
	}
	it, err := s.Store.Update(r.PathValue("id"), c)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.reply(w, http.StatusOK, map[string]any{"item": it})
}

func (s *Server) remove(w http.ResponseWriter, r *http.Request) {
	if err := s.Store.Remove(r.PathValue("id")); err != nil {
		s.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) clear(w http.ResponseWriter, r *http.Request) {
	checked, _, err := flag(r, "checked")
	if err != nil {
		s.fail(w, err)
		return
	}
	all, _, err := flag(r, "all")
	if err != nil {
		s.fail(w, err)
		return
	}
	if checked == all {
		s.problem(w, http.StatusBadRequest, "say which items: checked=true or all=true")
		return
	}
	n, err := s.Store.Clear(all)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.reply(w, http.StatusOK, map[string]int64{"removed": n})
}

func (s *Server) suggest(w http.ResponseWriter, r *http.Request) {
	limit := 10
	if v := r.FormValue("limit"); v != "" {
		var err error
		if limit, err = strconv.Atoi(v); err != nil || limit < 1 || limit > 500 {
			s.problem(w, http.StatusBadRequest, "limit must be between 1 and 500")
			return
		}
	}
	list, err := s.Store.Suggest(r.FormValue("q"), limit)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.reply(w, http.StatusOK, map[string]any{"suggestions": list})
}

// events streams the revision: once at the start, then after each change.
func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	changes, stop := s.Store.Watch()
	defer stop()
	_, rev, err := s.Store.List()
	if err != nil {
		s.fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	out := http.NewResponseController(w)
	send := func(format string, args ...any) bool {
		// A phone that has gone away should not be waited for.
		_ = out.SetWriteDeadline(time.Now().Add(20 * time.Second))
		_, err := fmt.Fprintf(w, format, args...)
		return err == nil && out.Flush() == nil
	}
	const change = "event: change\ndata: {\"revision\":%d}\n\n"
	ok := send(change, rev)
	beat := time.NewTicker(25 * time.Second)
	defer beat.Stop()
	for ok {
		select {
		case rev = <-changes:
			ok = send(change, rev)
		case <-beat.C:
			ok = send(": still here\n\n")
		case <-r.Context().Done():
			return
		case <-s.Closing:
			return
		}
	}
}

// manifest lets browsers install the page as an app, named after the list.
func (s *Server) manifest(w http.ResponseWriter, _ *http.Request) {
	icon := func(src, size, purpose string) map[string]string {
		return map[string]string{"src": src, "sizes": size, "type": "image/png", "purpose": purpose}
	}
	w.Header().Set("Content-Type", "application/manifest+json")
	w.Header().Set("Cache-Control", "no-cache")
	err := json.NewEncoder(w).Encode(map[string]any{
		"id": "./", "name": s.Name, "short_name": s.Name, "start_url": "./", "scope": "./",
		"description": "The household's shopping list", "display": "standalone",
		"background_color": "#edf1f4", "theme_color": "#edf1f4",
		"icons": []any{icon("icon-192.png", "192x192", "any"), icon("icon-512.png", "512x512", "any"),
			icon("icon-maskable-512.png", "512x512", "maskable")},
	})
	if err != nil {
		s.Log.Debug("writing a response", "err", err)
	}
}
