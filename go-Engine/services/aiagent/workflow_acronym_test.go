package aiagent

import (
	"testing"

	"gobackend/services/ragv2"
)

func TestQueryAcronymAbsentFromHits(t *testing.T) {
	randomHits := []ragv2.SearchHit{
		{Name: "Amity University", Slug: "amity-university"},
		{Name: "Amrita Vishwa Vidyapeetham", Slug: "amrita-vishwa-vidyapeetham"},
	}

	// Unknown specific college acronym -> hits are unrelated, must fall back.
	if !queryAcronymAbsentFromHits("Student stats of KPRIET", randomHits) {
		t.Fatalf("expected KPRIET absent from unrelated hits to be flagged")
	}
	// Known acronym present in a hit name/slug -> not absent.
	if queryAcronymAbsentFromHits("fees of AMITY", randomHits) {
		t.Fatalf("expected AMITY present in hits to not be flagged")
	}
	// No acronym in the message -> never flagged (genuine fuzzy discovery).
	if queryAcronymAbsentFromHits("which universities in Canada offer good scholarships?", randomHits) {
		t.Fatalf("expected no-acronym query to not be flagged")
	}
	// Stopword acronyms alone -> not flagged.
	if queryAcronymAbsentFromHits("QS top 5 universities 2026", randomHits) {
		t.Fatalf("expected QS stopword to not be flagged")
	}
	// Case-insensitive presence in slug counts.
	if queryAcronymAbsentFromHits("placements of PSG", []ragv2.SearchHit{{Name: "PSG College of Technology", Slug: "psg-college-of-technology"}}) {
		t.Fatalf("expected PSG present in hit slug to not be flagged")
	}
	// Lowercase + typo entity (exact user screenshot phrasing) -> must flag.
	if !queryAcronymAbsentFromHits("students stats for kpriet colllge", randomHits) {
		t.Fatalf("expected lowercase kpriet absent from unrelated hits to be flagged")
	}
	// Lowercase entity that IS present in a hit -> not flagged.
	if queryAcronymAbsentFromHits("students stats for amity", randomHits) {
		t.Fatalf("expected lowercase amity present in hits to not be flagged")
	}
}

func TestEntityCandidateTokens_Generic(t *testing.T) {
	if got := entityCandidateTokens("students stats for kpriet colllge"); len(got) == 0 || got[0] != "kpriet" {
		t.Fatalf("expected first candidate kpriet, got %v", got)
	}
	if got := entityCandidateTokens("which universities in Canada offer good scholarships?"); len(got) != 0 {
		t.Fatalf("expected no candidates for fuzzy discovery query, got %v", got)
	}
	if got := entityCandidateTokens("QS top 5 universities 2026"); len(got) != 0 {
		t.Fatalf("expected no candidates for QS query, got %v", got)
	}
}
