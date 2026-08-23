package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"config-version-resolver/internal/model"
	"config-version-resolver/internal/service"
)

// Handler holds the service dependency and serves HTTP requests.
type Handler struct {
	svc *service.Service
}

// NewHandler builds a Handler.
func NewHandler(svc *service.Service) *Handler {
	return &Handler{svc: svc}
}

func decodeSubmitRequest(r *http.Request) (SubmitRequest, error) {
	var body SubmitRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		return SubmitRequest{}, err
	}
	return body, nil
}

func packagesFromRequest(body SubmitRequest) []model.Package {
	packages := make([]model.Package, 0, len(body.Packages))
	for _, p := range body.Packages {
		deps := make([]model.Dependency, 0, len(p.Dependencies))
		for _, d := range p.Dependencies {
			deps = append(deps, model.Dependency{
				Name:       d.Name,
				Constraint: d.Constraint,
			})
		}
		packages = append(packages, model.Package{
			Name:         p.Name,
			Version:      p.Version,
			Dependencies: deps,
		})
	}
	return packages
}

// HandleSubmit processes POST /api/v1/parses.
func (h *Handler) HandleSubmit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed", nil)
		return
	}
	body, err := decodeSubmitRequest(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "request body is not valid JSON", []ErrorDetail{{Field: "body", Message: err.Error()}})
		return
	}

	packages := packagesFromRequest(body)

	id, status, err := h.svc.Submit(r.Context(), packages)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "internal error", nil)
		return
	}

	code := http.StatusCreated
	if status == model.StatusRejected {
		if req, gerr := h.svc.Get(r.Context(), id); gerr == nil && req.ErrorCode == "EMPTY_MANIFEST" {
			code = http.StatusUnprocessableEntity
		} else {
			code = http.StatusBadRequest
		}
	}

	writeJSON(w, code, map[string]any{"id": id, "status": string(status)})
}

// HandleGet processes GET /api/v1/parses/{id}.
func (h *Handler) HandleGet(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed", nil)
		return
	}
	id := r.PathValue("id")
	req, err := h.svc.Get(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "parse request not found", nil)
		return
	}
	writeJSON(w, http.StatusOK, ParseStatusResponse{
		ID:           req.ID,
		Status:       string(req.Status),
		ErrorCode:    req.ErrorCode,
		ErrorMessage: req.ErrorMessage,
		ResolvedAt:   req.ResolvedAt,
	})
}

// HandleResult processes GET /api/v1/parses/{id}/result.
func (h *Handler) HandleResult(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed", nil)
		return
	}
	id := r.PathValue("id")
	results, err := h.svc.GetResult(r.Context(), id)
	if err != nil {
		if errors.Is(err, service.ErrNotResolved) {
			writeError(w, http.StatusConflict, "NOT_RESOLVED", "parse request is not resolved", nil)
			return
		}
		writeError(w, http.StatusNotFound, "NOT_FOUND", "parse request not found", nil)
		return
	}
	items := make([]ResolutionResultResponse, 0, len(results))
	for _, rr := range results {
		items = append(items, ResolutionResultResponse{PackageName: rr.PackageName, LockedVersion: rr.LockedVersion})
	}
	writeJSON(w, http.StatusOK, items)
}

// HandleConflicts processes GET /api/v1/parses/{id}/conflicts.
func (h *Handler) HandleConflicts(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed", nil)
		return
	}
	id := r.PathValue("id")
	conflicts, err := h.svc.GetConflicts(r.Context(), id)
	if err != nil {
		if errors.Is(err, service.ErrNoConflict) {
			writeError(w, http.StatusConflict, "NO_CONFLICT", "parse request has no conflicts", nil)
			return
		}
		writeError(w, http.StatusNotFound, "NOT_FOUND", "parse request not found", nil)
		return
	}
	items := make([]ConflictResponse, 0, len(conflicts))
	for _, c := range conflicts {
		items = append(items, ConflictResponse{
			SubjectPackage: c.SubjectPackage,
			TargetPackage:  c.TargetPackage,
			ConstraintA:    c.ConstraintA,
			ConstraintB:    c.ConstraintB,
			Detail:         c.Detail,
		})
	}
	writeJSON(w, http.StatusOK, items)
}

// HandleList processes GET /api/v1/parses.
func (h *Handler) HandleList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed", nil)
		return
	}
	pg := paginationFromQuery(r)
	status := r.URL.Query().Get("status")

	items, total, err := h.svc.List(r.Context(), status, pg.page, pg.size)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "internal error", nil)
		return
	}
	resp := ParseListResponse{
		Items: make([]ParseStatusResponse, 0, len(items)),
		Total: total,
		Page:  pg.page,
		Size:  pg.size,
	}
	for _, it := range items {
		resp.Items = append(resp.Items, ParseStatusResponse{
			ID:           it.ID,
			Status:       string(it.Status),
			ErrorCode:    it.ErrorCode,
			ErrorMessage: it.ErrorMessage,
			ResolvedAt:   it.ResolvedAt,
		})
	}
	writeJSON(w, http.StatusOK, resp)
}

// HandleAudit processes GET /api/v1/parses/{id}/audit.
func (h *Handler) HandleAudit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed", nil)
		return
	}
	id := r.PathValue("id")
	logs, err := h.svc.GetAudit(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "parse request not found", nil)
		return
	}
	writeJSON(w, http.StatusOK, logs)
}
