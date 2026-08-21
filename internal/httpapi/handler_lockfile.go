package httpapi

import (
	"context"
	"errors"
	"io"
	"net/http"

	"config-version-resolver/internal/lockfile"
	"config-version-resolver/internal/service"
)

// HandleLockfileExport processes GET /api/v1/parses/{id}/lockfile, returning
// the deterministic lock file as application/json.
func (h *Handler) HandleLockfileExport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed", nil)
		return
	}
	data, err := h.svc.ExportLockfile(r.Context(), r.PathValue("id"))
	if err != nil {
		writeLockfileError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

// HandleLockfileImport processes POST /api/v1/parses/{id}/lockfile, validating
// the request body as a lock file and reporting whether it matches the stored
// locked results.
func (h *Handler) HandleLockfileImport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed", nil)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_LOCKFILE", "unable to read lockfile body", nil)
		return
	}
	ctx := lockfileImportContext(r.Context())
	matched, err := h.svc.ValidateLockfile(ctx, r.PathValue("id"), body)
	if err != nil {
		if errors.Is(err, lockfile.ErrInvalidFormat) {
			writeError(w, http.StatusBadRequest, "INVALID_LOCKFILE", err.Error(), nil)
			return
		}
		writeLockfileError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"valid": matched})
}

// lockfileImportContext derives the context used for lockfile processing.
func lockfileImportContext(parent context.Context) context.Context {
	deadline, ok := parent.Deadline()
	if !ok {
		return parent
	}
	child, cancel := context.WithDeadline(parent, deadline)
	defer cancel()
	return child
}

func writeLockfileError(w http.ResponseWriter, err error) {
	if errors.Is(err, service.ErrNotResolved) {
		writeError(w, http.StatusConflict, "NOT_RESOLVED", "parse request is not resolved", nil)
		return
	}
	writeError(w, http.StatusNotFound, "NOT_FOUND", "parse request not found", nil)
}
