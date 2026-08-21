package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"config-version-resolver/internal/approval"
	"config-version-resolver/internal/service"
)

// approvalRequest is the body of an approval create/decision request.
type approvalRequest struct {
	Requester string `json:"requester,omitempty"`
	Reviewer  string `json:"reviewer,omitempty"`
	Reason    string `json:"reason,omitempty"`
}

type approvalErrorResponse struct {
	status  int
	code    string
	message string
}

// HandleCreateApproval processes POST /api/v1/parses/{id}/approval.
func (h *Handler) HandleCreateApproval(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed", nil)
		return
	}
	var body approvalRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "request body is not valid JSON", []ErrorDetail{{Field: "body", Message: err.Error()}})
		return
	}
	a, err := h.svc.CreateApproval(r.Context(), r.PathValue("id"), body.Requester)
	if err != nil {
		writeApprovalError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, a)
}

// HandleGetApproval processes GET /api/v1/parses/{id}/approval.
func (h *Handler) HandleGetApproval(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed", nil)
		return
	}
	a, err := h.svc.GetApproval(r.Context(), r.PathValue("id"))
	if err != nil {
		if errors.Is(err, approval.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "approval not found", nil)
			return
		}
		writeError(w, http.StatusNotFound, "NOT_FOUND", "parse request not found", nil)
		return
	}
	writeJSON(w, http.StatusOK, a)
}

// HandleApprove processes POST /api/v1/approvals/{id}/approve.
func (h *Handler) HandleApprove(w http.ResponseWriter, r *http.Request) {
	h.handleDecision(w, r, true)
}

// HandleReject processes POST /api/v1/approvals/{id}/reject.
func (h *Handler) HandleReject(w http.ResponseWriter, r *http.Request) {
	h.handleDecision(w, r, false)
}

func (h *Handler) handleDecision(w http.ResponseWriter, r *http.Request, approve bool) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed", nil)
		return
	}
	var body approvalRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	_ = dec.Decode(&body)

	a, err := h.svc.DecideApproval(r.Context(), r.PathValue("id"), approve, body.Reviewer, body.Reason)
	if err != nil {
		writeApprovalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, a)
}

// HandleListApprovals processes GET /api/v1/approvals?page=&size=&status=,
// returning the paginated reviewer dashboard.
func (h *Handler) HandleListApprovals(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed", nil)
		return
	}
	pg := paginationFromQuery(r)
	status := approval.Status(r.URL.Query().Get("status"))
	items, total, err := h.svc.ListApprovals(r.Context(), status, pg.page, pg.size)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "internal error", nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items,
		"total": total,
		"page":  pg.page,
		"size":  pg.size,
	})
}

func writeApprovalError(w http.ResponseWriter, err error) {
	response := classifyApprovalError(err)
	writeError(w, response.status, response.code, response.message, nil)
}

func classifyApprovalError(err error) approvalErrorResponse {
	switch {
	case errors.Is(err, service.ErrNotResolved):
		return approvalErrorResponse{http.StatusConflict, "NOT_RESOLVED", "parse request is not resolved"}
	case errors.Is(err, approval.ErrNotFound):
		return approvalErrorResponse{http.StatusNotFound, "NOT_FOUND", "approval not found"}
	case errors.Is(err, approval.ErrInvalidTransition):
		return approvalErrorResponse{http.StatusConflict, "APPROVAL_TRANSITION", "approval cannot be decided in its current state"}
	default:
		return approvalErrorResponse{http.StatusInternalServerError, "INTERNAL_ERROR", "internal error"}
	}
}
