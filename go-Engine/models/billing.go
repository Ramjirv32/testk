package models

import "time"

// SubscriptionOrder is one billing attempt / payment record. The old Laravel
// app had no gateway, so orders are recorded honestly and marked paid only
// after the explicit confirm step (mock payment for now, real gateway later).
type SubscriptionOrder struct {
	ID            string    `json:"id" bson:"_id,omitempty"`
	OrderNo       string    `json:"order_no,omitempty" bson:"order_no,omitempty"`
	UserID        string    `json:"user_id" bson:"user_id"`
	UserEmail     string    `json:"user_email,omitempty" bson:"user_email,omitempty"`
	UserName      string    `json:"user_name,omitempty" bson:"user_name,omitempty"`
	PlanID        string    `json:"plan_id" bson:"plan_id"`
	PlanName      string    `json:"plan_name" bson:"plan_name"`
	FromPlanID    string    `json:"from_plan_id,omitempty" bson:"from_plan_id,omitempty"`
	FromPlanName  string    `json:"from_plan_name,omitempty" bson:"from_plan_name,omitempty"`
	ChangeType    string    `json:"change_type" bson:"change_type"` // new, upgrade, downgrade, change
	Amount        float64   `json:"amount" bson:"amount"`
	Currency      string    `json:"currency" bson:"currency"`
	Status        string    `json:"status" bson:"status"` // pending, paid, failed, cancelled
	PaymentMethod string    `json:"payment_method" bson:"payment_method"`
	CreatedAt     time.Time `json:"created_at" bson:"created_at"`
	PaidAt        time.Time `json:"paid_at,omitempty" bson:"paid_at,omitempty"`
	EffectiveAt   time.Time `json:"effective_at" bson:"effective_at"`

	// Admin refund bookkeeping. Refunds are recorded (status-only); no payment
	// gateway call is made, matching the mock checkout this app uses.
	ExpiredAt time.Time `json:"expired_at,omitempty" bson:"expired_at,omitempty"`

	RefundedAt   time.Time `json:"refunded_at,omitempty" bson:"refunded_at,omitempty"`
	RefundAmount float64   `json:"refund_amount,omitempty" bson:"refund_amount,omitempty"`
	RefundReason string    `json:"refund_reason,omitempty" bson:"refund_reason,omitempty"`
	RefundedBy   string    `json:"refunded_by,omitempty" bson:"refunded_by,omitempty"`
}

// CheckoutSummary is returned before payment so the UI can render an order
// summary without mutating the subscription.
type CheckoutSummary struct {
	Order       *SubscriptionOrder `json:"order"`
	CurrentPlan *SubscriptionView  `json:"current_plan"`
	Plan        *PlanOption        `json:"plan"`
}

// AdminStudentRow is one row of the admin Students list.
type AdminStudentRow struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Email       string    `json:"email"`
	Phone       string    `json:"phone"`
	Country     string    `json:"country"`
	StudentType string    `json:"student_type"`
	Age         int       `json:"age"`
	Verified    bool      `json:"verified"`
	Disabled    bool      `json:"disabled"`
	PlanID      string    `json:"plan_id,omitempty"`
	PlanName    string    `json:"plan_name,omitempty"`
	PlanEnd     string    `json:"plan_end,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	LastLogin   time.Time `json:"last_login,omitempty"`
	Deleted     bool      `json:"deleted,omitempty"`
	DeletedAt   time.Time `json:"deleted_at,omitempty"`
}

// AdminStudentDetail powers the student detail drawer/page.
type AdminStudentDetail struct {
	Student       *AdminStudentRow       `json:"student"`
	Profile       map[string]interface{} `json:"profile"`
	Subscription  *SubscriptionView      `json:"subscription"`
	Surveys       []AdminSurveyRow       `json:"surveys"`
	CareerSurveys []AdminCareerSurveyRow `json:"career_surveys"`
	Tests         []AdminTestRow         `json:"tests"`
	Enquiries     []AdminEnquiryRow      `json:"enquiries"`
	Orders        []SubscriptionOrder    `json:"orders"`
}

type AdminSurveyRow struct {
	ID         string    `json:"id"`
	Country    string    `json:"country"`
	Discipline string    `json:"discipline"`
	Intake     string    `json:"intake"`
	Priorities []string  `json:"priorities"`
	Rating     int       `json:"rating,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
}

type AdminTestRow struct {
	ID        string    `json:"id"`
	Slug      string    `json:"slug"`
	Label     string    `json:"label"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`

	// Result linkage so the admin can open the full answer sheet.
	ResultID  string `json:"result_id,omitempty"`
	AttemptID string `json:"attempt_id,omitempty"`

	// Score summary. Only Cognitive has right/wrong answers; the others are
	// scoring instruments, so Outcome carries the type/category instead.
	Score      int     `json:"score"`
	MaxScore   int     `json:"max_score"`
	Percentage float64 `json:"percentage"`
	Outcome    string  `json:"outcome,omitempty"`

	// Integrity / termination details.
	Terminated        bool      `json:"terminated"`
	TerminationReason string    `json:"termination_reason,omitempty"`
	TerminatedAt      time.Time `json:"terminated_at,omitempty"`
	ViolationCount    int       `json:"violation_count"`
	TabSwitches       int       `json:"tab_switches"`
}

// SurveyRating is one student's feedback on a submitted survey.
type SurveyRating struct {
	ID        string    `json:"id" bson:"_id,omitempty"`
	SurveyID  string    `json:"survey_id" bson:"survey_id"`
	UserID    string    `json:"user_id" bson:"user_id"`
	Rating    int       `json:"rating" bson:"rating"`
	Comment   string    `json:"comment,omitempty" bson:"comment,omitempty"`
	CreatedAt time.Time `json:"created_at" bson:"created_at"`
	UpdatedAt time.Time `json:"updated_at" bson:"updated_at"`
}

type SurveyHistoryRow struct {
	ID           string    `json:"id"`
	CountryID    string    `json:"country_id"`
	CountryName  string    `json:"country_name"`
	DisciplineID string    `json:"discipline_id"`
	Discipline   string    `json:"discipline"`
	Disciplines  []string  `json:"disciplines,omitempty"`
	RankTarget   string    `json:"rank_target,omitempty"`
	Intake       string    `json:"intake_targeting"`
	Priorities   []string  `json:"priorities"`
	Shortlist    int       `json:"shortlist_count"`
	Rating       int       `json:"rating,omitempty"`
	Comment      string    `json:"rating_comment,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}

// AdminSubscriberRow is one row of the admin subscriber list.
type AdminSubscriberRow struct {
	ID            string  `json:"id"`
	UserID        string  `json:"user_id"`
	Name          string  `json:"name"`
	Email         string  `json:"email"`
	PlanID        string  `json:"plan_id"`
	PlanName      string  `json:"plan_name"`
	Amount        float64 `json:"amount"`
	StartDate     string  `json:"start_date"`
	EndDate       string  `json:"end_date"`
	Status        string  `json:"status"`
	PaymentMethod string  `json:"payment_method"`
}

// AdminSurveyListRow is one Find Your Fit submission in the admin Surveys list.
type AdminSurveyListRow struct {
	ID            string    `json:"id"`
	UserID        string    `json:"user_id"`
	StudentName   string    `json:"student_name"`
	StudentEmail  string    `json:"student_email"`
	Country       string    `json:"country"`
	Discipline    string    `json:"discipline"`
	Intake        string    `json:"intake"`
	Priorities    []string  `json:"priorities"`
	Rating        int       `json:"rating,omitempty"`
	RatingComment string    `json:"rating_comment,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
}

// AdminCareerSurveyRow is one career-interest survey submission.
type AdminCareerSurveyRow struct {
	ID           string     `json:"id"`
	UserID       string     `json:"user_id"`
	StudentName  string     `json:"student_name"`
	StudentEmail string     `json:"student_email"`
	Answered     int        `json:"answered"`
	TopCategory  string     `json:"top_category"`
	CreatedAt    time.Time  `json:"created_at"`
	ViewedAt     *time.Time `json:"viewed_at,omitempty"`
	ViewedBy     string     `json:"viewed_by,omitempty"`
}

// CollegeMappingRow is one college -> attendance-types mapping.
type CollegeMappingRow struct {
	CollegeID       string    `json:"college_id"`
	CollegeName     string    `json:"college_name"`
	AttendanceIDs   []string  `json:"attendance_ids"`
	AttendanceNames []string  `json:"attendance_names"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// MarshalJSON keeps optional timestamps honest: a zero time is null, never
// "0001-01-01T00:00:00Z".
func (o SubscriptionOrder) MarshalJSON() ([]byte, error) {
	type alias SubscriptionOrder
	return marshalWithNullTimes(alias(o), map[string]time.Time{
		"paid_at":     o.PaidAt,
		"expired_at":  o.ExpiredAt,
		"refunded_at": o.RefundedAt,
	})
}

func (r AdminStudentRow) MarshalJSON() ([]byte, error) {
	type alias AdminStudentRow
	return marshalWithNullTimes(alias(r), map[string]time.Time{
		"last_login": r.LastLogin,
		"deleted_at": r.DeletedAt,
	})
}
