package studentsvc

import (
	"context"
	"os"
	"testing"

	"gobackend/config"
	"gobackend/models"

	"go.mongodb.org/mongo-driver/bson"
)

func liveCollege(t *testing.T, ctx context.Context, name string) map[string]interface{} {
	t.Helper()
	var doc map[string]interface{}
	if err := config.CollegeCollection.FindOne(ctx, bson.M{"college_name": name}).Decode(&doc); err != nil {
		t.Fatalf("load %s: %v", name, err)
	}
	return doc
}

func liveIELTS(overall, section float64) *models.TestScores {
	return &models.TestScores{IELTS: &models.IELTSScore{
		Overall: overall, Complete: true, Module: "Academic",
		Listening: section, Reading: section, Writing: section, Speaking: section,
	}}
}

func liveTOEFL(overall, reading, listening, writing, speaking int) *models.TestScores {
	return &models.TestScores{TOEFL: &models.TOEFLScore{
		Overall: overall, Complete: true, Format: "iBT",
		Reading: reading, Listening: listening, Writing: writing, Speaking: speaking,
	}}
}

// TestLiveRequirementFit checks the real college requirement shapes: structured
// IELTS + TOEFL rows, section minimums, a no-certificate policy, and a
// paper-based TOEFL requirement that must not be compared with an iBT score.
func TestLiveRequirementFit(t *testing.T) {
	if os.Getenv("TRU_TEST_MONGO") != "1" {
		t.Skip("set TRU_TEST_MONGO=1 to run the MongoDB integration test")
	}
	if err := config.ConnectDatabase(); err != nil {
		t.Fatalf("connect mongo: %v", err)
	}
	t.Cleanup(config.DisconnectDatabase)
	ctx := context.Background()

	antal := liveCollege(t, ctx, "Antwerp Management School")
	if fit, note := scoreFitFor(antal, liveIELTS(6.5, 6.0)); fit != "meets" || note == "" {
		t.Fatalf("Antwerp IELTS 6.5 should meet: %q / %q", fit, note)
	}
	if fit, _ := scoreFitFor(antal, liveIELTS(6.0, 6.0)); fit != "below" {
		t.Fatalf("Antwerp IELTS 6.0 should be below: %q", fit)
	}
	if fit, note := scoreFitFor(antal, liveTOEFL(90, 24, 24, 22, 22)); fit != "meets" || note == "" {
		t.Fatalf("Antwerp TOEFL 90 should meet: %q / %q", fit, note)
	}
	agsm := liveCollege(t, ctx, "AGSM at UNSW Business School")
	if fit, _ := scoreFitFor(agsm, liveTOEFL(105, 30, 30, 26, 22)); fit != "below" {
		t.Fatalf("AGSM publishes Speaking 23; 22 must be below: %q", fit)
	}
	if fit, note := scoreFitFor(agsm, liveTOEFL(105, 30, 30, 26, 24)); fit != "meets" || note == "" {
		t.Fatalf("AGSM TOEFL with all sections should meet: %q / %q", fit, note)
	}

	melbourne := liveCollege(t, ctx, "University of Melbourne")
	if fit, note := scoreFitFor(melbourne, liveIELTS(6.5, 6.0)); fit != "meets" || note == "" {
		t.Fatalf("Melbourne IELTS 6.5/6.0 should meet: %q / %q", fit, note)
	}
	if fit, _ := scoreFitFor(melbourne, liveIELTS(7.0, 5.5)); fit != "below" {
		t.Fatalf("Melbourne IELTS 7.0 with Writing 5.5 should be below: %q", fit)
	}
	if fit, note := scoreFitFor(melbourne, liveTOEFL(90, 24, 24, 22, 22)); fit != "meets" || note == "" {
		t.Fatalf("Melbourne TOEFL 90 should meet: %q / %q", fit, note)
	}

	badji := liveCollege(t, ctx, "Badji Mokhtar University – Annaba")
	if fit, _ := scoreFitFor(badji, liveIELTS(5.5, 5.5)); fit != "unknown" {
		t.Fatalf("Badji publishes no requirement, so it must be unknown: %q", fit)
	}

	bsu := liveCollege(t, ctx, "Belarusian State University")
	if fit, _ := scoreFitFor(bsu, liveIELTS(5.5, 5.5)); fit != "meets" {
		t.Fatalf("BSU no-certificate policy should meet: %q", fit)
	}

	aiub := liveCollege(t, ctx, "American International University-Bangladesh")
	if fit, note := scoreFitFor(aiub, liveIELTS(6.5, 6.5)); fit != "unknown" || note == "" {
		t.Fatalf("AIUB has no IELTS minimum, must be unknown: %q / %q", fit, note)
	}
	if fit, _ := scoreFitFor(aiub, liveTOEFL(90, 24, 24, 22, 22)); fit != "unknown" {
		t.Fatalf("AIUB publishes paper-based TOEFL 550; iBT 90 must not be compared: %q", fit)
	}
}

func TestLiveShortlistUsesScores(t *testing.T) {
	if os.Getenv("TRU_TEST_MONGO") != "1" {
		t.Skip("set TRU_TEST_MONGO=1 to run the MongoDB integration test")
	}
	if err := config.ConnectDatabase(); err != nil {
		t.Fatalf("connect mongo: %v", err)
	}
	t.Cleanup(config.DisconnectDatabase)

	survey := &models.StudentSurvey{
		ID:              "live-fit-test",
		UserID:          "live-fit-user",
		CountryID:       "Australia",
		DisciplineIDs:   []string{},
		IntakeTargeting: "September 2027",
		Priorities:      []string{"Quality/ranking"},
		Scores:          liveIELTS(6.5, 6.0),
	}
	res, err := ShortlistForSurvey(survey)
	if err != nil {
		t.Fatalf("shortlist: %v", err)
	}
	if len(res.Universities) == 0 {
		t.Fatalf("expected Australian universities")
	}
	first := res.Universities[0]
	if first.Name != "University of Melbourne" || first.ScoreFit != "meets" {
		t.Fatalf("expected Melbourne first with meets, got %s / %q", first.Name, first.ScoreFit)
	}
	for _, row := range res.Universities {
		if row.Name == "AGSM at UNSW Business School" && row.ScoreFit != "below" {
			t.Fatalf("AGSM requires IELTS 7.0; got %q", row.ScoreFit)
		}
	}
}

func TestLiveShortlistUsesFullCatalog(t *testing.T) {
	if os.Getenv("TRU_TEST_MONGO") != "1" {
		t.Skip("set TRU_TEST_MONGO=1 to run the MongoDB integration test")
	}
	if err := config.ConnectDatabase(); err != nil {
		t.Fatalf("connect mongo: %v", err)
	}
	t.Cleanup(config.DisconnectDatabase)

	survey := &models.StudentSurvey{
		ID:              "live-catalog-test",
		UserID:          "live-catalog-user",
		CountryID:       "Australia",
		DisciplineIDs:   []string{"business-management"},
		IntakeTargeting: "September 2027",
		Priorities:      []string{"Quality/ranking"},
	}
	res, err := ShortlistForSurvey(survey)
	if err != nil {
		t.Fatalf("shortlist: %v", err)
	}
	if len(res.Universities) < 3 {
		t.Fatalf("expected the full Australian catalog, got %d", len(res.Universities))
	}
	if res.Universities[0].Name == "" || res.Universities[0].GlobalRanking == nil {
		t.Fatalf("expected a ranked university, got %+v", res.Universities[0])
	}
	for i, row := range res.Universities {
		if i >= 5 {
			break
		}
		t.Logf("%d. %s | %v | %s", i+1, row.Name, row.GlobalRanking, row.ScoreFit)
	}
}
