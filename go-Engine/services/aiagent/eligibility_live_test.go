package aiagent

import (
	"context"
	"os"
	"testing"
	"time"

	"gobackend/config"
	"gobackend/services/qshistory"

	"github.com/joho/godotenv"
)

// TestLiveFetchCutoffsForCandidates verifies against the local tru-main MongoDB
// that batch cutoff lookup matches a real QS candidate ("The University of
// Melbourne" -> approved "University of Melbourne" with IELTS 6.5/6.0) in one
// query. Guarded by TRU_TEST_LIVE=1.
func TestLiveFetchCutoffsForCandidates(t *testing.T) {
	if os.Getenv("TRU_TEST_LIVE") != "1" {
		t.Skip("set TRU_TEST_LIVE=1 to run live Mongo eligibility cutoff test")
	}
	_ = godotenv.Load("../../.env")
	if err := config.ConnectDatabase(); err != nil {
		t.Fatalf("mongo connect: %v", err)
	}
	defer config.DisconnectDatabase()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	candidates := []qshistory.RankingEditionRecord{
		{InstitutionName: "The University of Melbourne", Country: "Australia", RankDisplay: "22", RankNumeric: 22},
		{InstitutionName: "Australian National University (ANU)", Country: "Australia", RankDisplay: "29", RankNumeric: 29},
		{InstitutionName: "AGSM at UNSW Business School", Country: "Australia", RankDisplay: "19", RankNumeric: 19},
	}
	cutoffs, err := FetchCutoffsForCandidates(ctx, candidates)
	if err != nil {
		t.Fatalf("FetchCutoffsForCandidates: %v", err)
	}
	melb, ok := cutoffs[NormalizeInstitutionName("The University of Melbourne")]
	if !ok || melb.IELTSOverall != 6.5 || melb.IELTSMinBand != 6.0 {
		t.Fatalf("expected University of Melbourne IELTS 6.5/6.0, got ok=%v %+v", ok, melb)
	}

	// Deterministic evaluation against real cutoff: eligible vs below.
	eligProf := StudentAcademicProfile{IELTSOverall: 7.0, IELTSMinBand: 6.5}
	rows := EvaluateEligibilityWithCutoffs(eligProf, candidates[:1], cutoffs)
	if len(rows) != 1 || rows[0].Status != EligibilityEligible {
		t.Fatalf("expected Eligible for IELTS 7.0/6.5, got %+v", rows)
	}
	belowProf := StudentAcademicProfile{IELTSOverall: 5.5, IELTSMinBand: 5.0}
	rows = EvaluateEligibilityWithCutoffs(belowProf, candidates[:1], cutoffs)
	if len(rows) != 1 || rows[0].Status != EligibilityBelow {
		t.Fatalf("expected Below Requirement for IELTS 5.5/5.0, got %+v", rows)
	}
}
