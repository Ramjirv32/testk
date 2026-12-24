package aiagent

import (
	"context"
	"strings"
	"testing"
)

func TestParseIntent_EdgeYearsLimitsCountries(t *testing.T) {
	ctx := context.Background()
	// Historical 4-digit year (19xx) must be treated as an explicit edition.
	if in := ParseIntent(ctx, "QS top 5 universities 1999", "", ""); in.Year != 1999 || in.Topic != "qs_top" {
		t.Fatalf("1999 year not captured: %+v", in)
	}
	// 3-digit limits must parse (workflow clamps to 50).
	if in := ParseIntent(ctx, "QS top 500 universities 2026", "", ""); in.Limit != 500 {
		t.Fatalf("top 500 limit=%d, want 500", in.Limit)
	}
	if in := ParseIntent(ctx, "list 1000 colleges in India", "", ""); in.Limit != 1000 || in.Country != "India" || in.Topic != "college_list" {
		t.Fatalf("list 1000 parsed wrong: %+v", in)
	}
	// Extended country aliases.
	if in := ParseIntent(ctx, "top 10 universities in Netherlands", "", ""); in.Country != "Netherlands" || in.Topic != "qs_top" {
		t.Fatalf("Netherlands not parsed: %+v", in)
	}
	if in := ParseIntent(ctx, "QS rankings 2026 vs 2027", "", ""); !in.IsComparison || len(in.Years) != 2 {
		t.Fatalf("comparison intent broken: %+v", in)
	}
	if in := ParseIntent(ctx, "last 2 years QS rankings", "", ""); !in.IsComparison || in.LastNYears != 2 {
		t.Fatalf("last-N comparison intent broken: %+v", in)
	}
	// Unknown all-caps institution acronym is captured deterministically.
	if in := ParseIntent(ctx, "Student stats of KPRIET", "", ""); in.CollegeQuery != "KPRIET" {
		t.Fatalf("KPRIET acronym not captured: %+v", in)
	}
	// Lowercase + typo phrasing (exact user screenshot) must also capture the entity.
	if in := ParseIntent(ctx, "students stats for kpriet colllge", "", ""); !strings.EqualFold(in.CollegeQuery, "kpriet") {
		t.Fatalf("lowercase kpriet not captured: %+v", in)
	}
}

func TestSlugFollowUpGuard(t *testing.T) {
	ctx := context.Background()
	slug := "psg-college-of-technology"
	// Follow-up with previous slug and no new college -> legacy slug context.
	for _, msg := range []string{"tell come para about now", "what about placements?", "and its fees?"} {
		det := ParseIntent(ctx, msg, slug, "")
		if det.CollegeQuery != "" {
			t.Fatalf("ParseIntent(%q) unexpectedly captured college %q", msg, det.CollegeQuery)
		}
		if !isSlugFollowUp(det) {
			t.Fatalf("ParseIntent(%q) should be a slug follow-up: %+v", msg, det)
		}
	}
	// Typo of the carried slug's college ("melboune") must also be a slug
	// follow-up with the requested row limit captured.
	typoMsg := "now give me 50 pg course on university of melboune now list in tab  course name alone fine"
	det := ParseIntent(ctx, typoMsg, "university-of-melbourne", "")
	if det.CollegeQuery != "" || det.CollegeSlug != "university-of-melbourne" {
		t.Fatalf("typo follow-up parsed wrong: %+v", det)
	}
	if det.Limit != 50 {
		t.Fatalf("limit=%d, want 50", det.Limit)
	}
	if !isSlugFollowUp(det) {
		t.Fatalf("typo follow-up must trigger slug guard: %+v", det)
	}
	// New college, global structured queries, auth, ambiguity, comparisons must NOT use the guard.
	notFollowUps := []string{
		"fees of MIT",
		"student stats of KPRIET",
		"fees of fakexyz university",
		"QS top 5 universities 2026",
		"list of colleges in India",
		"how many colleges are there",
		"universities in London suitable for my IELTS",
	}
	for _, msg := range notFollowUps {
		det := ParseIntent(ctx, msg, slug, "")
		if isSlugFollowUp(det) {
			t.Fatalf("ParseIntent(%q) must not trigger follow-up guard: %+v", msg, det)
		}
	}
}

func TestParseIntent_RankRange(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		msg      string
		from, to int
		topic    string
	}{
		{"list me top colleges in qs from rank 100 - 110 name and ranking now", 100, 110, "qs_top"},
		{"from rank 100 - 110 bro", 100, 110, "qs_top"},
		{"QS universities ranked 100 to 110", 100, 110, "qs_top"},
		{"between 50 and 60 in QS rankings", 50, 60, "qs_top"},
		{"rank 110-100 universities in QS", 100, 110, "qs_top"},
	}
	for _, c := range cases {
		in := ParseIntent(ctx, c.msg, "university-of-melbourne", "")
		if in.RankFrom != c.from || in.RankTo != c.to || in.Topic != c.topic {
			t.Fatalf("ParseIntent(%q): from=%d to=%d topic=%q, want %d-%d %q (%+v)", c.msg, in.RankFrom, in.RankTo, in.Topic, c.from, c.to, c.topic, in)
		}
		if in.CollegeSlug != "" {
			t.Fatalf("ParseIntent(%q): slug must be cleared for QS range: %+v", c.msg, in)
		}
	}
	// Year pairs must not be read as rank ranges.
	in := ParseIntent(ctx, "QS rankings 2026-2027", "", "")
	if in.RankFrom != 0 {
		t.Fatalf("year pair misread as rank range: %+v", in)
	}
	// Plain top-N unaffected.
	in = ParseIntent(ctx, "QS top 5 universities 2026", "", "")
	if in.RankFrom != 0 || in.Limit != 5 || in.Topic != "qs_top" {
		t.Fatalf("top-5 broken: %+v", in)
	}
}

func TestTrailingPlacePhrase(t *testing.T) {
	cases := map[string]string{
		"top colleges in Atlantis":      "Atlantis",
		"top 10 universities in London": "London",
		"QS top 5 universities 2026":    "",
		"show me fees of PSG":           "",
	}
	for msg, want := range cases {
		if got := trailingPlacePhrase(msg); got != want {
			t.Fatalf("trailingPlacePhrase(%q)=%q, want %q", msg, got, want)
		}
	}
}
