package models

import "time"

// NewsletterSubscriber is one email captured from the public site.
type NewsletterSubscriber struct {
	ID        string    `json:"id" bson:"_id,omitempty"`
	Email     string    `json:"email" bson:"email"`
	Source    string    `json:"source,omitempty" bson:"source,omitempty"`
	IP        string    `json:"ip,omitempty" bson:"ip,omitempty"`
	CreatedAt time.Time `json:"created_at" bson:"created_at"`
}
