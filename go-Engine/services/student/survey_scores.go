package studentsvc

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"gobackend/config"
	"gobackend/models"
	achievable "gobackend/services/achievable"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// ---------------------------------------------------------------------------
// TRU Achievable bridge (GRE / IELTS scores)
// ---------------------------------------------------------------------------

// userEmailFor resolves the login email of a user id. Scores live in another
// database and email is the only shared key.
func userEmailFor(ctx context.Context, userID string) string {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return ""
	}
	var row struct {
		Email string `bson:"email"`
	}
	if err := config.UserCollection.FindOne(ctx, bson.M{"_id": userID},
		options.FindOne().SetProjection(bson.M{"email": 1})).Decode(&row); err != nil {
		return ""
	}
	return strings.TrimSpace(row.Email)
}

// SurveyTestScores returns the scores the survey step should display.
func SurveyTestScores(userID string) (*models.TestScores, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	email := userEmailFor(ctx, userID)
	if strings.TrimSpace(email) == "" {
		return nil, fmt.Errorf("account has no email for score matching")
	}
	return achievable.LatestScores(ctx, email)
}

// scoresForUser is the submit-time variant. A lookup problem must not cost the
// student their survey, but it must be reported to the caller so the UI can say
// that scores were not included.
func scoresForUser(userID string) (*models.TestScores, error) {
	scores, err := SurveyTestScores(userID)
	if err != nil {
		return nil, err
	}
	if scores == nil {
		return nil, nil
	}
	return scores, nil
}

// ---------------------------------------------------------------------------
// Score fit
// ---------------------------------------------------------------------------

// englishRequirement is the part of a college's English policy this service can
// act on. The catalogue stores prose, not numbers, so the band is parsed and
// treated as the *lowest* published threshold — the easiest route in.
type englishRequirement struct {
	MinBand float64
	NoTest  bool
	Note    string
}

var reIELTSBand = regexp.MustCompile(`(?i)ielts[^0-9]{0,40}?([4-9](?:[.,][05])?)`)

// englishRequirementFor parses "IELTS Academic 7.0 overall (min 6.0 each)" or
// "IELTS 5.0–6.5 depending on programme" into the lowest band mentioned.
func englishRequirementFor(text string) englishRequirement {
	raw := strings.TrimSpace(text)
	if raw == "" {
		return englishRequirement{Note: "English requirement not published"}
	}
	lower := strings.ToLower(raw)

	// Some universities explicitly accept an internal interview/placement test
	// instead of a certificate.
	if strings.Contains(lower, "no external english certificate") ||
		strings.Contains(lower, "english certificate is not required") {
		return englishRequirement{NoTest: true, Note: "No external English certificate required"}
	}

	best := 0.0
	for _, m := range reIELTSBand.FindAllStringSubmatch(raw, -1) {
		v, err := strconv.ParseFloat(strings.Replace(m[1], ",", ".", 1), 64)
		if err != nil || v < 4 || v > 9 {
			continue
		}
		if best == 0 || v < best {
			best = v
		}
	}
	if best == 0 {
		return englishRequirement{Note: "English requirement not published as a band"}
	}
	return englishRequirement{
		MinBand: best,
		Note:    fmt.Sprintf("Lowest published IELTS band %.1f", best),
	}
}

// GREGuidance is a general (not college-specific) read on a GRE total. The
// catalogue carries no GRE minimums, so this is advisory only.
func GREGuidance(g *models.GREScore) string {
	if g == nil || g.Overall <= 0 {
		return ""
	}
	switch {
	case g.Overall < 290:
		return "Below the range most competitive programmes expect — a retake is worth planning."
	case g.Overall < 310:
		return "Competitive for many programmes; top-ranked ones usually look for more."
	default:
		return "Strong score for most programmes."
	}
}
