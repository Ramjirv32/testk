package models

import "time"

// ---------------------------------------------------------------------------
// Subscription plans — admin CRUD + student plan selection (billing)
// ---------------------------------------------------------------------------

// PlanUpsertRequest is the payload for creating/updating a subscription plan.
// Mirrors Laravel's StoreSubscriptionDetailRequest.
type PlanUpsertRequest struct {
	PlanName              string   `json:"plan_name"`
	PlanAmount            float64  `json:"plan_amount"`
	PlanDetails           string   `json:"plan_details"`
	PlanStatus            string   `json:"plan_status"`
	PlanDuration          int      `json:"plan_duration"`
	DurationType          string   `json:"duration_type"`
	DiscountPercent       float64  `json:"discount_percent"`
	FindYourFitLimit      int      `json:"find_your_fit_limit"`
	SearchUniversityLimit int      `json:"search_university_limit"`
	Features              []string `json:"features,omitempty"`
}

// PlanOption is one card in the student plan picker.
type PlanOption struct {
	ID                    string   `json:"id"`
	PlanName              string   `json:"plan_name"`
	PlanAmount            float64  `json:"plan_amount"`
	FinalAmount           float64  `json:"final_amount"`
	PlanDetails           string   `json:"plan_details"`
	PlanStatus            string   `json:"plan_status"`
	PlanDuration          int      `json:"plan_duration"`
	DurationType          string   `json:"duration_type"`
	DiscountPercent       float64  `json:"discount_percent"`
	FindYourFitLimit      int      `json:"find_your_fit_limit"`
	SearchUniversityLimit int      `json:"search_university_limit"`
	Features              []string `json:"features,omitempty"`
	IsCurrent             bool     `json:"is_current"`
}

// PlanChangeRequest selects a plan (the old app had no payment gateway, so the
// subscription is recorded with the payment method that was actually used).
type PlanChangeRequest struct {
	PlanID        string `json:"plan_id"`
	PaymentMethod string `json:"payment_method"`
}

// SubscriptionHistoryRow is one row of a student's billing history.
type SubscriptionHistoryRow struct {
	ID            string  `json:"id"`
	PlanID        string  `json:"plan_id"`
	PlanName      string  `json:"plan_name"`
	PlanAmount    float64 `json:"plan_amount"`
	DurationType  string  `json:"duration_type"`
	PlanDuration  int     `json:"plan_duration"`
	StartDate     string  `json:"start_date"`
	EndDate       string  `json:"end_date"`
	Status        string  `json:"status"`
	PaymentMethod string  `json:"payment_method"`
	CreatedAt     string  `json:"created_at"`
}

// ---------------------------------------------------------------------------
// Enquiry admin lists — port of EnquireDetailsController
// ---------------------------------------------------------------------------

type AdminEnquiryRow struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	Email          string    `json:"email"`
	PhoneNumber    string    `json:"phone_number"`
	Subject        string    `json:"subject,omitempty"`
	Message        string    `json:"message"`
	EnquireAbout   string    `json:"enquire_about,omitempty"`
	Status         string    `json:"status"`
	UniversityID   string    `json:"university_id,omitempty"`
	UniversityName string    `json:"university_name,omitempty"`
	RegisteredUser string    `json:"registered_user,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
	AdminReply     string    `json:"admin_reply,omitempty"`
	RepliedAt      time.Time `json:"replied_at,omitempty"`
	RepliedBy      string    `json:"replied_by,omitempty"`
}

// ---------------------------------------------------------------------------
// Attendance master data — port of Attendance + university_attendances
// ---------------------------------------------------------------------------

type Attendance struct {
	ID          string    `json:"id" bson:"_id,omitempty"`
	Name        string    `json:"name" bson:"name"`
	Description string    `json:"description,omitempty" bson:"description,omitempty"`
	Status      string    `json:"status" bson:"status"`
	CreatedAt   time.Time `json:"created_at,omitempty" bson:"created_at,omitempty"`
	UpdatedAt   time.Time `json:"updated_at,omitempty" bson:"updated_at,omitempty"`
}

// CollegeAttendance is the Mongo equivalent of the university_attendances
// pivot: one row per college holding the selected attendance ids.
type CollegeAttendance struct {
	CollegeID     string    `json:"college_id" bson:"_id"`
	CollegeName   string    `json:"college_name" bson:"college_name"`
	AttendanceIDs []string  `json:"attendance_ids" bson:"attendance_ids"`
	UpdatedAt     time.Time `json:"updated_at" bson:"updated_at"`
}

type AttendanceRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Status      string `json:"status"`
}

type CollegeAttendanceRequest struct {
	CollegeName   string   `json:"college_name"`
	AttendanceIDs []string `json:"attendance_ids"`
}

type CollegeOption struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (r AdminEnquiryRow) MarshalJSON() ([]byte, error) {
	type alias AdminEnquiryRow
	return marshalWithNullTimes(alias(r), map[string]time.Time{
		"replied_at": r.RepliedAt,
	})
}
