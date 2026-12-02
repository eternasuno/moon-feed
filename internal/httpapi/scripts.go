package httpapi

import (
	"net/http"

	"github.com/eternasuno/moon-feed/internal/catalog"
)

type scriptSummary struct {
	catalog.ScriptSummary
	OutputURL string `json:"output_url"`
}

type scriptDetail struct {
	catalog.ScriptDetail
	OutputURL string `json:"output_url"`
}

func (s *Server) outputURL(id string) string {
	return s.Config.AppURL.String() + "/rss/" + id + ".xml"
}

func (s *Server) handleListScripts(w http.ResponseWriter, r *http.Request) {
	scripts, err := s.Scripts.ListScripts(r.Context())
	if err != nil {
		s.writeError(w, r, err)

		return
	}

	result := make([]scriptSummary, 0, len(scripts))
	for _, script := range scripts {
		result = append(result, scriptSummary{ScriptSummary: script, OutputURL: s.outputURL(script.ID)})
	}

	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleGetScript(w http.ResponseWriter, r *http.Request) {
	script, err := s.Scripts.GetScript(r.Context(), r.PathValue("id"))
	if err != nil {
		s.writeError(w, r, err)

		return
	}

	writeJSON(w, http.StatusOK, scriptDetail{ScriptDetail: script, OutputURL: s.outputURL(script.ID)})
}

func (s *Server) handleCreateScript(w http.ResponseWriter, r *http.Request) {
	var input catalog.ScriptInput
	if err := decodeJSON(w, r, &input, maxBodyBytes); err != nil {
		s.writeError(w, r, err)

		return
	}

	script, err := s.Scripts.CreateScript(r.Context(), input)
	if err != nil {
		s.writeError(w, r, err)

		return
	}

	writeJSON(w, http.StatusCreated, scriptDetail{ScriptDetail: script, OutputURL: s.outputURL(script.ID)})
}

func (s *Server) handleUpdateScript(w http.ResponseWriter, r *http.Request) {
	var input catalog.ScriptPatch
	if err := decodeJSON(w, r, &input, maxBodyBytes); err != nil {
		s.writeError(w, r, err)

		return
	}

	script, err := s.Scripts.UpdateScript(r.Context(), r.PathValue("id"), input)
	if err != nil {
		s.writeError(w, r, err)

		return
	}

	writeJSON(w, http.StatusOK, scriptDetail{ScriptDetail: script, OutputURL: s.outputURL(script.ID)})
}

func (s *Server) handleDeleteScript(w http.ResponseWriter, r *http.Request) {
	if err := s.Scripts.DeleteScript(r.Context(), r.PathValue("id")); err != nil {
		s.writeError(w, r, err)

		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	stats, err := s.Scripts.Stats(r.Context())
	if err != nil {
		s.writeError(w, r, err)

		return
	}

	writeJSON(w, http.StatusOK, stats)
}

func (s *Server) handleListRuns(w http.ResponseWriter, r *http.Request) {
	runs, err := s.Scripts.ListRuns(r.Context(), r.PathValue("id"))
	if err != nil {
		s.writeError(w, r, err)

		return
	}

	writeJSON(w, http.StatusOK, runs)
}

func (s *Server) handleGetRun(w http.ResponseWriter, r *http.Request) {
	run, err := s.Scripts.GetRun(r.Context(), r.PathValue("id"), r.PathValue("run_id"))
	if err != nil {
		s.writeError(w, r, err)

		return
	}

	writeJSON(w, http.StatusOK, run)
}
