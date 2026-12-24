package studentsvc

import (
	"testing"

	"gobackend/models"
)

// Real strings taken from college_details.admissions.english_proficiency.
const (
	agsmText = "UNSW Business School postgraduate coursework minimums: IELTS Academic 7.0 overall (min 6.0 each subtest); TOEFL iBT 94 overall (min 25 writing, 23 reading/listening/speaking); PTE Academic 65 overall (min 54 each)."
	ceuText  = "Required for applicants whose first language is not English; native English speakers are normally exempt. Official minimums: TOEFL iBT 88 for bachelor's and master's, TOEFL iBT 100 for doctoral programs; IELTS Academic 6.5; TOEFL paper-based 570."
	aguText  = "Undergraduate: IELTS 6.0 (or equivalent TOEFL, or pass the AGU English test) for Doctor of Medicine; IELTS 5.5 or AGU English Placement Test at B2 for BSc Nursing. Postgraduate: IELTS 5.0–6.5 depending on programme."
	bsuText  = "No external English certificate (IELTS/TOEFL/PTE) is required. Foreign applicants to English-taught programmes must pass a BSU interview confirming a level of English sufficient to master the programme."
	aiubText = "International applicants must submit TOEFL/IELTS/GRE/GMAT/SAT scores as applicable. AIUB publishes a minimum TOEFL score of 550 (paper-based) but no minimum IELTS band."
)

func TestEnglishRequirementFor(t *testing.T) {
	cases := []struct {
		name    string
		text    string
		want    float64
		noTest  bool
		wantAny bool
	}{
		{"agsm overall band", agsmText, 7.0, false, true},
		{"ceu band", ceuText, 6.5, false, true},
		{"agu lowest published", aguText, 5.0, false, true},
		{"belarusian no certificate", bsuText, 0, true, true},
		{"aiub no ielts band", aiubText, 0, false, false},
		{"empty", "", 0, false, false},
	}
	for _, tc := range cases {
		got := englishRequirementFor(tc.text)
		if got.NoTest != tc.noTest {
			t.Fatalf("%s: NoTest=%v want %v", tc.name, got.NoTest, tc.noTest)
		}
		if tc.wantAny && got.MinBand != tc.want {
			t.Fatalf("%s: band=%v want %v", tc.name, got.MinBand, tc.want)
		}
		if got.Note == "" {
			t.Fatalf("%s: expected an explanatory note", tc.name)
		}
	}
}

func TestScoreFitFor(t *testing.T) {
	docWith := func(text string) map[string]interface{} {
		return map[string]interface{}{
			"admissions": map[string]interface{}{"english_proficiency": text},
		}
	}
	withIELTS := func(band float64) *models.TestScores {
		return &models.TestScores{IELTS: &models.IELTSScore{
			Overall: band, Complete: true,
			Listening: 6.0, Reading: 6.0, Writing: 6.0, Speaking: 6.0,
		}}
	}

	if fit, _ := scoreFitFor(docWith(agsmText), nil); fit != "" {
		t.Fatalf("no scores must produce no verdict, got %q", fit)
	}
	if fit, note := scoreFitFor(docWith(agsmText), withIELTS(7.0)); fit != "meets" || note == "" {
		t.Fatalf("7.0 vs 7.0 should meet, got %q / %q", fit, note)
	}
	if fit, _ := scoreFitFor(docWith(agsmText), withIELTS(6.5)); fit != "below" {
		t.Fatalf("6.5 vs 7.0 should be below, got %q", fit)
	}
	if fit, _ := scoreFitFor(docWith(aguText), withIELTS(5.0)); fit != "meets" {
		t.Fatalf("5.0 vs lowest published 5.0 should meet, got %q", fit)
	}
	if fit, _ := scoreFitFor(docWith(bsuText), withIELTS(5.5)); fit != "meets" {
		t.Fatalf("no-certificate university should meet, got %q", fit)
	}
	if fit, _ := scoreFitFor(docWith(aiubText), withIELTS(6.5)); fit != "unknown" {
		t.Fatalf("unpublished band should be unknown, got %q", fit)
	}
	// An incomplete IELTS is shown as pending, never as a verdict.
	if fit, note := scoreFitFor(docWith(agsmText), &models.TestScores{IELTS: &models.IELTSScore{Writing: 6}}); fit != "unknown" || note == "" {
		t.Fatalf("incomplete IELTS must be unknown with a note, got %q / %q", fit, note)
	}
}

func TestGREGuidance(t *testing.T) {
	if GREGuidance(nil) != "" {
		t.Fatalf("nil GRE must produce no guidance")
	}
	if GREGuidance(&models.GREScore{Overall: 0}) != "" {
		t.Fatalf("zero GRE must produce no guidance")
	}
	if GREGuidance(&models.GREScore{Overall: 269}) == "" {
		t.Fatalf("expected guidance for a 269")
	}
	if GREGuidance(&models.GREScore{Overall: 320}) == "" {
		t.Fatalf("expected guidance for a 320")
	}
}

func TestTestScoresHasAny(t *testing.T) {
	var empty *models.TestScores
	if empty.HasAny() {
		t.Fatalf("nil snapshot has nothing")
	}
	if (&models.TestScores{}).HasAny() {
		t.Fatalf("empty snapshot has nothing")
	}
	if !(&models.TestScores{GRE: &models.GREScore{Overall: 300}}).HasAny() {
		t.Fatalf("GRE total counts")
	}
	if !(&models.TestScores{IELTS: &models.IELTSScore{Overall: 6.5}}).HasAny() {
		t.Fatalf("IELTS overall counts")
	}
	if !(&models.TestScores{IELTS: &models.IELTSScore{Writing: 6}}).HasAny() {
		t.Fatalf("a recorded section must still be visible as a partial result")
	}
}

func TestScoreFitForTOEFL(t *testing.T) {
	doc := map[string]interface{}{
		"admissions": map[string]interface{}{
			"english_proficiency_requirements": []interface{}{
				map[string]interface{}{
					"test_name":             "TOEFL iBT",
					"minimum_overall_score": "81",
					"minimum_section_scores": map[string]interface{}{
						"Writing": "21", "Reading": "16", "Listening": "16", "Speaking": "19",
					},
				},
			},
		},
	}
	complete := &models.TestScores{TOEFL: &models.TOEFLScore{
		Overall: 90, Complete: true,
		Reading: 24, Listening: 24, Writing: 20, Speaking: 22,
	}}
	if fit, note := scoreFitFor(doc, complete); fit != "below" {
		// writing 20 < 21
		t.Fatalf("TOEFL section minimum must be enforced, got %q / %q", fit, note)
	}
	complete.TOEFL.Writing = 22
	if fit, note := scoreFitFor(doc, complete); fit != "meets" || note == "" {
		t.Fatalf("TOEFL overall+sections should meet, got %q / %q", fit, note)
	}

	pending := &models.TestScores{TOEFL: &models.TOEFLScore{
		Objective: 60, Pending: true, Reading: 30, Listening: 30,
	}}
	if fit, note := scoreFitFor(doc, pending); fit != "unknown" || note == "" {
		t.Fatalf("pending TOEFL must not be compared, got %q / %q", fit, note)
	}
}

func TestScoreFitForTOEFLOnlyCollegeWithIELTS(t *testing.T) {
	doc := map[string]interface{}{
		"admissions": map[string]interface{}{
			"english_proficiency": "TOEFL iBT 90",
		},
	}
	scores := &models.TestScores{IELTS: &models.IELTSScore{Overall: 7.0, Complete: true, Listening: 7, Reading: 7, Writing: 7, Speaking: 7}}
	if fit, note := scoreFitFor(doc, scores); fit != "unknown" || note == "" {
		t.Fatalf("IELTS-only student at a TOEFL-only college must be unknown, got %q / %q", fit, note)
	}
}

func TestScoreFitForTOEFLPendingIsNotMeets(t *testing.T) {
	doc := map[string]interface{}{
		"admissions": map[string]interface{}{
			"english_proficiency_requirements": []interface{}{
				map[string]interface{}{"test_name": "TOEFL iBT", "minimum_overall_score": "79"},
			},
		},
	}
	pending := &models.TestScores{TOEFL: &models.TOEFLScore{Objective: 60, Pending: true}}
	if fit, _ := scoreFitFor(doc, pending); fit == "meets" {
		t.Fatalf("an objective-only TOEFL must never meet a total-score requirement")
	}
}
