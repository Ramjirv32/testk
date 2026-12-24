package models

import "time"
import "strconv"

// ---------------------------------------------------------------------------
// Find-your-fit survey
// ---------------------------------------------------------------------------

// RankFilter is the university-ranking band the student asked for.
// Mode "top" means "world top N" (Max = N), "range" is an explicit band
// (Min..Max), "all" means any rank. A zero value is treated as "all".
type RankFilter struct {
	Mode string `json:"mode" bson:"mode,omitempty"`
	Min  int    `json:"min" bson:"min,omitempty"`
	Max  int    `json:"max" bson:"max,omitempty"`
}

// Label is the human form shown in history and result screens.
func (f *RankFilter) Label() string {
	if f == nil {
		return ""
	}
	switch f.Mode {
	case "top":
		return "Top " + strconv.Itoa(f.Max)
	case "range":
		return strconv.Itoa(f.Min) + "–" + strconv.Itoa(f.Max)
	case "ai":
		return "Decide by AI"
	}
	return ""
}

// StudentSurvey is one completed "Find Your Fit" submission. Field names follow
// the Laravel student_surveys table so an imported dump stays compatible.
type StudentSurvey struct {
	ID              string      `json:"id" bson:"_id,omitempty"`
	UserID          string      `json:"user_id" bson:"user_id"`
	CountryID       string      `json:"country_id" bson:"country_id"`
	DisciplineID    string      `json:"discipline_id" bson:"discipline_id"`
	DisciplineIDs   []string    `json:"discipline_ids,omitempty" bson:"discipline_ids,omitempty"`
	IntakeTargeting string      `json:"intake_targeting" bson:"intake_targeting"`
	RankFilter      *RankFilter `json:"rank_filter,omitempty" bson:"rank_filter,omitempty"`
	Scores          *TestScores `json:"scores,omitempty" bson:"scores,omitempty"`
	// ScoresError records a failed score lookup at submit time. The survey is
	// still saved, but the student must be told their scores were not included.
	ScoresError    string                       `json:"scores_error,omitempty" bson:"scores_error,omitempty"`
	Academic       *AcademicBackground          `json:"academic,omitempty" bson:"academic,omitempty"`
	Recommendation *StoredRecommendation        `json:"recommendation,omitempty" bson:"recommendation,omitempty"`
	Priorities     []string                     `json:"priorities" bson:"priorities"`
	Answers        map[string]map[string]string `json:"answers" bson:"answers"`
	CreatedAt      time.Time                    `json:"created_at" bson:"created_at"`
}

// SurveySubmitRequest is the payload posted by the Next.js wizard.
// DisciplineID stays for older clients; DisciplineIDs carries the multi-select.
type SurveySubmitRequest struct {
	CountryID       string      `json:"country_id"`
	DisciplineID    string      `json:"discipline_id"`
	DisciplineIDs   []string    `json:"discipline_ids"`
	IntakeTargeting string      `json:"intake_targeting"`
	RankFilter      *RankFilter `json:"rank_filter"`
	// SkipScores honours "continue without my test scores" in the wizard.
	SkipScores bool `json:"skip_scores"`
	// UseAI asks for the AI tier. It is now the default for every survey; the
	// field keeps older clients working and lets the controller decide.
	UseAI      bool                         `json:"use_ai"`
	Academic   *AcademicBackground          `json:"academic"`
	Priorities []string                     `json:"priorities"`
	Answers    map[string]map[string]string `json:"answers"`
}

// Discipline powers the survey's course dropdown and the shortlist matcher.
// Rows are seeded on first use from the curated list in services/student.
type Discipline struct {
	ID       string   `json:"id" bson:"_id,omitempty"`
	Name     string   `json:"name" bson:"name"`
	Keywords []string `json:"keywords,omitempty" bson:"keywords,omitempty"`
	Status   int      `json:"status" bson:"status"`
}

type SurveyMeta struct {
	Countries   []Option `json:"countries"`
	Disciplines []Option `json:"disciplines"`
}

type Option struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// ---------------------------------------------------------------------------
// Subscriptions (read-only port: plan name, dates and usage limits)
// ---------------------------------------------------------------------------

type SubscriptionDetail struct {
	ID                    string   `json:"id" bson:"_id,omitempty"`
	PlanName              string   `json:"plan_name" bson:"plan_name"`
	PlanAmount            float64  `json:"plan_amount" bson:"plan_amount"`
	PlanDetails           string   `json:"plan_details" bson:"plan_details"`
	PlanStatus            string   `json:"plan_status" bson:"plan_status"`
	PlanDuration          int      `json:"plan_duration" bson:"plan_duration"`
	DurationType          string   `json:"duration_type" bson:"duration_type"`
	DiscountPercent       float64  `json:"discount_percent" bson:"discount_percent"`
	FindYourFitLimit      int      `json:"find_your_fit_limit" bson:"find_your_fit_limit"`
	SearchUniversityLimit int      `json:"search_university_limit" bson:"search_university_limit"`
	Features              []string `json:"features,omitempty" bson:"features,omitempty"`
	SubscriberCount       int64    `json:"subscriber_count,omitempty" bson:"-"`
}

type UserSubscription struct {
	ID             string    `json:"id" bson:"_id,omitempty"`
	UserID         string    `json:"user_id" bson:"user_id"`
	SubscriptionID string    `json:"subscription_id" bson:"subscription_id"`
	PlanStartDate  time.Time `json:"plan_start_date" bson:"plan_start_date"`
	PlanEndDate    time.Time `json:"plan_end_date" bson:"plan_end_date"`
	Status         string    `json:"status" bson:"status"`
	PaymentMethod  string    `json:"payment_method" bson:"payment_method"`
	CanceledAt     time.Time `json:"canceled_at,omitempty" bson:"canceled_at,omitempty"`
	// CancelAtPeriodEnd keeps the paid plan usable until PlanEndDate.
	CancelAtPeriodEnd bool      `json:"cancel_at_period_end,omitempty" bson:"cancel_at_period_end,omitempty"`
	NextBillingDate   time.Time `json:"next_billing_date,omitempty" bson:"next_billing_date,omitempty"`
	CreatedAt         time.Time `json:"created_at,omitempty" bson:"created_at,omitempty"`

	// Scheduled downgrade (takes effect at the end of the current cycle).
	PendingPlanID      string    `json:"pending_plan_id,omitempty" bson:"pending_plan_id,omitempty"`
	PendingPlanName    string    `json:"pending_plan_name,omitempty" bson:"pending_plan_name,omitempty"`
	PendingEffectiveAt time.Time `json:"pending_effective_at,omitempty" bson:"pending_effective_at,omitempty"`
	PendingOrderID     string    `json:"pending_order_id,omitempty" bson:"pending_order_id,omitempty"`
}

// SubscriptionView is the dashboard-shaped summary of the active plan.
type SubscriptionView struct {
	PlanID            string  `json:"plan_id,omitempty"`
	PlanName          string  `json:"plan_name"`
	PlanAmount        float64 `json:"plan_amount"`
	PlanDetails       string  `json:"plan_details,omitempty"`
	PlanStartDate     string  `json:"plan_start_date"`
	PlanEndDate       string  `json:"plan_end_date"`
	PlanDuration      int     `json:"plan_duration,omitempty"`
	DurationType      string  `json:"duration_type,omitempty"`
	DiscountPercent   float64 `json:"discount_percent,omitempty"`
	Status            string  `json:"status"`
	CancelAtPeriodEnd bool    `json:"cancel_at_period_end,omitempty"`
	PaymentMethod     string  `json:"payment_method,omitempty"`
	FindYourFitLimit  int     `json:"find_your_fit_limit"`
	SurveysUsed       int     `json:"surveys_used"`
	PercentUsed       float64 `json:"percent_used"`

	// Downgrade scheduled for the end of the current cycle.
	PendingPlanID      string `json:"pending_plan_id,omitempty"`
	PendingPlanName    string `json:"pending_plan_name,omitempty"`
	PendingEffectiveAt string `json:"pending_effective_at,omitempty"`
	ActiveUntil        string `json:"active_until,omitempty"`

	// Discontinued is set when the subscribed plan was deleted/deactivated.
	// The student keeps access until PlanEndDate, then falls back to Free.
	Discontinued bool `json:"discontinued,omitempty"`
}

// ---------------------------------------------------------------------------
// Enquiries (Get In Touch)
// ---------------------------------------------------------------------------

type Enquiry struct {
	ID           string    `json:"id" bson:"_id,omitempty"`
	UserID       string    `json:"user_id" bson:"user_id"`
	Name         string    `json:"name" bson:"name"`
	Email        string    `json:"email" bson:"email"`
	PhoneNumber  string    `json:"phone_number" bson:"phone_number"`
	Subject      string    `json:"subject" bson:"subject"`
	Message      string    `json:"message" bson:"message"`
	EnquireAbout string    `json:"enquire_about" bson:"enquire_about"`
	UniversityID string    `json:"university_id,omitempty" bson:"university_id,omitempty"`
	Status       string    `json:"status" bson:"status"`
	CreatedAt    time.Time `json:"created_at" bson:"created_at"`

	// Admin reply (stored here; email delivery depends on SMTP being configured).
	AdminReply string    `json:"admin_reply,omitempty" bson:"admin_reply,omitempty"`
	RepliedAt  time.Time `json:"replied_at,omitempty" bson:"replied_at,omitempty"`
	RepliedBy  string    `json:"replied_by,omitempty" bson:"replied_by,omitempty"`
	UpdatedAt  time.Time `json:"updated_at,omitempty" bson:"updated_at,omitempty"`
}

// EnquiryRequest accepts both the Get In Touch form (subject/message) and the
// university enquiry form (phone_number/enquire_about).
type EnquiryRequest struct {
	Name         string `json:"name"`
	Email        string `json:"email"`
	Phone        string `json:"phone"`
	PhoneNumber  string `json:"phone_number"`
	Subject      string `json:"subject"`
	Message      string `json:"message"`
	EnquireAbout string `json:"enquire_about"`
	UniversityID string `json:"university_id"`
}

// ---------------------------------------------------------------------------
// Dashboard DTOs — shape consumed by app/(student)/student/page.tsx
// ---------------------------------------------------------------------------

type CountryRef struct {
	ID   string `json:"id,omitempty"`
	Name string `json:"name"`
}

type NameRef struct {
	ID   string `json:"id,omitempty"`
	Name string `json:"name"`
}

type DashboardProfile struct {
	Name    string      `json:"name"`
	Email   string      `json:"email"`
	PhoneNo string      `json:"phone_no"`
	Gender  string      `json:"gender"`
	Address string      `json:"address"`
	City    string      `json:"city"`
	State   string      `json:"state"`
	Pincode string      `json:"pincode"`
	Country *CountryRef `json:"country"`
	// Academic is the saved study level / GPA the survey prefills from.
	Academic  *AcademicBackground `json:"academic,omitempty"`
	CreatedAt time.Time           `json:"created_at"`
}

type SurveyView struct {
	ID              string                       `json:"id"`
	CountryID       string                       `json:"country_id"`
	DisciplineID    string                       `json:"discipline_id"`
	DisciplineIDs   []string                     `json:"discipline_ids,omitempty"`
	IntakeTargeting string                       `json:"intake_targeting"`
	RankFilter      *RankFilter                  `json:"rank_filter,omitempty"`
	Scores          *TestScores                  `json:"scores,omitempty"`
	ScoresError     string                       `json:"scores_error,omitempty"`
	Academic        *AcademicBackground          `json:"academic,omitempty"`
	Recommendation  *StoredRecommendation        `json:"recommendation,omitempty"`
	Priorities      []string                     `json:"priorities"`
	Answers         map[string]map[string]string `json:"answers"`
	Country         *CountryRef                  `json:"country"`
	Discipline      *NameRef                     `json:"discipline"`
	Disciplines     []NameRef                    `json:"disciplines,omitempty"`
	CreatedAt       time.Time                    `json:"created_at"`
}

// AcademicBackground is what the student is applying with. Only the level is
// used to filter; the GPA is context for the model because the catalogue
// publishes no numeric academic thresholds.
type AcademicBackground struct {
	Level    string  `json:"level,omitempty" bson:"level,omitempty"` // bachelor|master|doctorate
	Field    string  `json:"field,omitempty" bson:"field,omitempty"`
	GPAScore float64 `json:"gpa_score,omitempty" bson:"gpa_score,omitempty"`
	GPAScale float64 `json:"gpa_scale,omitempty" bson:"gpa_scale,omitempty"`
	Backlogs int     `json:"backlogs,omitempty" bson:"backlogs,omitempty"`
}

// StoredRecommendation freezes what the student saw: the ordered college ids,
// the one-line reasons and which tier produced them. Storing it keeps history
// accurate without paying for another LLM call on every page view.
type StoredRecommendation struct {
	Tier          string            `json:"tier" bson:"tier"`
	CollegeIDs    []string          `json:"college_ids" bson:"college_ids"`
	TopCollegeIDs []string          `json:"top_college_ids,omitempty" bson:"top_college_ids,omitempty"`
	Reasons       map[string]string `json:"reasons,omitempty" bson:"reasons,omitempty"`
	Note          string            `json:"note,omitempty" bson:"note,omitempty"`
	Model         string            `json:"model,omitempty" bson:"model,omitempty"`
	CreatedAt     time.Time         `json:"created_at" bson:"created_at"`
}

type ShortlistUniversity struct {
	ID            string      `json:"id"`
	Name          string      `json:"name"`
	Logo          *string     `json:"logo"`
	Address       string      `json:"address"`
	CountryName   string      `json:"country_name"`
	Attendances   []string    `json:"attendances"`
	GlobalRanking interface{} `json:"global_ranking"`
	URL           string      `json:"url"`
	// ScoreFit is "meets" / "below" / "unknown"; empty when the student has no
	// IELTS band to compare with.
	ScoreFit  string `json:"score_fit,omitempty"`
	ScoreNote string `json:"score_note,omitempty"`
	// Reason is the AI's one-line justification when the AI tier ranked it.
	Reason string `json:"reason,omitempty"`
	// LevelNote says whether the college teaches the level the student asked for.
	LevelNote string `json:"level_note,omitempty"`
}

type DashboardChart struct {
	Labels []string `json:"labels"`
	Data   []int    `json:"data"`
}

type CareerSurveyRef struct {
	ID         string `json:"id"`
	HasResults bool   `json:"has_results"`
}

// CollegeHighlight is one fact shown in the dashboard's "at a glance" panel.
// Only facts present in the catalogue are produced — never placeholders.
type CollegeHighlight struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// CollegeGlance is the per-college pie/legend data used by the shortlist
// dropdown on the survey detail page. A shortlist row can be selected and its
// own statistics replace the chart without leaving the page.
type CollegeGlance struct {
	CollegeID   string             `json:"college_id"`
	CollegeName string             `json:"college_name"`
	Chart       *DashboardChart    `json:"chart"`
	Highlights  []CollegeHighlight `json:"highlights"`
}

type DashboardSummary struct {
	Profile      *DashboardProfile     `json:"profile"`
	SurveysTaken int                   `json:"surveys_taken"`
	Subscription *SubscriptionView     `json:"subscription"`
	LastSurvey   *SurveyView           `json:"last_survey"`
	Shortlist    []ShortlistUniversity `json:"shortlist"`
	Chart        *DashboardChart       `json:"chart"`
	// Highlights describe the top shortlisted college (max 5).
	Highlights    []CollegeHighlight `json:"highlights,omitempty"`
	HighlightsFor string             `json:"highlights_for,omitempty"`
	// Tier is "rag" when the AI ordered the list, "rules" otherwise.
	Tier         string           `json:"tier,omitempty"`
	Note         string           `json:"note,omitempty"`
	CareerSurvey *CareerSurveyRef `json:"career_survey"`
}

// StudentProfileUpdate is the Edit Profile offcanvas payload.
type StudentProfileUpdate struct {
	Name     string              `json:"name"`
	Email    string              `json:"email"`
	PhoneNo  string              `json:"phone_no"`
	Gender   string              `json:"gender"`
	Address  string              `json:"address"`
	City     string              `json:"city"`
	State    string              `json:"state"`
	Country  string              `json:"country"`
	Pincode  string              `json:"pincode"`
	Academic *AcademicBackground `json:"academic"`
}

func (e Enquiry) MarshalJSON() ([]byte, error) {
	type alias Enquiry
	return marshalWithNullTimes(alias(e), map[string]time.Time{
		"replied_at": e.RepliedAt,
		"updated_at": e.UpdatedAt,
	})
}
