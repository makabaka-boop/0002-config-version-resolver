package httpapi

import "config-version-resolver/internal/approval"

// SubmitRequest is the parsed body of a POST /api/v1/parses request.
type SubmitRequest struct {
	Packages []packageDTO `json:"packages"`
}

type packageDTO struct {
	Name         string          `json:"name"`
	Version      string          `json:"version"`
	Dependencies []dependencyDTO `json:"dependencies,omitempty"`
}

type dependencyDTO struct {
	Name       string `json:"name"`
	Constraint string `json:"constraint"`
}

// ParseStatusResponse is the response of GET /api/v1/parses/{id}.
type ParseStatusResponse struct {
	ID           string  `json:"id"`
	Status       string  `json:"status"`
	ErrorCode    string  `json:"error_code,omitempty"`
	ErrorMessage string  `json:"error_message,omitempty"`
	ResolvedAt   *string `json:"resolved_at,omitempty"`
}

// ParseListResponse is the paginated history response.
type ParseListResponse struct {
	Items []ParseStatusResponse `json:"items"`
	Total int                   `json:"total"`
	Page  int                   `json:"page"`
	Size  int                   `json:"size"`
}

// ResolutionResultResponse is a single locked result item.
type ResolutionResultResponse struct {
	PackageName   string `json:"package_name"`
	LockedVersion string `json:"locked_version"`
}

// ConflictResponse is a single conflict detail item.
type ConflictResponse struct {
	SubjectPackage string `json:"subject_package"`
	TargetPackage  string `json:"target_package"`
	ConstraintA    string `json:"constraint_a"`
	ConstraintB    string `json:"constraint_b"`
	Detail         string `json:"detail"`
}

// ApprovalResponse is the response shape shared by approval endpoints.
type ApprovalResponse struct {
	ID        string `json:"id"`
	RequestID string `json:"request_id"`
	Status    string `json:"status"`
	Requester string `json:"requester,omitempty"`
	Reviewer  string `json:"reviewer,omitempty"`
	Reason    string `json:"reason,omitempty"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
	DecidedAt string `json:"decided_at,omitempty"`
}

func approvalResponse(a *approval.Approval) ApprovalResponse {
	return ApprovalResponse{
		ID:        a.ID,
		RequestID: a.RequestID,
		Status:    string(a.Status),
		Requester: a.Requester,
		Reviewer:  a.Reviewer,
		Reason:    a.Reason,
		CreatedAt: a.CreatedAt,
		UpdatedAt: a.UpdatedAt,
		DecidedAt: a.DecidedAt,
	}
}
