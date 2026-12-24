package models

import "time"

// Score status values. A score is only usable for an admission comparison when
// Status is "evaluated", Complete is true and Expired is false.
const (
	ScoreStatusEvaluated = "evaluated"
	ScoreStatusPending   = "pending"
	ScoreStatusPartial   = "partial"
	ScoreStatusExpired   = "expired"
)

// GREScore is the student's latest scored full-length GRE attempt, mirrored
// read-only from the TRU Achievable database (gre_db.test_allocations).
type GREScore struct {
	Overall    int       `json:"overall"`
	Quant      int       `json:"quant"`
	Verbal     int       `json:"verbal"`
	AWA        float64   `json:"awa,omitempty"`
	TestType   string    `json:"test_type,omitempty"`
	TakenAt    time.Time `json:"taken_at"`
	Status     string    `json:"status,omitempty"`
	Complete   bool      `json:"complete"`
	Expired    bool      `json:"expired,omitempty"`
	ValidUntil time.Time `json:"valid_until,omitempty"`
	AttemptID  string    `json:"attempt_id,omitempty"`
}

// IELTSScore is one IELTS attempt. Sections are never merged across attempts:
// a complete attempt is required for an admission comparison. A partial
// attempt is still returned so the UI can say what is missing.
type IELTSScore struct {
	Overall    float64   `json:"overall"`
	Listening  float64   `json:"listening,omitempty"`
	Reading    float64   `json:"reading,omitempty"`
	Writing    float64   `json:"writing,omitempty"`
	Speaking   float64   `json:"speaking,omitempty"`
	Complete   bool      `json:"complete"`
	Status     string    `json:"status,omitempty"`
	Expired    bool      `json:"expired,omitempty"`
	TakenAt    time.Time `json:"taken_at"`
	ValidUntil time.Time `json:"valid_until,omitempty"`
	AttemptID  string    `json:"attempt_id,omitempty"`
	Module     string    `json:"module,omitempty"`
}

// TOEFLScore is one TOEFL attempt. Reading and Listening are auto-scored and
// make up the Objective subtotal (0-60). The Overall total (0-120) is only
// populated when Writing and Speaking have also been evaluated. Until then the
// attempt is Pending and must not be compared with a university minimum.
type TOEFLScore struct {
	Overall      int       `json:"overall"`
	Reading      int       `json:"reading,omitempty"`
	Listening    int       `json:"listening,omitempty"`
	Writing      int       `json:"writing,omitempty"`
	Speaking     int       `json:"speaking,omitempty"`
	Objective    int       `json:"objective,omitempty"`
	Complete     bool      `json:"complete"`
	Pending      bool      `json:"pending,omitempty"`
	Status       string    `json:"status,omitempty"`
	ResultStatus string    `json:"result_status,omitempty"`
	Expired      bool      `json:"expired,omitempty"`
	TakenAt      time.Time `json:"taken_at"`
	ValidUntil   time.Time `json:"valid_until,omitempty"`
	AttemptID    string    `json:"attempt_id,omitempty"`
	Format       string    `json:"format,omitempty"`
}

// ScoreVersion changes when the score shape or comparison rules change, so a
// stored survey snapshot can be identified as old.
const ScoreVersion = "2026-12-08"

// TestScores is the snapshot of a student's standardised-test results used by
// the Find Your Fit survey and its recommendations.
type TestScores struct {
	Version   string      `json:"version,omitempty"`
	Source    string      `json:"source"`
	FetchedAt time.Time   `json:"fetched_at"`
	GRE       *GREScore   `json:"gre,omitempty"`
	IELTS     *IELTSScore `json:"ielts,omitempty"`
	TOEFL     *TOEFLScore `json:"toefl,omitempty"`
}

// HasAny reports whether at least one test attempt was found. It does not mean
// the attempt is complete or usable for admission comparison.
func (t *TestScores) HasAny() bool {
	if t == nil {
		return false
	}
	if t.GRE != nil && (t.GRE.Overall > 0 || t.GRE.Complete) {
		return true
	}
	if t.IELTS != nil && (t.IELTS.Overall > 0 || t.IELTS.Complete ||
		t.IELTS.Listening > 0 || t.IELTS.Reading > 0 || t.IELTS.Writing > 0 || t.IELTS.Speaking > 0) {
		return true
	}
	if t.TOEFL != nil && (t.TOEFL.Overall > 0 || t.TOEFL.Objective > 0 ||
		t.TOEFL.Reading > 0 || t.TOEFL.Listening > 0 || t.TOEFL.Writing > 0 || t.TOEFL.Speaking > 0) {
		return true
	}
	return false
}

// Usable reports whether any score can be used for an admission comparison.
func (t *TestScores) Usable() bool {
	if t == nil {
		return false
	}
	if t.GRE != nil && t.GRE.Complete && !t.GRE.Expired && t.GRE.Overall > 0 {
		return true
	}
	if t.IELTS != nil && t.IELTS.Complete && !t.IELTS.Expired && t.IELTS.Overall > 0 {
		return true
	}
	if t.TOEFL != nil && t.TOEFL.Complete && !t.TOEFL.Expired && t.TOEFL.Overall > 0 {
		return true
	}
	return false
}
