package assessmentsvc

import (
	"context"
	"errors"
	"fmt"
	"gobackend/config"
	"gobackend/models"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var TestDurationsMins = map[string]int{
	"mbti":         45,
	"cognitive":    40,
	"psychometric": 10,
	"pescio":       20,
	"behavioral":   10,
}

// TestQuestionCounts is the single server-side source of truth for the
// instructions screen and the client timer seed.
var TestQuestionCounts = map[string]int{
	"mbti":         70,
	"cognitive":    60,
	"psychometric": 15,
	"pescio":       36,
	"behavioral":   15,
}

var TestLabels = map[string]string{
	"mbti":         "MBTI Test",
	"cognitive":    "Cognitive Test",
	"psychometric": "Psychometric Test",
	"pescio":       "PESCIO Test",
	"behavioral":   "Behavioral Test",
}

var testCollections = map[string]string{
	"mbti":         "mbti_registrations",
	"cognitive":    "cognitive_registrations",
	"psychometric": "psychometric_registrations",
	"pescio":       "pescio_registrations",
	"behavioral":   "behavioral_registrations",
}

type AttemptState struct {
	ID             string      `json:"id" bson:"_id"`
	AttemptID      string      `json:"attempt_id" bson:"attempt_id"`
	UserID         string      `json:"user_id" bson:"user_id"`
	Email          string      `json:"email,omitempty" bson:"email,omitempty"`
	Name           string      `json:"name,omitempty" bson:"name,omitempty"`
	Age            int         `json:"age,omitempty" bson:"age,omitempty"`
	StudentType    string      `json:"student_type,omitempty" bson:"student_type,omitempty"`
	Status         string      `json:"status" bson:"status"`
	CreatedAt      time.Time   `json:"created_at,omitempty" bson:"created_at,omitempty"`
	ApprovedAt     time.Time   `json:"approved_at,omitempty" bson:"approved_at,omitempty"`
	StartedAt      time.Time   `json:"started_at,omitempty" bson:"started_at,omitempty"`
	ExpiresAt      time.Time   `json:"expires_at,omitempty" bson:"expires_at,omitempty"`
	SavedAnswers   map[int]int `json:"saved_answers,omitempty" bson:"saved_answers,omitempty"`
	IntegrityFlags []string    `json:"integrity_flags,omitempty" bson:"integrity_flags,omitempty"`
	TabSwitches    int         `json:"tab_switches" bson:"tab_switches"`
	ViolationCount int         `json:"violation_count" bson:"violation_count"`
	ActiveTabID    string      `json:"-" bson:"active_tab_id,omitempty"`
	TabLastSeen    time.Time   `json:"-" bson:"tab_last_seen,omitempty"`
	Terminated     bool        `json:"terminated"`
	ResultID       string      `json:"result_id,omitempty" bson:"result_id,omitempty"`
	DurationMins   int         `json:"duration_mins"`
	SecondsLeft    int         `json:"seconds_left"`
	Expired        bool        `json:"expired"`
}

func regCol(slug string) (*mongo.Collection, int, error) {
	colName, ok := testCollections[slug]
	if !ok {
		return nil, 0, errors.New("unknown test type")
	}
	// TruDB is nil in unit tests (and on a failed startup) — every caller must
	// get a clean error, never a nil-pointer panic.
	if config.TruDB == nil {
		return nil, 0, errors.New("database not connected")
	}
	return config.TruDB.Collection(colName), TestDurationsMins[slug], nil
}

// StartOrResumeAttempt marks an approved attempt as in_progress on first start and returns current state.
func StartOrResumeAttempt(slug, userID, attemptID string) (*AttemptState, error) {
	col, dur, err := regCol(slug)
	if err != nil {
		return nil, err
	}
	ctx := context.Background()
	filter := bson.M{"user_id": userID, "status": bson.M{"$in": []string{"approved", "in_progress"}}}
	if attemptID != "" {
		filter["_id"] = attemptID
	}
	var st AttemptState
	err = col.FindOne(ctx, filter, options.FindOne().SetSort(bson.D{{Key: "created_at", Value: -1}})).Decode(&st)
	if err != nil {
		return nil, errors.New("no active attempt found")
	}
	now := time.Now()
	// Approved registrations have a limited start window. Once it lapses the
	// registration is expired server-side and can no longer be started — this
	// also unblocks re-registration instead of trapping the student.
	if st.StartedAt.IsZero() && st.Status == "approved" && ApprovalExpired(st.ApprovedAt, st.CreatedAt) {
		_, _ = col.UpdateOne(ctx, bson.M{"_id": st.ID}, bson.M{"$set": bson.M{
			"status":     "expired",
			"updated_at": now,
		}})
		return nil, errors.New("the start window for this approval has expired")
	}
	if st.StartedAt.IsZero() {
		// Atomic conditional start: only one concurrent caller may flip
		// approved -> in_progress. Two tabs racing here used to both write
		// their own started_at/expires_at and diverge the timer.
		st.StartedAt = now
		st.ExpiresAt = now.Add(time.Duration(dur) * time.Minute)
		st.Status = "in_progress"
		res, uerr := col.UpdateOne(ctx,
			bson.M{"_id": st.ID, "started_at": bson.M{"$in": bson.A{nil, time.Time{}}}, "status": bson.M{"$in": []string{"approved", "in_progress"}}},
			bson.M{"$set": bson.M{
				"status":     "in_progress",
				"started_at": st.StartedAt,
				"expires_at": st.ExpiresAt,
				"updated_at": now,
			}})
		if uerr != nil {
			return nil, uerr
		}
		if res.MatchedCount == 0 {
			// Another caller won the race (or it was finalized in between) —
			// re-read and serve the authoritative state.
			var cur AttemptState
			if rerr := col.FindOne(ctx, bson.M{"_id": st.ID}).Decode(&cur); rerr == nil {
				cur.DurationMins = dur
				if cur.StartedAt.IsZero() {
					return nil, errors.New("this attempt can no longer be started")
				}
				st.StartedAt = cur.StartedAt
				st.ExpiresAt = cur.ExpiresAt
				st.Status = cur.Status
			}
		}
	}
	st.DurationMins = dur
	rem := int(st.ExpiresAt.Sub(now).Seconds())
	if rem < 0 {
		rem = 0
		st.Expired = true
	}
	st.SecondsLeft = rem
	return &st, nil
}

func GetAttemptState(slug, userID, attemptID string) (*AttemptState, error) {
	col, dur, err := regCol(slug)
	if err != nil {
		return nil, err
	}
	ctx := context.Background()
	filter := bson.M{"user_id": userID}
	if attemptID != "" {
		filter["_id"] = attemptID
	}
	var st AttemptState
	err = col.FindOne(ctx, filter, options.FindOne().SetSort(bson.D{{Key: "created_at", Value: -1}})).Decode(&st)
	if err != nil {
		return nil, err
	}
	st.DurationMins = dur
	if !st.ExpiresAt.IsZero() {
		rem := int(st.ExpiresAt.Sub(time.Now()).Seconds())
		if rem <= 0 {
			rem = 0
			st.Expired = true
		}
		st.SecondsLeft = rem
	} else {
		st.SecondsLeft = dur * 60
	}
	st.Terminated = st.Status == "terminated"
	// A void/finalizing/expired attempt must never look like a live one — the
	// exam player would show instructions for a test that no longer exists.
	if st.Status == "void" || st.Status == "finalizing" || st.Status == "completed" || st.Status == "submitting" || st.Status == "submitted" {
		st.Expired = true
	}
	return &st, nil
}

func SaveAttemptProgress(slug, userID, attemptID, tabID string, answers map[int]int, flag string, tabSwitch bool) error {
	col, _, err := regCol(slug)
	if err != nil {
		return err
	}
	ctx := context.Background()
	filter := bson.M{"user_id": userID, "status": bson.M{"$in": []string{"approved", "in_progress"}}}
	if attemptID != "" {
		filter["_id"] = attemptID
	}

	// Load the attempt once: needed for tab-ownership and deadline enforcement.
	// Sort newest-first so answers land on the same attempt StartOrResume picks —
	// an unsorted FindOne with several rows is nondeterministic.
	var st AttemptState
	if err := col.FindOne(ctx, filter, options.FindOne().SetSort(bson.D{{Key: "created_at", Value: -1}})).Decode(&st); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return NewUserError("you must have an approved registration to take the test")
		}
		return fmt.Errorf("save attempt progress lookup: %w", err)
	}

	// Tab-lock enforcement: when a live tab owns the attempt, only that tab may
	// write answers. This makes the lock meaningful — a force-takeover in another
	// tab invalidates writes from the previous one instead of both writing freely.
	if answers != nil && st.ActiveTabID != "" && st.ActiveTabID != tabID {
		return NewUserError("this exam is open in another tab or window — please continue there")
	}

	set := bson.M{"updated_at": time.Now()}
	if answers != nil {
		// Drop tampered/corrupt entries so they never reach storage or scoring.
		set["saved_answers"] = FilterValidAnswers(slug, answers)
	}
	update := bson.M{"$set": set}
	if flag != "" {
		update["$push"] = bson.M{"integrity_flags": time.Now().Format("2006-01-02 15:04:05") + " " + flag}
	}
	// Never accept new answers past the server deadline — the attempt is finalised
	// server-side instead. Violations themselves are still recorded.
	if answers != nil {
		if !st.ExpiresAt.IsZero() && time.Now().After(st.ExpiresAt) {
			delete(set, "saved_answers")
			update["$push"] = bson.M{"integrity_flags": time.Now().Format("2006-01-02 15:04:05") + " late_save_blocked"}
		}
	}
	if tabSwitch {
		update["$inc"] = bson.M{"tab_switches": 1}
	}
	// Target the exact attempt we validated — the broad filter could match a
	// different row if the state changed mid-request.
	res, err := col.UpdateOne(ctx, bson.M{
		"_id":    st.ID,
		"status": bson.M{"$in": []string{"approved", "in_progress"}},
	}, update)
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		// The attempt was submitted/terminated/finalized between the read and
		// the write. Returning 200 here told the client the answers were saved —
		// it then cleared its offline queue and the answers were lost forever.
		return ErrAttemptNotWritable
	}
	return nil
}

// ErrAttemptNotWritable means the attempt left the writable state before the
// save landed — the client must keep its offline queue instead of clearing it.
var ErrAttemptNotWritable = NewUserError("this attempt is no longer active — your answers could not be saved")

// ValidateTabOwnership returns an error when the attempt is owned by a different
// live tab. Used on the submit path so only the lock-holding tab can finish the exam.
func ValidateTabOwnership(slug, userID, attemptID, tabID string) error {
	col, _, err := regCol(slug)
	if err != nil {
		return err
	}
	filter := bson.M{"user_id": userID, "status": bson.M{"$in": []string{"approved", "in_progress"}}}
	if attemptID != "" {
		filter["_id"] = attemptID
	}
	var st AttemptState
	if err := col.FindOne(context.Background(), filter).Decode(&st); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return NewUserError("you must have an approved registration to take the test")
		}
		return fmt.Errorf("validate tab ownership: %w", err)
	}
	if st.ActiveTabID != "" && st.ActiveTabID != tabID {
		return NewUserError("this exam is open in another tab or window — please continue there")
	}
	return nil
}

// MaxViolations is the malpractice threshold. The violation that reaches the limit
// terminates the attempt and scores whatever the student had answered.
const MaxViolations = 5

// ErrNoActiveAttempt is returned when a violation/save targets an attempt that
// is not live (missing, submitted, terminated or void).
var ErrNoActiveAttempt = errors.New("no active attempt found")

type ViolationOutcome struct {
	Count      int    `json:"violation_count"`
	MaxAllowed int    `json:"max_allowed"`
	Terminated bool   `json:"terminated"`
	ResultID   string `json:"result_id,omitempty"`
}

// LogAttemptViolation atomically records an integrity violation and terminates
// the attempt once the threshold is reached.
func LogAttemptViolation(slug, userID, attemptID, violationType, details string) (*ViolationOutcome, error) {
	col, _, err := regCol(slug)
	if err != nil {
		return nil, err
	}
	ctx := context.Background()
	filter := bson.M{"user_id": userID, "status": bson.M{"$in": []string{"approved", "in_progress"}}}
	if attemptID != "" {
		filter["_id"] = attemptID
	}

	flag := time.Now().Format("2006-01-02 15:04:05") + " " + violationType
	if details != "" {
		flag += ": " + details
	}

	var st AttemptState
	err = col.FindOneAndUpdate(ctx, filter, bson.M{
		"$inc":  bson.M{"violation_count": 1},
		"$push": bson.M{"integrity_flags": flag},
		"$set":  bson.M{"updated_at": time.Now()},
	}, options.FindOneAndUpdate().SetReturnDocument(options.After)).Decode(&st)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			// No live attempt matched — nothing was recorded. Reporting
			// terminated:true here used to kill the UI for a phantom reason.
			return nil, ErrNoActiveAttempt
		}
		return nil, err
	}

	out := &ViolationOutcome{Count: st.ViolationCount, MaxAllowed: MaxViolations}
	if st.ViolationCount >= MaxViolations {
		out.Terminated = true
		out.ResultID = terminateAndScore(slug, userID, attemptID, &st, violationType)
	}
	return out, nil
}

// scoreAttempt runs the same scoring pipeline as a normal submit using the
// answers saved so far. Returns the created result id (empty on failure).
func scoreAttempt(slug, userID string, st *AttemptState) string {
	email := st.Email
	if email == "" {
		email = "unknown"
	}
	tt := int(time.Since(st.StartedAt).Seconds())
	if tt < 1 {
		tt = 1
	}
	answers := buildRequiredAnswers(st.SavedAnswers)
	plainAnswers := buildPlainAnswers(st.SavedAnswers)

	var resultID string
	switch slug {
	case "psychometric":
		req := models.PsychometricSubmitRequest{AttemptID: st.ID, TotalTimeSpent: tt, Answers: answers, AutoSubmit: true}
		if r, err := NewPsychometricService().SubmitTest(userID, email, req); err == nil && r != nil {
			resultID = r.ID
		}
	case "cognitive":
		req := models.CognitiveTestSubmitRequest{AttemptID: st.ID, TotalTimeSpent: tt, Answers: answers}
		if r, err := NewCognitiveService().SubmitTest(userID, email, req); err == nil && r != nil {
			resultID = r.ID
		}
	case "mbti":
		// Server-side expiry/termination is an automatic submit: accept the
		// answers recorded so far even when the student did not finish 70/70.
		req := models.MBTITestSubmitRequest{AttemptID: st.ID, TotalTimeSpent: tt, Answers: answers, AutoSubmit: true}
		if r, err := NewMBTIService().SubmitTest(userID, email, req); err == nil && r != nil {
			resultID = r.ID
		}
	case "pescio":
		req := models.PescioTestSubmitRequest{AttemptID: st.ID, TotalTimeSpent: tt, Answers: answers, AutoSubmit: true}
		if r, err := NewPESCIOService().SubmitTest(userID, email, req); err == nil && r != nil {
			resultID = r.ID
		}
	case "behavioral":
		req := models.BehavioralSubmitRequest{AttemptID: st.ID, TotalTimeSpent: tt, Answers: plainAnswers, AutoSubmit: true}
		if r, err := NewBehavioralTestService().SubmitTest(userID, email, req); err == nil && r != nil {
			resultID = behavioralResultID(r)
		}
	}

	return resultID
}

// terminateAndScore scores saved answers, then marks the attempt terminated
// (mirrors GRE: result keeps real numbers, status is malpractice). When the
// student never saved a single answer, scoring would produce a meaningless
// permanent 0% "completed" result — instead the attempt is voided, which
// keeps it out of result history and lets the student re-register.
func terminateAndScore(slug, userID, attemptID string, st *AttemptState, reason string) string {
	col, _, err := regCol(slug)
	if err != nil {
		return ""
	}
	now := time.Now()
	if len(st.SavedAnswers) == 0 {
		_, _ = col.UpdateOne(context.Background(), bson.M{"_id": st.ID}, bson.M{"$set": bson.M{
			"status":             "void",
			"termination_reason": reason + " (no answers recorded)",
			"terminated_at":      now,
			"updated_at":         now,
		}})
		return ""
	}
	// Atomically claim finalization first — without this, concurrent reads can
	// score the same attempt twice and write duplicate results.
	claim, cerr := col.UpdateOne(context.Background(),
		bson.M{"_id": st.ID, "status": bson.M{"$in": []string{"approved", "in_progress"}}},
		bson.M{"$set": bson.M{"status": "finalizing", "updated_at": now}})
	if cerr != nil || claim.MatchedCount == 0 {
		return "" // another finalizer owns it
	}
	resultID := scoreAttempt(slug, userID, st)
	if resultID == "" {
		// Scoring failed — a "terminated" status with no result sends the
		// student to a result page that can never exist. Void instead so they
		// can re-register, and keep the real reason visible.
		_, _ = col.UpdateOne(context.Background(), bson.M{"_id": st.ID}, bson.M{"$set": bson.M{
			"status":             "void",
			"termination_reason": reason + " (scoring failed)",
			"terminated_at":      now,
			"updated_at":         now,
		}})
		return ""
	}
	_, _ = col.UpdateOne(context.Background(), bson.M{"_id": st.ID}, bson.M{"$set": bson.M{
		"status":             "terminated",
		"termination_reason": reason,
		"terminated_at":      now,
		"result_id":          resultID,
		"updated_at":         now,
	}})
	return resultID
}

// FinalizeExpiredForUser completes any in_progress attempt whose server deadline
// has passed, scoring saved answers — mirrors GRE's server-side auto-submit.
// Called from history/registration reads so attempts never get stuck.
func FinalizeExpiredForUser(slug, userID string) {
	// Approved registrations past their start window expire lazily here too, so
	// students are never permanently blocked from re-registering.
	ExpireStaleApprovals(slug, userID)
	col, _, err := regCol(slug)
	if err != nil {
		return
	}
	ctx := context.Background()
	now := time.Now()
	cursor, err := col.Find(ctx, bson.M{
		"user_id":    userID,
		"status":     "in_progress",
		"expires_at": bson.M{"$gt": time.Time{}, "$lte": now},
	})
	if err != nil {
		return
	}
	defer cursor.Close(ctx)
	for cursor.Next(ctx) {
		var st AttemptState
		if err := cursor.Decode(&st); err != nil {
			continue
		}
		if st.StartedAt.IsZero() {
			continue
		}
		// Same void rule as termination: an expired attempt with zero saved
		// answers must not produce a permanent 0% result.
		if len(st.SavedAnswers) == 0 {
			_, _ = col.UpdateOne(ctx, bson.M{"_id": st.ID, "status": "in_progress"}, bson.M{"$set": bson.M{
				"status":     "void",
				"updated_at": now,
			}})
			continue
		}
		// Atomically claim finalization. Without this the attempt stayed
		// in_progress after scoring and was re-scored — writing a duplicate
		// result — on every single history/registration read.
		claim, cerr := col.UpdateOne(ctx,
			bson.M{"_id": st.ID, "status": "in_progress"},
			bson.M{"$set": bson.M{"status": "finalizing", "updated_at": now}})
		if cerr != nil || claim.MatchedCount == 0 {
			continue // another finalizer owns it
		}
		resultID := scoreAttempt(slug, userID, &st)
		if resultID == "" {
			// Scoring failed — do not leave the attempt stuck in "finalizing":
			// roll back to in_progress so a later read can retry.
			_, _ = col.UpdateOne(ctx, bson.M{"_id": st.ID, "status": "finalizing"}, bson.M{"$set": bson.M{
				"status":     "in_progress",
				"updated_at": now,
			}})
			continue
		}
		_, _ = col.UpdateOne(ctx, bson.M{"_id": st.ID}, bson.M{
			"$push": bson.M{"integrity_flags": time.Now().Format("2006-01-02 15:04:05") + " AUTO_SUBMIT: server deadline passed"},
			"$set": bson.M{
				"updated_at":   now,
				"status":       "completed",
				"completed_at": now,
				"result_id":    resultID,
			},
		})
	}

	// Recover attempts stuck in "finalizing" from a crashed pass: if no result
	// landed within 5 minutes, roll them back so they can be finalized again.
	stuckBefore := now.Add(-5 * time.Minute)
	_, _ = col.UpdateMany(ctx,
		bson.M{"user_id": userID, "status": "finalizing", "updated_at": bson.M{"$lt": stuckBefore}},
		bson.M{"$set": bson.M{"status": "in_progress", "updated_at": now}})
}

func buildRequiredAnswers(saved map[int]int) []struct {
	QuestionID     int `json:"question_id" binding:"required"`
	SelectedOption int `json:"selected_option" binding:"required"`
} {
	out := make([]struct {
		QuestionID     int `json:"question_id" binding:"required"`
		SelectedOption int `json:"selected_option" binding:"required"`
	}, 0, len(saved))
	for qid, sel := range saved {
		out = append(out, struct {
			QuestionID     int `json:"question_id" binding:"required"`
			SelectedOption int `json:"selected_option" binding:"required"`
		}{qid, sel})
	}
	return out
}

func buildPlainAnswers(saved map[int]int) []struct {
	QuestionID     int `json:"question_id"`
	SelectedOption int `json:"selected_option"`
} {
	out := make([]struct {
		QuestionID     int `json:"question_id"`
		SelectedOption int `json:"selected_option"`
	}, 0, len(saved))
	for qid, sel := range saved {
		out = append(out, struct {
			QuestionID     int `json:"question_id"`
			SelectedOption int `json:"selected_option"`
		}{qid, sel})
	}
	return out
}

func behavioralResultID(r *models.BehavioralTestResult) string {
	if r == nil || r.ID == nil {
		return ""
	}
	switch v := r.ID.(type) {
	case primitive.ObjectID:
		return v.Hex()
	case string:
		return v
	}
	return ""
}

// tabStaleAfter is how long a silent tab is considered dead, after which a new
// tab may take over the attempt (like GRE's lease expiry).
const tabStaleAfter = 45 * time.Second

// AcquireAttemptTab claims (or heartbeats) the exam session for a browser tab.
// Returns conflict=true when another live tab owns the attempt.
func AcquireAttemptTab(slug, userID, attemptID, tabID string, force bool) (conflict bool, err error) {
	col, _, err := regCol(slug)
	if err != nil {
		return false, err
	}
	ctx := context.Background()
	filter := bson.M{"user_id": userID, "status": bson.M{"$in": []string{"approved", "in_progress"}}}
	if attemptID != "" {
		filter["_id"] = attemptID
	}
	var st AttemptState
	if err := col.FindOne(ctx, filter).Decode(&st); err != nil {
		return false, err
	}
	now := time.Now()
	stale := st.TabLastSeen.IsZero() || now.Sub(st.TabLastSeen) > tabStaleAfter
	if st.ActiveTabID != "" && st.ActiveTabID != tabID && !stale && !force {
		return true, nil
	}
	_, err = col.UpdateOne(ctx, bson.M{"_id": st.ID}, bson.M{"$set": bson.M{
		"active_tab_id": tabID,
		"tab_last_seen": now,
		"updated_at":    now,
	}})
	return false, err
}

// ReleaseAttemptTab frees the attempt so another tab/device can open it.
func ReleaseAttemptTab(slug, userID, attemptID, tabID string) error {
	col, _, err := regCol(slug)
	if err != nil {
		return err
	}
	ctx := context.Background()
	filter := bson.M{"user_id": userID, "active_tab_id": tabID}
	if attemptID != "" {
		filter["_id"] = attemptID
	}
	_, err = col.UpdateOne(ctx, filter, bson.M{"$set": bson.M{
		"active_tab_id": "",
		"updated_at":    time.Now(),
	}})
	return err
}
