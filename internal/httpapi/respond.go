package httpapi

import (
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"io"
	"net/http"

	"github.com/eternasuno/moon-feed/internal/apperr"
)

const maxBodyBytes = 1 << 20

type errorBody struct {
	Error errorDetail `json:"error"`
}

type errorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Field   string `json:"field,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// writeError writes err as the API error body. Errors that are not
// *apperr.Error are logged and reported as internal.
func (s *Server) writeError(w http.ResponseWriter, r *http.Request, err error) {
	var appErr *apperr.Error
	if !errors.As(err, &appErr) {
		s.Logger.ErrorContext(r.Context(), "request failed", "method", r.Method, "path", r.URL.Path, "error", err)
		appErr = &apperr.Error{Code: apperr.CodeInternal, Message: "internal error"}
	}

	writeJSON(w, apperr.Status(appErr), errorBody{Error: errorDetail{
		Code:    appErr.Code,
		Message: appErr.Message,
		Field:   appErr.Field,
	}})
}

// decodeJSON decodes the request body into v, rejecting unknown fields and
// trailing data.
func decodeJSON(w http.ResponseWriter, r *http.Request, v any, limit int64) error {
	dec := jsontext.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	value, err := dec.ReadValue()
	if err != nil {
		return apperr.Validation("", "invalid JSON body: "+err.Error())
	}

	if err := jsonv2.Unmarshal(value, v, jsonv2.RejectUnknownMembers(true)); err != nil {
		return apperr.Validation("", "invalid JSON body: "+err.Error())
	}

	if _, err := dec.ReadValue(); !errors.Is(err, io.EOF) {
		return apperr.Validation("", "invalid JSON body: trailing data")
	}

	return nil
}
