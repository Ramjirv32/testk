package qshistory

import (
	"context"
	"testing"

	"go.mongodb.org/mongo-driver/bson"
)

func TestDecodeLegacyQS_PreservesBandsAndTies(t *testing.T) {
	doc := bson.M{
		"ranking_year": 2026,
		"name":         "A'Sharqiyah University",
		"country":      "Oman",
		"location":     "Ibra, Oman",
		"rank":         "1201-1400",
		"rank_order":   1201,
		"key":          "https://www.topuniversities.com/universities/asharqiyah-university",
		"tied":         true,
		"source":       "QS",
	}
	rec := decodeLegacyQS(doc)
	if rec.EditionYear != 2026 {
		t.Fatalf("expected 2026, got %d", rec.EditionYear)
	}
	if rec.RankDisplay != "1201-1400" || !rec.IsBand || !rec.Tied {
		t.Fatalf("expected band & tied preserved, got %+v", rec)
	}
	if rec.RankNumeric != 1201 || rec.InstitutionName != "A'Sharqiyah University" {
		t.Fatalf("unexpected decoded record: %+v", rec)
	}
}

func TestFilterGlobalTopRecords_TiesAndLocation(t *testing.T) {
	// Two universities tied at rank 2 (Imperial and Oxford, both UK) plus rank 1 (MIT, US) and rank 4 (Stanford, US).
	records := []RankingEditionRecord{
		{InstitutionName: "MIT", Country: "United States", City: "Cambridge, United States", RankNumeric: 1, RankDisplay: "1"},
		{InstitutionName: "Imperial College London", Country: "United Kingdom", City: "London, United Kingdom", RankNumeric: 2, RankDisplay: "=2", Tied: true},
		{InstitutionName: "University of Oxford", Country: "United Kingdom", City: "Oxford, United Kingdom", RankNumeric: 2, RankDisplay: "=2", Tied: true},
		{InstitutionName: "Stanford University", Country: "United States", City: "Stanford, United States", RankNumeric: 4, RankDisplay: "4"},
	}

	// Global top 2 in UK must include BOTH tied rank-2 UK universities.
	gotUK := filterGlobalTopRecords(records, TopNQuery{Country: "United Kingdom", Limit: 2, GlobalFiltered: true})
	if len(gotUK) != 2 {
		t.Fatalf("expected 2 tied UK universities in global top 2, got %d: %+v", len(gotUK), gotUK)
	}
	if gotUK[0].InstitutionName != "Imperial College London" || gotUK[1].InstitutionName != "University of Oxford" {
		t.Fatalf("unexpected UK tied results: %+v", gotUK)
	}

	// Global top 2 in London must only match London (not Oxford).
	gotLondon := filterGlobalTopRecords(records, TopNQuery{City: "London", Limit: 2, GlobalFiltered: true})
	if len(gotLondon) != 1 || gotLondon[0].InstitutionName != "Imperial College London" {
		t.Fatalf("expected only Imperial College London, got %+v", gotLondon)
	}

	// Global top 2 in Europe must include both UK universities.
	gotEurope := filterGlobalTopRecords(records, TopNQuery{Region: "Europe", Limit: 2, GlobalFiltered: true})
	if len(gotEurope) != 2 {
		t.Fatalf("expected 2 European universities in global top 2, got %d", len(gotEurope))
	}
}

func TestRepo_NilCollectionReturnsError(t *testing.T) {
	repo := &Repo{}
	ctx := context.Background()
	if _, err := repo.LatestPublishedYear(ctx); err == nil {
		t.Fatalf("expected error for nil collection in LatestPublishedYear")
	}
	if _, err := repo.TopN(ctx, TopNQuery{Year: 2026, Limit: 5}); err == nil {
		t.Fatalf("expected error for nil collection in TopN")
	}
	if _, err := repo.HistoryForInstitution(ctx, "MIT", 5); err == nil {
		t.Fatalf("expected error for nil collection in HistoryForInstitution")
	}
}
