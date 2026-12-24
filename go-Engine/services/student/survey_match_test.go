package studentsvc

import (
	"testing"

	"gobackend/models"
)

func TestNormalizeDisciplineIDs(t *testing.T) {
	cases := []struct {
		name     string
		primary  string
		ids      []string
		expected []string
	}{
		{"legacy primary only", "engineering", nil, []string{"engineering"}},
		{"list wins order", "engineering", []string{"law", "engineering"}, []string{"engineering", "law"}},
		{"dedupe case-insensitive", "", []string{"Law", "law", " engineering "}, []string{"Law", "engineering"}},
		{"blank ignored", "  ", []string{"", "law"}, []string{"law"}},
		{"capped at max", "", []string{"a", "b", "c", "d"}, []string{"a", "b", "c"}},
		{"nothing", "", nil, nil},
	}
	for _, tc := range cases {
		got := normalizeDisciplineIDs(tc.primary, tc.ids)
		if len(got) != len(tc.expected) {
			t.Fatalf("%s: got %v want %v", tc.name, got, tc.expected)
		}
		for i := range got {
			if got[i] != tc.expected[i] {
				t.Fatalf("%s: got %v want %v", tc.name, got, tc.expected)
			}
		}
	}
}

func TestParseRankAnswer(t *testing.T) {
	cases := []struct {
		in       string
		wantMode string
		wantMin  int
		wantMax  int
		wantNil  bool
	}{
		{"Top 500", "top", 1, 500, false},
		{"top 50", "top", 1, 50, false},
		{"300 - 800", "range", 300, 800, false},
		{"300–800", "range", 300, 800, false},
		{"No", "", 0, 0, true},
		{"", "", 0, 0, true},
		{"800-300", "", 0, 0, true},
	}
	for _, tc := range cases {
		got := parseRankAnswer(tc.in)
		if tc.wantNil {
			if got != nil {
				t.Fatalf("%q: expected nil, got %+v", tc.in, got)
			}
			continue
		}
		if got == nil || got.Mode != tc.wantMode || got.Min != tc.wantMin || got.Max != tc.wantMax {
			t.Fatalf("%q: got %+v", tc.in, got)
		}
	}
}

func TestRankFilterFromAnswers(t *testing.T) {
	answers := map[string]map[string]string{
		"Quality/ranking": {
			"Do you prefer World Ranking and High Quality Institutions?": "Yes",
			"What is the university ranking you are targeting?":          "Top 200",
		},
	}
	f := rankFilterFromAnswers(answers)
	if f == nil || f.Mode != "top" || f.Max != 200 {
		t.Fatalf("got %+v", f)
	}

	// Saying No to the preference means no ranking filter at all.
	answers["Quality/ranking"]["Do you prefer World Ranking and High Quality Institutions?"] = "No"
	if f := rankFilterFromAnswers(answers); f != nil {
		t.Fatalf("expected nil when preference is No, got %+v", f)
	}

	// A budget range must never be read as a ranking band.
	budget := map[string]map[string]string{
		"Budget": {"What is your budget? (Tuition Fees + Living Expense)": "10-20 lakhs"},
	}
	if f := rankFilterFromAnswers(budget); f != nil {
		t.Fatalf("budget range leaked into rank filter: %+v", f)
	}

	// But a bare "Top 500" anywhere is still honoured.
	bare := map[string]map[string]string{
		"Other": {"Anything else?": "Top 500"},
	}
	if f := rankFilterFromAnswers(bare); f == nil || f.Max != 500 {
		t.Fatalf("bare Top 500 not detected: %+v", f)
	}

	if f := rankFilterFromAnswers(nil); f != nil {
		t.Fatalf("expected nil for empty answers, got %+v", f)
	}
}

func TestContainsRank(t *testing.T) {
	top := &models.RankFilter{Mode: "top", Min: 1, Max: 500}
	if !containsRank(top, 33) || containsRank(top, 530) || containsRank(top, 0) {
		t.Fatalf("top-500 band is wrong")
	}
	band := &models.RankFilter{Mode: "range", Min: 300, Max: 800}
	if !containsRank(band, 300) || !containsRank(band, 800) || containsRank(band, 299) || containsRank(band, 801) {
		t.Fatalf("range band is wrong")
	}
	if !containsRank(nil, 0) {
		t.Fatalf("no filter must accept unranked colleges")
	}
}

func TestNormalizeRankFilter(t *testing.T) {
	if got := normalizeRankFilter(nil); got != nil {
		t.Fatalf("nil stays nil")
	}
	if got := normalizeRankFilter(&models.RankFilter{Mode: "all"}); got != nil {
		t.Fatalf("all means no filter")
	}
	if got := normalizeRankFilter(&models.RankFilter{Mode: "top"}); got != nil {
		t.Fatalf("top without a bound is invalid")
	}
	got := normalizeRankFilter(&models.RankFilter{Mode: "TOP", Max: 500})
	if got == nil || got.Mode != "top" || got.Min != 1 || got.Max != 500 {
		t.Fatalf("got %+v", got)
	}
	if got := normalizeRankFilter(&models.RankFilter{Mode: "range", Min: 300, Max: 200}); got != nil {
		t.Fatalf("inverted range is invalid")
	}
}

func TestFoldUniversityName(t *testing.T) {
	a := foldUniversityName("Badji Mokhtar University – Annaba")
	b := foldUniversityName("badji mokhtar university - annaba")
	if a != b {
		t.Fatalf("expected equal folds: %q vs %q", a, b)
	}
	if foldUniversityName("Université Paris-Saclay") != foldUniversityName("universite paris saclay") {
		t.Fatalf("accents must fold")
	}
	// QS prefixes many names with "The"; the catalogue does not.
	if foldUniversityName("The University of Melbourne") != foldUniversityName("University of Melbourne") {
		t.Fatalf("leading article must fold: %q vs %q",
			foldUniversityName("The University of Melbourne"), foldUniversityName("University of Melbourne"))
	}
}

func TestWorldRankUsesQSOnly(t *testing.T) {
	theOnly := map[string]interface{}{
		"rankings": map[string]interface{}{"the_world_rank": "300 (THE World University Rankings 2026)"},
	}
	if got := worldRankOf(theOnly, map[string]int{}); got != 0 {
		t.Fatalf("THE rank must not be used as a QS rank, got %d", got)
	}
	qsDoc := map[string]interface{}{
		"rankings": map[string]interface{}{"qs_world_rank": "=530 (QS World University Rankings 2027)"},
	}
	if got := worldRankOf(qsDoc, map[string]int{}); got != 530 {
		t.Fatalf("QS document fallback wrong: %d", got)
	}
	index := map[string]int{foldUniversityName("The University of Melbourne"): 22}
	if got := worldRankOf(map[string]interface{}{"college_name": "University of Melbourne"}, index); got != 22 {
		t.Fatalf("QS name index with leading article wrong: %d", got)
	}
	aliasIndex := map[string]int{foldUniversityName("Universidad Austral"): 530}
	if got := worldRankOf(map[string]interface{}{"college_name": "Austral University"}, aliasIndex); got != 530 {
		t.Fatalf("QS alias wrong: %d", got)
	}
}

func TestCountDisciplineMatches(t *testing.T) {
	doc := map[string]interface{}{
		"college_name": "Example Institute",
		"departments":  []interface{}{"Department of Computer Science", "Department of Law"},
		"ug_programs":  []interface{}{"Software Engineering"},
	}
	sets := []DisciplineKeywords{
		{Name: "Computer Science", Keywords: []string{"computer science"}},
		{Name: "Law", Keywords: []string{"law"}},
		{Name: "Medicine", Keywords: []string{"medicine"}},
	}
	if got := countDisciplineMatches(doc, sets); got != 2 {
		t.Fatalf("expected 2 matches, got %d", got)
	}
	if got := countDisciplineMatches(doc, nil); got != 0 {
		t.Fatalf("expected 0 without sets, got %d", got)
	}
}

func TestShortlistScoreBoostsMultiDiscipline(t *testing.T) {
	single := shortlistCandidate{world: 600, matches: 1}
	double := shortlistCandidate{world: 600, matches: 2}
	if double.score() >= single.score() {
		t.Fatalf("multi-discipline candidate should rank higher: %d vs %d", double.score(), single.score())
	}
	// The boost must never beat a clearly better ranking.
	better := shortlistCandidate{world: 100, matches: 1}
	if better.score() >= double.score() {
		t.Fatalf("ranking must dominate the tie-break: %d vs %d", better.score(), double.score())
	}
}

func TestSelectByRankStrictThenFallback(t *testing.T) {
	mk := func(worlds ...int) []shortlistCandidate {
		out := make([]shortlistCandidate, 0, len(worlds))
		for _, w := range worlds {
			out = append(out, shortlistCandidate{doc: map[string]interface{}{}, name: "u", world: w, matches: 1})
		}
		return out
	}

	// A band with even one match is honoured strictly: no #239 university may
	// appear in a "Top 50" shortlist.
	mixed := mk(33, 239, 530)
	got, applied := selectByRank(mixed, &models.RankFilter{Mode: "top", Max: 50})
	if applied == nil || applied.Max != 50 {
		t.Fatalf("band with a match must be applied, got %+v", applied)
	}
	if len(got) != 1 || got[0].world != 33 {
		t.Fatalf("expected only the #33 college, got %v", worlds(got))
	}

	// An empty band falls back to every college, ranked or not.
	all := mk(0, 33, 530, 0)
	got, applied = selectByRank(all, &models.RankFilter{Mode: "top", Max: 10})
	if len(got) != len(all) {
		t.Fatalf("expected all %d colleges as fallback, got %d", len(all), len(got))
	}
	if applied != nil {
		t.Fatalf("a full fallback must report no applied band, got %+v", applied)
	}
	unranked := 0
	for _, c := range got {
		if c.world == 0 {
			unranked++
		}
	}
	if unranked != 2 {
		t.Fatalf("unranked colleges must be included in the fallback, got %d", unranked)
	}

	// Custom range is strict on both bounds.
	inRange := mk(299, 300, 500, 800, 801)
	got, applied = selectByRank(inRange, &models.RankFilter{Mode: "range", Min: 300, Max: 800})
	if applied == nil || applied.Mode != "range" {
		t.Fatalf("custom range must be applied, got %+v", applied)
	}
	if len(got) != 3 {
		t.Fatalf("expected 300/500/800, got %v", worlds(got))
	}

	// Top 1000 keeps a #950 college and drops an unranked one.
	wide := mk(0, 950)
	got, applied = selectByRank(wide, &models.RankFilter{Mode: "top", Max: 1000})
	if applied == nil || len(got) != 1 || got[0].world != 950 {
		t.Fatalf("Top 1000 filter wrong: %v / %+v", worlds(got), applied)
	}

	// No filter means everything, ranked or not.
	got, applied = selectByRank(all, nil)
	if applied != nil || len(got) != len(all) {
		t.Fatalf("nil band must return all colleges unchanged")
	}
}

func worlds(cs []shortlistCandidate) []int {
	out := make([]int, 0, len(cs))
	for _, c := range cs {
		out = append(out, c.world)
	}
	return out
}
