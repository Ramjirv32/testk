package rag

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// Profile is the student-facing picture used to build the search text. It only
// contains what the student told us — no scores are invented.
type Profile struct {
	Country     string
	Disciplines []string
	Intake      string
	Priorities  []string
	Budget      string
	RankLabel   string
	IELTSScore  float64
	TOEFLScore  int
	GREScore    int
	// Academic context. The catalogue publishes no numeric GPA thresholds, so
	// these inform the model's judgement rather than filtering anything.
	Level    string
	GPA      string
	Backlogs int
}

// BuildQuery turns a profile into the sentence that gets embedded.
func BuildQuery(p Profile) string {
	var b strings.Builder
	b.WriteString("A student wants to study abroad")
	if len(p.Disciplines) > 0 {
		b.WriteString(" in " + strings.Join(p.Disciplines, " or "))
	}
	if p.Country != "" {
		b.WriteString(" in " + p.Country)
	}
	if p.Intake != "" {
		b.WriteString(", starting " + p.Intake)
	}
	if p.RankLabel != "" && !strings.EqualFold(p.RankLabel, "Decide by AI") {
		b.WriteString(". Target university ranking: " + p.RankLabel)
	}
	if len(p.Priorities) > 0 {
		b.WriteString(". Priorities: " + strings.Join(p.Priorities, ", "))
	}
	if p.Budget != "" {
		b.WriteString(". Budget: " + p.Budget)
	}
	if p.IELTSScore > 0 {
		b.WriteString(fmt.Sprintf(". IELTS %.1f", p.IELTSScore))
	}
	if p.TOEFLScore > 0 {
		b.WriteString(fmt.Sprintf(". TOEFL %d", p.TOEFLScore))
	}
	if p.GREScore > 0 {
		b.WriteString(fmt.Sprintf(". GRE %d", p.GREScore))
	}
	if p.Level != "" {
		b.WriteString(". Applying for a " + p.Level + " programme")
	}
	if p.GPA != "" {
		b.WriteString(". Academic score " + p.GPA)
	}
	if p.Backlogs > 0 {
		b.WriteString(fmt.Sprintf(". %d backlog(s)", p.Backlogs))
	}
	b.WriteString(".")
	return b.String()
}

// Result is what the recommender produces for one request.
type Result struct {
	Hits []Hit
	Tier string // "rag" (LLM re-ordered) or "vector" (semantic order only)
	Note string
}

const rerankCandidateCap = 20

// Recommend embeds the query, searches inside the candidate set, then asks the
// LLM to re-order those candidates and explain each pick.
func Recommend(ctx context.Context, s Settings, query string, candidateIDs []string, limit int) (Result, error) {
	if !s.Enabled() {
		return Result{}, fmt.Errorf("rag is not configured")
	}
	if len(candidateIDs) == 0 {
		return Result{}, fmt.Errorf("no candidates")
	}
	if limit <= 0 || limit > rerankCandidateCap {
		limit = rerankCandidateCap
	}

	vectors, err := Embed(ctx, s, []string{query})
	if err != nil {
		return Result{}, err
	}

	pointIDs := make([]string, 0, len(candidateIDs))
	for _, id := range candidateIDs {
		pointIDs = append(pointIDs, PointID(id))
	}

	hits, err := Search(ctx, s, vectors[0], pointIDs, limit)
	if err != nil {
		return Result{}, err
	}
	if len(hits) == 0 {
		return Result{}, fmt.Errorf("vector search returned no hits")
	}

	ranked, tier, note := rerank(ctx, s, query, hits)
	return Result{Hits: ranked, Tier: tier, Note: note}, nil
}

// rerank asks the LLM to order the candidates. Anything it returns that is not
// one of the candidates is discarded; if the call fails the semantic order is
// kept untouched. That is the guardrail that makes a bad model harmless.
func rerank(ctx context.Context, s Settings, query string, hits []Hit) ([]Hit, string, string) {
	if len(hits) <= 1 {
		return hits, "vector", ""
	}

	cards := make([]map[string]interface{}, 0, len(hits))
	valid := make(map[string]bool, len(hits))
	for _, h := range hits {
		valid[h.CollegeID] = true
		card := map[string]interface{}{
			"id":      h.CollegeID,
			"name":    text(h.Payload["name"]),
			"country": text(h.Payload["country"]),
		}
		if rank, ok := h.Payload["rank"].(float64); ok && rank > 0 {
			card["world_rank"] = int(rank)
		}
		if programs := list(h.Payload["programs"], 8); len(programs) > 0 {
			card["programmes"] = programs
		}
		if english := text(h.Payload["english"]); english != "" {
			card["english_requirement"] = truncate(english, 180)
		}
		cards = append(cards, card)
	}

	candidatesJSON, err := json.Marshal(cards)
	if err != nil {
		return hits, "vector", "AI ranking unavailable"
	}

	system := "You rank universities for a study-abroad student. " +
		"Use ONLY the candidates provided. Never invent a university or an id. " +
		"Reply with JSON only, no prose, in this shape: " +
		`{"ranking":[{"id":"<candidate id>","reason":"one short sentence"}]}`
	user := fmt.Sprintf("Student profile: %s\n\nCandidates (%d):\n%s\n\n"+
		"Order every candidate best-fit first, considering country, field of study, ranking target, "+
		"published English requirement and programme availability. "+
		"Give each a reason of at most 20 words that a student can act on.",
		query, len(cards), string(candidatesJSON))

	ctxRerank, cancel := context.WithTimeout(ctx, 30e9)
	defer cancel()

	content, err := chatJSON(ctxRerank, s, system, user, 1500)
	if err != nil {
		return hits, "vector", "AI ranking unavailable, showing semantic order"
	}

	var parsed struct {
		Ranking []struct {
			ID     string `json:"id"`
			Reason string `json:"reason"`
		} `json:"ranking"`
	}
	if err := json.Unmarshal([]byte(stripCodeFences(content)), &parsed); err != nil || len(parsed.Ranking) == 0 {
		return hits, "vector", "AI ranking unavailable, showing semantic order"
	}

	byID := make(map[string]Hit, len(hits))
	for _, h := range hits {
		byID[h.CollegeID] = h
	}

	out := make([]Hit, 0, len(hits))
	seen := make(map[string]bool, len(hits))
	dropped := 0
	for _, row := range parsed.Ranking {
		hit, ok := byID[row.ID]
		if !ok || seen[row.ID] {
			// The model invented an id or repeated one: ignore it.
			dropped++
			continue
		}
		seen[row.ID] = true
		hit.Reason = truncate(text(row.Reason), 200)
		out = append(out, hit)
	}
	if len(out) == 0 {
		return hits, "vector", "AI ranking unavailable, showing semantic order"
	}

	// Candidates the model did not mention keep their semantic order after the
	// ranked ones, so a short answer never shortens the shortlist.
	for _, h := range hits {
		if !seen[h.CollegeID] {
			out = append(out, h)
		}
	}

	note := ""
	if dropped > 0 {
		note = "Some AI suggestions were discarded because they were not real colleges."
	}
	return out, "rag", note
}
