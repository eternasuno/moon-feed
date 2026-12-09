package httpapi

import (
	"database/sql"
	"errors"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"
)

func (s *Server) handleRSS(w http.ResponseWriter, r *http.Request) {
	id, isRSS := strings.CutSuffix(r.PathValue("file"), ".xml")
	if !isRSS || id == "" || strings.ContainsAny(id, ".\\/") {
		http.NotFound(w, r)

		return
	}

	var authRequired bool
	var body, etag sql.NullString
	err := s.Outputs.QueryRowContext(r.Context(), `SELECT s.auth_required, o.xml, o.etag
		FROM scripts s LEFT JOIN outputs o ON o.script_id = s.id WHERE s.id = ?`, id).Scan(&authRequired, &body, &etag)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.NotFound(w, r)
		} else {
			s.writeError(w, r, err)
		}

		return
	}

	if authRequired && !s.authorizeRSS(w, r) {
		return
	}

	if !body.Valid {
		http.NotFound(w, r)

		return
	}

	serveRSS(w, r, id, body.String, etag.String, authRequired)
}

func serveRSS(w http.ResponseWriter, r *http.Request, id, body, etag string, authRequired bool) {
	cacheControl := "max-age=300"
	if authRequired {
		cacheControl = "private, no-cache"
	}

	w.Header().Set("Content-Type", "application/rss+xml; charset=utf-8")
	w.Header().Set("Cache-Control", cacheControl)
	w.Header().Set("ETag", `"`+etag+`"`)
	http.ServeContent(w, r, id+".xml", time.Time{}, strings.NewReader(body))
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
