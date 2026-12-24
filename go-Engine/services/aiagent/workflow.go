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
	"gobackend/services/aiobs"
	"gobackend/services/qshistory"
	"gobackend/services/ragv2"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/compose"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
	"go.mongodb.org/mongo-driver/mongo/readpref"
)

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
	OnEvent      func(ToolCallEvent)
	PlannerModel model.ToolCallingChatModel
	// PreviousUserPrompts carries only earlier USER prompts from this chat
	// (never assistant responses — answers are deterministic/cached). The
	// planner uses them to resolve references like "same, add links".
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
	ClearActiveCollege   bool                             `json:"clearActiveCollege,omitempty"`
	ResolvedSlug         string                           `json:"resolvedSlug,omitempty"`
	ResolvedCollegeQuery string                           `json:"resolvedCollegeQuery,omitempty"`
	ResolvedFilters      ConversationFilters              `json:"resolvedFilters,omitempty"`
	CanonicalAction      string                           `json:"canonicalAction,omitempty"`
	StandaloneRAGQuery   string                           `json:"standaloneRagQuery,omitempty"`
	Blocks               []WorkflowBlock                  `json:"blocks,omitempty"`
	QSHits               []qshistory.RankingEditionRecord `json:"-"`
	RAGHits              []ragv2.SearchHit                `json:"-"`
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

		// 3. Server-Side ConversationState + Canonical Structured Router:
		//    - First check high-confidence deterministic structured guards
		//      (ambiguous campuses, guest auth wall, multi-edition comparison,
		//      explicit QS rankings/range, explicit college list, count) so we
		//      do not waste LLM tokens/latency on deterministic MongoDB queries.
		//    - Otherwise run RouteWithLLM with ConversationState so slang, typos,
		//      Tanglish, 1-word follow-ups ("PG"), college switches ("kumaraguru"),
		//      and column edits ("just course name and linkn") resolve cleanly.
		//    - If the LLM router fails or breaker is open, fall back to det.
		convState := LoadConversationStateWithHandoff(ctx, req.UserScope, req.GuestID, req.SessionID)
		if convState.ActiveCollegeSlug == "" && strings.TrimSpace(req.Slug) != "" {
			convState.ActiveCollegeSlug = strings.TrimSpace(req.Slug)
		}

		var in Intent
		var plannedTool string
		var semanticQuery string
		var activeCollegeIDFilter string
		var activeSlugFilter string

		det := ParseIntent(ctx, req.Message, req.Slug, req.Topic)
		detRoute := DecideRoute(det, req.UserID != "")
		in = det

		deterministicFirst := det.IsAmbiguous ||
			(det.IsComparison && !det.NeedsAuth) ||
			(det.NeedsAuth && req.UserID == "") ||
			detRoute == RouteDeterministicGreeting ||
			detRoute == RouteAuthRequired ||
			detRoute == RouteDeterministicCount ||
			detRoute == RouteDeterministicQSTop ||
			detRoute == RouteDeterministicCollegeList

		if !deterministicFirst {
			t0 := time.Now()
			emitTool(req, "tc-intent", "route_user_query", "Understanding your request", "start", t0, nil)
			if plan, err := RouteWithLLM(ctx, req.PlannerModel, convState, req.Message, req.Slug, req.Topic, req.PreviousUserPrompts); err == nil {
				aiobs.RecordLLMCall(false)
				emitTool(req, "tc-intent", "route_user_query", "Understanding your request", "end", t0, nil)
				MergeCanonicalPlan(&convState, plan)
				SaveConversationState(ctx, convState)

				if plan.Action == "ask_which_college" || (plan.CollegeScope == "clear_active" && (plan.Action == "" || plan.Action == "get_college_section") && strings.TrimSpace(plan.CollegeQuery) == "") {
					return WorkflowResult{
						Route:              RouteAgenticWorkflow,
						Topic:              "general",
						ClearActiveCollege: true,
						CanonicalAction:    "ask_which_college",
						Answer:             "Sure — which college or university would you like to check next?",
					}, nil
				}

				if plan.Action == "off_topic" {
					ClearActiveCollege(&convState)
					SaveConversationState(ctx, convState)
					return WorkflowResult{
						Route:              RouteAgenticWorkflow,
						Topic:              "general",
						ClearActiveCollege: true,
						CanonicalAction:    "off_topic",
						Answer:             "I'm TRU AI — I can only help with university and college questions like fees, placements, rankings, admissions, scholarships, campus and courses.",
					}, nil
				}

				// Map CanonicalRoutePlan to Intent / tool execution.
				in.Country = plan.Filters.Country
				in.City = plan.Filters.City
				in.Region = plan.Filters.Region
				in.Year = plan.Filters.Year
				in.RankFrom = plan.Filters.RankFrom
				in.RankTo = plan.Filters.RankTo
				in.Limit = plan.Filters.Limit
				if plan.Topic != "" {
					in.Topic = plan.Topic
				}
				if plan.Filters.Level != "" && (in.Topic == "" || in.Topic == "overview") {
					in.Topic = "programs"
				}

				switch plan.Action {
				case "list_colleges":
					in.Topic = "college_list"
					in.CollegeSlug = ""
					in.CollegeQuery = ""
				case "query_qs_rankings":
					in.Topic = "qs_top"
					in.CollegeSlug = ""
					in.CollegeQuery = ""
				case "count_colleges":
					in.Topic = "count"
					in.CollegeSlug = ""
					in.CollegeQuery = ""
				case "evaluate_eligibility":
					in.Topic = "recommendation"
					in.NeedsAuth = true
					in.CollegeSlug = ""
				case "semantic_search":
					plannedTool = "search_colleges_semantic"
					semanticQuery = plan.StandaloneRAGQuery
					if semanticQuery == "" {
						semanticQuery = req.Message
					}
					if plan.CollegeScope == "keep_active" {
						activeCollegeIDFilter = convState.ActiveCollegeID
						activeSlugFilter = convState.ActiveCollegeSlug
					}
				default:
					// get_college_section / compare / clarify
					resolvedSlug := ""
					if plan.CollegeScope == "keep_active" {
						resolvedSlug = convState.ActiveCollegeSlug
					}
					return WorkflowResult{
						Route:                RouteAgenticWorkflow,
						Topic:                in.Topic,
						ClearActiveCollege:   plan.CollegeScope == "clear_active",
						ResolvedSlug:         resolvedSlug,
						ResolvedCollegeQuery: plan.CollegeQuery,
						ResolvedFilters:      convState.Filters,
						CanonicalAction:      plan.Action,
						StandaloneRAGQuery:   plan.StandaloneRAGQuery,
						FallbackLegacy:       true,
					}, nil
				}
			} else {
				// LLM unavailable / breaker open / invalid output -> emergency deterministic fallback.
				aiobs.RecordLLMCall(true)
				emitTool(req, "tc-intent", "route_user_query", "Understanding your request", "error", t0, err)
				in = det
			}
		}

		if plannedTool == "search_colleges_semantic" {
			tSem := time.Now()
			emitTool(req, "tc-sem", "search_colleges_semantic", "Searching universities", "start", tSem, nil)
			q := semanticQuery
			if q == "" {
				q = req.Message
			}
			lim := uint64(in.Limit)
			if lim == 0 || lim > 20 {
				lim = 5
			}
			hits, err := SearchQdrantApprovedScoped(ctx, q, activeCollegeIDFilter, activeSlugFilter, in.Country, in.Topic, lim)
			if err != nil {
				emitTool(req, "tc-sem", "search_colleges_semantic", "Searching universities", "error", tSem, err)
				if ctx.Err() != nil {
					return WorkflowResult{FallbackLegacy: true}, ctx.Err()
				}
				return WorkflowResult{Route: RouteAgenticWorkflow, Topic: in.Topic, FallbackLegacy: true}, nil
			}
			emitTool(req, "tc-sem", "search_colleges_semantic", "Searching universities", "end", tSem, nil)
			if len(hits) == 0 {
				return WorkflowResult{Route: RouteAgenticWorkflow, Topic: in.Topic, FallbackLegacy: true}, nil
			}
			// Specific-college guard: if the user named an institution acronym
			// (e.g. "Student stats of KPRIET") that none of the hits actually
			// correspond to, these are unrelated universities. Fall back to the
			// legacy pipeline, which honestly reports it couldn't find that
			// college (with suggestions) instead of dumping random matches.
			if queryAcronymAbsentFromHits(req.Message, hits) {
				return WorkflowResult{Route: RouteAgenticWorkflow, Topic: in.Topic, FallbackLegacy: true}, nil
			}
			rows := make([]map[string]string, 0, len(hits))
			for _, h := range hits {
				rows = append(rows, map[string]string{
					"name":    h.Name,
					"country": h.Country,
					"details": cleanSearchSnippet(h.Text),
				})
			}
			return WorkflowResult{
				Route:   RouteAgenticWorkflow,
				Topic:   in.Topic,
				RAGHits: hits,
				Answer:  fmt.Sprintf("Here are %d universities that match your question:", len(hits)),
				Blocks: []WorkflowBlock{
					{
						Type:    "table",
						Section: in.Topic,
						Title:   "Matching Universities",
						Columns: []map[string]string{
							{"header": "University", "key": "name"},
							{"header": "Country", "key": "country"},
							{"header": "Highlights", "key": "details"},
						},
						Rows: rows,
					},
				},
			}, nil
		}

		route := DecideRoute(in, req.UserID != "")

		// Multi-edition QS comparison ("2026 vs 2027", "last 3 years"): query
		// each published edition and show ranks side by side. Never collapse a
		// comparison into a single-year top-N list.
		if in.IsComparison && !in.NeedsAuth && in.CollegeQuery == "" {
			years := append([]int(nil), in.Years...)
			if len(years) < 2 && in.LastNYears > 0 && config.TruDB != nil {
				if vals, derr := config.TruDB.Collection("qs_rankings").Distinct(ctx, "ranking_year", bson.M{"published": bson.M{"$ne": false}}); derr == nil {
					ys := make([]int, 0, len(vals))
					for _, v := range vals {
						switch n := v.(type) {
						case int32:
							ys = append(ys, int(n))
						case int64:
							ys = append(ys, int(n))
						case float64:
							ys = append(ys, int(n))
						case int:
							ys = append(ys, n)
						}
					}
					sort.Sort(sort.Reverse(sort.IntSlice(ys)))
					if len(ys) > in.LastNYears {
						ys = ys[:in.LastNYears]
					}
					years = ys
				}
			}
			if len(years) >= 2 {
				cmpRes, cmpErr := buildRankingComparison(ctx, req, years, in)
				if cmpErr == nil {
					return cmpRes, nil
				}
				if ctx.Err() != nil {
					return WorkflowResult{FallbackLegacy: true}, ctx.Err()
				}
			}
		}

		switch route {
		case RouteAuthRequired:
			return WorkflowResult{
				Route: route,
				Topic: in.Topic,
				Answer: "Please sign in and I can check your IELTS, GRE or GPA against university requirements and suggest suitable options. " +
					"Your scores stay private to your account.",
			}, nil

		case RouteDeterministicGreeting:
			return WorkflowResult{
				Route:  route,
				Topic:  "greeting",
				Answer: "Hi! I'm TRU AI. Ask me about any university — fees, placements, rankings, admissions, scholarships, courses and more. For example: \"QS top 5 universities 2026\" or \"fees of University of Melbourne\".",
			}, nil

		case RouteDeterministicCount:
			tCount := time.Now()
			emitTool(req, "tc-count", "count_colleges", "Counting universities", "start", tCount, nil)
			var total int64
			if config.TruDB != nil {
				col := config.TruDB.Collection("college_details", options.Collection().SetReadPreference(readpref.SecondaryPreferred()))
				var err error
				total, err = col.CountDocuments(ctx, bson.M{})
				if err != nil {
					emitTool(req, "tc-count", "count_colleges", "Counting universities", "error", tCount, err)
					if ctx.Err() != nil {
						return WorkflowResult{FallbackLegacy: true}, ctx.Err()
					}
					return WorkflowResult{
						Route:  route,
						Topic:  "count",
						Answer: "I couldn't reach the college catalogue right now. Please try again in a moment.",
					}, nil
				}
			}
			emitTool(req, "tc-count", "count_colleges", "Counting universities", "end", tCount, nil)
			totalStr := groupThousands(total)
			return WorkflowResult{
				Route:  route,
				Topic:  "count",
				Answer: fmt.Sprintf("I currently cover %s colleges and universities. Ask me about any of them — for example, \"student stats of Amrita Vishwa Vidyapeetham\" or \"placements of University of Melbourne\".", totalStr),
				Blocks: []WorkflowBlock{
					{
						Type:    "stat_cards",
						Section: "overview",
						Title:   "Colleges covered",
						Items: []map[string]string{
							{"label": "Colleges and universities", "value": totalStr},
						},
					},
				},
			}, nil

		case RouteDeterministicQSTop:
			// Validate any trailing "in <place>" phrase that wasn't recognised by
			// ParseIntent: resolve it to a real QS country/city, or answer
			// honestly that we don't have listings for that place (e.g. Atlantis).
			if in.Country == "" && in.City == "" && in.Region == "" {
				if phrase := trailingPlacePhrase(req.Message); phrase != "" {
					if country, city, ok := resolveQSPlace(ctx, phrase); ok {
						if country != "" {
							in.Country = country
						} else {
							in.City = city
						}
					} else {
						return WorkflowResult{
							Route:  route,
							Topic:  "rankings",
							Answer: fmt.Sprintf("Sorry, I don't have college or ranking listings for “%s” yet. You can search for another country or city such as India, the United Kingdom or London.", phrase),
						}, nil
					}
				}
			}
			tQS := time.Now()
			emitTool(req, "tc-qs", "query_qs_rankings", "Searching QS rankings", "start", tQS, nil)
			repo := qshistory.NewRepo(nil)
			res, err := repo.TopN(ctx, qshistory.TopNQuery{
				Year:           in.Year,
				Country:        in.Country,
				City:           in.City,
				Region:         in.Region,
				Limit:          in.Limit,
				GlobalFiltered: in.IsGlobalFiltered,
				RankFrom:       in.RankFrom,
				RankTo:         in.RankTo,
			})
			if err != nil {
				emitTool(req, "tc-qs", "query_qs_rankings", "Searching QS rankings", "error", tQS, err)
				if ctx.Err() != nil {
					return WorkflowResult{FallbackLegacy: true}, ctx.Err()
				}
				return WorkflowResult{Route: route, Topic: "rankings", FallbackLegacy: true}, nil
			}
			emitTool(req, "tc-qs", "query_qs_rankings", "Searching QS rankings", "end", tQS, nil)

			if res.MissingYear {
				return WorkflowResult{
					Route:  route,
					Topic:  "rankings",
					Answer: fmt.Sprintf("I don't have QS World University Rankings for %d yet.", in.Year),
				}, nil
			}
			scope := "Global"
			if in.Region != "" {
				scope = in.Region
			}
			if in.Country != "" {
				scope = in.Country
			}
			if in.City != "" {
				scope = in.City
			}
			if len(res.Records) == 0 {
				if in.RankFrom > 0 {
					return WorkflowResult{
						Route:  route,
						Topic:  "rankings",
						Answer: fmt.Sprintf("I couldn't find any universities ranked %d–%d in %s for the %d QS World University Rankings.", in.RankFrom, in.RankTo, scope, res.EditionYear),
					}, nil
				}
				return WorkflowResult{
					Route:  route,
					Topic:  "rankings",
					Answer: fmt.Sprintf("I couldn't find any universities in %s for the %d QS World University Rankings.", scope, res.EditionYear),
				}, nil
			}
			rows := make([]map[string]string, 0, len(res.Records))
			for _, rec := range res.Records {
				rows = append(rows, map[string]string{
					"rank":    rec.RankDisplay,
					"name":    rec.InstitutionName,
					"country": rec.Country,
					"city":    rec.City,
					"year":    fmt.Sprintf("%d", rec.EditionYear),
				})
			}
			title := fmt.Sprintf("QS Top %d Universities — %s (%d Edition)", len(res.Records), scope, res.EditionYear)
			answer := fmt.Sprintf("Here are the top %d universities in %s from the %d QS World University Rankings:", len(res.Records), scope, res.EditionYear)
			if in.RankFrom > 0 {
				title = fmt.Sprintf("QS Ranked %d–%d Universities — %s (%d Edition)", in.RankFrom, in.RankTo, scope, res.EditionYear)
				answer = fmt.Sprintf("Here are the universities ranked %d–%d in %s from the %d QS World University Rankings:", in.RankFrom, in.RankTo, scope, res.EditionYear)
			}
			return WorkflowResult{
				Route:  route,
				Topic:  "rankings",
				QSHits: res.Records,
				Answer: answer,
				Blocks: []WorkflowBlock{
					{
						Type:    "table",
						Section: "rankings",
						Title:   title,
						Columns: []map[string]string{
							{"header": "Rank", "key": "rank"},
							{"header": "University", "key": "name"},
							{"header": "Country", "key": "country"},
							{"header": "Location", "key": "city"},
						},
						Rows: rows,
					},
				},
			}, nil

		case RouteDeterministicCollegeList:
			tList := time.Now()
			emitTool(req, "tc-list", "list_colleges", "Listing matching colleges", "start", tList, nil)
			if config.TruDB == nil {
				emitTool(req, "tc-list", "list_colleges", "Listing matching colleges", "error", tList, fmt.Errorf("database not initialized"))
				return WorkflowResult{Route: route, Topic: "college_list", FallbackLegacy: true}, nil
			}
			limit := in.Limit
			if limit <= 0 {
				limit = 10
			}
			if limit > 50 {
				limit = 50
			}
			filter := bson.M{}
			if strings.TrimSpace(in.Country) != "" {
				filter["country"] = bson.M{"$regex": "^" + regexp.QuoteMeta(strings.TrimSpace(in.Country)) + "$", "$options": "i"}
			} else if strings.TrimSpace(in.Region) != "" {
				if regCountries := qshistory.RegionCountries(in.Region); len(regCountries) > 0 {
					filter["country"] = bson.M{"$in": regCountries}
				}
			}
			if strings.TrimSpace(in.City) != "" {
				filter["location"] = bson.M{"$regex": `\b` + regexp.QuoteMeta(strings.TrimSpace(in.City)) + `\b`, "$options": "i"}
			}
			col := config.TruDB.Collection("college_details", options.Collection().SetReadPreference(readpref.SecondaryPreferred()))
			opts := options.Find().
				SetSort(bson.D{
					{Key: "qs_rank_order", Value: 1},
					{Key: "college_name", Value: 1},
				}).
				SetLimit(int64(limit)).
				SetProjection(bson.M{
					"college_name": 1,
					"country":      1,
					"location":     1,
				})
			cur, err := col.Find(ctx, filter, opts)
			if err != nil {
				emitTool(req, "tc-list", "list_colleges", "Listing matching colleges", "error", tList, err)
				if ctx.Err() != nil {
					return WorkflowResult{FallbackLegacy: true}, ctx.Err()
				}
				return WorkflowResult{Route: route, Topic: "college_list", FallbackLegacy: true}, nil
			}
			defer cur.Close(ctx)
			var docs []bson.M
			if err := cur.All(ctx, &docs); err != nil {
				emitTool(req, "tc-list", "list_colleges", "Listing matching colleges", "error", tList, err)
				return WorkflowResult{Route: route, Topic: "college_list", FallbackLegacy: true}, nil
			}
			emitTool(req, "tc-list", "list_colleges", "Listing matching colleges", "end", tList, nil)

			scope := in.Country
			if in.City != "" {
				scope = in.City
			}
			if scope == "" {
				scope = in.Region
			}
			if len(docs) == 0 {
				return WorkflowResult{
					Route:  route,
					Topic:  "college_list",
					Answer: fmt.Sprintf("No colleges or universities were found in %s.", scope),
				}, nil
			}
			rows := make([]map[string]string, 0, len(docs))
			for _, d := range docs {
				name, _ := d["college_name"].(string)
				country, _ := d["country"].(string)
				loc, _ := d["location"].(string)
				rows = append(rows, map[string]string{
					"name":     strings.TrimSpace(name),
					"country":  strings.TrimSpace(country),
					"location": strings.TrimSpace(loc),
				})
			}
			answer := fmt.Sprintf("Here are %d colleges and universities:", len(rows))
			title := fmt.Sprintf("Colleges and Universities (%d)", len(rows))
			if scope != "" {
				answer = fmt.Sprintf("Here are %d colleges and universities in %s:", len(rows), scope)
				title = fmt.Sprintf("Colleges in %s (%d)", scope, len(rows))
			}
			return WorkflowResult{
				Route:  route,
				Topic:  "college_list",
				Answer: answer,
				Blocks: []WorkflowBlock{
					{
						Type:    "table",
						Section: "overview",
						Title:   title,
						Columns: []map[string]string{
							{"header": "Name", "key": "name"},
							{"header": "Country", "key": "country"},
							{"header": "Location", "key": "location"},
						},
						Rows: rows,
					},
				},
			}, nil

		default:
			// Authenticated personalized recommendation path: parallel profile + QS candidate fetch
			if in.NeedsAuth && req.UserID != "" {
				var prof StudentAcademicProfile
				var qsRes qshistory.TopNResult
				var profErr, qsErr error

				tProf := time.Now()
				tQS := time.Now()
				emitTool(req, "tc-prof", "get_student_profile", "Retrieving your academic profile", "start", tProf, nil)
				emitTool(req, "tc-qs", "query_qs_rankings", "Searching QS rankings", "start", tQS, nil)

				_ = RunParallel(ctx,
					func(gctx context.Context) error {
						prof, profErr = FetchStudentProfile(gctx, req.UserID)
						if profErr != nil {
							emitTool(req, "tc-prof", "get_student_profile", "Retrieving your academic profile", "error", tProf, profErr)
						} else {
							emitTool(req, "tc-prof", "get_student_profile", "Retrieving your academic profile", "end", tProf, nil)
						}
						return nil
					},
					func(gctx context.Context) error {
						repo := qshistory.NewRepo(nil)
						qsRes, qsErr = repo.TopN(gctx, qshistory.TopNQuery{
							Year:    in.Year,
							Country: in.Country,
							City:    in.City,
							Region:  in.Region,
							Limit:   10,
						})
						if qsErr != nil {
							emitTool(req, "tc-qs", "query_qs_rankings", "Searching QS rankings", "error", tQS, qsErr)
						} else {
							emitTool(req, "tc-qs", "query_qs_rankings", "Searching QS rankings", "end", tQS, nil)
						}
						return nil
					},
				)
				if err := ctx.Err(); err != nil {
					return WorkflowResult{FallbackLegacy: true}, err
				}

				if len(qsRes.Records) == 0 && qsErr != nil {
					return WorkflowResult{
						Route:  route,
						Topic:  "recommendation",
						Answer: "I couldn't load candidate universities from QS rankings right now. Please try again in a moment.",
					}, nil
				}

				tElig := time.Now()
				emitTool(req, "tc-elig", "evaluate_eligibility", "Comparing admission requirements", "start", tElig, nil)
				// Batch-fetch published admission cutoffs for all candidates in ONE
				// SecondaryPreferred query, then compare deterministically.
				cutoffs, cutoffErr := FetchCutoffsForCandidates(ctx, qsRes.Records)
				var eligRows []EligibilityRow
				if cutoffErr != nil {
					eligRows = EvaluateEligibilityWithCutoffs(prof, qsRes.Records, nil)
					emitTool(req, "tc-elig", "evaluate_eligibility", "Comparing admission requirements", "error", tElig, cutoffErr)
				} else {
					eligRows = EvaluateEligibilityWithCutoffs(prof, qsRes.Records, cutoffs)
					emitTool(req, "tc-elig", "evaluate_eligibility", "Comparing admission requirements", "end", tElig, nil)
				}

				rows := make([]map[string]string, 0, len(eligRows))
				for _, r := range eligRows {
					rows = append(rows, map[string]string{
						"university": r.University,
						"status":     r.Status,
						"note":       r.Note,
					})
				}
				return WorkflowResult{
					Route:        route,
					Topic:        "recommendation",
					Personalized: true,
					Answer:       fmt.Sprintf("I compared %d universities with your profile using the admission requirements they list. Final admission decisions rest with each university — please confirm details on their official admissions page.", len(eligRows)),
					Blocks: []WorkflowBlock{
						{
							Type:    "table",
							Section: "admissions",
							Title:   "Universities & Eligibility",
							Columns: []map[string]string{
								{"header": "University", "key": "university"},
								{"header": "Eligibility", "key": "status"},
								{"header": "Notes", "key": "note"},
							},
							Rows: rows,
						},
					},
				}, nil
			}

			// Otherwise delegate to legacy deterministic/Mongo college lookup & blocks
			return WorkflowResult{
				Route:          route,
				Topic:          in.Topic,
				FallbackLegacy: true,
			}, nil
		}
	}))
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
