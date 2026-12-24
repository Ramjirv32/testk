package rag

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestBuildQdrantFilter(t *testing.T) {
	if got := buildQdrantFilter(CandidateFilter{}); got != nil {
		t.Fatalf("empty filter must be nil, got %v", got)
	}

	got := buildQdrantFilter(CandidateFilter{
		Countries:     []string{"Austria", "Germany", "Austria"}, // duplicate collapses
		DisciplineIDs: []string{"engineering"},
	})
	raw, _ := json.Marshal(got)
	text := string(raw)

	if !strings.Contains(text, `"any":["Austria","Germany"]`) {
		t.Fatalf("country clause missing or not de-duplicated: %s", text)
	}
	if !strings.Contains(text, `"discipline_ids"`) || !strings.Contains(text, `"any":["engineering"]`) {
		t.Fatalf("discipline clause missing: %s", text)
	}
}

func TestTagDisciplineIDs(t *testing.T) {
	tags := []DisciplineTag{
		{ID: "engineering", Name: "Engineering", Keywords: []string{"engineering", "mechanical"}},
		{ID: "business-management", Name: "Business & Management", Keywords: []string{"business", "mba"}},
		{ID: "law", Name: "Law", Keywords: []string{"law"}},
	}
	point := &Point{Payload: map[string]interface{}{}}
	tagDisciplineIDs(point, "Central European University | departments: Department of Mechanical Engineering, Business School", tags)

	ids, _ := point.Payload["discipline_ids"].([]string)
	if len(ids) != 2 {
		t.Fatalf("expected two disciplines, got %v", ids)
	}
	found := map[string]bool{}
	for _, id := range ids {
		found[id] = true
	}
	if !found["engineering"] || !found["business-management"] {
		t.Fatalf("wrong disciplines tagged: %v", ids)
	}

	// No matches -> the key is omitted rather than storing an empty array.
	empty := &Point{Payload: map[string]interface{}{}}
	tagDisciplineIDs(empty, "nothing relevant here", tags)
	if _, ok := empty.Payload["discipline_ids"]; ok {
		t.Fatalf("empty discipline list should be omitted")
	}
}

func TestCleanList(t *testing.T) {
	got := cleanList([]string{" a ", "", "a", "b"})
	if len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("cleanList = %v", got)
	}
}

// The discipline tagger must see every programme, not the truncated window used
// for the embedding text. A college with 116 programmes lost its engineering
// entry when tagging from the summary.
func TestBuildTagTextUsesFullProgrammeList(t *testing.T) {
	ug := make([]interface{}, 0, 40)
	for i := 0; i < 39; i++ {
		ug = append(ug, "Filler Programme "+string(rune('A'+i%26)))
	}
	ug = append(ug, "Bachelor of Mechanical Engineering")

	doc := map[string]interface{}{
		"college_name": "Large University",
		"ug_programs":  ug,
		"pg_programs":  []interface{}{},
		"phd_programs": []interface{}{"PhD in Engineering"},
	}
	text := BuildTagText(doc)
	if !strings.Contains(text, "Bachelor of Mechanical Engineering") {
		t.Fatalf("programme at the end of the list was dropped: %d chars", len(text))
	}
	if !strings.Contains(text, "PhD in Engineering") {
		t.Fatalf("phd programmes missing from the tag text")
	}

	// ...while the embedded summary stays trimmed.
	_, summary := BuildPoint(doc)
	if len(summary) > 6000 {
		t.Fatalf("summary must stay truncated, got %d chars", len(summary))
	}
}
