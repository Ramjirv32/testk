// Package achievable reads a student's GRE/IELTS/TOEFL results from the TRU
// Achievable database.
//
// The two products share one Mongo server: TRU lives in `tru-main` while the
// exam app lives in `gre_db`. Students are matched by email, which is the only
// identifier both sides agree on today. Everything here is read-only.
package achievable

import (
	"context"
	"math"
	"regexp"
	"strings"
	"sync"
	"time"

	"gobackend/config"
	"gobackend/models"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// ScoresSource labels where a snapshot came from.
const ScoresSource = "tru-achievable"

// ---------------------------------------------------------------------------
// Cache: the survey step asks for scores on every visit, and the history page
// rebuilds the shortlist per row. Two minutes is short enough that a freshly
// completed test shows up without a restart. Only positive snapshots are
// cached: a student who has no scores yet must see a new attempt immediately.
// ---------------------------------------------------------------------------

type cacheEntry struct {
	scores  *models.TestScores
	expires time.Time
}

var (
	cacheMu sync.Mutex
	cache   = map[string]cacheEntry{}
)

const cacheTTL = 2 * time.Minute

func cached(email string) (*models.TestScores, bool) {
	cacheMu.Lock()
	defer cacheMu.Unlock()
	entry, ok := cache[email]
	if !ok || time.Now().After(entry.expires) {
		if ok {
			delete(cache, email)
		}
		return nil, false
	}
	return entry.scores, true
}

func store(email string, scores *models.TestScores) {
	cacheMu.Lock()
	defer cacheMu.Unlock()
	cache[email] = cacheEntry{scores: scores, expires: time.Now().Add(cacheTTL)}
	// Keep the map from growing unbounded across a long-running process.
	if len(cache) > 5000 {
		cache = map[string]cacheEntry{}
	}
}

// Invalidate drops the cached snapshot for one email. Call this when a test is
// completed so the next survey visit sees the new result immediately.
func Invalidate(email string) {
	email = normalizeEmail(email)
	if email == "" {
		return
	}
	cacheMu.Lock()
	defer cacheMu.Unlock()
	delete(cache, email)
}

// ---------------------------------------------------------------------------
// Public API
// ---------------------------------------------------------------------------

// LatestScores returns the newest GRE, IELTS and TOEFL attempts for an email
// address. A student with no attempts gets a non-nil, empty snapshot (never an
// error), because "no scores yet" is a normal state the survey must handle.
func LatestScores(ctx context.Context, email string) (*models.TestScores, error) {
	email = normalizeEmail(email)
	if email == "" {
		return emptyScores(), nil
	}
	if hit, ok := cached(email); ok {
		return hit, nil
	}

	scores, err := fetchScores(ctx, email)
	if err != nil {
		return nil, err
	}
	// Cache only positive snapshots. A negative result must not hide a test the
	// student finishes a minute later.
	if scores.HasAny() {
		store(email, scores)
	}
	return scores, nil
}

func emptyScores() *models.TestScores {
	return &models.TestScores{Version: models.ScoreVersion, Source: ScoresSource, FetchedAt: time.Now().UTC()}
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func emailFilter(email string) bson.M {
	return bson.M{"$regex": "^" + regexp.QuoteMeta(email) + "$", "$options": "i"}
}

// allocation is the subset of gre_db.test_allocations this service reads.
type allocation struct {
	ID                    primitive.ObjectID `bson:"_id"`
	StudentEmail          string             `bson:"student_email"`
	StudentName           string             `bson:"student_name"`
	TestType              string             `bson:"test_type"`
	Product               string             `bson:"product"`
	Status                string             `bson:"status"`
	ResultStatus          string             `bson:"result_status"`
	OverallScore          int                `bson:"overall_score"`
	QuantScore            int                `bson:"quant_score"`
	VerbalScore           int                `bson:"verbal_score"`
	AwaScore              float64            `bson:"awa_score"`
	OverallBand           float64            `bson:"overall_band"`
	ListeningBand         float64            `bson:"listening_band"`
	ReadingBand           float64            `bson:"reading_band"`
	WritingBand           float64            `bson:"writing_band"`
	SpeakingBand          float64            `bson:"speaking_band"`
	ToeflReadingScore     float64            `bson:"toefl_reading_score"`
	ToeflListeningScore   float64            `bson:"toefl_listening_score"`
	ToeflWritingScore     int                `bson:"toefl_writing_score"`
	ToeflSpeakingScore    int                `bson:"toefl_speaking_score"`
	ToeflObjectiveScore   int                `bson:"toefl_objective_score"`
	ToeflTotalScore       int                `bson:"toefl_total_score"`
	ToeflWritingAnswered  int                `bson:"toefl_writing_answered"`
	ToeflSpeakingAnswered int                `bson:"toefl_speaking_answered"`
	SubmittedAt           time.Time          `bson:"submitted_at"`
	UpdatedAt             time.Time          `bson:"updated_at"`
}

func fetchScores(ctx context.Context, email string) (*models.TestScores, error) {
	if config.AchievableDB == nil {
		return emptyScores(), nil
	}
	coll := config.AchievableDB.Collection("test_allocations")

	scores := emptyScores()

	gre, err := latestGRE(ctx, coll, email)
	if err != nil {
		return nil, err
	}
	scores.GRE = gre

	ielts, err := latestIELTS(ctx, coll, email)
	if err != nil {
		return nil, err
	}
	scores.IELTS = ielts

	toefl, err := latestTOEFL(ctx, coll, email)
	if err != nil {
		return nil, err
	}
	scores.TOEFL = toefl

	return scores, nil
}

func isPendingResult(status string) bool {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case "PENDING", "PENDING_EVALUATION", "IN_PROGRESS":
		return true
	}
	return false
}

func isUsableAttemptStatus(status string) bool {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case "EXPIRED", "IN_PROGRESS", "TERMINATED", "CANCELLED":
		return false
	}
	return true
}

func attemptTime(row allocation) time.Time {
	when := row.SubmittedAt
	if when.IsZero() {
		when = row.UpdatedAt
	}
	return when.UTC()
}

func validUntil(taken time.Time, years int) time.Time {
	if taken.IsZero() {
		return time.Time{}
	}
	return taken.AddDate(years, 0, 0).UTC()
}

func expiredAt(valid time.Time) bool {
	return !valid.IsZero() && time.Now().UTC().After(valid)
}

// latestGRE picks the newest full-length GRE attempt. Sectional and topic-wise
// drills are practice scores, not GRE totals, so they are never used. A
// pending full-length attempt is returned for display but marked unusable.
func latestGRE(ctx context.Context, coll *mongo.Collection, email string) (*models.GREScore, error) {
	filter := bson.M{
		"student_email": emailFilter(email),
		"overall_score": bson.M{"$gt": 0},
		"test_type":     bson.M{"$regex": "^FULL", "$options": "i"},
		"status":        bson.M{"$nin": []string{"EXPIRED", "IN_PROGRESS", "TERMINATED", "CANCELLED"}},
		"$or": []bson.M{
			{"product": bson.M{"$regex": "^GRE", "$options": "i"}},
			{"product": bson.M{"$exists": false}},
		},
	}

	var row allocation
	err := coll.FindOne(ctx, filter, options.FindOne().
		SetSort(bson.D{{Key: "submitted_at", Value: -1}})).Decode(&row)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	taken := attemptTime(row)
	valid := validUntil(taken, 5)
	complete := row.OverallScore > 0 && !isPendingResult(row.ResultStatus)
	status := models.ScoreStatusEvaluated
	if !complete {
		status = models.ScoreStatusPending
	}
	if expiredAt(valid) {
		status = models.ScoreStatusExpired
	}

	return &models.GREScore{
		Overall:    row.OverallScore,
		Quant:      row.QuantScore,
		Verbal:     row.VerbalScore,
		AWA:        row.AwaScore,
		TestType:   row.TestType,
		TakenAt:    taken,
		Status:     status,
		Complete:   complete,
		Expired:    expiredAt(valid),
		ValidUntil: valid,
		AttemptID:  row.ID.Hex(),
	}, nil
}

// latestIELTS returns one attempt, never a composite. The previous version
// merged the newest non-zero band per section across up to 40 attempts, which
// invented an overall band no IELTS test ever produced. A complete attempt is
// required for admission comparison; the latest partial attempt is still
// returned so the UI can say which sections are missing.
func latestIELTS(ctx context.Context, coll *mongo.Collection, email string) (*models.IELTSScore, error) {
	// IELTS must not read a TOEFL row: the TOEFL submit path also writes
	// reading_band/listening_band as section scores, which used to leak into the
	// IELTS result as a phantom 2.0 reading band.
	filter := bson.M{
		"student_email": emailFilter(email),
		"status":        bson.M{"$nin": []string{"EXPIRED", "IN_PROGRESS", "TERMINATED", "CANCELLED"}},
		"$and": []bson.M{
			{"$or": []bson.M{
				{"product": bson.M{"$regex": "^IELTS", "$options": "i"}},
				{"test_type": bson.M{"$regex": "^IELTS", "$options": "i"}},
			}},
			{"$or": []bson.M{
				{"overall_band": bson.M{"$gt": 0}},
				{"listening_band": bson.M{"$gt": 0}},
				{"reading_band": bson.M{"$gt": 0}},
				{"writing_band": bson.M{"$gt": 0}},
				{"speaking_band": bson.M{"$gt": 0}},
			}},
		},
	}
	cur, err := coll.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "submitted_at", Value: -1}}).
		SetLimit(20))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)

	var rows []allocation
	if err := cur.All(ctx, &rows); err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}

	var completeRow *allocation
	var partialRow *allocation
	for i := range rows {
		row := &rows[i]
		allSections := row.ListeningBand > 0 && row.ReadingBand > 0 &&
			row.WritingBand > 0 && row.SpeakingBand > 0
		if allSections && !isPendingResult(row.ResultStatus) && completeRow == nil {
			completeRow = row
		}
		if partialRow == nil {
			partialRow = row
		}
	}

	pick := completeRow
	if pick == nil {
		pick = partialRow
	}
	if pick == nil {
		return nil, nil
	}

	taken := attemptTime(*pick)
	valid := validUntil(taken, 2)
	complete := pick == completeRow
	overall := 0.0
	if complete {
		overall = pick.OverallBand
		if overall <= 0 {
			overall = roundIELTSBand((pick.ListeningBand + pick.ReadingBand + pick.WritingBand + pick.SpeakingBand) / 4)
		}
	}
	status := models.ScoreStatusPartial
	if complete {
		status = models.ScoreStatusEvaluated
	} else if isPendingResult(pick.ResultStatus) {
		status = models.ScoreStatusPending
	}
	if expiredAt(valid) {
		status = models.ScoreStatusExpired
	}

	return &models.IELTSScore{
		Overall:    overall,
		Listening:  pick.ListeningBand,
		Reading:    pick.ReadingBand,
		Writing:    pick.WritingBand,
		Speaking:   pick.SpeakingBand,
		Complete:   complete,
		Status:     status,
		Expired:    expiredAt(valid),
		TakenAt:    taken,
		ValidUntil: valid,
		AttemptID:  pick.ID.Hex(),
		Module:     "Academic", // TRU Achievable IELTS is Academic; General is not offered.
	}, nil
}

// latestTOEFL returns the newest completed TOEFL attempt. Reading + Listening
// are the Objective subtotal (0-60). The 0-120 Overall is only set when Writing
// and Speaking have both been evaluated, so a pending attempt can never be
// compared with a university's total-score minimum.
func latestTOEFL(ctx context.Context, coll *mongo.Collection, email string) (*models.TOEFLScore, error) {
	filter := bson.M{
		"student_email": emailFilter(email),
		"test_type":     bson.M{"$regex": "^TOEFL", "$options": "i"},
		"status":        bson.M{"$nin": []string{"EXPIRED", "IN_PROGRESS", "TERMINATED", "CANCELLED"}},
		"$or": []bson.M{
			{"toefl_reading_score": bson.M{"$gt": 0}},
			{"toefl_listening_score": bson.M{"$gt": 0}},
			{"toefl_total_score": bson.M{"$gt": 0}},
			{"overall_score": bson.M{"$gt": 0}},
		},
	}
	cur, err := coll.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "submitted_at", Value: -1}}).
		SetLimit(10))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)

	var rows []allocation
	if err := cur.All(ctx, &rows); err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	row := rows[0]

	reading := int(math.Round(row.ToeflReadingScore))
	listening := int(math.Round(row.ToeflListeningScore))
	writing := row.ToeflWritingScore
	speaking := row.ToeflSpeakingScore
	objective := row.ToeflObjectiveScore
	if objective <= 0 {
		objective = reading + listening
	}

	// Writing/Speaking are only complete when both have a published 0-30 score
	// and the attempt is marked EVALUATED. Reading/Listening may legitimately be
	// 0, so completeness is driven by the two evaluated sections plus status.
	complete := writing > 0 && speaking > 0 &&
		(strings.EqualFold(strings.TrimSpace(row.ResultStatus), "EVALUATED") || row.ToeflTotalScore > 0)
	total := 0
	if complete {
		total = row.ToeflTotalScore
		if total <= 0 {
			total = objective + writing + speaking
		}
	}

	taken := attemptTime(row)
	valid := validUntil(taken, 2)
	status := models.ScoreStatusPending
	if complete {
		status = models.ScoreStatusEvaluated
	}
	if expiredAt(valid) {
		status = models.ScoreStatusExpired
	}

	return &models.TOEFLScore{
		Overall:      total,
		Reading:      reading,
		Listening:    listening,
		Writing:      writing,
		Speaking:     speaking,
		Objective:    objective,
		Complete:     complete,
		Pending:      !complete,
		Status:       status,
		ResultStatus: row.ResultStatus,
		Expired:      expiredAt(valid),
		TakenAt:      taken,
		ValidUntil:   valid,
		AttemptID:    row.ID.Hex(),
		Format:       "iBT",
	}, nil
}

// roundIELTSBand rounds an average to the nearest half band (IELTS convention).
func roundIELTSBand(v float64) float64 {
	return math.Round(v*2) / 2
}
