package studentsvc

import (
	"testing"

	"gobackend/models"

	"go.mongodb.org/mongo-driver/bson"
)

func TestNormalizeAcademicLevel(t *testing.T) {
	cases := map[string]string{
		"Bachelor":      LevelBachelor,
		"bachelor's":    LevelBachelor,
		"UG":            LevelBachelor,
		"undergraduate": LevelBachelor,
		"Master":        LevelMaster,
		"Master's":      LevelMaster,
		"MSc":           LevelMaster,
		"PG":            LevelMaster,
		"Doctorate":     LevelDoctorate,
		"PhD":           LevelDoctorate,
		"ph.d.":         LevelDoctorate,
		"":              "",
		"diploma":       "",
	}
	for in, want := range cases {
		if got := NormalizeAcademicLevel(in); got != want {
			t.Fatalf("NormalizeAcademicLevel(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNormalizeAcademic(t *testing.T) {
	if got := NormalizeAcademic(nil); got != nil {
		t.Fatalf("nil must stay nil")
	}
	if got := NormalizeAcademic(&models.AcademicBackground{}); got != nil {
		t.Fatalf("empty block must be dropped")
	}

	got := NormalizeAcademic(&models.AcademicBackground{Level: "Masters", GPAScore: 7.8, GPAScale: 10, Backlogs: 2})
	if got == nil || got.Level != LevelMaster || got.GPAScore != 7.8 || got.Backlogs != 2 {
		t.Fatalf("unexpected normalisation: %+v", got)
	}

	// Unsupported scale drops the score instead of comparing 8/10 with 3.5/4.
	got = NormalizeAcademic(&models.AcademicBackground{Level: "master", GPAScore: 8, GPAScale: 7})
	if got == nil || got.GPAScore != 0 || got.GPAScale != 0 {
		t.Fatalf("unsupported scale must drop the GPA: %+v", got)
	}

	// Score above the scale is nonsense.
	got = NormalizeAcademic(&models.AcademicBackground{Level: "master", GPAScore: 12, GPAScale: 10})
	if got == nil || got.GPAScore != 0 {
		t.Fatalf("score above scale must drop: %+v", got)
	}

	// Negative backlogs clamp to zero.
	got = NormalizeAcademic(&models.AcademicBackground{Level: "master", Backlogs: -3})
	if got == nil || got.Backlogs != 0 {
		t.Fatalf("negative backlogs must clamp: %+v", got)
	}
}

func TestCheckLevel(t *testing.T) {
	pgOnly := map[string]interface{}{
		"college_name": "AGSM",
		"pg_programs":  []interface{}{"MBA", "Master of Finance"},
		"ug_programs":  []interface{}{},
	}
	both := map[string]interface{}{
		"college_name": "CEU",
		"ug_programs":  []interface{}{"Bachelor of Economics"},
		"pg_programs":  []interface{}{"Master in Computer Science"},
	}

	if got := checkLevel(pgOnly, LevelBachelor, nil); got.Known || got.Offers {
		t.Fatalf("a PG-only college has no UG data: %+v", got)
	}
	if got := checkLevel(pgOnly, LevelMaster, nil); !got.Known || !got.Offers || !got.Matched {
		t.Fatalf("PG programmes should match: %+v", got)
	}
	if got := checkLevel(both, LevelBachelor, []string{"economics"}); !got.Matched {
		t.Fatalf("field match should hit: %+v", got)
	}
	if got := checkLevel(both, LevelBachelor, []string{"medicine"}); got.Matched {
		t.Fatalf("wrong field must not match: %+v", got)
	}
}

func TestPreferLevelNeverEmpties(t *testing.T) {
	mk := func(docs ...map[string]interface{}) []shortlistCandidate {
		out := make([]shortlistCandidate, 0, len(docs))
		for _, d := range docs {
			out = append(out, shortlistCandidate{doc: d, name: str(d["college_name"])})
		}
		return out
	}
	pgOnly := map[string]interface{}{"college_name": "PG Only", "pg_programs": []interface{}{"MBA"}}
	both := map[string]interface{}{"college_name": "Both", "ug_programs": []interface{}{"BSc"}, "pg_programs": []interface{}{"MSc"}}

	// Requested level exists in the field: keep only those colleges.
	got, note := preferLevel(mk(pgOnly, both), LevelBachelor, nil)
	if len(got) != 1 || got[0].name != "Both" {
		t.Fatalf("expected only the bachelor college, got %v", got)
	}
	if note != "" {
		t.Fatalf("no note expected when the filter applied: %q", note)
	}

	// Nothing teaches that level: keep everything and explain.
	got, note = preferLevel(mk(pgOnly), LevelBachelor, nil)
	if len(got) != 1 {
		t.Fatalf("must not empty the list, got %d", len(got))
	}
	if note == "" {
		t.Fatalf("expected an explanation")
	}

	// No level asked: untouched.
	got, note = preferLevel(mk(pgOnly, both), "", nil)
	if len(got) != 2 || note != "" {
		t.Fatalf("empty level must not filter")
	}
}

func TestStructuredEnglishMin(t *testing.T) {
	doc := func(rows ...map[string]interface{}) map[string]interface{} {
		list := make([]interface{}, 0, len(rows))
		for _, r := range rows {
			list = append(list, r)
		}
		return map[string]interface{}{"admissions": map[string]interface{}{"english_proficiency_requirements": list}}
	}

	if got := structuredEnglishMin(doc(map[string]interface{}{"test_name": "IELTS Academic", "minimum_overall_score": "7.0"})); got != 7.0 {
		t.Fatalf("simple band: got %v", got)
	}
	// The AGU shape: several programmes in one string -> lowest published band.
	multi := doc(map[string]interface{}{
		"test_name":             "IELTS",
		"minimum_overall_score": "6.0 (Doctor of Medicine); 5.5 (BSc Nursing, BSc EMS); 5.0–6.5 by postgraduate programme",
	})
	if got := structuredEnglishMin(multi); got != 5.0 {
		t.Fatalf("multi-programme band: got %v", got)
	}
	// A TOEFL row must be ignored.
	if got := structuredEnglishMin(doc(map[string]interface{}{"test_name": "TOEFL iBT", "minimum_overall_score": "88"})); got != 0 {
		t.Fatalf("TOEFL must not be read as IELTS: got %v", got)
	}
	// A null IELTS row is "not published", not zero.
	if got := structuredEnglishMin(doc(map[string]interface{}{"test_name": "IELTS", "minimum_overall_score": nil})); got != 0 {
		t.Fatalf("null band must be 0, got %v", got)
	}
	if got := structuredEnglishMin(map[string]interface{}{}); got != 0 {
		t.Fatalf("missing field must be 0, got %v", got)
	}
}

func TestScoreFitUsesStructuredFirst(t *testing.T) {
	// Prose says 6.0, the structured row says 7.0: the structured value wins.
	doc := map[string]interface{}{
		"admissions": map[string]interface{}{
			"english_proficiency": "IELTS Academic 6.0",
			"english_proficiency_requirements": []interface{}{
				map[string]interface{}{"test_name": "IELTS Academic", "minimum_overall_score": "7.0"},
			},
		},
	}
	scores := func(band float64) *models.TestScores {
		return &models.TestScores{IELTS: &models.IELTSScore{Overall: band, Complete: true}}
	}

	if fit, _ := scoreFitFor(doc, scores(6.5)); fit != "below" {
		t.Fatalf("6.5 vs structured 7.0 must be below, got %q", fit)
	}
	if fit, _ := scoreFitFor(doc, scores(7.0)); fit != "meets" {
		t.Fatalf("7.0 vs 7.0 must meet, got %q", fit)
	}

	// With no structured row, the prose is still used.
	proseOnly := map[string]interface{}{
		"admissions": map[string]interface{}{"english_proficiency": "IELTS Academic 6.5"},
	}
	if fit, _ := scoreFitFor(proseOnly, scores(6.0)); fit != "below" {
		t.Fatalf("prose fallback failed, got %q", fit)
	}
}

// Regression: BSON arrays decode into primitive.A, which a []interface{} type
// switch silently misses. Everything that reads a list off a college document
// must handle it.
func TestDecodedBSONArraysAreRead(t *testing.T) {
	raw, err := bson.Marshal(bson.M{
		"college_name": "Decoded College",
		"pg_programs":  bson.A{"Master of Business Administration", "MSc Finance"},
		"ug_programs":  bson.A{},
		"admissions": bson.M{"english_proficiency_requirements": bson.A{
			bson.M{"test_name": "IELTS Academic", "minimum_overall_score": "6.5"},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]interface{}
	if err := bson.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}

	if got := stringSlice(doc["pg_programs"]); len(got) != 2 {
		t.Fatalf("stringSlice missed decoded array: %v", got)
	}
	check := checkLevel(doc, LevelMaster, []string{"finance"})
	if !check.Known || !check.Matched {
		t.Fatalf("checkLevel missed decoded programmes: %+v", check)
	}
	if got := structuredEnglishMin(doc); got != 6.5 {
		t.Fatalf("structuredEnglishMin missed decoded requirements: %v", got)
	}
}
