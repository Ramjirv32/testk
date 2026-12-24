package aichat

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func blocksContainLiteralNull(blocks []Block) string {
	for _, b := range blocks {
		if strings.Contains(strings.ToLower(b.Title), " null") || b.Title == "null" {
			return "title: " + b.Title
		}
		for _, it := range b.Items {
			if strings.Contains(strings.ToLower(it.Label+" "+it.Value), "null") {
				return "item: " + it.Label + "=" + it.Value
			}
		}
		for _, r := range b.Rows {
			for k, v := range r {
				if strings.Contains(strings.ToLower(v), "null") {
					return "cell " + k + "=" + v
				}
			}
		}
		for _, l := range b.List {
			if strings.Contains(strings.ToLower(l), "null") {
				return "list: " + l
			}
		}
	}
	return ""
}

func TestBuildPrograms_StructuredTablesAndNotAvailable(t *testing.T) {
	doc := map[string]interface{}{
		"college_name":    "Test University",
		"approval_status": "approved",
		// Scraped files metadata must NEVER leak into the response.
		"files": map[string]interface{}{
			"ug.json": map[string]interface{}{
				"notes":   "extraction notes: international fees are null; partial_list: false",
				"courses": []interface{}{"junk string that must not be shown"},
			},
		},
		"ug_courses_detail": []interface{}{
			[]interface{}{"B.Tech CSE", "BTech", "4 years", "Engineering", nil, nil, "12th pass with PCM", "https://example.edu/cse"},
		},
		"pg_courses_detail": []interface{}{
			[]interface{}{"M.Sc. Biotech", "MSc", "2 years", "Science", "INR 50,000", nil, "BSc Life Sciences", "https://example.edu/msc"},
		},
		"phd_courses_detail": []interface{}{
			[]interface{}{"PhD Physics", "PhD", "Physics", "3 years", "Science", "Fellowship available", "MSc Physics", "https://example.edu/phd"},
		},
	}

	blocks, facts, sources := BuildBlocks("programs", doc)
	if len(blocks) != 4 {
		t.Fatalf("expected stat_cards + 3 tables, got %d blocks", len(blocks))
	}
	if blocks[0].Type != "stat_cards" || len(blocks[0].Items) != 4 {
		t.Fatalf("expected 4 stat items (UG/PG/PhD/Total), got %+v", blocks[0])
	}
	for _, b := range blocks[1:] {
		if b.Type != "table" {
			t.Fatalf("expected table block, got %s (%s)", b.Type, b.Title)
		}
		if len(b.Rows) != 1 {
			t.Fatalf("%s: expected 1 row, got %d", b.Title, len(b.Rows))
		}
	}
	ugRow := blocks[1].Rows[0]
	if ugRow["course_name"] != "B.Tech CSE" || ugRow["degree_type"] != "BTech" {
		t.Fatalf("unexpected UG row: %+v", ugRow)
	}
	if ugRow["domestic_fee_per_year"] != notAvailableText || ugRow["international_fee_per_year"] != notAvailableText {
		t.Fatalf("expected missing fee cells to be %q, got %+v", notAvailableText, ugRow)
	}
	pgRow := blocks[2].Rows[0]
	if pgRow["domestic_fee_per_year"] != "INR 50,000" || pgRow["international_fee_per_year"] != notAvailableText {
		t.Fatalf("unexpected PG row: %+v", pgRow)
	}
	phdRow := blocks[3].Rows[0]
	if phdRow["field_of_study"] != "Physics" || phdRow["funding_notes"] != "Fellowship available" {
		t.Fatalf("unexpected PhD row: %+v", phdRow)
	}

	raw, _ := json.Marshal(blocks)
	all := string(raw) + "\n" + strings.Join(facts, "\n")
	for _, forbidden := range []string{"extraction notes", "partial_list", "junk string", `"null"`} {
		if strings.Contains(all, forbidden) {
			t.Fatalf("program response leaked %q:\n%s", forbidden, all[:1200])
		}
	}
	if leak := blocksContainLiteralNull(blocks); leak != "" {
		t.Fatalf("block leaked literal null: %s", leak)
	}
	if len(sources) < 3 {
		t.Fatalf("expected course link sources, got %d", len(sources))
	}

	answer := programsSummaryAnswer(CollegeRef{Name: "Test University"}, blocks)
	if !strings.Contains(answer, "Test University offers 3 programmes") || !strings.Contains(answer, "1 undergraduate (UG) programme") {
		t.Fatalf("unexpected summary answer: %s", answer)
	}
	for _, banned := range []string{"null", "sources", "database", "not available", "published"} {
		if strings.Contains(strings.ToLower(answer), banned) {
			t.Fatalf("summary answer contains banned wording %q: %s", banned, answer)
		}
	}
}

func TestBuildPrograms_RowDisplayCaps(t *testing.T) {
	makeRows := func(n int, prefix string) []interface{} {
		rows := make([]interface{}, 0, n)
		for i := 0; i < n; i++ {
			rows = append(rows, []interface{}{fmt.Sprintf("%s Course %02d", prefix, i+1), "Degree", "2 years", "Dept", nil, nil, "Req", "https://example.edu"})
		}
		return rows
	}
	// All three levels together -> 40 rows per table, full counts in cards/summary.
	docAll := map[string]interface{}{
		"college_name":       "Big University",
		"ug_courses_detail":  makeRows(100, "UG"),
		"pg_courses_detail":  makeRows(80, "PG"),
		"phd_courses_detail": makeRows(75, "PhD"),
	}
	blocks, _, _ := BuildBlocks("programs", docAll)
	if len(blocks) != 4 {
		t.Fatalf("expected stat_cards + 3 tables, got %d", len(blocks))
	}
	for _, b := range blocks[1:] {
		if len(b.Rows) != maxSectionRowsCombined {
			t.Fatalf("%s: rows=%d, want %d", b.Title, len(b.Rows), maxSectionRowsCombined)
		}
		if !strings.Contains(b.Title, "showing 40 of") {
			t.Fatalf("%s: expected showing-N-of-M in title, got %q", b.Title, b.Title)
		}
	}
	answer := programsSummaryAnswer(CollegeRef{Name: "Big University"}, blocks)
	if !strings.Contains(answer, "offers 255 programmes") || !strings.Contains(answer, "100 undergraduate (UG) programmes") {
		t.Fatalf("summary must use full counts, got: %s", answer)
	}

	// Single level only -> 70 rows max.
	docOne := map[string]interface{}{"college_name": "Single University", "ug_courses_detail": makeRows(100, "UG")}
	blocksOne, _, _ := BuildBlocks("programs", docOne)
	if len(blocksOne) != 2 || len(blocksOne[1].Rows) != maxSectionRowsSingle {
		t.Fatalf("expected one table capped at %d rows, got %d blocks / %d rows", maxSectionRowsSingle, len(blocksOne), len(blocksOne[1].Rows))
	}
	if !strings.Contains(blocksOne[1].Title, "showing 70 of 100") {
		t.Fatalf("unexpected capped title: %q", blocksOne[1].Title)
	}
}

func TestBuildPrograms_LevelPreferenceCapsAt70(t *testing.T) {
	makeRows := func(n int, prefix string) []interface{} {
		rows := make([]interface{}, 0, n)
		for i := 0; i < n; i++ {
			rows = append(rows, []interface{}{fmt.Sprintf("%s Course %03d", prefix, i+1), "Degree", "2 years", "Dept", nil, nil, "Req", "https://example.edu"})
		}
		return rows
	}
	doc := map[string]interface{}{
		"college_name":       "Big University",
		"ug_courses_detail":  makeRows(100, "UG"),
		"pg_courses_detail":  makeRows(80, "PG"),
		"phd_courses_detail": makeRows(75, "PhD"),
	}
	// Asking only UG -> single UG table, capped at 70 (not 40).
	blocks, _, _ := buildProgramsWithPref(doc, "UG")
	if len(blocks) != 2 {
		t.Fatalf("expected stat_cards + 1 UG table, got %d blocks", len(blocks))
	}
	if strings.Contains(blocks[1].Title, "PG") || strings.Contains(blocks[1].Title, "PhD") {
		t.Fatalf("expected only UG table, got title %q", blocks[1].Title)
	}
	if len(blocks[1].Rows) != maxSectionRowsSingle || !strings.Contains(blocks[1].Title, "showing 70 of 100") {
		t.Fatalf("expected UG table capped at 70/100, got %d rows title=%q", len(blocks[1].Rows), blocks[1].Title)
	}
	answer := programsSummaryAnswer(CollegeRef{Name: "Big University"}, blocks)
	if !strings.Contains(answer, "offers 100 programmes") || !strings.Contains(answer, "100 undergraduate (UG) programmes") {
		t.Fatalf("unexpected UG-only summary: %s", answer)
	}

	if got := programLevelPreference("UG courses of Big University"); got != "UG" {
		t.Fatalf("programLevelPreference(UG)=%q", got)
	}
	if got := programLevelPreference("PG courses of Big University"); got != "PG" {
		t.Fatalf("programLevelPreference(PG)=%q", got)
	}
	if got := programLevelPreference("PhD programmes of Big University"); got != "PhD" {
		t.Fatalf("programLevelPreference(PhD)=%q", got)
	}
	if got := programLevelPreference("courses of Big University"); got != "" {
		t.Fatalf("programLevelPreference(all)=%q, want empty", got)
	}
}

func TestHeavySections_DisplayCaps(t *testing.T) {
	// Departments list capped at 70.
	depts := make([]interface{}, 0, 120)
	for i := 0; i < 120; i++ {
		depts = append(depts, fmt.Sprintf("Department %03d", i+1))
	}
	docDept := map[string]interface{}{
		"departments": depts,
	}
	blocks, _, _ := buildDepartments(docDept)
	if len(blocks) != 1 || len(blocks[0].List) != maxSectionRowsSingle {
		t.Fatalf("expected departments list capped at %d, got %+v", maxSectionRowsSingle, blocks)
	}
	if !strings.Contains(blocks[0].Title, "showing 70 of 120") {
		t.Fatalf("unexpected departments title: %q", blocks[0].Title)
	}

	// Scholarships table capped at 70.
	sch := make([]interface{}, 0, 95)
	for i := 0; i < 95; i++ {
		sch = append(sch, map[string]interface{}{"name": fmt.Sprintf("Scholarship %03d", i+1), "amount": "INR 50,000"})
	}
	docSch := map[string]interface{}{
		"scholarships": map[string]interface{}{"scholarships": sch},
	}
	// buildScholarships receives the section data map directly.
	data := asMap(docSch["scholarships"])
	sBlocks, _, _ := buildScholarships(data)
	if len(sBlocks) != 1 || sBlocks[0].Type != "table" || len(sBlocks[0].Rows) != maxSectionRowsSingle {
		t.Fatalf("expected scholarships table capped at %d rows, got %+v", maxSectionRowsSingle, sBlocks)
	}
	if !strings.Contains(sBlocks[0].Title, "showing 70 of 95") {
		t.Fatalf("unexpected scholarships title: %q", sBlocks[0].Title)
	}
}

func TestBuildPrograms_FallbackNamesOnlyWithoutFilesScraping(t *testing.T) {
	doc := map[string]interface{}{
		"college_name": "Fallback University",
		"files": map[string]interface{}{
			"ug.json": map[string]interface{}{"notes": "should be ignored", "meta": "more junk"},
		},
		"ug_programs": []interface{}{"B.A. English", "B.Sc. Mathematics"},
	}
	blocks, facts, _ := BuildBlocks("programs", doc)
	if len(blocks) != 2 {
		t.Fatalf("expected stat_cards + 1 fallback table, got %d", len(blocks))
	}
	tbl := blocks[1]
	if tbl.Type != "table" || len(tbl.Rows) != 2 || len(tbl.Columns) != 1 {
		t.Fatalf("unexpected fallback table: %+v", tbl)
	}
	if tbl.Rows[0]["course_name"] != "B.A. English" {
		t.Fatalf("unexpected fallback row: %+v", tbl.Rows[0])
	}
	all, _ := json.Marshal(blocks)
	if strings.Contains(string(all)+strings.Join(facts, ""), "should be ignored") {
		t.Fatalf("files metadata leaked into fallback programs output")
	}
}

func TestSanitizeResponse_NoLiteralNullReachesClient(t *testing.T) {
	resp := Response{
		Answer: "International fees are null and rankings are null.",
		Blocks: []Block{
			{
				Type:    "table",
				Title:   "Fees",
				Columns: []TableCol{{Header: "Course", Key: "course"}},
				Rows: []map[string]string{
					{"course": "B.Tech", "fee": "null", "note": ""},
				},
			},
		},
	}
	SanitizeResponse(&resp)
	if strings.Contains(strings.ToLower(resp.Answer), "null") {
		t.Fatalf("answer still contains null: %q", resp.Answer)
	}
	if resp.Blocks[0].Rows[0]["fee"] != "—" || resp.Blocks[0].Rows[0]["note"] != "—" {
		t.Fatalf("expected null/empty cells sanitized to —, got %+v", resp.Blocks[0].Rows[0])
	}
}
