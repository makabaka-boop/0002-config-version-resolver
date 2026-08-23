package httpapi

import (
	"errors"
	"net/http"

	"config-version-resolver/internal/service"
)

// HandleGraph processes GET /api/v1/parses/{id}/graph, returning the node/edge
// dependency graph for a RESOLVED request.
func (h *Handler) HandleGraph(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed", nil)
		return
	}
	g, err := h.svc.GetGraph(r.Context(), r.PathValue("id"))
	if err != nil {
		if errors.Is(err, service.ErrNotResolved) {
			writeError(w, http.StatusConflict, "NOT_RESOLVED", "parse request is not resolved", nil)
			return
		}
		writeError(w, http.StatusNotFound, "NOT_FOUND", "parse request not found", nil)
		return
	}
	writeJSON(w, http.StatusOK, g)
}
