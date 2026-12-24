package models

import "time"

// AuditEntry is one administrative action, kept for accountability: who did
// what to which record, when, and from where.
type AuditEntry struct {
	ID         string                 `json:"id" bson:"_id,omitempty"`
	ActorID    string                 `json:"actor_id" bson:"actor_id"`
	ActorEmail string                 `json:"actor_email" bson:"actor_email"`
	Action     string                 `json:"action" bson:"action"`
	Entity     string                 `json:"entity" bson:"entity"`
	EntityID   string                 `json:"entity_id,omitempty" bson:"entity_id,omitempty"`
	Meta       map[string]interface{} `json:"meta,omitempty" bson:"meta,omitempty"`
	IP         string                 `json:"ip,omitempty" bson:"ip,omitempty"`
	CreatedAt  time.Time              `json:"created_at" bson:"created_at"`
}
