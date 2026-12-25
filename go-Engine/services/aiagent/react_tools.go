package aiagent

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gobackend/config"
	"gobackend/services/ragv2"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/components/tool/utils"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"go.mongodb.org/mongo-driver/mongo/readpref"
)

const maxReActToolCalls = 5

// reactTurnState holds per-turn mutable side-channel state collected while
// Eino's ReAct agent invokes composable read-only domain tools.
type reactTurnState struct {
	req           WorkflowRequest
	callSeq       int64
	mu            sync.Mutex
	blocks        []WorkflowBlock
	activeSlug    string
	activeName    string
	lastTopic     string
	personalized  bool
	ragHits       []ragv2.SearchHit
	shownColleges []ShownCollegeRef
}

func newReactTurnState(req WorkflowRequest) *reactTurnState {
	return &reactTurnState{
		req:        req,
		activeSlug: strings.TrimSpace(req.Slug),
	}
}

func (s *reactTurnState) beginTool(name, label string) (string, time.Time, error) {
	n := atomic.AddInt64(&s.callSeq, 1)
	if n > maxReActToolCalls {
		return "", time.Time{}, fmt.Errorf("tool call budget (%d) reached; synthesize your answer from the data already retrieved", maxReActToolCalls)
	}
	id := fmt.Sprintf("tc-%s-%d", name, n)
	t0 := time.Now()
	emitTool(s.req, id, name, label, "start", t0, nil)
	return id, t0, nil
}

func (s *reactTurnState) endTool(id, name, label string, t0 time.Time, err error) {
	if id == "" {
		return
	}
	if err != nil {
		emitTool(s.req, id, name, label, "error", t0, err)
		return
	}
	emitTool(s.req, id, name, label, "end", t0, nil)
}

func (s *reactTurnState) addBlock(b WorkflowBlock) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if b.Section != "" {
		for i := range s.blocks {
			if s.blocks[i].Section == b.Section && s.blocks[i].Type == b.Type {
				s.blocks[i] = b
				return
			}
		}
	}
	s.blocks = append(s.blocks, b)
}

func (s *reactTurnState) setShownColleges(cols []ShownCollegeRef) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(cols) > 0 {
		s.shownColleges = append([]ShownCollegeRef(nil), cols...)
	}
}

func (s *reactTurnState) setCollege(slug, name, topic string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if slug != "" {
		s.activeSlug = slug
	}
	if name != "" {
		s.activeName = name
	}
	if topic != "" {
		s.lastTopic = topic
	}
}

func (s *reactTurnState) setTopic(topic string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if topic != "" {
		s.lastTopic = topic
	}
}

func (s *reactTurnState) markPersonalized() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.personalized = true
}

func (s *reactTurnState) addRAGHits(hits []ragv2.SearchHit) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ragHits = append(s.ragHits, hits...)
}

// --- Tool 1: search_programs ---

type searchProgramsInput struct {
	SubjectQuery     string   `json:"subject_query" jsonschema:"description=Subject or degree keyword (e.g. computer science, AI, MBA, mechanical). Empty matches all programs."`
	Level            string   `json:"level,omitempty" jsonschema:"description=Degree level: UG, PG, PhD, or any"`
	Countries        []string `json:"countries,omitempty" jsonschema:"description=Include only these countries (e.g. United States, United Kingdom)"`
	ExcludeCountries []string `json:"exclude_countries,omitempty" jsonschema:"description=Exclude these countries (e.g. India)"`
	Cities           []string `json:"cities,omitempty" jsonschema:"description=Include only these cities"`
	MaxFee           float64  `json:"max_fee,omitempty" jsonschema:"description=Optional maximum tuition fee filter if numeric fee is present"`
	SortBy           string   `json:"sort_by,omitempty" jsonschema:"description=Sort order: qs_rank (default), fee, or placement"`
	Limit            int      `json:"limit,omitempty" jsonschema:"description=Max universities to return (default 10, max 25)"`
}

type matchedProgramItem struct {
	Name     string `json:"name"`
	Level    string `json:"level,omitempty"`
	Fee      string `json:"fee,omitempty"`
	Duration string `json:"duration,omitempty"`
	Link     string `json:"link,omitempty"`
}

type searchProgramCollege struct {
	Name            string               `json:"name"`
	Slug            string               `json:"slug"`
	Country         string               `json:"country"`
	City            string               `json:"city,omitempty"`
	QSRank          int                  `json:"qs_rank,omitempty"`
	NationalRank    string               `json:"national_rank,omitempty"`
	MatchedPrograms []matchedProgramItem `json:"matched_programs"`
}

type searchProgramsOutput struct {
	TotalMatches  int                    `json:"total_matches"`
	Returned      int                    `json:"returned"`
	Colleges      []searchProgramCollege `json:"colleges"`
	QSCatalogNote string                 `json:"qs_catalog_note,omitempty"`
	Error         string                 `json:"error,omitempty"`
}

func newSearchProgramsTool(state *reactTurnState) (tool.InvokableTool, error) {
	return utils.InferTool(
		"search_programs",
		"Search approved universities and their UG/PG/PhD programs by subject, level, country inclusions/exclusions, city, or sort order (qs_rank, fee, placement).",
		func(ctx context.Context, in searchProgramsInput) (searchProgramsOutput, error) {
			id, t0, err := state.beginTool("search_programs", "Searching university programs")
			if err != nil {
				return searchProgramsOutput{Error: err.Error()}, nil
			}
			out, execErr := execSearchPrograms(ctx, in)
			state.endTool(id, "search_programs", "Searching university programs", t0, execErr)
			if execErr != nil {
				return searchProgramsOutput{Error: execErr.Error()}, nil
			}
			if execErr == nil {
				state.setTopic("programs")
				if len(out.Colleges) > 0 {
					rows := make([]map[string]string, 0, len(out.Colleges))
					shown := make([]ShownCollegeRef, 0, len(out.Colleges))
					for _, c := range out.Colleges {
						progNames := make([]string, 0, len(c.MatchedPrograms))
						for _, p := range c.MatchedPrograms {
							progNames = append(progNames, p.Name)
							if len(progNames) >= 4 {
								break
							}
						}
						rankStr := formatDisplayRank(c.QSRank, c.NationalRank)
						rows = append(rows, map[string]string{
							"name":     c.Name,
							"country":  c.Country,
							"qs_rank":  rankStr,
							"programs": strings.Join(progNames, " | "),
						})
						shown = append(shown, ShownCollegeRef{
							Slug:         c.Slug,
							Name:         c.Name,
							Country:      c.Country,
							QSRank:       c.QSRank,
							NationalRank: c.NationalRank,
						})
					}
					state.setShownColleges(shown)
					state.addBlock(WorkflowBlock{
						Type:    "table",
						Section: "programs",
						Title:   "Matching Universities & Programs",
						Columns: []map[string]string{
							{"header": "University", "key": "name"},
							{"header": "Country", "key": "country"},
							{"header": "QS / National Rank", "key": "qs_rank"},
							{"header": "Matched Programs", "key": "programs"},
						},
						Rows: rows,
					})
				}
			}
			return out, execErr
		},
	)
}

func execSearchPrograms(ctx context.Context, in searchProgramsInput) (searchProgramsOutput, error) {
	if config.TruDB == nil {
		return searchProgramsOutput{}, fmt.Errorf("database not initialized")
	}
	limit := clampLimit(in.Limit, 10, 25)
	filter := buildApprovedCollegeMongoFilter(in.Countries, in.ExcludeCountries, in.Cities, nil, "")

	level := strings.ToUpper(strings.TrimSpace(in.Level))
	proj := bson.M{
		"_id": 1, "college_name": 1, "name": 1, "slug": 1, "college_slug": 1,
		"country": 1, "city": 1, "qs_rank_order": 1, "rankings": 1, "placements": 1,
		"ug_programs": 1, "pg_programs": 1, "phd_programs": 1, "programs": 1, "courses": 1,
	}
	col := config.TruDB.Collection("college_details", options.Collection().SetReadPreference(readpref.PrimaryPreferred()))
	cur, err := col.Find(ctx, filter, options.Find().SetProjection(proj).SetLimit(600))
	if err != nil {
		return searchProgramsOutput{}, err
	}
	defer cur.Close(ctx)

	subjTokens := tokenizeQuery(in.SubjectQuery)
	type scoredProg struct {
		item  matchedProgramItem
		score int
	}
	type scoredCollege struct {
		item      searchProgramCollege
		qsRank    int
		placement float64
		score     int
	}
	var matched []scoredCollege

	for cur.Next(ctx) {
		var doc bson.M
		if err := cur.Decode(&doc); err != nil {
			continue
		}
		progs := extractCollegeProgramsForLevel(doc, level)
		var progHits []scoredProg
		bestScore := 0
		for _, p := range progs {
			if len(subjTokens) == 0 {
				progHits = append(progHits, scoredProg{item: p, score: 1})
				continue
			}
			sc := matchProgramTokens(p.Name, subjTokens)
			if sc > 0 {
				progHits = append(progHits, scoredProg{item: p, score: sc})
				if sc > bestScore {
					bestScore = sc
				}
			}
		}
		if len(progHits) == 0 {
			continue
		}
		sort.SliceStable(progHits, func(i, j int) bool {
			return progHits[i].score > progHits[j].score
		})
		if len(progHits) > 6 {
			progHits = progHits[:6]
		}
		hits := make([]matchedProgramItem, len(progHits))
		for i, ph := range progHits {
			hits[i] = ph.item
		}
		qsRank := int(toFloat(doc["qs_rank_order"]))
		natRank := extractNationalRanking(doc)
		matched = append(matched, scoredCollege{
			item: searchProgramCollege{
				Name:            collegeDisplayName(doc),
				Slug:            collegeDisplaySlug(doc),
				Country:         strVal(doc["country"]),
				City:            strVal(doc["city"]),
				QSRank:          qsRank,
				NationalRank:    natRank,
				MatchedPrograms: hits,
			},
			qsRank:    qsRank,
			placement: extractPlacementRate(doc),
			score:     bestScore,
		})
	}

	sortMode := strings.ToLower(strings.TrimSpace(in.SortBy))
	sort.SliceStable(matched, func(i, j int) bool {
		if matched[i].score != matched[j].score && len(subjTokens) > 0 {
			return matched[i].score > matched[j].score
		}
		switch sortMode {
		case "placement":
			if matched[i].placement != matched[j].placement {
				return matched[i].placement > matched[j].placement
			}
		}
		ri, rj := matched[i].qsRank, matched[j].qsRank
		if ri <= 0 {
			ri = 999999
		}
		if rj <= 0 {
			rj = 999999
		}
		if ri != rj {
			return ri < rj
		}
		return matched[i].item.Name < matched[j].item.Name
	})

	total := len(matched)
	if len(matched) > limit {
		matched = matched[:limit]
	}
	colleges := make([]searchProgramCollege, 0, len(matched))
	for _, m := range matched {
		colleges = append(colleges, m.item)
	}
	out := searchProgramsOutput{
		TotalMatches: total,
		Returned:     len(colleges),
		Colleges:     colleges,
	}
	if total < limit {
		out.QSCatalogNote = fmt.Sprintf("Only %d approved universities in the detailed course catalog matched these exact criteria; call query_qs_rankings if the user wants broader global QS leaders.", total)
	}
	return out, nil
}

// --- Tool 2: search_colleges ---

type searchCollegesInput struct {
	NameQuery        string   `json:"name_query,omitempty" jsonschema:"description=Partial college name or acronym"`
	Countries        []string `json:"countries,omitempty" jsonschema:"description=Include only these countries"`
	ExcludeCountries []string `json:"exclude_countries,omitempty" jsonschema:"description=Exclude these countries (e.g. India)"`
	Cities           []string `json:"cities,omitempty" jsonschema:"description=Include only these cities"`
	Regions          []string `json:"regions,omitempty" jsonschema:"description=Include only these regions (e.g. Europe, Asia)"`
	MinPlacementRate float64  `json:"min_placement_rate,omitempty" jsonschema:"description=Minimum placement percentage (0-100)"`
	HasScholarships  bool     `json:"has_scholarships,omitempty" jsonschema:"description=Only return colleges with scholarship info"`
	SortBy           string   `json:"sort_by,omitempty" jsonschema:"description=Sort by qs_rank (default), placement, or name"`
	Limit            int      `json:"limit,omitempty" jsonschema:"description=Max colleges to return (default 10, max 25)"`
}

type searchCollegeItem struct {
	Name          string  `json:"name"`
	Slug          string  `json:"slug"`
	Country       string  `json:"country"`
	City          string  `json:"city,omitempty"`
	QSRank        int     `json:"qs_rank,omitempty"`
	NationalRank  string  `json:"national_rank,omitempty"`
	PlacementRate float64 `json:"placement_rate,omitempty"`
	Website       string  `json:"website,omitempty"`
}

type searchCollegesOutput struct {
	TotalMatches int                 `json:"total_matches"`
	Colleges     []searchCollegeItem `json:"colleges"`
}

func newSearchCollegesTool(state *reactTurnState) (tool.InvokableTool, error) {
	return utils.InferTool(
		"search_colleges",
		"Filter approved universities in the catalog by name, country inclusions/exclusions, city, region, placement rate, or scholarships.",
		func(ctx context.Context, in searchCollegesInput) (searchCollegesOutput, error) {
			id, t0, err := state.beginTool("search_colleges", "Searching universities")
			if err != nil {
				return searchCollegesOutput{}, err
			}
			out, execErr := execSearchColleges(ctx, in)
			state.endTool(id, "search_colleges", "Searching universities", t0, execErr)
			if execErr == nil {
				state.setTopic("college_list")
				if len(out.Colleges) > 0 {
					rows := make([]map[string]string, 0, len(out.Colleges))
					shown := make([]ShownCollegeRef, 0, len(out.Colleges))
					for _, c := range out.Colleges {
						rankStr := formatDisplayRank(c.QSRank, c.NationalRank)
						placeStr := "-"
						if c.PlacementRate > 0 {
							placeStr = fmt.Sprintf("%.1f%%", c.PlacementRate)
						}
						rows = append(rows, map[string]string{
							"name":      c.Name,
							"country":   c.Country,
							"city":      c.City,
							"qs_rank":   rankStr,
							"placement": placeStr,
						})
						shown = append(shown, ShownCollegeRef{
							Slug:         c.Slug,
							Name:         c.Name,
							Country:      c.Country,
							QSRank:       c.QSRank,
							NationalRank: c.NationalRank,
						})
					}
					state.setShownColleges(shown)
					state.addBlock(WorkflowBlock{
						Type:    "table",
						Section: "college_list",
						Title:   "Universities",
						Columns: []map[string]string{
							{"header": "University", "key": "name"},
							{"header": "Country", "key": "country"},
							{"header": "City", "key": "city"},
							{"header": "QS / National Rank", "key": "qs_rank"},
							{"header": "Placement", "key": "placement"},
						},
						Rows: rows,
					})
				}
			}
			return out, execErr
		},
	)
}

func execSearchColleges(ctx context.Context, in searchCollegesInput) (searchCollegesOutput, error) {
	if config.TruDB == nil {
		return searchCollegesOutput{}, fmt.Errorf("database not initialized")
	}
	limit := clampLimit(in.Limit, 10, 25)
	filter := buildApprovedCollegeMongoFilter(in.Countries, in.ExcludeCountries, in.Cities, in.Regions, in.NameQuery)
	if in.HasScholarships {
		filter["scholarships"] = bson.M{"$exists": true, "$ne": nil}
	}
	proj := bson.M{
		"_id": 1, "college_name": 1, "name": 1, "slug": 1, "college_slug": 1,
		"country": 1, "city": 1, "qs_rank_order": 1, "rankings": 1, "placements": 1, "website": 1,
	}
	col := config.TruDB.Collection("college_details", options.Collection().SetReadPreference(readpref.PrimaryPreferred()))
	cur, err := col.Find(ctx, filter, options.Find().SetProjection(proj).SetLimit(500))
	if err != nil {
		return searchCollegesOutput{}, err
	}
	defer cur.Close(ctx)

	var items []searchCollegeItem
	for cur.Next(ctx) {
		var doc bson.M
		if err := cur.Decode(&doc); err != nil {
			continue
		}
		pr := extractPlacementRate(doc)
		if in.MinPlacementRate > 0 && pr < in.MinPlacementRate {
			continue
		}
		items = append(items, searchCollegeItem{
			Name:          collegeDisplayName(doc),
			Slug:          collegeDisplaySlug(doc),
			Country:       strVal(doc["country"]),
			City:          strVal(doc["city"]),
			QSRank:        int(toFloat(doc["qs_rank_order"])),
			NationalRank:  extractNationalRanking(doc),
			PlacementRate: pr,
			Website:       strVal(doc["website"]),
		})
	}
	sortMode := strings.ToLower(strings.TrimSpace(in.SortBy))
	sort.SliceStable(items, func(i, j int) bool {
		switch sortMode {
		case "placement":
			if items[i].PlacementRate != items[j].PlacementRate {
				return items[i].PlacementRate > items[j].PlacementRate
			}
		case "name":
			return items[i].Name < items[j].Name
		}
		ri, rj := items[i].QSRank, items[j].QSRank
		if ri <= 0 {
			ri = 999999
		}
		if rj <= 0 {
			rj = 999999
		}
		if ri != rj {
			return ri < rj
		}
		return items[i].Name < items[j].Name
	})

	total := len(items)
	if len(items) > limit {
		items = items[:limit]
	}
	return searchCollegesOutput{TotalMatches: total, Colleges: items}, nil
}

// --- Tool 3: get_college_details ---

type getCollegeDetailsInput struct {
	Slug         string   `json:"slug,omitempty" jsonschema:"description=Exact college slug if known"`
	NameQuery    string   `json:"name_query,omitempty" jsonschema:"description=College name or acronym (e.g. PSG Tech, IIT Madras)"`
	Slugs        []string `json:"slugs,omitempty" jsonschema:"description=Batch mode: up to 15 college slugs to inspect/compare in a single call"`
	Names        []string `json:"names,omitempty" jsonschema:"description=Batch mode: up to 15 college names to inspect/compare in a single call"`
	Sections     []string `json:"sections,omitempty" jsonschema:"description=Sections to fetch: overview, fees, placements, programs, admissions, scholarships, rankings, campus, student_stats"`
	ProgramLevel string   `json:"program_level,omitempty" jsonschema:"description=Optional program level filter: UG, PG, or PhD"`
	Limit        int      `json:"limit,omitempty" jsonschema:"description=Max items per section (default 15, max 40)"`
}

type getCollegeDetailsOutput struct {
	Found        bool                      `json:"found"`
	Name         string                    `json:"name,omitempty"`
	Slug         string                    `json:"slug,omitempty"`
	Country      string                    `json:"country,omitempty"`
	City         string                    `json:"city,omitempty"`
	QSRank       int                       `json:"qs_rank,omitempty"`
	NationalRank string                    `json:"national_rank,omitempty"`
	Sections     map[string]any            `json:"sections,omitempty"`
	Colleges     []getCollegeDetailsOutput `json:"colleges,omitempty"`
	Message      string                    `json:"message,omitempty"`
}

func newGetCollegeDetailsTool(state *reactTurnState) (tool.InvokableTool, error) {
	return utils.InferTool(
		"get_college_details",
		"Get verified details (rankings including NIRF/national ranks when QS is unavailable, fees, placements, programs, scholarships, admissions, campus, student stats) for one college OR a batch of up to 15 colleges via slugs[]/names[].",
		func(ctx context.Context, in getCollegeDetailsInput) (getCollegeDetailsOutput, error) {
			id, t0, err := state.beginTool("get_college_details", "Loading university details")
			if err != nil {
				return getCollegeDetailsOutput{Found: false, Message: err.Error()}, nil
			}
			out, execErr := execGetCollegeDetails(ctx, in)
			state.endTool(id, "get_college_details", "Loading university details", t0, execErr)
			if execErr != nil {
				return getCollegeDetailsOutput{Found: false, Message: execErr.Error()}, nil
			}
			if out.Found {
				topic := "overview"
				if len(in.Sections) > 0 && strings.TrimSpace(in.Sections[0]) != "" {
					topic = strings.TrimSpace(in.Sections[0])
				}
				if len(out.Colleges) > 0 {
					state.setTopic(topic)
					rows := make([]map[string]string, 0, len(out.Colleges))
					for _, c := range out.Colleges {
						rows = append(rows, map[string]string{
							"name":     c.Name,
							"country":  c.Country,
							"qs_rank":  formatDisplayRank(c.QSRank, c.NationalRank),
							"national": c.NationalRank,
						})
					}
					state.addBlock(WorkflowBlock{
						Type:    "table",
						Section: topic,
						Title:   "University Comparison",
						Columns: []map[string]string{
							{"header": "University", "key": "name"},
							{"header": "Country", "key": "country"},
							{"header": "QS / National Rank", "key": "qs_rank"},
							{"header": "National / NIRF Rank", "key": "national"},
						},
						Rows: rows,
					})
				} else {
					state.setCollege(out.Slug, out.Name, topic)
				}
			}
			return out, nil
		},
	)
}

func execGetCollegeDetails(ctx context.Context, in getCollegeDetailsInput) (getCollegeDetailsOutput, error) {
	if config.TruDB == nil {
		return getCollegeDetailsOutput{}, fmt.Errorf("database not initialized")
	}
	col := config.TruDB.Collection("college_details", options.Collection().SetReadPreference(readpref.PrimaryPreferred()))
	if len(in.Slugs) > 0 || len(in.Names) > 0 {
		return execGetCollegeDetailsBatch(ctx, col, in)
	}
	var filter bson.M
	if slug := strings.TrimSpace(in.Slug); slug != "" {
		filter = bson.M{
			"approval_status": "approved",
			"$or":             []bson.M{{"slug": slug}, {"college_slug": slug}},
		}
	} else if q := strings.TrimSpace(in.NameQuery); q != "" {
		rx := primitive.Regex{Pattern: regexp.QuoteMeta(q), Options: "i"}
		filter = bson.M{
			"approval_status": "approved",
			"$or":             []bson.M{{"college_name": rx}, {"name": rx}, {"short_name": rx}, {"slug": rx}},
		}
	} else {
		return getCollegeDetailsOutput{Found: false, Message: "Provide slug, name_query, slugs[], or names[]."}, nil
	}

	var doc bson.M
	if err := col.FindOne(ctx, filter).Decode(&doc); err != nil {
		return getCollegeDetailsOutput{Found: false, Message: "No approved university matched that name or slug in the detailed catalog."}, nil
	}
	return buildCollegeDetailsItem(doc, in), nil
}

func execGetCollegeDetailsBatch(ctx context.Context, col interface {
	Find(context.Context, interface{}, ...*options.FindOptions) (*mongo.Cursor, error)
}, in getCollegeDetailsInput) (getCollegeDetailsOutput, error) {
	var orConds []bson.M
	for _, s := range in.Slugs {
		if t := strings.TrimSpace(s); t != "" {
			orConds = append(orConds, bson.M{"slug": t}, bson.M{"college_slug": t})
		}
		if len(orConds) >= 30 {
			break
		}
	}
	for _, n := range in.Names {
		if t := strings.TrimSpace(n); t != "" {
			rx := primitive.Regex{Pattern: regexp.QuoteMeta(t), Options: "i"}
			orConds = append(orConds, bson.M{"college_name": rx}, bson.M{"name": rx}, bson.M{"short_name": rx})
		}
		if len(orConds) >= 45 {
			break
		}
	}
	if len(orConds) == 0 {
		return getCollegeDetailsOutput{Found: false, Message: "No valid slugs or names provided."}, nil
	}
	filter := bson.M{
		"approval_status": "approved",
		"$or":             orConds,
	}
	cur, err := col.Find(ctx, filter, options.Find().SetLimit(20))
	if err != nil {
		return getCollegeDetailsOutput{}, err
	}
	defer cur.Close(ctx)

	var items []getCollegeDetailsOutput
	for cur.Next(ctx) {
		var doc bson.M
		if err := cur.Decode(&doc); err != nil {
			continue
		}
		items = append(items, buildCollegeDetailsItem(doc, in))
	}
	if len(items) == 0 {
		return getCollegeDetailsOutput{Found: false, Message: "No approved universities matched the provided slugs/names."}, nil
	}
	return getCollegeDetailsOutput{Found: true, Colleges: items}, nil
}

func buildCollegeDetailsItem(doc bson.M, in getCollegeDetailsInput) getCollegeDetailsOutput {

	secs := make(map[string]any)
	wanted := make(map[string]bool)
	for _, s := range in.Sections {
		wanted[strings.ToLower(strings.TrimSpace(s))] = true
	}
	wantAll := len(wanted) == 0 || wanted["overview"]
	if wantAll {
		secs["overview"] = firstNonNil(doc["about"], doc["overview"], doc["highlights"])
	}
	if wantAll || wanted["fees"] {
		secs["fees"] = firstNonNil(doc["fees"], doc["fees_by_year"], doc["tuition"])
	}
	if wantAll || wanted["placements"] {
		secs["placements"] = firstNonNil(doc["placements"], doc["gender_based_placement_last_3_years"])
	}
	if wantAll || wanted["programs"] || wanted["courses"] {
		progs := extractCollegeProgramsForLevel(doc, strings.ToUpper(strings.TrimSpace(in.ProgramLevel)))
		lim := clampLimit(in.Limit, 15, 40)
		if len(progs) > lim {
			progs = progs[:lim]
		}
		secs["programs"] = progs
	}
	if wantAll || wanted["admissions"] || wanted["eligibility"] {
		secs["admissions"] = firstNonNil(doc["admissions"], doc["admission_process"], doc["eligibility"])
	}
	if wantAll || wanted["scholarships"] {
		secs["scholarships"] = doc["scholarships"]
	}
	if wantAll || wanted["rankings"] {
		secs["rankings"] = doc["rankings"]
	}
	if wantAll || wanted["campus"] {
		secs["campus"] = firstNonNil(doc["campus"], doc["hostel_details"], doc["infrastructure"])
	}
	if wantAll || wanted["student_stats"] {
		secs["student_stats"] = firstNonNil(doc["student_statistics"], doc["studentstats"], doc["total_students"])
	}

	return getCollegeDetailsOutput{
		Found:        true,
		Name:         collegeDisplayName(doc),
		Slug:         collegeDisplaySlug(doc),
		Country:      strVal(doc["country"]),
		City:         strVal(doc["city"]),
		QSRank:       int(toFloat(doc["qs_rank_order"])),
		NationalRank: extractNationalRanking(doc),
		Sections:     secs,
	}
}

// --- Tool 4: query_qs_rankings ---

type queryQSRankingsInput struct {
	Year             int      `json:"year,omitempty" jsonschema:"description=QS ranking edition year (e.g. 2026 or 2027)"`
	Countries        []string `json:"countries,omitempty" jsonschema:"description=Include only these countries"`
	ExcludeCountries []string `json:"exclude_countries,omitempty" jsonschema:"description=Exclude these countries"`
	Cities           []string `json:"cities,omitempty" jsonschema:"description=Include only these cities"`
	Regions          []string `json:"regions,omitempty" jsonschema:"description=Include only these regions"`
	RankFrom         int      `json:"rank_from,omitempty" jsonschema:"description=Minimum rank (inclusive)"`
	RankTo           int      `json:"rank_to,omitempty" jsonschema:"description=Maximum rank (inclusive)"`
	NameQuery        string   `json:"name_query,omitempty" jsonschema:"description=Filter by university name"`
	Limit            int      `json:"limit,omitempty" jsonschema:"description=Max rows to return (default 10, max 25)"`
}

type qsRankingItem struct {
	RankDisplay string `json:"rank_display"`
	RankOrder   int    `json:"rank_order"`
	University  string `json:"university"`
	Country     string `json:"country"`
	City        string `json:"city,omitempty"`
	Region      string `json:"region,omitempty"`
	Year        int    `json:"year"`
}

type queryQSRankingsOutput struct {
	Year     int             `json:"year"`
	Returned int             `json:"returned"`
	Rankings []qsRankingItem `json:"rankings"`
}

func newQueryQSRankingsTool(state *reactTurnState) (tool.InvokableTool, error) {
	return utils.InferTool(
		"query_qs_rankings",
		"Query official QS World University Rankings by edition year, rank range, country inclusions/exclusions, city, region, or university name.",
		func(ctx context.Context, in queryQSRankingsInput) (queryQSRankingsOutput, error) {
			id, t0, err := state.beginTool("query_qs_rankings", "Searching QS rankings")
			if err != nil {
				return queryQSRankingsOutput{}, err
			}
			out, execErr := execQueryQSRankings(ctx, in)
			state.endTool(id, "query_qs_rankings", "Searching QS rankings", t0, execErr)
			if execErr == nil {
				state.setTopic("rankings")
				if len(out.Rankings) > 0 {
					rows := make([]map[string]string, 0, len(out.Rankings))
					for _, r := range out.Rankings {
						rows = append(rows, map[string]string{
							"rank":       r.RankDisplay,
							"university": r.University,
							"country":    r.Country,
							"city":       r.City,
						})
					}
					state.addBlock(WorkflowBlock{
						Type:    "table",
						Section: "rankings",
						Title:   fmt.Sprintf("QS World University Rankings %d", out.Year),
						Columns: []map[string]string{
							{"header": "Rank", "key": "rank"},
							{"header": "University", "key": "university"},
							{"header": "Country", "key": "country"},
							{"header": "City", "key": "city"},
						},
						Rows: rows,
					})
				}
			}
			return out, execErr
		},
	)
}

func execQueryQSRankings(ctx context.Context, in queryQSRankingsInput) (queryQSRankingsOutput, error) {
	if config.TruDB == nil {
		return queryQSRankingsOutput{}, fmt.Errorf("database not initialized")
	}
	col := config.TruDB.Collection("qs_rankings", options.Collection().SetReadPreference(readpref.PrimaryPreferred()))
	year := in.Year
	if year <= 0 {
		// Default to latest published edition year
		var latest bson.M
		if err := col.FindOne(ctx, bson.M{"published": bson.M{"$ne": false}}, options.FindOne().SetSort(bson.D{{Key: "ranking_year", Value: -1}})).Decode(&latest); err == nil {
			year = int(toFloat(latest["ranking_year"]))
		}
		if year <= 0 {
			year = 2026
		}
	}

	filter := bson.M{
		"ranking_year": year,
		"published":    bson.M{"$ne": false},
	}
	applyStringInNinFilter(filter, "country", in.Countries, in.ExcludeCountries)
	applyStringInNinFilter(filter, "city", in.Cities, nil)
	applyStringInNinFilter(filter, "region", in.Regions, nil)
	if in.RankFrom > 0 || in.RankTo > 0 {
		rng := bson.M{}
		if in.RankFrom > 0 {
			rng["$gte"] = in.RankFrom
		}
		if in.RankTo > 0 {
			rng["$lte"] = in.RankTo
		}
		filter["rank_order"] = rng
	}
	if q := strings.TrimSpace(in.NameQuery); q != "" {
		filter["institution_name"] = primitive.Regex{Pattern: regexp.QuoteMeta(q), Options: "i"}
	}

	limit := clampLimit(in.Limit, 10, 25)
	opts := options.Find().SetSort(bson.D{{Key: "rank_order", Value: 1}}).SetLimit(int64(limit))
	cur, err := col.Find(ctx, filter, opts)
	if err != nil {
		return queryQSRankingsOutput{}, err
	}
	defer cur.Close(ctx)

	var items []qsRankingItem
	for cur.Next(ctx) {
		var doc bson.M
		if err := cur.Decode(&doc); err != nil {
			continue
		}
		ro := int(toFloat(doc["rank_order"]))
		disp := strVal(doc["rank_display"])
		if disp == "" && ro > 0 {
			disp = fmt.Sprintf("#%d", ro)
		}
		items = append(items, qsRankingItem{
			RankDisplay: disp,
			RankOrder:   ro,
			University:  strVal(doc["institution_name"]),
			Country:     strVal(doc["country"]),
			City:        strVal(doc["city"]),
			Region:      strVal(doc["region"]),
			Year:        year,
		})
	}
	return queryQSRankingsOutput{Year: year, Returned: len(items), Rankings: items}, nil
}

// --- Tool 5: semantic_search_rag ---

type semanticSearchInput struct {
	Query            string   `json:"query" jsonschema:"required,description=Natural language semantic search query"`
	CollegeSlug      string   `json:"college_slug,omitempty" jsonschema:"description=Optional college slug to scope search"`
	Countries        []string `json:"countries,omitempty" jsonschema:"description=Optional country filter (first country used if provided)"`
	ExcludeCountries []string `json:"exclude_countries,omitempty" jsonschema:"description=Countries to exclude from vector search results"`
	Section          string   `json:"section,omitempty" jsonschema:"description=Optional section filter (overview, fees, placements, programs, scholarships, admissions)"`
	Limit            int      `json:"limit,omitempty" jsonschema:"description=Max passages to return (default 5, max 15)"`
}

type semanticSearchOutput struct {
	Returned int               `json:"returned"`
	Hits     []ragv2.SearchHit `json:"hits"`
}

func newSemanticSearchRAGTool(state *reactTurnState) (tool.InvokableTool, error) {
	return utils.InferTool(
		"semantic_search_rag",
		"Semantic vector search over approved university sections in Qdrant for open-ended, descriptive, or cross-topic questions.",
		func(ctx context.Context, in semanticSearchInput) (semanticSearchOutput, error) {
			id, t0, err := state.beginTool("semantic_search_rag", "Searching knowledge base")
			if err != nil {
				return semanticSearchOutput{}, err
			}
			country := ""
			if len(in.Countries) > 0 {
				country = strings.TrimSpace(in.Countries[0])
			}
			limit := uint64(clampLimit(in.Limit, 5, 15))
			hits, execErr := SearchQdrantApprovedWithOpts(ctx, ragv2.SearchFilterOpts{
				QueryText:        in.Query,
				Slug:             strings.TrimSpace(in.CollegeSlug),
				Country:          country,
				ExcludeCountries: in.ExcludeCountries,
				Section:          strings.TrimSpace(in.Section),
				Limit:            limit,
			})
			state.endTool(id, "semantic_search_rag", "Searching knowledge base", t0, execErr)
			if execErr != nil {
				return semanticSearchOutput{}, execErr
			}
			state.addRAGHits(hits)
			for i := range hits {
				hits[i].Text = cleanSearchSnippet(hits[i].Text)
			}
			return semanticSearchOutput{Returned: len(hits), Hits: hits}, nil
		},
	)
}

// --- Tool 6: evaluate_student_fit ---

type evaluateStudentFitInput struct {
	TargetLevel      string   `json:"target_level,omitempty" jsonschema:"description=Target degree level: UG, PG, or PhD"`
	Subject          string   `json:"subject,omitempty" jsonschema:"description=Target subject or field of study"`
	Countries        []string `json:"countries,omitempty" jsonschema:"description=Preferred destination countries"`
	ExcludeCountries []string `json:"exclude_countries,omitempty" jsonschema:"description=Countries to exclude"`
	Limit            int      `json:"limit,omitempty" jsonschema:"description=Max universities to evaluate (default 5, max 15)"`
}

type evaluateStudentFitOutput struct {
	AuthRequired  bool                   `json:"auth_required,omitempty"`
	MissingFields []string               `json:"missing_fields,omitempty"`
	Profile       *StudentAcademicProfile `json:"profile,omitempty"`
	Results       []EligibilityRow       `json:"results,omitempty"`
	Message       string                 `json:"message,omitempty"`
}

func newEvaluateStudentFitTool(state *reactTurnState) (tool.InvokableTool, error) {
	return utils.InferTool(
		"evaluate_student_fit",
		"Evaluate admission eligibility and best-fit universities for the currently signed-in student using their saved academic profile (GPA, IELTS, GRE).",
		func(ctx context.Context, in evaluateStudentFitInput) (evaluateStudentFitOutput, error) {
			id, t0, err := state.beginTool("evaluate_student_fit", "Evaluating student eligibility")
			if err != nil {
				return evaluateStudentFitOutput{}, err
			}
			state.markPersonalized()
			state.setTopic("recommendation")

			uid := strings.TrimSpace(state.req.UserID)
			if uid == "" {
				state.endTool(id, "evaluate_student_fit", "Evaluating student eligibility", t0, nil)
				return evaluateStudentFitOutput{
					AuthRequired: true,
					Message:      "Sign in to evaluate personalized admission fit using your saved GPA, IELTS, and GRE scores.",
				}, nil
			}
			prof, execErr := FetchStudentProfile(ctx, uid)
			if execErr != nil {
				state.endTool(id, "evaluate_student_fit", "Evaluating student eligibility", t0, execErr)
				return evaluateStudentFitOutput{}, execErr
			}
			var missing []string
			if prof.GPA == 0 {
				missing = append(missing, "GPA")
			}
			if prof.IELTSOverall == 0 {
				missing = append(missing, "IELTS")
			}
			if prof.ProfileIncomplete {
				state.endTool(id, "evaluate_student_fit", "Evaluating student eligibility", t0, nil)
				return evaluateStudentFitOutput{
					MissingFields: []string{"GPA", "IELTS", "GRE"},
					Profile:       &prof,
					Message:       "Your student profile does not have academic scores saved yet. Share your GPA, IELTS, or GRE score so I can check fit.",
				}, nil
			}

			countries := in.Countries
			if len(countries) == 0 && prof.PreferredCountry != "" {
				countries = []string{prof.PreferredCountry}
			}
			progOut, pErr := execSearchPrograms(ctx, searchProgramsInput{
				SubjectQuery:     in.Subject,
				Level:            in.TargetLevel,
				Countries:        countries,
				ExcludeCountries: in.ExcludeCountries,
				Limit:            clampLimit(in.Limit, 5, 15),
			})
			if pErr != nil {
				state.endTool(id, "evaluate_student_fit", "Evaluating student eligibility", t0, pErr)
				return evaluateStudentFitOutput{}, pErr
			}
			rows := make([]EligibilityRow, 0, len(progOut.Colleges))
			for _, c := range progOut.Colleges {
				rankStr := "-"
				if c.QSRank > 0 {
					rankStr = fmt.Sprintf("#%d", c.QSRank)
				}
				rows = append(rows, EligibilityRow{
					University: c.Name,
					Country:    c.Country,
					QSRank:     rankStr,
					Status:     "Verify Official Cutoffs",
					Note:       fmt.Sprintf("Matched %d %s program(s) in catalog; verify official entry criteria against your GPA %.2f / IELTS %.1f.", len(c.MatchedPrograms), strings.TrimSpace(in.TargetLevel), prof.GPA, prof.IELTSOverall),
				})
			}
			state.endTool(id, "evaluate_student_fit", "Evaluating student eligibility", t0, nil)
			return evaluateStudentFitOutput{
				MissingFields: missing,
				Profile:       &prof,
				Results:       rows,
			}, nil
		},
	)
}

func buildReActTools(state *reactTurnState) ([]tool.BaseTool, error) {
	t1, err := newSearchProgramsTool(state)
	if err != nil {
		return nil, err
	}
	t2, err := newSearchCollegesTool(state)
	if err != nil {
		return nil, err
	}
	t3, err := newGetCollegeDetailsTool(state)
	if err != nil {
		return nil, err
	}
	t4, err := newQueryQSRankingsTool(state)
	if err != nil {
		return nil, err
	}
	t5, err := newSemanticSearchRAGTool(state)
	if err != nil {
		return nil, err
	}
	t6, err := newEvaluateStudentFitTool(state)
	if err != nil {
		return nil, err
	}
	return []tool.BaseTool{t1, t2, t3, t4, t5, t6}, nil
}

// --- Shared BSON / query helpers ---

func clampLimit(val, def, max int) int {
	if val <= 0 {
		return def
	}
	if val > max {
		return max
	}
	return val
}

func buildApprovedCollegeMongoFilter(countries, excludeCountries, cities, regions []string, nameQuery string) bson.M {
	filter := bson.M{"approval_status": "approved"}
	applyStringInNinFilter(filter, "country", countries, excludeCountries)
	applyStringInNinFilter(filter, "city", cities, nil)
	applyStringInNinFilter(filter, "region", regions, nil)
	if q := strings.TrimSpace(nameQuery); q != "" {
		rx := primitive.Regex{Pattern: regexp.QuoteMeta(q), Options: "i"}
		filter["$or"] = []bson.M{{"college_name": rx}, {"name": rx}, {"short_name": rx}, {"slug": rx}}
	}
	return filter
}

func applyStringInNinFilter(filter bson.M, field string, includes, excludes []string) {
	cond := bson.M{}
	if len(includes) > 0 {
		patterns := make([]primitive.Regex, 0, len(includes))
		for _, v := range includes {
			if t := strings.TrimSpace(v); t != "" {
				patterns = append(patterns, primitive.Regex{Pattern: "^" + regexp.QuoteMeta(t) + "$", Options: "i"})
			}
		}
		if len(patterns) > 0 {
			cond["$in"] = patterns
		}
	}
	if len(excludes) > 0 {
		patterns := make([]primitive.Regex, 0, len(excludes))
		for _, v := range excludes {
			if t := strings.TrimSpace(v); t != "" {
				patterns = append(patterns, primitive.Regex{Pattern: "^" + regexp.QuoteMeta(t) + "$", Options: "i"})
			}
		}
		if len(patterns) > 0 {
			cond["$nin"] = patterns
		}
	}
	if len(cond) > 0 {
		filter[field] = cond
	}
}

var genericAcademicTokens = map[string]bool{
	"science": true, "sciences": true, "engineering": true, "technology": true,
	"management": true, "arts": true, "studies": true, "research": true,
	"applications": true, "system": true, "systems": true,
}

func tokenizeQuery(q string) []string {
	low := strings.ToLower(strings.TrimSpace(q))
	if low == "" {
		return nil
	}
	stop := map[string]bool{
		"in": true, "for": true, "of": true, "the": true, "and": true, "or": true,
		"course": true, "courses": true, "program": true, "programs": true, "degree": true,
		"masters": true, "master": true, "bachelor": true, "bachelors": true, "phd": true,
	}
	parts := strings.FieldsFunc(low, func(r rune) bool {
		return !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'))
	})
	seen := map[string]bool{}
	var out []string
	addTok := func(tok string) {
		if len(tok) >= 2 && !stop[tok] && !seen[tok] {
			seen[tok] = true
			out = append(out, tok)
		}
	}
	for _, p := range parts {
		switch p {
		case "cse", "cs":
			addTok("computer")
			addTok("cse")
		case "ai":
			addTok("artificial")
			addTok("intelligence")
			addTok("ai")
		case "ml":
			addTok("machine")
			addTok("learning")
		default:
			addTok(p)
		}
	}
	return out
}

func matchProgramTokens(name string, tokens []string) int {
	if name == "" || len(tokens) == 0 {
		return 0
	}
	low := strings.ToLower(name)
	var specificTokens []string
	for _, tok := range tokens {
		if !genericAcademicTokens[tok] {
			specificTokens = append(specificTokens, tok)
		}
	}
	specificHits := 0
	genericHits := 0
	for _, tok := range tokens {
		if strings.Contains(low, tok) {
			if genericAcademicTokens[tok] {
				genericHits++
			} else {
				specificHits++
			}
		}
	}
	// If the query has specific subject tokens (e.g. "computer", "cse", "data"),
	// never match unrelated degrees solely on generic words like "science".
	if len(specificTokens) > 0 && specificHits == 0 {
		return 0
	}
	totalHits := specificHits + genericHits
	if totalHits == 0 {
		return 0
	}
	if totalHits == len(tokens) {
		return 200 + specificHits*20 + genericHits
	}
	return specificHits*30 + genericHits*5
}

func extractNationalRanking(doc bson.M) string {
	rk := toBSONMap(doc["rankings"])
	if rk == nil {
		return ""
	}
	if nr := strVal(rk["national_rank"]); nr != "" && !strings.EqualFold(nr, "null") {
		return nr
	}
	if nirf := strVal(rk["nirf_rank"]); nirf != "" && !strings.EqualFold(nirf, "null") {
		return "NIRF #" + strings.TrimPrefix(nirf, "#")
	}
	if deptList := toSliceOfAny(rk["department_rankings"]); len(deptList) > 0 {
		best := ""
		for _, item := range deptList {
			m := toBSONMap(item)
			if m == nil {
				continue
			}
			body := strVal(m["ranking_body"])
			dept := strVal(m["department"])
			rank := strVal(m["rank"])
			year := strVal(m["year"])
			if rank == "" {
				continue
			}
			cand := strings.TrimSpace(fmt.Sprintf("%s %s %s #%s", body, year, dept, strings.TrimPrefix(rank, "#")))
			lowDept := strings.ToLower(dept)
			if strings.Contains(lowDept, "engineering") || strings.Contains(lowDept, "computer") || strings.Contains(lowDept, "overall") {
				return cand
			}
			if best == "" {
				best = cand
			}
		}
		if best != "" {
			return best
		}
	}
	if asia := strVal(rk["qs_asia_rank"]); asia != "" && !strings.EqualFold(asia, "null") {
		return "QS Asia #" + strings.TrimPrefix(asia, "#")
	}
	if sr := strVal(rk["state_rank"]); sr != "" && !strings.EqualFold(sr, "null") {
		return "State #" + strings.TrimPrefix(sr, "#")
	}
	return ""
}

func formatDisplayRank(qsRank int, nationalRank string) string {
	if qsRank > 0 {
		if nationalRank != "" {
			return fmt.Sprintf("QS #%d | %s", qsRank, nationalRank)
		}
		return fmt.Sprintf("QS #%d", qsRank)
	}
	if nationalRank != "" {
		return nationalRank
	}
	return "-"
}

func extractCollegeProgramsForLevel(doc bson.M, level string) []matchedProgramItem {
	var fields []struct {
		key   string
		level string
	}
	switch level {
	case "UG":
		fields = []struct{ key, level string }{{"ug_programs", "UG"}}
	case "PG":
		fields = []struct{ key, level string }{{"pg_programs", "PG"}}
	case "PHD":
		fields = []struct{ key, level string }{{"phd_programs", "PhD"}}
	default:
		fields = []struct{ key, level string }{
			{"ug_programs", "UG"}, {"pg_programs", "PG"}, {"phd_programs", "PhD"}, {"programs", ""}, {"courses", ""},
		}
	}
	var out []matchedProgramItem
	for _, f := range fields {
		raw := doc[f.key]
		if raw == nil {
			continue
		}
		for _, item := range toSliceOfAny(raw) {
			switch v := item.(type) {
			case string:
				if t := strings.TrimSpace(v); t != "" {
					out = append(out, matchedProgramItem{Name: t, Level: f.level})
				}
			default:
				if m := toBSONMap(v); m != nil {
					name := strVal(firstNonNil(m["name"], m["program_name"], m["course_name"], m["title"]))
					if name == "" {
						continue
					}
					out = append(out, matchedProgramItem{
						Name:     name,
						Level:    f.level,
						Fee:      strVal(firstNonNil(m["fee"], m["tuition_fee"], m["fees"])),
						Duration: strVal(firstNonNil(m["duration"], m["length"])),
						Link:     strVal(firstNonNil(m["link"], m["url"], m["program_url"])),
					})
				}
			}
		}
	}
	return out
}

func extractPlacementRate(doc bson.M) float64 {
	m := toBSONMap(doc["placements"])
	if m == nil {
		return 0
	}
	return toFloat(firstNonNil(m["placement_rate"], m["rate"], m["percentage"]))
}

func collegeDisplayName(doc bson.M) string {
	return strVal(firstNonNil(doc["college_name"], doc["name"], doc["short_name"], doc["slug"]))
}

func collegeDisplaySlug(doc bson.M) string {
	return strVal(firstNonNil(doc["slug"], doc["college_slug"]))
}

func firstNonNil(vals ...any) any {
	for _, v := range vals {
		if v != nil {
			return v
		}
	}
	return nil
}

func strVal(v any) string {
	if v == nil {
		return ""
	}
	s, ok := v.(string)
	if ok {
		return strings.TrimSpace(s)
	}
	return strings.TrimSpace(fmt.Sprint(v))
}

func toSliceOfAny(v any) []any {
	switch s := v.(type) {
	case []any:
		return s
	case primitive.A:
		return []any(s)
	default:
		return nil
	}
}
