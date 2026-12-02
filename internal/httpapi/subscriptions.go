package httpapi

import (
	"net/http"

	"github.com/eternasuno/moon-feed/internal/catalog"
)

func (s *Server) handleListSubscriptions(w http.ResponseWriter, r *http.Request) {
	subscriptions, err := s.Subscriptions.ListSubscriptions(r.Context())
	if err != nil {
		s.writeError(w, r, err)

		return
	}

	writeJSON(w, http.StatusOK, subscriptions)
}

func (s *Server) handleGetSubscription(w http.ResponseWriter, r *http.Request) {
	subscription, err := s.Subscriptions.GetSubscription(r.Context(), r.PathValue("id"))
	if err != nil {
		s.writeError(w, r, err)

		return
	}

	writeJSON(w, http.StatusOK, subscription)
}

func (s *Server) handleCreateSubscription(w http.ResponseWriter, r *http.Request) {
	var input catalog.SubscriptionInput
	if err := decodeJSON(w, r, &input, maxBodyBytes); err != nil {
		s.writeError(w, r, err)

		return
	}

	subscription, err := s.Subscriptions.CreateSubscription(r.Context(), input)
	if err != nil {
		s.writeError(w, r, err)

		return
	}

	writeJSON(w, http.StatusCreated, subscription)
}

func (s *Server) handleUpdateSubscription(w http.ResponseWriter, r *http.Request) {
	var input catalog.SubscriptionPatch
	if err := decodeJSON(w, r, &input, maxBodyBytes); err != nil {
		s.writeError(w, r, err)

		return
	}

	subscription, err := s.Subscriptions.UpdateSubscription(r.Context(), r.PathValue("id"), input)
	if err != nil {
		s.writeError(w, r, err)

		return
	}

	writeJSON(w, http.StatusOK, subscription)
}

func (s *Server) handleDeleteSubscription(w http.ResponseWriter, r *http.Request) {
	if err := s.Subscriptions.DeleteSubscription(r.Context(), r.PathValue("id")); err != nil {
		s.writeError(w, r, err)

		return
	}

	w.WriteHeader(http.StatusNoContent)
}
