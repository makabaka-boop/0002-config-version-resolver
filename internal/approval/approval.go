// Package approval implements the post-resolution review gate. After a request
// reaches RESOLVED it may enter a pending review; production use is gated on an
// explicit approval decision by a reviewer.
package approval

import "errors"

// Status is the lifecycle state of an approval review.
type Status string

const (
	// StatusPending means the review is awaiting a decision.
	StatusPending Status = "PENDING"
	// StatusApproved means a reviewer accepted the resolution for production use.
	StatusApproved Status = "APPROVED"
	// StatusRejected means a reviewer declined the resolution.
	StatusRejected Status = "REJECTED"
)

// ErrNotFound is returned when a referenced approval does not exist.
var ErrNotFound = errors.New("approval not found")

// ErrInvalidTransition is returned when a decision targets a non-pending review.
var ErrInvalidTransition = errors.New("invalid approval transition")

// Approval is a review record attached to a RESOLVED parse request.
type Approval struct {
	ID        string `json:"id"`
	RequestID string `json:"request_id"`
	Status    Status `json:"status"`
	Requester string `json:"requester,omitempty"`
	Reviewer  string `json:"reviewer,omitempty"`
	Reason    string `json:"reason,omitempty"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
	DecidedAt string `json:"decided_at,omitempty"`
}

// IsTerminal reports whether the review has reached a final decision.
func (s Status) IsTerminal() bool {
	return s == StatusApproved || s == StatusRejected
}
