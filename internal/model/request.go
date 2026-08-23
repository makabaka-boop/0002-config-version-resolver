package model

// Status is the lifecycle state of a ParseRequest.
type Status string

const (
	StatusPending    Status = "PENDING"
	StatusResolving  Status = "RESOLVING"
	StatusResolved   Status = "RESOLVED"
	StatusConflicted Status = "CONFLICTED"
	StatusRejected   Status = "REJECTED"
)

// IsTerminal reports whether the status is one of the terminal states.
func (s Status) IsTerminal() bool {
	return s == StatusResolved || s == StatusConflicted || s == StatusRejected
}

// ParseRequest is the persisted record for a single parse submission.
type ParseRequest struct {
	ID            string  `json:"id"`
	InputManifest string  `json:"input_manifest"`
	InputHash     string  `json:"input_hash"`
	Status        Status  `json:"status"`
	ErrorCode     string  `json:"error_code,omitempty"`
	ErrorMessage  string  `json:"error_message,omitempty"`
	CreatedAt     string  `json:"created_at"`
	UpdatedAt     string  `json:"updated_at"`
	ResolvedAt    *string `json:"resolved_at,omitempty"`
}
