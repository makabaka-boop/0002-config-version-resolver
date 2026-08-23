package httpapi

import (
	"errors"
	"net/http"

	"config-version-resolver/internal/service"
)

// HandleDiff processes GET /api/v1/parses/{leftID}/diff/{rightID}, returning the
// change set between the locked results of two RESOLVED requests.
func (h *Handler) HandleDiff(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed", nil)
		return
	}
	leftID := r.PathValue("leftID")
	rightID := r.PathValue("rightID")
	if leftID == "" || rightID == "" {
		writeError(w, http.StatusBadRequest, "INVALID_ARGUMENT", "both diff request ids are required", nil)
		return
	}
	changes, err := h.svc.Diff(r.Context(), leftID, rightID)
	if err != nil {
		if errors.Is(err, service.ErrNotResolved) {
			writeError(w, http.StatusConflict, "NOT_RESOLVED", "both parse requests must be resolved", nil)
			return
		}
		writeError(w, http.StatusNotFound, "NOT_FOUND", "parse request not found", nil)
		return
	}
	writeJSON(w, http.StatusOK, changes)
}
