package aiagent

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"gobackend/config"
	"gobackend/services/qshistory"
	"gobackend/services/ragv2"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/compose"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// HistoryTurn represents a single prior conversation message passed to the ReAct agent.
type HistoryTurn struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// WorkflowRequest is the input to the Eino orchestration graph.
type WorkflowRequest struct {
	RequestID    string
	SessionID    string
	UserScope    string
	UserID       string
	GuestID      string
	Message      string
	Slug         string
	Topic        string
	OnEvent           func(ToolCallEvent)
	PlannerModel      model.ToolCallingChatModel
	History           []HistoryTurn
	LastShownColleges []ShownCollegeRef
	// PreviousUserPrompts carries only earlier USER prompts from this chat
	// (fallback when History is not populated).
	PreviousUserPrompts []string
}

// WorkflowBlock is a lightweight representation of an aichat Block to avoid import cycles.
type WorkflowBlock struct {
	Type    string              `json:"type"`
	Section string              `json:"section,omitempty"`
	Title   string              `json:"title,omitempty"`
	Columns []map[string]string `json:"columns,omitempty"`
	Rows    []map[string]string `json:"rows,omitempty"`
	Items   []map[string]string `json:"items,omitempty"`
}

// WorkflowResult is the assembled output from the Eino orchestration graph.
type WorkflowResult struct {
	Answer               string                           `json:"answer"`
	Topic                string                           `json:"topic"`
	Route                RouteKind                        `json:"route"`
	SecurityBlocked      bool                             `json:"securityBlocked,omitempty"`
	Personalized         bool                             `json:"personalized,omitempty"`
	SkipCache            bool                             `json:"-"`
	ClearActiveCollege   bool                             `json:"clearActiveCollege,omitempty"`
	ResolvedSlug         string                           `json:"resolvedSlug,omitempty"`
	ResolvedCollegeQuery string                           `json:"resolvedCollegeQuery,omitempty"`
	ResolvedFilters      ConversationFilters              `json:"resolvedFilters,omitempty"`
	CanonicalAction      string                           `json:"canonicalAction,omitempty"`
	StandaloneRAGQuery   string                           `json:"standaloneRagQuery,omitempty"`
	Blocks               []WorkflowBlock                  `json:"blocks,omitempty"`
	QSHits               []qshistory.RankingEditionRecord `json:"-"`
	RAGHits              []ragv2.SearchHit                `json:"-"`
	ShownColleges        []ShownCollegeRef                `json:"-"`
	FallbackLegacy       bool                             `json:"-"`
}

func emitTool(req WorkflowRequest, id, name, label, status string, start time.Time, err error) {
	if req.OnEvent == nil {
		return
	}
	ev := ToolCallEvent{
		CallID: id,
		Name:   name,
		Label:  label,
		Status: status,
	}
	if status != "start" {
		ev.Duration = time.Since(start).Milliseconds()
	}
	if err != nil {
		ev.Error = err.Error()
	}
	req.OnEvent(ev)
}

// isSlugFollowUp reports whether an intent parsed with a previous college slug
// is a follow-up that should resolve the college from slug context instead of
// invoking the semantic planner. Global/structured queries clear CollegeSlug in
// ParseIntent, while auth walls, ambiguous campuses, comparisons and newly
// named colleges keep their own routing.
func isSlugFollowUp(det Intent) bool {
	return det.CollegeSlug != "" && det.CollegeQuery == "" && !det.IsAmbiguous &&
		!det.NeedsAuth && !det.IsComparison
}

// CompileGraph builds the bounded Eino DAG for TRU AI orchestration.
func CompileGraph(ctx context.Context) (compose.Runnable[WorkflowRequest, WorkflowResult], error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	g := compose.NewGraph[WorkflowRequest, WorkflowResult]()
	_ = g.AddLambdaNode("orchestrate", compose.InvokableLambda(func(ctx context.Context, req WorkflowRequest) (WorkflowResult, error) {
		if err := ctx.Err(); err != nil {
			return WorkflowResult{FallbackLegacy: true}, err
		}

		trimmedMsg := strings.ToLower(strings.TrimSpace(req.Message))
		// 1. Short-circuit trivial exact greetings
		if isGreeting(trimmedMsg) {
			return WorkflowResult{
				Route:  RouteDeterministicGreeting,
				Topic:  "greeting",
				Answer: "Hi! I'm TRU AI. Ask me about any university — fees, placements, rankings, admissions, scholarships, courses and more. For example: \"QS top 5 universities 2026\" or \"fees of University of Melbourne\".",
			}, nil
		}

		// 2. Short-circuit explicit collegeSlug UI section clicks
		if strings.TrimSpace(req.Slug) != "" && strings.TrimSpace(req.Topic) != "" {
			return WorkflowResult{
				Route:          RouteAgenticWorkflow,
				Topic:          strings.TrimSpace(req.Topic),
				FallbackLegacy: true,
			}, nil
		}

		// 3. ReAct Multi-Step Tool-Calling Agent Loop:
		//    All free-text prompts go straight to Eino's ReAct agent over the
		//    6 composable domain tools (no regex gatekeeping, no 1-shot switch).
		convState := LoadConversationStateWithHandoff(ctx, req.UserScope, req.GuestID, req.SessionID)
		if strings.TrimSpace(req.Slug) == "" && convState.ActiveCollegeSlug != "" {
			req.Slug = convState.ActiveCollegeSlug
		}
		if len(convState.Turns) > len(req.History) {
			req.History = append([]HistoryTurn(nil), convState.Turns...)
		}
		if len(req.LastShownColleges) == 0 && len(convState.LastShownColleges) > 0 {
			req.LastShownColleges = append([]ShownCollegeRef(nil), convState.LastShownColleges...)
		}
		res, err := RunReActAgent(ctx, req)
		if err != nil {
			return WorkflowResult{SkipCache: true}, err
		}
		if !res.SkipCache && strings.TrimSpace(req.SessionID) != "" {
			if res.ResolvedSlug != "" {
				convState.ActiveCollegeSlug = res.ResolvedSlug
				convState.ActiveCollegeName = res.ResolvedCollegeQuery
			}
			if res.Topic != "" {
				convState.ActiveTopic = res.Topic
			}
			if len(res.ShownColleges) > 0 {
				convState.LastShownColleges = append([]ShownCollegeRef(nil), res.ShownColleges...)
			}
			AppendSessionTurns(&convState, req.Message, res.Answer, MaxSessionContextChars)
			SaveConversationState(ctx, convState)
		}
		return res, nil
	}))

	// Keep legacy deterministic helper referenced for AI_AGENT_V2=false rollback.
	_ = isSlugFollowUp
	_ = g.AddEdge(compose.START, "orchestrate")
	_ = g.AddEdge("orchestrate", compose.END)
	return g.Compile(ctx)
}

var acronymTokenRe = regexp.MustCompile(`\b[A-Z][A-Z0-9]{2,}\b`)

var acronymStopwords = map[string]bool{
	"QS": true, "NIRF": true, "UG": true, "PG": true, "PHD": true,
	"IELTS": true, "GRE": true, "GPA": true, "GMAT": true, "TOEFL": true,
	"MBA": true, "BTECH": true, "MTECH": true, "BSC": true, "MSC": true,
	"BBA": true, "BCA": true, "MCA": true, "BE": true, "ME": true,
	"AI": true, "ML": true, "USA": true, "UK": true, "US": true,
	"THE": true, "AND": true, "FOR": true, "TOP": true, "NEW": true,
}

// queryAcronymAbsentFromHits reports whether the user's message names a
// specific institution (all-caps acronym like KPRIET, or a lowercase/typo
// entity like "kpriet colllge") that appears in none of the semantic hits.
// Such hits are unrelated universities and must never be presented as matches
// for a specific-college question.
func queryAcronymAbsentFromHits(message string, hits []ragv2.SearchHit) bool {
	candidates := map[string]bool{}
	for _, tok := range acronymTokenRe.FindAllString(message, -1) {
		upper := strings.ToUpper(tok)
		if acronymStopwords[upper] || len(upper) < 4 {
			continue
		}
		candidates[strings.ToLower(upper)] = true
	}
	for _, cand := range entityCandidateTokens(message) {
		candidates[cand] = true
	}
	if len(candidates) == 0 {
		return false
	}
	for cand := range candidates {
		found := false
		for _, h := range hits {
			hay := strings.ToLower(h.Name + " " + h.Slug)
			if strings.Contains(hay, cand) {
				found = true
				break
			}
		}
		if !found {
			return true
		}
	}
	return false
}

// joinYearsNatural formats ["2026","2027","2028"] as "2026, 2027 and 2028".
func joinYearsNatural(years []string) string {
	switch len(years) {
	case 0:
		return ""
	case 1:
		return years[0]
	case 2:
		return years[0] + " and " + years[1]
	default:
		return strings.Join(years[:len(years)-1], ", ") + " and " + years[len(years)-1]
	}
}

var trailingPlaceRe = regexp.MustCompile(`(?i)\b(?:in|from)\s+([a-z][a-z .'-]*?)\s*[?.!]*$`)

// trailingPlacePhrase extracts a trailing "in <place>" / "from <place>" phrase.
func trailingPlacePhrase(message string) string {
	m := trailingPlaceRe.FindStringSubmatch(strings.TrimSpace(message))
	if len(m) < 2 {
		return ""
	}
	p := strings.TrimSpace(m[1])
	if p == "" || len(strings.Fields(p)) > 4 {
		return ""
	}
	switch strings.ToLower(p) {
	case "the world", "world", "global", "the global":
		return ""
	}
	return p
}

// resolveQSPlace resolves a trailing place phrase to a canonical QS country or
// city. ok=false means the place does not exist in the ranking data at all.
func resolveQSPlace(ctx context.Context, phrase string) (country, city string, ok bool) {
	phrase = strings.TrimSpace(phrase)
	if phrase == "" || config.TruDB == nil {
		return "", "", false
	}
	col := config.TruDB.Collection("qs_rankings")
	if vals, err := col.Distinct(ctx, "country", bson.M{"published": bson.M{"$ne": false}}); err == nil {
		for _, v := range vals {
			if s, isStr := v.(string); isStr && strings.EqualFold(strings.TrimSpace(s), phrase) {
				return s, "", true
			}
		}
	}
	n, err := col.CountDocuments(ctx,
		bson.M{"location": bson.M{"$regex": `\b` + regexp.QuoteMeta(phrase) + `\b`, "$options": "i"}, "published": bson.M{"$ne": false}},
		options.Count().SetLimit(1))
	if err == nil && n > 0 {
		return "", phrase, true
	}
	return "", "", false
}

// buildRankingComparison builds a side-by-side table of QS ranks across
// multiple published editions (e.g. 2026 vs 2027).
func buildRankingComparison(ctx context.Context, req WorkflowRequest, years []int, in Intent) (WorkflowResult, error) {
	tQS := time.Now()
	emitTool(req, "tc-qs", "query_qs_rankings", "Comparing QS rankings", "start", tQS, nil)
	repo := qshistory.NewRepo(nil)
	limit := in.Limit
	if limit <= 0 {
		limit = 5
	}
	if limit > 20 {
		limit = 20
	}
	type cmpEntry struct {
		name    string
		country string
		ranks   map[int]string
		best    int
	}
	byKey := map[string]*cmpEntry{}
	order := []string{}
	missingYears := []int{}
	for _, y := range years {
		res, err := repo.TopN(ctx, qshistory.TopNQuery{
			Year:           y,
			Country:        in.Country,
			City:           in.City,
			Region:         in.Region,
			Limit:          limit,
			GlobalFiltered: in.IsGlobalFiltered,
		})
		if err != nil {
			emitTool(req, "tc-qs", "query_qs_rankings", "Comparing QS rankings", "error", tQS, err)
			return WorkflowResult{}, err
		}
		if res.MissingYear {
			missingYears = append(missingYears, y)
			continue
		}
		for _, rec := range res.Records {
			key := NormalizeInstitutionName(rec.InstitutionName)
			if key == "" {
				continue
			}
			e := byKey[key]
			if e == nil {
				e = &cmpEntry{name: rec.InstitutionName, country: rec.Country, ranks: map[int]string{}, best: 1 << 30}
				byKey[key] = e
				order = append(order, key)
			}
			e.ranks[y] = rec.RankDisplay
			if rec.RankNumeric > 0 && rec.RankNumeric < e.best {
				e.best = rec.RankNumeric
			}
		}
	}
	emitTool(req, "tc-qs", "query_qs_rankings", "Comparing QS rankings", "end", tQS, nil)

	yearStrs := make([]string, len(years))
	cols := []map[string]string{
		{"header": "University", "key": "university"},
		{"header": "Country", "key": "country"},
	}
	for i, y := range years {
		ys := strconv.Itoa(y)
		yearStrs[i] = ys
		cols = append(cols, map[string]string{"header": ys + " QS Rank", "key": "rank_" + ys})
	}
	if len(order) == 0 {
		if len(missingYears) == len(years) {
			return WorkflowResult{
				Route:  RouteDeterministicQSTop,
				Topic:  "rankings",
				Answer: fmt.Sprintf("I don't have QS World University Rankings for %s yet.", strings.Join(yearStrs, " or ")),
			}, nil
		}
		return WorkflowResult{
			Route:  RouteDeterministicQSTop,
			Topic:  "rankings",
			Answer: fmt.Sprintf("I couldn't find matching universities for the %s QS World University Rankings comparison.", strings.Join(yearStrs, " vs ")),
		}, nil
	}
	sort.SliceStable(order, func(i, j int) bool {
		a, b := byKey[order[i]], byKey[order[j]]
		if a.best != b.best {
			return a.best < b.best
		}
		return strings.ToLower(a.name) < strings.ToLower(b.name)
	})
	maxRows := limit * 2
	if maxRows > 20 {
		maxRows = 20
	}
	if len(order) > maxRows {
		order = order[:maxRows]
	}
	rows := make([]map[string]string, 0, len(order))
	for _, key := range order {
		e := byKey[key]
		row := map[string]string{
			"university": e.name,
			"country":    e.country,
		}
		for _, y := range years {
			if r := e.ranks[y]; r != "" {
				row["rank_"+strconv.Itoa(y)] = r
			} else {
				row["rank_"+strconv.Itoa(y)] = "—"
			}
		}
		rows = append(rows, row)
	}
	answer := fmt.Sprintf("Here's how the top universities compare between the %s QS World University Rankings editions:", joinYearsNatural(yearStrs))
	if len(missingYears) > 0 {
		miss := make([]string, len(missingYears))
		for i, y := range missingYears {
			miss[i] = strconv.Itoa(y)
		}
		answer += fmt.Sprintf(" I don't have the %s edition yet, so those ranks are shown as —.", strings.Join(miss, ", "))
	}
	return WorkflowResult{
		Route:  RouteDeterministicQSTop,
		Topic:  "rankings",
		Answer: answer,
		Blocks: []WorkflowBlock{
			{
				Type:    "table",
				Section: "rankings",
				Title:   fmt.Sprintf("QS Rankings Comparison — %s", strings.Join(yearStrs, " vs ")),
				Columns: cols,
				Rows:    rows,
			},
		},
	}, nil
}

// plannerToolFamily maps a planner tool name to its intent family.
func plannerToolFamily(tool string) string {
	switch tool {
	case "query_qs_rankings":
		return "qs"
	case "list_colleges":
		return "list"
	case "count_colleges":
		return "count"
	case "evaluate_eligibility", "get_student_profile":
		return "auth"
	default:
		return "other"
	}
}

// deterministicFamily maps a deterministic route/intent to its intent family.
func deterministicFamily(det Intent, route RouteKind) string {
	if det.NeedsAuth {
		return "auth"
	}
	switch route {
	case RouteDeterministicQSTop:
		return "qs"
	case RouteDeterministicCollegeList:
		return "list"
	case RouteDeterministicCount:
		return "count"
	default:
		return "other"
	}
}

// exactFieldsConflict reports whether the plan's structured params differ at
// all from the deterministic parse. For exact intents (QS/list) the parser is
// authoritative — including "unspecified" semantics (Year 0 = latest edition,
// GlobalFiltered false = within-place top-N) — so any drift conflicts and the
// deterministic intent wins.
func exactFieldsConflict(det, plan Intent) bool {
	if det.Year != plan.Year {
		return true
	}
	if det.RankFrom != plan.RankFrom || det.RankTo != plan.RankTo {
		return true
	}
	if det.Limit != plan.Limit {
		return true
	}
	if det.IsGlobalFiltered != plan.IsGlobalFiltered {
		return true
	}
	if !strings.EqualFold(det.Country, plan.Country) {
		return true
	}
	if !strings.EqualFold(det.City, plan.City) {
		return true
	}
	if !strings.EqualFold(det.Region, plan.Region) {
		return true
	}
	return false
}

// plannerConflictsWithDeterministic is the agent-first coherence guard: the
// planner runs first and normally wins, except when it contradicts a
// high-confidence structured intent or hijacks a known-college section query
// into generic semantic search.
func plannerConflictsWithDeterministic(det Intent, detRoute RouteKind, plan Intent, planTool string) bool {
	// Known-college section queries must use the section tool path
	// (get_college_section → deterministic section blocks), not semantic search.
	if det.CollegeQuery != "" && planTool == "search_colleges_semantic" {
		return true
	}
	detFam := deterministicFamily(det, detRoute)
	if detFam == "other" {
		return false
	}
	if plannerToolFamily(planTool) != detFam {
		return true
	}
	return exactFieldsConflict(det, plan)
}

// cleanSearchSnippet removes internal indexing headers ("College: ... | Country:
// ... | Section: ...") from a retrieved chunk and keeps a readable highlight.
func cleanSearchSnippet(text string) string {
	text = strings.TrimSpace(text)
	lines := strings.Split(text, "\n")
	kept := make([]string, 0, len(lines))
	for _, ln := range lines {
		t := strings.TrimSpace(ln)
		if t == "" {
			continue
		}
		if strings.HasPrefix(t, "College:") && strings.Contains(t, "| Section:") {
			continue
		}
		kept = append(kept, t)
	}
	out := strings.Join(kept, " ")
	out = strings.Join(strings.Fields(out), " ")
	if len([]rune(out)) > 280 {
		out = string([]rune(out)[:280]) + "…"
	}
	return out
}

// groupThousands formats an integer with comma separators (e.g. 1428 -> "1,428").
func groupThousands(n int64) string {
	s := strconv.FormatInt(n, 10)
	neg := strings.HasPrefix(s, "-")
	if neg {
		s = s[1:]
	}
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}

var (
	compiledGraphOnce sync.Once
	compiledGraph     compose.Runnable[WorkflowRequest, WorkflowResult]
	compiledGraphErr  error
)

func getCompiledGraph() (compose.Runnable[WorkflowRequest, WorkflowResult], error) {
	compiledGraphOnce.Do(func() {
		compiledGraph, compiledGraphErr = CompileGraph(context.Background())
	})
	return compiledGraph, compiledGraphErr
}

// RunWorkflow executes the compiled Eino graph for a request.
func RunWorkflow(ctx context.Context, req WorkflowRequest) (WorkflowResult, error) {
	if err := ctx.Err(); err != nil {
		return WorkflowResult{FallbackLegacy: true}, err
	}
	runnable, err := getCompiledGraph()
	if err != nil {
		return WorkflowResult{FallbackLegacy: true}, err
	}
	res, err := runnable.Invoke(ctx, req)
	if err != nil {
		return WorkflowResult{FallbackLegacy: true}, err
	}
	_ = strings.TrimSpace(res.Answer)
	return res, nil
}
