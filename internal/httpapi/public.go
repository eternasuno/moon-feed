package httpapi

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/eternasuno/moon-feed/internal/apperr"
	"github.com/eternasuno/moon-feed/internal/rss"
)

func (s *Server) handleRSS(w http.ResponseWriter, r *http.Request) {
	id, isRSS := strings.CutSuffix(r.PathValue("file"), ".xml")
	if !isRSS {
		s.handleStatic(w, r)

		return
	}

	if id == "" || strings.ContainsAny(id, ".\\/") {
		http.NotFound(w, r)

		return
	}

	body, err := rss.Render(r.Context(), s.DB, id, s.Config.AppURL.String())
	if errors.Is(err, apperr.ErrNotFound) {
		http.NotFound(w, r)

		return
	}

	if err != nil {
		s.writeError(w, r, err)

		return
	}

	w.Header().Set("Content-Type", "application/rss+xml; charset=utf-8")
	w.Header().Set("Cache-Control", "max-age=300")
	w.Header().Set("ETag", fmt.Sprintf(`"%x"`, sha256.Sum256(body)))
	http.ServeContent(w, r, id+".xml", time.Time{}, bytes.NewReader(body))
}

func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	if s.Static == nil {
		http.NotFound(w, r)

		return
	}

	name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if name == "" {
		name = "."
	}

	info, err := fs.Stat(s.Static, name)
	if errors.Is(err, fs.ErrNotExist) || (err == nil && info.IsDir()) {
		name = "index.html"
	}

	http.ServeFileFS(w, r, s.Static, name)
}
