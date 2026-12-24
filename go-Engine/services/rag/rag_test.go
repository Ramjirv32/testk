package rag

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

func TestPointIDIsStableUUID(t *testing.T) {
	shape := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

	a := PointID("6b0e5a3dcb72bc778d9d88ef")
	if !shape.MatchString(a) {
		t.Fatalf("not a UUID shape: %q", a)
	}
	if a != PointID("6b0e5a3dcb72bc778d9d88ef") {
		t.Fatalf("point ids must be stable across calls")
	}
	if a == PointID("6b0e5a3dcb72bc778d9d88f0") {
		t.Fatalf("different colleges must not collide")
	}
	if PointID(" 6b0e5a3dcb72bc778d9d88ef ") != a {
		t.Fatalf("whitespace must not change the id")
	}
}

func TestBuildPoint(t *testing.T) {
	doc := map[string]interface{}{
		"_id":          "6b0e5a3dcb72bc778d9d88ef",
		"college_name": "Central European University",
		"country":      "Austria",
		"location":     "Vienna",
		"rankings":     map[string]interface{}{"qs_world_rank": "239 (QS World University Rankings 2027)"},
		"ug_programs":  []interface{}{"Economics", "Computer Science"},
		"admissions":   map[string]interface{}{"english_proficiency": "IELTS Academic 6.5"},
	}

	point, summary := BuildPoint(doc)

	if got := point.Payload["college_id"]; got != "6b0e5a3dcb72bc778d9d88ef" {
		t.Fatalf("college_id payload = %v", got)
	}
	if got := point.Payload["name"]; got != "Central European University" {
		t.Fatalf("name payload = %v", got)
	}
	if got := point.Payload["rank"]; got != 239 {
		t.Fatalf("rank payload = %v, want 239", got)
	}
	if !strings.Contains(summary, "Computer Science") || !strings.Contains(summary, "IELTS Academic 6.5") {
		t.Fatalf("summary missing key facts: %q", summary)
	}
	if !strings.Contains(summary, "world ranking #239") {
		t.Fatalf("summary missing the rank: %q", summary)
	}
}

func TestBuildPointHandlesMissingFields(t *testing.T) {
	point, summary := BuildPoint(map[string]interface{}{"_id": "abc", "college_name": "Bare College"})
	if point.Payload["college_id"] != "abc" || point.Payload["name"] != "Bare College" {
		t.Fatalf("unexpected payload: %+v", point.Payload)
	}
	if !strings.Contains(summary, "Bare College") {
		t.Fatalf("summary must at least name the college: %q", summary)
	}
	if _, ok := point.Payload["rank"]; !ok {
		t.Fatalf("rank should always be present (0 when unknown)")
	}
}

func TestBuildQuery(t *testing.T) {
	q := BuildQuery(Profile{
		Country:     "Austria",
		Disciplines: []string{"Engineering", "Business & Management"},
		Intake:      "September 2027",
		Priorities:  []string{"Quality/ranking", "Budget"},
		Budget:      "EUR 30000",
		RankLabel:   "Top 200",
		IELTSScore:  6.5,
		GREScore:    300,
	})
	for _, want := range []string{"Engineering", "Austria", "September 2027", "Top 200", "EUR 30000", "IELTS 6.5", "GRE 300"} {
		if !strings.Contains(q, want) {
			t.Fatalf("query missing %q: %s", want, q)
		}
	}
	// "Decide by AI" is not a ranking band and must not leak into the query.
	if strings.Contains(BuildQuery(Profile{RankLabel: "Decide by AI"}), "Decide by AI") {
		t.Fatalf("AI label leaked into the query text")
	}
}

func TestStripCodeFences(t *testing.T) {
	cases := map[string]string{
		"{\"a\":1}":                   "{\"a\":1}",
		"```json\n{\"a\":1}\n```":     "{\"a\":1}",
		"```\n{\"a\":1}\n```":         "{\"a\":1}",
		"  ```JSON\n{\"a\":1}\n```  ": "{\"a\":1}",
	}
	for in, want := range cases {
		if got := stripCodeFences(in); got != want {
			t.Fatalf("stripCodeFences(%q) = %q, want %q", in, got, want)
		}
	}
}

// fakeLLM returns a chat completion whose content is built by the callback.
func fakeLLM(t *testing.T, content string, status int, dim int) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/embeddings"):
			vector := make([]float64, dim)
			for i := range vector {
				vector[i] = 0.01
			}
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"data": []map[string]interface{}{{"index": 0, "embedding": vector}},
			})
		case strings.HasSuffix(r.URL.Path, "/chat/completions"):
			w.WriteHeader(status)
			if status != http.StatusOK {
				_, _ = w.Write([]byte(`{"error":{"message":"boom"}}`))
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"choices": []map[string]interface{}{{"message": map[string]string{"content": content}}},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
}

func testSettings(serverURL string, dim int) Settings {
	return Settings{
		QdrantURL:    "http://127.0.0.1:1", // never reached in rerank tests
		Collection:   "test",
		EmbedBaseURL: serverURL,
		EmbedModel:   "fake-embed",
		EmbedAPIKey:  "x",
		Dim:          dim,
		LLMBaseURL:   serverURL,
		LLMModel:     "fake-llm",
		LLMAPIKey:    "x",
	}
}

func hits(ids ...string) []Hit {
	out := make([]Hit, 0, len(ids))
	for i, id := range ids {
		out = append(out, Hit{CollegeID: id, Score: 1 - float64(i)/10, Payload: map[string]interface{}{
			"college_id": id,
			"name":       "College " + id,
			"country":    "Austria",
		}})
	}
	return out
}

// The guardrail: a model that invents ids must not add colleges.
func TestRerankDropsInventedIDs(t *testing.T) {
	content := `{"ranking":[{"id":"GHOST","reason":"invented"},{"id":"b","reason":"second pick"},{"id":"a","reason":"first pick"}]}`
	srv := fakeLLM(t, content, http.StatusOK, 8)
	defer srv.Close()

	orig := hits("a", "b")
	ranked, tier, note := rerank(context.Background(), testSettings(srv.URL, 8), "query", orig)

	if tier != "rag" {
		t.Fatalf("tier = %q, want rag", tier)
	}
	if len(ranked) != 2 {
		t.Fatalf("invented college survived: %d hits", len(ranked))
	}
	if ranked[0].CollegeID != "b" || ranked[1].CollegeID != "a" {
		t.Fatalf("order not applied: %v", []string{ranked[0].CollegeID, ranked[1].CollegeID})
	}
	if ranked[0].Reason != "second pick" {
		t.Fatalf("reason not attached: %q", ranked[0].Reason)
	}
	if note == "" {
		t.Fatalf("dropping an invented id should be reported")
	}
}

// A partial answer must not shrink the shortlist.
func TestRerankKeepsUnmentionedCandidates(t *testing.T) {
	content := `{"ranking":[{"id":"c","reason":"best"}]}`
	srv := fakeLLM(t, content, http.StatusOK, 8)
	defer srv.Close()

	ranked, tier, _ := rerank(context.Background(), testSettings(srv.URL, 8), "query", hits("a", "b", "c"))
	if tier != "rag" || len(ranked) != 3 {
		t.Fatalf("expected 3 ranked hits, got %d (tier %q)", len(ranked), tier)
	}
	if ranked[0].CollegeID != "c" {
		t.Fatalf("model pick must lead: %v", ranked[0].CollegeID)
	}
}

// A broken model leaves the semantic order untouched.
func TestRerankFailureKeepsVectorOrder(t *testing.T) {
	srv := fakeLLM(t, "", http.StatusInternalServerError, 8)
	defer srv.Close()

	orig := hits("a", "b", "c")
	ranked, tier, note := rerank(context.Background(), testSettings(srv.URL, 8), "query", orig)

	if tier != "vector" {
		t.Fatalf("tier = %q, want vector", tier)
	}
	if len(ranked) != len(orig) {
		t.Fatalf("hits lost on failure")
	}
	for i := range orig {
		if ranked[i].CollegeID != orig[i].CollegeID {
			t.Fatalf("order changed on failure at %d", i)
		}
	}
	if note == "" {
		t.Fatalf("failure should be explained")
	}
}

// Garbage instead of JSON is treated as a model failure, not a crash.
func TestRerankInvalidJSONFallsBack(t *testing.T) {
	srv := fakeLLM(t, "I think college a is nice!", http.StatusOK, 8)
	defer srv.Close()

	ranked, tier, _ := rerank(context.Background(), testSettings(srv.URL, 8), "query", hits("a", "b"))
	if tier != "vector" || len(ranked) != 2 {
		t.Fatalf("invalid JSON must fall back, got tier=%q len=%d", tier, len(ranked))
	}
}

// Unreachable Qdrant is an error, never an invented answer.
func TestRecommendFailsWhenQdrantIsDown(t *testing.T) {
	srv := fakeLLM(t, "{}", http.StatusOK, 8)
	defer srv.Close()

	settings := testSettings(srv.URL, 8)
	settings.QdrantURL = "http://127.0.0.1:1"

	_, err := Recommend(context.Background(), settings, "query", []string{"a"}, 5)
	if err == nil {
		t.Fatalf("expected an error when Qdrant is unreachable")
	}
	if !strings.Contains(err.Error(), "search failed") && !strings.Contains(err.Error(), "connect") &&
		!strings.Contains(err.Error(), "refused") {
		t.Logf("error was: %v", err)
	}
}

func TestEmbedRejectsDimensionMismatch(t *testing.T) {
	srv := fakeLLM(t, "", http.StatusOK, 8)
	defer srv.Close()

	settings := testSettings(srv.URL, 1024) // server returns 8
	if _, err := Embed(context.Background(), settings, []string{"hello"}); err == nil {
		t.Fatalf("expected a dimension mismatch error")
	}
}
