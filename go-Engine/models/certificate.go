package models

import "time"

// Certificate is a server-issued completion certificate for one test result.
// The PDF is stored at issue time and the certificate number doubles as the
// public verification key.
// CertificateDetail is one label/value pair printed in the certificate's
// detail strip (test sections, scores, duration...). Stored with the
// certificate so a re-download always shows what was issued.
type CertificateDetail struct {
	Label string `json:"label" bson:"label"`
	Value string `json:"value" bson:"value"`
}

type Certificate struct {
	ID         string              `json:"id" bson:"_id,omitempty"`
	CertNo     string              `json:"cert_no" bson:"cert_no"`
	UserID     string              `json:"user_id" bson:"user_id"`
	UserName   string              `json:"user_name" bson:"user_name"`
	UserEmail  string              `json:"user_email,omitempty" bson:"user_email,omitempty"`
	TestSlug   string              `json:"test_slug" bson:"test_slug"`
	TestName   string              `json:"test_name" bson:"test_name"`
	ResultID   string              `json:"result_id" bson:"result_id"`
	Outcome    string              `json:"outcome,omitempty" bson:"outcome,omitempty"`
	Score      int                 `json:"score,omitempty" bson:"score,omitempty"`
	MaxScore   int                 `json:"max_score,omitempty" bson:"max_score,omitempty"`
	Percentage float64             `json:"percentage,omitempty" bson:"percentage,omitempty"`
	Details    []CertificateDetail `json:"details,omitempty" bson:"details,omitempty"`
	IssuedAt   time.Time           `json:"issued_at" bson:"issued_at"`
	Revoked    bool                `json:"revoked" bson:"revoked"`
	RevokedAt  time.Time           `json:"revoked_at,omitempty" bson:"revoked_at,omitempty"`
	PDF        []byte              `json:"-" bson:"pdf"`
	Downloaded int                 `json:"downloaded" bson:"downloaded"`
	CreatedAt  time.Time           `json:"created_at" bson:"created_at"`
}
