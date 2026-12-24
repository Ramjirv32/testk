package assessmentsvc

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// approvalWindow is how long an approved registration stays valid for starting
// the test. Matches the client-side display window so server and UI agree.
const approvalWindow = 72 * time.Hour

// submitGracePeriod covers network latency for auto-submits fired exactly at
// the deadline. Abuse value is negligible compared to the exam duration.
const submitGracePeriod = 30 * time.Second

// answerSpec describes the valid answer protocol for a test: which question
// IDs exist, how many options each has, and whether option values are 0-based
// or 1-based (mirrors the optionBase config in ExamPlayer.tsx).
type answerSpec struct {
	optionCounts map[int]int
	base         int
}

func specFor(slug string) *answerSpec {
	counts := map[int]int{}
	base := 1
	switch slug {
	case "cognitive":
		base = 0
		for _, q := range NewCognitiveService().GetCognitiveQuestions() {
			counts[q.QuestionID] = len(q.Options)
		}
	case "psychometric":
		for _, q := range NewPsychometricService().GetPsychometricQuestions() {
			counts[q.QuestionID] = len(q.Options)
		}
	case "pescio":
		base = 0
		for _, q := range NewPESCIOService().GetPESCIOQuestions() {
			counts[q.QuestionID] = len(q.Options)
		}
	case "behavioral":
		for _, q := range NewBehavioralTestService().GetBehavioralQuestions() {
			counts[q.QuestionID] = len(q.Options)
		}
	case "mbti":
		for _, q := range NewMBTIService().GetMBTIQuestions() {
			counts[q.QuestionID] = len(q.Options)
		}
	default:
		return nil
	}
	return &answerSpec{optionCounts: counts, base: base}
}

// validAnswer reports whether qid exists for the test and val is inside the
// valid option range for that question.
func validAnswer(spec *answerSpec, qid, val int) bool {
	n, ok := spec.optionCounts[qid]
	if !ok || n == 0 {
		return false
	}
	return val >= spec.base && val < spec.base+n
}

// ValidateSubmitAnswers strictly validates a set of answers: every question ID
// must exist, no duplicates, and every selected option must be in range.
// Used on the user-facing submit path — any violation rejects the submission.
func ValidateSubmitAnswers(slug string, pairs [][2]int) error {
	spec := specFor(slug)
	if spec == nil {
		return errors.New("unknown test")
	}
	seen := make(map[int]bool, len(pairs))
	for _, p := range pairs {
		qid, val := p[0], p[1]
		if _, ok := spec.optionCounts[qid]; !ok {
			return NewUserError(fmt.Sprintf("invalid question ID: %d", qid))
		}
		if seen[qid] {
			return NewUserError(fmt.Sprintf("duplicate answer for question %d", qid))
		}
		seen[qid] = true
		if !validAnswer(spec, qid, val) {
			return NewUserError(fmt.Sprintf("answer out of range for question %d", qid))
		}
	}
	return nil
}

// FilterValidAnswers drops entries that are not valid question/option pairs so
// corrupt or tampered saved answers never reach storage or scoring.
func FilterValidAnswers(slug string, answers map[int]int) map[int]int {
	spec := specFor(slug)
	if spec == nil {
		return answers
	}
	out := make(map[int]int, len(answers))
	for qid, val := range answers {
		if validAnswer(spec, qid, val) {
			out[qid] = val
		}
	}
	return out
}

// ValidateSubmitWindow enforces the timing rules for a user-initiated submit:
// the attempt must have been started (timer running) and the server deadline
// must not have passed (beyond a small grace period). Server-side finalization
// of expired/terminated attempts bypasses this by calling the services directly.
func ValidateSubmitWindow(slug, userID, attemptID string) error {
	col, _, err := regCol(slug)
	if err != nil {
		return err
	}
	filter := bson.M{"user_id": userID, "status": bson.M{"$in": []string{"approved", "in_progress"}}}
	if attemptID != "" {
		filter["_id"] = attemptID
	}
	var st AttemptState
	err = col.FindOne(context.Background(), filter, options.FindOne().SetSort(bson.D{{Key: "created_at", Value: -1}})).Decode(&st)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return NewUserError("you must have an approved registration to take the test")
		}
		// Infrastructure failure — internal, never shown raw to students.
		return fmt.Errorf("validate submit window: %w", err)
	}
	if st.StartedAt.IsZero() {
		return NewUserError("the test has not been started yet")
	}
	if !st.ExpiresAt.IsZero() && time.Now().After(st.ExpiresAt.Add(submitGracePeriod)) {
		return NewUserError("the time limit for this test has expired")
	}
	return nil
}

// ExpireStaleApprovals moves approved registrations whose start window has
// passed to status "expired" so students can re-register instead of being
// permanently blocked. Uses approved_at when present, falling back to created_at.
func ExpireStaleApprovals(slug, userID string) {
	col, _, err := regCol(slug)
	if err != nil {
		return
	}
	ctx := context.Background()
	cutoff := time.Now().Add(-approvalWindow)
	filter := bson.M{
		"user_id": userID,
		"status":  "approved",
		"$or": []bson.M{
			{"approved_at": bson.M{"$gt": time.Time{}, "$lt": cutoff}},
			{"approved_at": bson.M{"$lte": time.Time{}}, "created_at": bson.M{"$lt": cutoff}},
			{"approved_at": bson.M{"$exists": false}, "created_at": bson.M{"$lt": cutoff}},
		},
	}
	_, _ = col.UpdateMany(ctx, filter, bson.M{"$set": bson.M{
		"status":     "expired",
		"updated_at": time.Now(),
	}})
}

// ApprovalExpired reports whether an approved registration's start window has passed.
func ApprovalExpired(approvedAt, createdAt time.Time) bool {
	base := approvedAt
	if base.IsZero() {
		base = createdAt
	}
	if base.IsZero() {
		return false
	}
	return time.Since(base) > approvalWindow
}

// claimAttempt atomically transitions an attempt into "submitting" state. This
// closes the double-submit race: two concurrent submits can no longer both pass
// the status check — only the first claim succeeds.
func claimAttempt(col *mongo.Collection, attemptID string) error {
	res, err := col.UpdateOne(context.Background(),
		bson.M{"_id": attemptID, "status": bson.M{"$in": []string{"approved", "in_progress"}}},
		bson.M{"$set": bson.M{"status": "submitting", "updated_at": time.Now()}})
	if err != nil {
		return err
	}
	if res.ModifiedCount == 0 {
		return NewUserError("this test has already been submitted")
	}
	return nil
}

// releaseAttemptClaim rolls a failed submission back to in_progress so the
// student can retry (only used when result persistence itself fails).
func releaseAttemptClaim(col *mongo.Collection, attemptID string) {
	_, _ = col.UpdateOne(context.Background(),
		bson.M{"_id": attemptID, "status": "submitting"},
		bson.M{"$set": bson.M{"status": "in_progress", "updated_at": time.Now()}})
}
