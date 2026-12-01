package web

import (
	"errors"
	"net/http"

	"github.com/birdnet-team/smartfinch-pi/internal/update"
)

// Software update from the UI (F-39). Reading the status is open like the
// rest of the settings; checking and installing sit behind the settings
// protection (F-41). The check contacts the release server, so it is a POST:
// nothing reaches the internet without a deliberate click.

// SetUpdater wires the update manager; without one the endpoints answer 503.
func (s *Server) SetUpdater(u *update.Manager) {
	s.updater = u
}

func (s *Server) handleUpdateStatus(w http.ResponseWriter, r *http.Request) {
	if !s.requireUpdater(w) {
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	s.writeJSON(w, http.StatusOK, s.updater.Status())
}

func (s *Server) handleUpdateCheck(w http.ResponseWriter, r *http.Request) {
	if !s.requireUpdater(w) {
		return
	}
	var empty struct{}
	if !s.readOptionalJSON(w, r, &empty) {
		return
	}
	status, err := s.updater.Check(r.Context())
	if errors.Is(err, update.ErrBusy) {
		s.writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "code": "busy", "status": status})
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	s.writeJSON(w, http.StatusOK, status)
}

func (s *Server) handleUpdateInstall(w http.ResponseWriter, r *http.Request) {
	if !s.requireUpdater(w) {
		return
	}
	var req struct {
		Version string `json:"version"`
	}
	if !s.readJSON(w, r, &req) {
		return
	}
	if req.Version == "" {
		s.writeError(w, http.StatusBadRequest, "version is required")
		return
	}
	status, err := s.updater.Install(req.Version)
	switch {
	case errors.Is(err, update.ErrBusy):
		s.writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "code": "busy", "status": status})
	case errors.Is(err, update.ErrNotChecked):
		s.writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "code": "not_checked", "status": status})
	case err != nil:
		s.writeError(w, http.StatusInternalServerError, err.Error())
	default:
		s.writeJSON(w, http.StatusAccepted, status)
	}
}

func (s *Server) requireUpdater(w http.ResponseWriter) bool {
	if s.updater == nil {
		s.writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"error": "update from the UI is not available on this device",
			"code":  "update_unavailable",
		})
		return false
	}
	return true
}
