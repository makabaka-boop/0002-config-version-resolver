package model

// AuditLog is an append-only record of a mutation on an entity.
type AuditLog struct {
	ID         string `json:"id"`
	EntityType string `json:"entity_type"`
	EntityID   string `json:"entity_id"`
	Action     string `json:"action"`
	BeforeJSON string `json:"before_json"`
	AfterJSON  string `json:"after_json"`
	CreatedAt  string `json:"created_at"`
}
