package certificate

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"gobackend/config"
	"gobackend/models"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var (
	ErrUnknownTest   = errors.New("unknown test type")
	ErrResultMissing = errors.New("result not found")
	ErrNotOwner      = errors.New("this result does not belong to you")
	ErrNotCompleted  = errors.New("only completed tests receive a certificate")
	ErrCertNotFound  = errors.New("certificate not found")
	ErrNotEligible   = errors.New("this assessment was terminated for malpractice and is not eligible for a certificate")
	ErrCertRevoked   = errors.New("this certificate has been revoked")
)

type testMeta struct {
	collection string
	name       string
}

var tests = map[string]testMeta{
	"mbti":         {"mbti_results", "MBTI Personality Assessment"},
	"cognitive":    {"cognitive_results", "Cognitive Ability Test"},
	"psychometric": {"psychometric_results", "Psychometric Assessment"},
	"pescio":       {"pescio_results", "PESCIO Career Assessment"},
	"behavioral":   {"behavioral_test_results", "Behavioral Assessment"},
}

// registrationCollections maps a test slug to the attempt/registration
// collection. A scored result still has a registration row whose status is
// "terminated" when the attempt was ended for malpractice; that result must
// never produce a certificate.
var registrationCollections = map[string]string{
	"mbti":         "mbti_registrations",
	"cognitive":    "cognitive_registrations",
	"psychometric": "psychometric_registrations",
	"pescio":       "pescio_registrations",
	"behavioral":   "behavioral_registrations",
}

// InitCertificates creates the uniqueness guarantees for issued certificates.
func InitCertificates() {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_, _ = config.CertificatesCollection.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "cert_no", Value: 1}},
		Options: options.Index().SetUnique(true).SetName("uniq_cert_no"),
	})
	_, _ = config.CertificatesCollection.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "test_slug", Value: 1}, {Key: "result_id", Value: 1}},
		Options: options.Index().SetUnique(true).SetName("uniq_cert_result"),
	})
}

func nextCertNo(at time.Time) (string, error) {
	fy := financialYear(at)
	key := "certificate:" + fy
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	var counter models.Counter
	if err := config.CountersCollection.FindOneAndUpdate(ctx,
		bson.M{"_id": key}, bson.M{"$inc": bson.M{"seq": 1}},
		options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
	).Decode(&counter); err != nil {
		return "", err
	}
	return fmt.Sprintf("TRU-CERT-%s-%06d", fy, counter.Seq), nil
}

func financialYear(t time.Time) string {
	y := t.Year()
	if t.Month() < time.April {
		y--
	}
	return fmt.Sprintf("%d-%02d", y, (y+1)%100)
}

func resultFilter(id string) bson.M {
	or := []bson.M{{"_id": id}}
	if oid, err := primitive.ObjectIDFromHex(id); err == nil {
		or = append(or, bson.M{"_id": oid})
	}
	return bson.M{"$or": or}
}

func asString(v interface{}) string {
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case primitive.ObjectID:
		return x.Hex()
	default:
		return ""
	}
}

func asInt(v interface{}) int {
	switch x := v.(type) {
	case int:
		return x
	case int32:
		return int(x)
	case int64:
		return int(x)
	case float64:
		return int(x)
	default:
		return 0
	}
}

func asFloat(v interface{}) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int32:
		return float64(x)
	case int64:
		return float64(x)
	case int:
		return float64(x)
	default:
		return 0
	}
}

func firstValue(doc bson.M, keys ...string) interface{} {
	for _, k := range keys {
		if v, ok := doc[k]; ok && v != nil {
			if s, isStr := v.(string); isStr && strings.TrimSpace(s) == "" {
				continue
			}
			return v
		}
	}
	return nil
}

// Issue creates (or returns the existing) certificate for a result.
// userID is empty for admin access.
func Issue(userID, slug, resultID string) (*models.Certificate, error) {
	meta, ok := tests[strings.ToLower(strings.TrimSpace(slug))]
	if !ok {
		return nil, ErrUnknownTest
	}
	resultID = strings.TrimSpace(resultID)
	if resultID == "" {
		return nil, ErrResultMissing
	}

	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()

	// Idempotent: one certificate per result.
	var existing models.Certificate
	if err := config.CertificatesCollection.FindOne(ctx, bson.M{"test_slug": slug, "result_id": resultID}).Decode(&existing); err == nil {
		if userID != "" && existing.UserID != userID {
			return nil, ErrNotOwner
		}
		// The certificate number and issue date stay untouched, but the PDF is
		// re-rendered from the stored row on every download. This lets already
		// issued certificates pick up template changes without re-issuing them.
		// Certificates issued before the detail strip existed are upgraded once.
		// Details and the headline are recomputed from the result document so
		// certificates issued by an older template pick up the current rules
		// (including the removal of judgemental free text from the headline).
		var resultDoc bson.M
		if err := config.TruDB.Collection(meta.collection).FindOne(ctx, resultFilter(resultID)).Decode(&resultDoc); err == nil {
			pct := asFloat(resultDoc["percentage"])
			if pct == 0 {
				if max := asInt(resultDoc["max_score"]); max > 0 {
					pct = float64(asInt(firstValue(resultDoc, "total_score", "score"))) / float64(max) * 100
				}
			}
			details := detailsFor(slug, resultDoc)
			outcome := deriveOutcome(slug, resultDoc, pct)
			if len(details) > 0 || outcome != existing.Outcome {
				existing.Details = details
				existing.Outcome = outcome
				_, _ = config.CertificatesCollection.UpdateOne(ctx,
					bson.M{"_id": existing.ID},
					bson.M{"$set": bson.M{"details": details, "outcome": outcome}})
			}
		}
		pdfBytes, err := Render(&existing)
		if err != nil {
			return nil, err
		}
		existing.PDF = pdfBytes
		_, _ = config.CertificatesCollection.UpdateOne(ctx,
			bson.M{"_id": existing.ID}, bson.M{"$set": bson.M{"pdf": pdfBytes}})
		return &existing, nil
	}

	var doc bson.M
	if err := config.TruDB.Collection(meta.collection).FindOne(ctx, resultFilter(resultID)).Decode(&doc); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, ErrResultMissing
		}
		return nil, err
	}

	owner := asString(doc["user_id"])
	if userID != "" && owner != userID {
		return nil, ErrNotOwner
	}

	completed := false
	if v, ok := doc["is_completed"]; ok {
		completed = v == true
	}
	if !completed {
		if t, ok := doc["completed_at"].(primitive.DateTime); ok && t.Time().Year() > 2000 {
			completed = true
		}
	}
	if !completed {
		return nil, ErrNotCompleted
	}

	// A terminated (malpractice) or voided attempt is scored so the admin can
	// audit it, but it is not a completed assessment: the certificate must be
	// blocked even though the result document says is_completed=true.
	if attemptID := asString(doc["attempt_id"]); attemptID != "" {
		if regName, ok := registrationCollections[strings.ToLower(slug)]; ok {
			var reg bson.M
			if err := config.TruDB.Collection(regName).FindOne(ctx, bson.M{"_id": attemptID}).Decode(&reg); err == nil {
				switch asString(reg["status"]) {
				case "terminated", "void":
					return nil, ErrNotEligible
				}
			}
		}
	}

	name := asString(firstValue(doc, "name", "user_name"))
	email := asString(firstValue(doc, "email", "user_email"))
	// Result documents sometimes store the email in the name field. Prefer the
	// account's display name whenever the stored name is empty or an email.
	var user models.User
	if err := config.UserCollection.FindOne(ctx, bson.M{"_id": owner}).Decode(&user); err == nil {
		if user.Email != "" && email == "" {
			email = user.Email
		}
		if strings.TrimSpace(user.Name) != "" && (name == "" || name == email || strings.Contains(name, "@")) {
			name = user.Name
		}
	}
	if name == "" {
		name = email
	}

	score := asInt(firstValue(doc, "total_score", "score"))
	maxScore := asInt(firstValue(doc, "max_score"))
	pct := asFloat(doc["percentage"])
	if pct == 0 && maxScore > 0 {
		pct = float64(score) / float64(maxScore) * 100
	}

	outcome := deriveOutcome(slug, doc, pct)

	now := time.Now().UTC()
	no, err := nextCertNo(now)
	if err != nil {
		return nil, err
	}
	cert := &models.Certificate{
		ID:         primitive.NewObjectID().Hex(),
		CertNo:     no,
		UserID:     owner,
		UserName:   name,
		UserEmail:  email,
		TestSlug:   strings.ToLower(slug),
		TestName:   meta.name,
		ResultID:   resultID,
		Outcome:    outcome,
		Details:    detailsFor(slug, doc),
		Score:      score,
		MaxScore:   maxScore,
		Percentage: round1(pct),
		IssuedAt:   now,
		CreatedAt:  now,
	}
	pdfBytes, err := Render(cert)
	if err != nil {
		return nil, err
	}
	cert.PDF = pdfBytes
	if _, err := config.CertificatesCollection.InsertOne(ctx, cert); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			var again models.Certificate
			if e := config.CertificatesCollection.FindOne(ctx, bson.M{"test_slug": slug, "result_id": resultID}).Decode(&again); e == nil {
				return &again, nil
			}
		}
		return nil, err
	}
	return cert, nil
}

// GetPDF issues (or returns) the certificate and returns its PDF bytes.
func GetPDF(userID, slug, resultID string) (*models.Certificate, error) {
	cert, err := Issue(userID, slug, resultID)
	if err != nil {
		return nil, err
	}
	// A revoked certificate stays in the collection for the audit trail, but
	// the PDF must no longer be downloadable — otherwise revocation is cosmetic.
	if cert.Revoked {
		return nil, ErrCertRevoked
	}
	touchDownload(cert.ID)
	return cert, nil
}

// GetPDFForAdmin is the audit-path download: an admin may still retrieve a
// revoked certificate document to investigate a dispute.
func GetPDFForAdmin(slug, resultID string) (*models.Certificate, error) {
	cert, err := Issue("", slug, resultID)
	if err != nil {
		return nil, err
	}
	touchDownload(cert.ID)
	return cert, nil
}

func touchDownload(id string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, _ = config.CertificatesCollection.UpdateOne(ctx, bson.M{"_id": id}, bson.M{"$inc": bson.M{"downloaded": 1}})
}

func ListForUser(userID string) ([]models.Certificate, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	cur, err := config.CertificatesCollection.Find(ctx, bson.M{"user_id": userID},
		options.Find().SetSort(bson.D{{Key: "issued_at", Value: -1}}).SetProjection(bson.M{"pdf": 0}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	out := make([]models.Certificate, 0)
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// VerifyByNo powers the public verification page.
func VerifyByNo(no string) (*models.Certificate, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	var cert models.Certificate
	if err := config.CertificatesCollection.FindOne(ctx, bson.M{"cert_no": strings.TrimSpace(no)},
		options.FindOne().SetProjection(bson.M{"pdf": 0})).Decode(&cert); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, ErrCertNotFound
		}
		return nil, err
	}
	return &cert, nil
}

// Revoke marks a certificate invalid without deleting its audit trail.
func Revoke(no string, revoked bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	set := bson.M{"revoked": revoked}
	if revoked {
		set["revoked_at"] = time.Now().UTC()
	}
	res, err := config.CertificatesCollection.UpdateOne(ctx, bson.M{"cert_no": no}, bson.M{"$set": set})
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return ErrCertNotFound
	}
	return nil
}

// ---------------------------------------------------------------------------
// Certificate content
// ---------------------------------------------------------------------------

// deriveOutcome is the headline line under the test name. Only the cognitive
// test is a right/wrong scored test; the rest are interpretive and must never
// print a percentage.
func deriveOutcome(slug string, doc bson.M, pct float64) string {
	switch strings.ToLower(slug) {
	case "mbti":
		if v := asString(doc["mbti_type"]); v != "" {
			return "Personality type: " + v
		}
	case "pescio":
		if v := asString(doc["top_category"]); v != "" {
			return "Top career category: " + v
		}
	case "cognitive":
		if asInt(firstValue(doc, "max_score")) > 0 {
			return fmt.Sprintf("Overall score: %.0f%%", pct)
		}
	}
	// Free-text interpretations are deliberately NOT used here. They contain
	// judgements ("needs improvement", "challenges in emotional control") that
	// have no place on a credential a student shows to a university. A
	// certificate states facts: the type, the category, the score.
	return ""
}

// asSlice accepts the shapes a decoded BSON array can take (primitive.A).
func asSlice(v interface{}) []interface{} {
	switch rows := v.(type) {
	case primitive.A:
		return rows
	case []interface{}:
		return rows
	}
	return nil
}

// formatDuration turns the stored seconds into something a reader understands.
func formatDuration(seconds int) string {
	if seconds <= 0 {
		return ""
	}
	if seconds < 60 {
		return fmt.Sprintf("%ds", seconds)
	}
	m := seconds / 60
	s := seconds % 60
	if s == 0 {
		return fmt.Sprintf("%dm", m)
	}
	return fmt.Sprintf("%dm %ds", m, s)
}

// detailsFor builds the certificate's detail strip for one test type. Every
// value is taken from the stored result — nothing is invented, and sections
// that were not scored are left out.
func detailsFor(slug string, doc bson.M) []models.CertificateDetail {
	out := make([]models.CertificateDetail, 0, 8)
	add := func(label, value string) {
		if strings.TrimSpace(value) == "" || len(out) >= 8 {
			return
		}
		out = append(out, models.CertificateDetail{Label: label, Value: value})
	}
	pct := func(v interface{}) string {
		f := asFloat(v)
		if f <= 0 {
			return ""
		}
		return fmt.Sprintf("%.0f%%", f)
	}

	switch strings.ToLower(slug) {
	case "cognitive":
		answers := asSlice(doc["answers"])
		add("Questions", fmt.Sprintf("%d", len(answers)))
		if correct, total := asInt(doc["correct_answers"]), asInt(doc["total_questions"]); total > 0 {
			add("Correct answers", fmt.Sprintf("%d / %d", correct, total))
		}
		for _, section := range []struct{ label, key string }{
			{"Numerical", "numerical_percentage"},
			{"Verbal", "verbal_percentage"},
			{"Logical", "logical_percentage"},
			{"Abstract", "abstract_percentage"},
			{"Spatial", "spatial_percentage"},
		} {
			add(section.label, pct(doc[section.key]))
		}

	case "pescio":
		for _, area := range []struct{ label, key string }{
			{"Practical", "practical_score"},
			{"Enterprising", "enterprising_score"},
			{"Social", "social_score"},
			{"Creative", "creative_score"},
			{"Investigative", "investigative_score"},
			{"Organisational", "organisational_score"},
		} {
			if v := asInt(doc[area.key]); v > 0 {
				add(area.label, fmt.Sprintf("%d", v))
			}
		}

	case "mbti":
		if answers := asSlice(doc["answers"]); len(answers) > 0 {
			add("Questions answered", fmt.Sprintf("%d", len(answers)))
		}

	case "psychometric", "behavioral":
		if score, maxScore := asInt(firstValue(doc, "total_score", "score")), asInt(doc["max_score"]); maxScore > 0 {
			add("Score", fmt.Sprintf("%d / %d", score, maxScore))
		}
	}

	if d := formatDuration(asInt(doc["total_time_spent"])); d != "" {
		add("Time taken", d)
	}
	if t, ok := doc["completed_at"].(primitive.DateTime); ok {
		if when := t.Time(); when.Year() > 2000 {
			add("Completed", when.Format("2 Jan 2006"))
		}
	}
	return out
}
