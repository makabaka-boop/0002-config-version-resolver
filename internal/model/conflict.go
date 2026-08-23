package model

// ConflictDetail records an incompatible pair of constraints on the same dependency.
type ConflictDetail struct {
	ID             string `json:"id"`
	RequestID      string `json:"request_id"`
	SubjectPackage string `json:"subject_package"`
	TargetPackage  string `json:"target_package"`
	ConstraintA    string `json:"constraint_a"`
	ConstraintB    string `json:"constraint_b"`
	Detail         string `json:"detail"`
}
