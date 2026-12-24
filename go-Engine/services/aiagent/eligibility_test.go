package aiagent

import (
	"strings"
	"testing"

	"gobackend/services/qshistory"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

func TestExtractAdmissionCutoffs_StructuredAndAmbiguous(t *testing.T) {
	// Structured bson.M (as decoded from MongoDB) with IELTS overall + bands.
	doc := map[string]interface{}{
		"college_name":    "Example University",
		"approval_status": "approved",
		"admissions": bson.M{
			"english_proficiency_requirements": primitive.A{
				bson.M{
					"test_name":              "IELTS Academic",
					"minimum_overall_score":  "7.0",
					"minimum_section_scores": bson.M{"listening": "6.0", "reading": "6.0", "speaking": "6.0", "writing": "6.5"},
				},
				bson.M{
					"test_name":              "TOEFL iBT",
					"minimum_overall_score":  "94",
					"minimum_section_scores": bson.M{"writing": "25"},
				},
			},
			"gre_total":  "320",
			"gre_quant":  float64(165),
			"gre_verbal": "155",
			"gpa_min":    8.0,
			"gpa_scale":  10,
		},
	}
	co := ExtractAdmissionCutoffs(doc)
	if co.IELTSOverall != 7.0 || co.IELTSMinBand != 6.5 || co.IELTSAmbiguous {
		t.Fatalf("unexpected IELTS cutoffs: %+v", co)
	}
	if co.GRETotal != 320 || co.GREQuant != 165 || co.GREVerbal != 155 {
		t.Fatalf("unexpected GRE cutoffs: %+v", co)
	}
	if co.GPA != 8.0 || co.GPAScale != 10 {
		t.Fatalf("unexpected GPA cutoffs: %+v", co)
	}

	// Programme-specific ambiguous score string must never collapse to one number.
	amb := ExtractAdmissionCutoffs(map[string]interface{}{
		"college_name":    "Ambiguous University",
		"approval_status": "approved",
		"admissions": bson.M{
			"english_proficiency_requirements": primitive.A{
				bson.M{
					"test_name":             "IELTS Academic",
					"minimum_overall_score": "6.0 (Doctor of Medicine); 5.5 (BSc Nursing); 5.0–6.5 by postgraduate programme",
				},
			},
		},
	})
	if amb.IELTSOverall != 0 || !amb.IELTSAmbiguous || amb.HasAny() {
		t.Fatalf("expected ambiguous with no fabricated cutoff, got %+v", amb)
	}

	// Unapproved docs never yield cutoffs.
	unapproved := ExtractAdmissionCutoffs(map[string]interface{}{
		"approval_status": "pending",
		"admissions": bson.M{
			"english_proficiency_requirements": primitive.A{
				bson.M{"test_name": "IELTS Academic", "minimum_overall_score": "6.5"},
			},
		},
	})
	if unapproved.HasAny() || unapproved.IELTSOverall != 0 {
		t.Fatalf("expected zero cutoffs for unapproved doc, got %+v", unapproved)
	}
}

func TestExtractAdmissionCutoffs_TextAndCourseFallback(t *testing.T) {
	// Free-text english_proficiency fallback: single unambiguous IELTS + band.
	docText := map[string]interface{}{
		"approval_status": "approved",
		"admissions": bson.M{
			"english_proficiency": "Standard requirement: IELTS 6.5 overall with 6.0 in each band; TOEFL iBT 81.",
		},
	}
	co := ExtractAdmissionCutoffs(docText)
	if co.IELTSOverall != 6.5 || co.IELTSMinBand != 6.0 || co.IELTSAmbiguous {
		t.Fatalf("unexpected text fallback cutoffs: %+v", co)
	}

	// Multiple programme-specific IELTS scores in text -> ambiguous, no guess.
	docMulti := map[string]interface{}{
		"approval_status": "approved",
		"admissions": bson.M{
			"english_proficiency": "IELTS 6.0 (Medicine); 5.5 (Nursing); 6.5 (Law).",
		},
	}
	coMulti := ExtractAdmissionCutoffs(docMulti)
	if coMulti.IELTSOverall != 0 || !coMulti.IELTSAmbiguous {
		t.Fatalf("expected ambiguous text fallback, got %+v", coMulti)
	}

	// Course-level fallback: consistent course requirement rows.
	docCourse := map[string]interface{}{
		"approval_status": "approved",
		"admissions":      bson.M{},
		"ug_courses_detail": primitive.A{
			primitive.A{"BSc Computer Science", "Requirements: IELTS 6.5 overall"},
			primitive.A{"BSc Mathematics", "Requirements: IELTS 6.5 overall"},
		},
	}
	coCourse := ExtractAdmissionCutoffs(docCourse)
	if coCourse.IELTSOverall != 6.5 || coCourse.Source != "course_level_requirements" {
		t.Fatalf("expected course-level IELTS 6.5, got %+v", coCourse)
	}

	// Conflicting course-level values -> ambiguous.
	docCourseConflict := map[string]interface{}{
		"approval_status": "approved",
		"admissions":      bson.M{},
		"pg_courses_detail": primitive.A{
			primitive.A{"MSc Data Science", "IELTS 6.5 required"},
			primitive.A{"MSc Medicine", "IELTS 7.5 required"},
		},
	}
	coConflict := ExtractAdmissionCutoffs(docCourseConflict)
	if coConflict.IELTSOverall != 0 || !coConflict.IELTSAmbiguous {
		t.Fatalf("expected ambiguous conflicting course requirements, got %+v", coConflict)
	}
}

func TestNormalizeInstitutionName(t *testing.T) {
	if got := NormalizeInstitutionName("The University of Melbourne"); got != "university of melbourne" {
		t.Fatalf("got %q", got)
	}
	if NormalizeInstitutionName("University of Melbourne") != NormalizeInstitutionName("The University of Melbourne") {
		t.Fatalf("expected 'The' prefix to normalize away")
	}
}

func TestEvaluateEligibilityWithCutoffs_DeterministicStatuses(t *testing.T) {
	candidates := []qshistory.RankingEditionRecord{
		{InstitutionName: "The University of Melbourne", Country: "Australia", RankDisplay: "22", RankNumeric: 22},
		{InstitutionName: "Unknown Cutoff University", Country: "Australia", RankDisplay: "28", RankNumeric: 28},
	}
	cutoffs := map[string]AdmissionCutoffs{
		NormalizeInstitutionName("The University of Melbourne"): {
			IELTSOverall: 6.5, IELTSMinBand: 6.0,
			GRETotal: 320, GREQuant: 165,
			GPA: 8.0, GPAScale: 10,
		},
	}

	// 1. Eligible: meets every published cutoff.
	prof := StudentAcademicProfile{IELTSOverall: 7.0, IELTSMinBand: 6.5, GRETotal: 325, GREQuant: 168, GPA: 8.6, GPAScale: 10}
	rows := EvaluateEligibilityWithCutoffs(prof, candidates, cutoffs)
	if len(rows) != 2 {
		t.Fatalf("expected 2 rows, got %d", len(rows))
	}
	if rows[0].Status != EligibilityEligible {
		t.Fatalf("expected Eligible, got %q (%s)", rows[0].Status, rows[0].Note)
	}
	if !strings.Contains(rows[0].Note, "QS rank does not imply") {
		t.Fatalf("expected QS disclaimer in note, got %q", rows[0].Note)
	}
	if rows[1].Status != EligibilityUnknown {
		t.Fatalf("expected Unknown for candidate without cutoffs, got %q", rows[1].Status)
	}

	// 2. Borderline: IELTS 0.5 below published overall -> Borderline (not Eligible).
	profBorder := StudentAcademicProfile{IELTSOverall: 6.0, IELTSMinBand: 6.0, GRETotal: 325, GPA: 8.6, GPAScale: 10}
	rows = EvaluateEligibilityWithCutoffs(profBorder, candidates[:1], cutoffs)
	if rows[0].Status != EligibilityBorderline {
		t.Fatalf("expected Borderline, got %q (%s)", rows[0].Status, rows[0].Note)
	}

	// 3. Below Requirement: well below IELTS/GRE cutoffs.
	profBelow := StudentAcademicProfile{IELTSOverall: 5.5, IELTSMinBand: 5.5, GRETotal: 290, GREQuant: 145, GPA: 8.6, GPAScale: 10}
	rows = EvaluateEligibilityWithCutoffs(profBelow, candidates[:1], cutoffs)
	if rows[0].Status != EligibilityBelow {
		t.Fatalf("expected Below Requirement, got %q (%s)", rows[0].Status, rows[0].Note)
	}
	if !strings.Contains(rows[0].Note, "IELTS overall") || !strings.Contains(rows[0].Note, "GRE total") {
		t.Fatalf("expected failing dimensions in note, got %q", rows[0].Note)
	}

	// 4. Partial profile: only IELTS provided -> compares IELTS, flags missing GRE/GPA.
	profPartial := StudentAcademicProfile{IELTSOverall: 7.0}
	rows = EvaluateEligibilityWithCutoffs(profPartial, candidates[:1], cutoffs)
	if rows[0].Status != EligibilityEligible {
		t.Fatalf("expected Eligible on partial profile, got %q (%s)", rows[0].Status, rows[0].Note)
	}
	if !strings.Contains(rows[0].Note, "GRE total not provided") {
		t.Fatalf("expected missing GRE note, got %q", rows[0].Note)
	}

	// 5. Partial profile with no overlapping dimension -> Unknown (no guessing).
	profNoOverlap := StudentAcademicProfile{IELTSOverall: 7.0}
	onlyGRE := map[string]AdmissionCutoffs{
		NormalizeInstitutionName("The University of Melbourne"): {GRETotal: 320},
	}
	rows = EvaluateEligibilityWithCutoffs(profNoOverlap, candidates[:1], onlyGRE)
	if rows[0].Status != EligibilityUnknown {
		t.Fatalf("expected Unknown when profile has no overlapping score, got %q (%s)", rows[0].Status, rows[0].Note)
	}

	// 6. Incomplete profile -> Unknown with sign-in/profile guidance.
	rows = EvaluateEligibilityWithCutoffs(StudentAcademicProfile{ProfileIncomplete: true}, candidates[:1], cutoffs)
	if rows[0].Status != EligibilityUnknown || !strings.Contains(rows[0].Note, "Add your IELTS/GRE/GPA") {
		t.Fatalf("expected Unknown with profile guidance, got %q (%s)", rows[0].Status, rows[0].Note)
	}

	// 7. GPA scale mismatch is never compared across scales.
	mismatch := map[string]AdmissionCutoffs{
		NormalizeInstitutionName("The University of Melbourne"): {GPA: 3.5, GPAScale: 4},
	}
	rows = EvaluateEligibilityWithCutoffs(StudentAcademicProfile{GPA: 8.6, GPAScale: 10}, candidates[:1], mismatch)
	if rows[0].Status != EligibilityUnknown || !strings.Contains(rows[0].Note, "GPA scales differ") {
		t.Fatalf("expected GPA scale mismatch to stay Unknown, got %q (%s)", rows[0].Status, rows[0].Note)
	}

	// 8. High QS rank candidate with low scores is still Below Requirement.
	profLow := StudentAcademicProfile{IELTSOverall: 5.0, GRETotal: 280, GPA: 6.0, GPAScale: 10}
	rankOne := []qshistory.RankingEditionRecord{{InstitutionName: "The University of Melbourne", Country: "Australia", RankDisplay: "1", RankNumeric: 1}}
	rows = EvaluateEligibilityWithCutoffs(profLow, rankOne, cutoffs)
	if rows[0].Status != EligibilityBelow {
		t.Fatalf("expected Below Requirement regardless of QS rank, got %q", rows[0].Status)
	}
}
