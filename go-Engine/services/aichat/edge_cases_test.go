package aichat

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

func TestProtectedAcronymCollisions(t *testing.T) {
	// Monterrey Institute of Technology derives the initialism "mit" — a user
	// typing "MIT" must never be routed to Monterrey.
	if !isProtectedAcronymCollision("MIT", "monterrey-institute-of-technology", "Monterrey Institute of Technology") {
		t.Fatalf("expected MIT->Monterrey to be rejected as a protected-acronym collision")
	}
	if isProtectedAcronymCollision("MIT", "massachusetts-institute-of-technology", "Massachusetts Institute of Technology") {
		t.Fatalf("expected the real MIT to be allowed")
	}
	if isProtectedAcronymCollision("PSG", "psg-college-of-technology", "PSG College of Technology") {
		t.Fatalf("expected PSG College of Technology to be allowed")
	}
	if isProtectedAcronymCollision("VIT", "vit-university", "VIT University") {
		t.Fatalf("expected VIT University to be allowed")
	}
	// Non-protected aliases are untouched.
	if isProtectedAcronymCollision("kpriet", "kpriet", "KPRIET") {
		t.Fatalf("unexpected collision flag for non-protected acronym")
	}
}

func TestCoaching_DifferentCollegeCue(t *testing.T) {
	ref := CollegeRef{Name: "PSG College of Technology", Slug: "psg-college-of-technology"}
	if !hasDifferentCollegeCue("fees of MIT", ref) {
		t.Fatalf("expected a different-college cue for MIT while on PSG context")
	}
	if hasDifferentCollegeCue("and its fees?", ref) {
		t.Fatalf("follow-up without a new college must keep context")
	}
	// Casual/typo follow-up phrasings must not be treated as a new college.
	for _, msg := range []string{
		"tell come para about now",
		"tell me a paragraph about it",
		"what about now?",
		"please give a brief summary",
		"can you tell me more",
	} {
		if hasDifferentCollegeCue(msg, ref) {
			t.Fatalf("follow-up %q must keep PSG context, but was flagged as a new college", msg)
		}
	}
}

func TestCoaching_TypoOfPreviousCollegeKeepsContext(t *testing.T) {
	ref := CollegeRef{Name: "University of Melbourne", ShortName: "Melbourne", Slug: "university-of-melbourne", Location: "Parkville, Victoria", Country: "Australia"}
	msg := "now give me 50 pg course on university of melboune now list in tab  course name alone fine"
	if hasDifferentCollegeCue(msg, ref) {
		t.Fatalf("typo of the same college must keep Melbourne context")
	}
	// A genuinely different college must still be detected.
	if !hasDifferentCollegeCue("fees of Stanford University", ref) {
		t.Fatalf("different college must still trigger a different-college cue")
	}
}

func TestShapeProgramTables_LimitAndNamesOnly(t *testing.T) {
	rows := make([]map[string]string, 70)
	for i := range rows {
		rows[i] = map[string]string{
			"course_name": fmt.Sprintf("Course %d", i+1),
			"degree_type": "Master",
		}
	}
	blocks := []Block{{
		Type:    "table",
		Section: "programs",
		Title:   "PG Programmes (showing 70 of 424)",
		Columns: []TableCol{
			{Header: "Course", Key: "course_name"},
			{Header: "Degree", Key: "degree_type"},
		},
		Rows: rows,
	}}
	msg := "now give me 50 pg course on university of melboune now list in tab  course name alone fine"
	if got := requestedProgramLimit(msg); got != 50 {
		t.Fatalf("requestedProgramLimit(%q)=%d, want 50", msg, got)
	}
	if !wantsProgramNamesOnly(msg) {
		t.Fatalf("expected names-only request to be detected")
	}
	out := shapeProgramTables(blocks, msg)
	if len(out) != 1 {
		t.Fatalf("expected 1 block, got %d", len(out))
	}
	b := out[0]
	if len(b.Rows) != 50 {
		t.Fatalf("rows=%d, want 50", len(b.Rows))
	}
	if len(b.Columns) != 1 || b.Columns[0].Key != "course_name" {
		t.Fatalf("columns=%+v, want only course_name", b.Columns)
	}
	if len(b.Rows[0]) != 1 || b.Rows[0]["course_name"] != "Course 1" {
		t.Fatalf("row not trimmed to course name: %+v", b.Rows[0])
	}
	if b.Title != "PG Programmes (showing 50 of 424)" {
		t.Fatalf("title=%q", b.Title)
	}
}

func TestQueryMatchTokens_RequestMetaWordsAreFiller(t *testing.T) {
	// "bro show first 7 ug courses of amrita in table names only" must reduce
	// to the single identifying token so coverage is not diluted.
	got := queryMatchTokens("bro show first 7 ug courses of amrita in table names only")
	if len(got) != 1 || got[0] != "amrita" {
		t.Fatalf("queryMatchTokens=%v, want [amrita]", got)
	}
	// With only the identifying token left, Amrita is a confident fuzzy match.
	ref := CollegeRef{Name: "Amrita Vishwa Vidyapeetham", Slug: "amrita-vishwa-vidyapeetham"}
	if s := ScoreCollegeMatch("bro show first 7 ug courses of amrita in table names only", ref); s < 70 {
		t.Fatalf("ScoreCollegeMatch(amrita slang)=%d, want >=70", s)
	}
}

func TestMultiTask_GuardRejectsPlainCompare(t *testing.T) {
	// No trailing list clause -> not a multi-task shape (falls through).
	if _, ok := multiTaskAnswer(context.Background(), "compare fees of PSG College of Technology and Amrita", "fees"); ok {
		t.Fatalf("plain compare must not trigger multi-task")
	}
	// No comparison at all -> never multi-task.
	if _, ok := multiTaskAnswer(context.Background(), "list 5 pg courses of Amrita in table names alone", "programs"); ok {
		t.Fatalf("single list request must not trigger multi-task")
	}
}

func TestSecondTaskRegex_SplitsCompareAndList(t *testing.T) {
	msg := "compare fees of PSG College of Technology and Amrita, and list 5 pg courses of Amrita in table names alone"
	loc := secondTaskRe.FindStringIndex(msg)
	if loc == nil {
		t.Fatalf("second-task clause not found in %q", msg)
	}
	compareClause := strings.TrimSpace(msg[:loc[0]])
	if !strings.Contains(strings.ToLower(compareClause), "compare fees") {
		t.Fatalf("compareClause=%q", compareClause)
	}
	listClause := strings.TrimSpace(msg[loc[0]+3:])
	if !strings.HasPrefix(strings.ToLower(listClause), "list 5 pg") {
		t.Fatalf("listClause=%q", listClause)
	}
}

func TestShapeRefinement_KeepsMelbourneContextAndAddsLinkColumn(t *testing.T) {
	ref := CollegeRef{Name: "University of Melbourne", ShortName: "Melbourne", Slug: "university-of-melbourne", Location: "Parkville, Victoria", Country: "Australia"}
	msg := "course link for each coure avaiable add as column two give table now"
	if hasDifferentCollegeCue(msg, ref) {
		t.Fatalf("shape-refinement follow-up must keep Melbourne context")
	}
	cols := requestedColumns(msg)
	if len(cols) != 2 || cols[0] != "name" || cols[1] != "link" {
		t.Fatalf("requestedColumns(%q)=%v, want [name link]", msg, cols)
	}
	// History inheritance: level/limit from the previous PG request.
	hist := []ChatMessage{
		{Role: "user", Content: "now give me 50 pg course on university of melboune now list in tab  course name alone fine"},
		{Role: "assistant", Content: "University of Melbourne offers 424 programmes..."},
	}
	level, limit, hcols := inheritedProgramShape(hist)
	if level != "PG" || limit != 50 || len(hcols) != 1 || hcols[0] != "name" {
		t.Fatalf("inherited level=%q limit=%d cols=%v, want PG/50/[name]", level, limit, hcols)
	}
	// Shaping applies Course + Course Link with 50 rows and the real total.
	rows := make([]map[string]string, 70)
	for i := range rows {
		rows[i] = map[string]string{
			"course_name": fmt.Sprintf("Course %d", i+1),
			"course_link": fmt.Sprintf("https://example.edu/c%d", i+1),
			"degree_type": "Master",
		}
	}
	blocks := []Block{{
		Type: "table", Section: "programs", Title: "PG Programmes (showing 70 of 424)",
		Columns: []TableCol{
			{Header: "Course", Key: "course_name"},
			{Header: "Degree", Key: "degree_type"},
			{Header: "Course Link", Key: "course_link"},
		},
		Rows: rows,
	}}
	out := shapeProgramTablesCtx(blocks, 50, cols)
	b := out[0]
	if len(b.Rows) != 50 || len(b.Columns) != 2 || b.Columns[1].Key != "course_link" {
		t.Fatalf("shaped rows=%d cols=%+v", len(b.Rows), b.Columns)
	}
	if b.Rows[0]["course_link"] == "" {
		t.Fatalf("course link missing in shaped row: %+v", b.Rows[0])
	}
	if b.Title != "PG Programmes (showing 50 of 424)" {
		t.Fatalf("title=%q", b.Title)
	}
}

func TestPreviousUserPrompts_UserOnlyCapped(t *testing.T) {
	hist := []ChatMessage{
		{Role: "user", Content: "fees of PSG College of Technology"},
		{Role: "assistant", Content: "PSG fees are ... (cached answer, must be excluded)"},
		{Role: "user", Content: "now give me 50 pg courses of university of melboune names alone"},
		{Role: "assistant", Content: "424 programmes ..."},
		{Role: "user", Content: "course link for each course add as column two"},
	}
	got := previousUserPrompts(hist, 4)
	if len(got) != 3 || got[0] != "fees of PSG College of Technology" || got[2] != "course link for each course add as column two" {
		t.Fatalf("previousUserPrompts=%v", got)
	}
	for _, p := range got {
		if strings.Contains(p, "excluded") || strings.Contains(p, "424 programmes") {
			t.Fatalf("assistant response leaked into previous prompts: %q", p)
		}
	}
	// Cap keeps only the most recent n user prompts.
	if capped := previousUserPrompts(hist, 2); len(capped) != 2 || capped[0] != "now give me 50 pg courses of university of melboune names alone" {
		t.Fatalf("capped=%v", capped)
	}
}

func TestSuggestionNameCore_KAISTVariants(t *testing.T) {
	want := "korea advanced institute of science and technology"
	for _, name := range []string{
		"KAIST - Korea Advanced Institute of Science & Technology",
		"Korea Advanced Institute of Science and Technology",
		"Korea Advanced Institute of Science and Technology (KAIST)",
	} {
		if got := suggestionNameCore(name); got != want {
			t.Fatalf("suggestionNameCore(%q) = %q, want %q", name, got, want)
		}
	}
	// Distinct institutions must not collapse together.
	if suggestionNameCore("PSG College of Technology") == suggestionNameCore("Amrita Vishwa Vidyapeetham") {
		t.Fatalf("distinct colleges must have distinct cores")
	}
	if suggestionNameCore("Korea Advanced Institute of Science and Technology") == suggestionNameCore("Korea Aerospace University") {
		t.Fatalf("KAIST and Korea Aerospace University must not collapse")
	}
}
