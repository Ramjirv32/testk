package studentsvc

import (
	"context"
	"fmt"
	"hash/fnv"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"gobackend/config"
	"gobackend/models"
	"gobackend/services/rag"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// RecommendSurvey runs the AI tier for a survey:
//
//	Mongo (country + discipline hard filters) -> candidate ids
//	Qdrant (vector search inside those ids)
//	LLM (re-order + one-line reasons)
//
// Every step degrades to the deterministic rule engine, so a failure costs
// ordering quality, never correctness.
// ---------------------------------------------------------------------------
// Result cache: an AI recommendation costs one embedding plus one model call
// (~10s). The same profile within the TTL returns the same answer without
// paying twice. Keyed per user so one student never sees another's result.
// ---------------------------------------------------------------------------

type recCacheEntry struct {
	result  *ShortlistResult
	stored  *models.StoredRecommendation
	expires time.Time
}

var (
	recCacheMu sync.Mutex
	recCache   = map[string]recCacheEntry{}
)

const recCacheTTL = 10 * time.Minute

func recommendCacheKey(survey *models.StudentSurvey, candidateIDs []string) string {
	parts := []string{
		survey.UserID,
		strings.ToLower(resolveCountryName(context.Background(), survey.CountryID)),
		strings.Join(surveyDisciplineIDs(survey), ","),
		survey.IntakeTargeting,
		strings.Join(survey.Priorities, ","),
		budgetFromAnswers(survey.Answers),
	}
	if survey.Academic != nil {
		parts = append(parts, survey.Academic.Level, formatGPA(survey.Academic))
	}
	if survey.Scores != nil && survey.Scores.IELTS != nil {
		parts = append(parts, fmt.Sprintf("ielts:%.1f", survey.Scores.IELTS.Overall))
	}
	if survey.Scores != nil && survey.Scores.TOEFL != nil {
		parts = append(parts, fmt.Sprintf("toefl:%d:%v:%d", survey.Scores.TOEFL.Overall, survey.Scores.TOEFL.Complete, survey.Scores.TOEFL.Objective))
	}
	if survey.Scores != nil && survey.Scores.GRE != nil {
		parts = append(parts, fmt.Sprintf("gre:%d", survey.Scores.GRE.Overall))
	}
	ids := append([]string(nil), candidateIDs...)
	sort.Strings(ids)
	parts = append(parts, strings.Join(ids, ","))

	h := fnv.New64a()
	_, _ = h.Write([]byte(strings.Join(parts, "|")))
	return fmt.Sprintf("%x", h.Sum64())
}

func cacheGet(key string) (*ShortlistResult, *models.StoredRecommendation, bool) {
	recCacheMu.Lock()
	defer recCacheMu.Unlock()
	entry, ok := recCache[key]
	if !ok || time.Now().After(entry.expires) {
		delete(recCache, key)
		return nil, nil, false
	}
	return entry.result, entry.stored, true
}

func cachePut(key string, result *ShortlistResult, stored *models.StoredRecommendation) {
	recCacheMu.Lock()
	defer recCacheMu.Unlock()
	if len(recCache) > 500 {
		recCache = map[string]recCacheEntry{}
	}
	recCache[key] = recCacheEntry{result: result, stored: stored, expires: time.Now().Add(recCacheTTL)}
}

// RecommendSurvey runs the AI tier for a survey:
//
//	Mongo (country + discipline hard filters) -> candidate ids
//	Qdrant (vector search inside those ids)
//	LLM (re-order + one-line reasons)
//
// Every step degrades to the deterministic rule engine, so a failure costs
// ordering quality, never correctness.
func RecommendSurvey(survey *models.StudentSurvey) (*ShortlistResult, *models.StoredRecommendation, error) {
	rules, err := ShortlistForSurvey(survey)
	if err != nil {
		return nil, nil, err
	}
	if rules == nil {
		return nil, nil, nil
	}
	rules.Tier = "rules"
	started := time.Now()

	settings := rag.LoadSettings()
	if !settings.Enabled() {
		rules.Note = "AI ranking is not configured right now, so these are rule-based matches."
		return rules, nil, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// Never query a partial vector index. While the 3,800-college rebuild is
	// running, the deterministic rules engine uses the Mongo catalog instead.
	if !rag.CoverageOK(ctx, settings) {
		rules.Note = "AI ranking is rebuilding its university index right now, so these are rule-based matches ordered by QS ranking."
		return rules, nil, nil
	}

	disciplineIDs := surveyDisciplineIDs(survey)
	_, disciplineNames := disciplineKeywordsFor(ctx, disciplineIDs)
	country := resolveCountryName(ctx, survey.CountryID)

	level := ""
	if survey.Academic != nil {
		level = survey.Academic.Level
	}
	candidates, countryNote, err := surveyCandidates(ctx, country, disciplineIDs, level)
	if err != nil {
		rules.Note = "AI ranking had no candidates to work with, so these are rule-based matches."
		return rules, nil, nil
	}

	// The chosen country is a hard wall: if the student picked Australia, the
	// AI may only re-order Australian colleges. "All countries" arrives here as
	// an empty country and therefore skips the filter entirely. Widening beyond
	// the country was the bug that showed universities from other countries in
	// an Australia-only survey.
	if len(candidates) == 0 {
		rules.Note = joinNotes(countryNote, "AI ranking had no candidates to work with, so these are rule-based matches.")
		recordRun(survey, "rules", 0, 0, "", time.Since(started), rules.Note)
		return rules, nil, nil
	}

	candidateIDs := make([]string, 0, len(candidates))
	for _, c := range candidates {
		candidateIDs = append(candidateIDs, idString(c.doc["_id"]))
	}
	cacheKey := recommendCacheKey(survey, candidateIDs)
	if cachedResult, cachedStored, ok := cacheGet(cacheKey); ok {
		recordRun(survey, cachedResult.Tier+"+cache", len(candidates), len(cachedResult.Universities), "", time.Since(started), cachedResult.Note)
		return cachedResult, cachedStored, nil
	}

	// A ranking band, when chosen, restricts the pool the AI may pick from.
	band := normalizeRankFilter(survey.RankFilter)
	if band == nil {
		band = rankFilterFromAnswers(survey.Answers)
	}
	if band != nil && band.Mode == "ai" {
		band = nil
	}
	bandNote := ""
	if band != nil {
		qsIndex := qsRankIndex(ctx)
		for i := range candidates {
			candidates[i].world = worldRankOf(candidates[i].doc, qsIndex)
		}
		if kept, applied := selectByRank(candidates, band); applied != nil && len(kept) > 0 {
			candidates = kept
		} else {
			bandNote = fmt.Sprintf("No college in our catalogue is ranked %s, so the AI pool includes colleges outside that band.", band.Label())
		}
	}

	// The LLM may reorder candidates, but it must not promote a university
	// whose published requirement the student does not meet. Build the
	// eligible/unknown pool deterministically before the model sees it.
	filtered, scoreNote := candidatesForAI(candidates, survey.Scores)
	candidates = filtered

	ids := make([]string, 0, len(candidates))
	for _, c := range candidates {
		if id := idString(c.doc["_id"]); id != "" {
			ids = append(ids, id)
		}
	}

	profile := rag.Profile{
		Country:     country,
		Disciplines: disciplineNames,
		Intake:      survey.IntakeTargeting,
		Priorities:  survey.Priorities,
		Budget:      budgetFromAnswers(survey.Answers),
	}
	if survey.Academic != nil {
		profile.Level = LevelLabel(survey.Academic.Level)
		profile.GPA = formatGPA(survey.Academic)
	}
	if survey.RankFilter != nil && survey.RankFilter.Mode != "ai" {
		profile.RankLabel = survey.RankFilter.Label()
	}
	if survey.Scores != nil && survey.Scores.IELTS != nil {
		profile.IELTSScore = survey.Scores.IELTS.Overall
	}
	if survey.Scores != nil && survey.Scores.GRE != nil {
		profile.GREScore = survey.Scores.GRE.Overall
	}

	result, err := rag.Recommend(ctx, settings, rag.BuildQuery(profile), ids, rerankCandidates())
	if err != nil || len(result.Hits) == 0 {
		rules.Note = joinNotes(countryNote, "AI ranking is unavailable, so these are rule-based matches ordered by ranking.")
		recordRun(survey, "rules", len(candidates), len(rules.Universities), settings.LLMModel, time.Since(started), rules.Note)
		return rules, nil, nil
	}

	byID := make(map[string]shortlistCandidate, len(candidates))
	for _, c := range candidates {
		byID[idString(c.doc["_id"])] = c
	}

	ordered := make([]shortlistCandidate, 0, len(result.Hits))
	reasons := map[string]string{}
	for _, hit := range result.Hits {
		c, ok := byID[hit.CollegeID]
		if !ok {
			continue
		}
		ordered = append(ordered, c)
		if strings.TrimSpace(hit.Reason) != "" {
			reasons[hit.CollegeID] = hit.Reason
		}
	}
	if len(ordered) == 0 {
		rules.Note = "AI ranking returned no usable colleges, so these are rule-based matches."
		recordRun(survey, "rules", len(candidates), len(rules.Universities), settings.LLMModel, time.Since(started), rules.Note)
		return rules, nil, nil
	}

	// Keep the model's order within an eligibility band, but never let a
	// below-requirement college outrank a qualifying one.
	fitByID := make(map[string]string, len(candidates))
	for _, c := range candidates {
		f, _ := scoreFitFor(c.doc, survey.Scores)
		fitByID[idString(c.doc["_id"])] = f
	}
	sort.SliceStable(ordered, func(i, j int) bool {
		a, b := ordered[i], ordered[j]
		aFit := displayFitRank(fitByID[idString(a.doc["_id"])])
		bFit := displayFitRank(fitByID[idString(b.doc["_id"])])
		if aFit != bFit {
			return aFit < bFit
		}
		// The LLM may explain, but QS rank still decides within the same
		// eligibility band: #33 must not outrank #22 just because the model
		// liked its programme list.
		aRank, bRank := effectiveRank(a), effectiveRank(b)
		if aRank != bRank {
			return aRank < bRank
		}
		return false
	})

	shortlistLimit := 5
	if len(ordered) < shortlistLimit {
		shortlistLimit = len(ordered)
	}
	topLimit := 10
	if len(ordered) < topLimit {
		topLimit = len(ordered)
	}

	out := buildShortlistRows(ctx, ordered, survey, reasons)
	res := &ShortlistResult{
		Universities: out.rows[:shortlistLimit],
		Chart:        out.chart,
		RankNote:     countryNote,
		RankApplied:  "",
		Tier:         result.Tier,
		Note:         joinNotes(countryNote, bandNote, result.Note, scoreNote),
		TopColleges:  out.rows[:topLimit],
	}
	if len(ordered) > 0 {
		attachHighlights(ctx, res, ordered[0].doc)
	}

	stored := &models.StoredRecommendation{
		Tier:          result.Tier,
		CollegeIDs:    idsOf(out.rows[:shortlistLimit]),
		TopCollegeIDs: idsOf(out.rows[:topLimit]),
		Reasons:       reasons,
		Note:          res.Note,
		Model:         settings.LLMModel,
		CreatedAt:     time.Now().UTC(),
	}
	cachePut(cacheKey, res, stored)
	recordRun(survey, result.Tier, len(candidates), len(res.Universities), settings.LLMModel, time.Since(started), res.Note)
	return res, stored, nil
}

// candidatesForAI removes colleges whose published English requirement the
// student does not meet. Unknown requirements are kept: the catalogue does not
// cover every programme, and "unknown" must never become "ineligible".
func candidatesForAI(candidates []shortlistCandidate, scores *models.TestScores) ([]shortlistCandidate, string) {
	if scores == nil || !scores.Usable() || len(candidates) == 0 {
		return candidates, ""
	}
	kept := make([]shortlistCandidate, 0, len(candidates))
	for _, c := range candidates {
		fit, _ := scoreFitFor(c.doc, scores)
		if fit != "below" {
			kept = append(kept, c)
		}
	}
	if len(kept) == 0 {
		return candidates, "None of the matching universities publishes an English requirement you currently meet; these are the closest matches."
	}
	if len(kept) < len(candidates) {
		return kept, "Universities whose published English requirement you do not meet are not included in this AI shortlist."
	}
	return candidates, ""
}

// RecommendationRun is one audit row: who asked, which tier answered, how long
// it took and what came back.
type RecommendationRun struct {
	ID         string    `json:"id" bson:"_id"`
	UserID     string    `json:"user_id" bson:"user_id"`
	SurveyID   string    `json:"survey_id,omitempty" bson:"survey_id,omitempty"`
	Tier       string    `json:"tier" bson:"tier"`
	Candidates int       `json:"candidates" bson:"candidates"`
	Shortlist  int       `json:"shortlist" bson:"shortlist"`
	Model      string    `json:"model,omitempty" bson:"model,omitempty"`
	TookMS     int64     `json:"took_ms" bson:"took_ms"`
	Note       string    `json:"note,omitempty" bson:"note,omitempty"`
	CreatedAt  time.Time `json:"created_at" bson:"created_at"`
}

// recordRun never fails the recommendation; the audit is best-effort.
func recordRun(survey *models.StudentSurvey, tier string, candidates, shortlist int, model string, took time.Duration, note string) {
	if survey == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, _ = config.TruDB.Collection("recommendation_runs").InsertOne(ctx, RecommendationRun{
		ID:         newID(),
		UserID:     survey.UserID,
		SurveyID:   survey.ID,
		Tier:       tier,
		Candidates: candidates,
		Shortlist:  shortlist,
		Model:      model,
		TookMS:     took.Milliseconds(),
		Note:       truncateText(note, 300),
		CreatedAt:  time.Now().UTC(),
	})
}

// RecentRecommendationRuns powers the admin audit view.
func RecentRecommendationRuns(limit int64) ([]RecommendationRun, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	cur, err := config.TruDB.Collection("recommendation_runs").Find(ctx, bson.M{},
		options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}}).SetLimit(limit))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)

	out := make([]RecommendationRun, 0, limit)
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// shortlistRows bundles the built rows with the chart metrics.
type shortlistRows struct {
	rows  []models.ShortlistUniversity
	chart *models.DashboardChart
}

func buildShortlistRows(ctx context.Context, ordered []shortlistCandidate, survey *models.StudentSurvey, reasons map[string]string) shortlistRows {
	qsIndex := qsRankIndex(ctx)
	attendanceIDs := make([]string, 0, len(ordered))
	for _, c := range ordered {
		if id := idString(c.doc["_id"]); id != "" {
			attendanceIDs = append(attendanceIDs, id)
		}
	}
	mappedAttendance := attendanceNamesForCollegeIDs(ctx, attendanceIDs)

	rows := make([]models.ShortlistUniversity, 0, len(ordered))
	for _, c := range ordered {
		row := shortlistRow(c.doc, qsIndex, qsRankYearNow())
		if names := mappedAttendance[row.ID]; len(names) > 0 {
			row.Attendances = names
		}
		row.ScoreFit, row.ScoreNote = scoreFitFor(c.doc, survey.Scores)
		if survey.Academic != nil {
			row.LevelNote = levelNote(c.doc, survey.Academic.Level)
		}
		row.Reason = reasons[row.ID]
		rows = append(rows, row)
	}

	var chart *models.DashboardChart
	best := 0
	for _, c := range ordered {
		candidateChart := chartFor(c.doc)
		if candidateChart == nil {
			continue
		}
		filled := 0
		for _, v := range candidateChart.Data {
			if v > 0 {
				filled++
			}
		}
		if filled > best {
			best = filled
			chart = candidateChart
		}
	}
	return shortlistRows{rows: rows, chart: chart}
}

func idsOf(rows []models.ShortlistUniversity) []string {
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		if r.ID != "" {
			out = append(out, r.ID)
		}
	}
	return out
}

// shortlistFromStored rebuilds the shortlist a saved AI recommendation produced.
func shortlistFromStored(survey *models.StudentSurvey) (*ShortlistResult, error) {
	rec := survey.Recommendation
	ids := rec.CollegeIDs
	if len(ids) == 0 {
		return nil, fmt.Errorf("empty recommendation")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	// Stored ids are hex strings; college_details uses ObjectIDs.
	lookups := make([]interface{}, 0, len(ids))
	for _, id := range ids {
		if oid, err := primitive.ObjectIDFromHex(id); err == nil {
			lookups = append(lookups, oid)
		} else {
			lookups = append(lookups, id)
		}
	}
	filter := bson.M{"_id": bson.M{"$in": lookups}}
	// Older AI surveys were stored before the country became a hard filter, so
	// their recommendation can name colleges from other countries. Filtering
	// here repairs those rows too; an empty result falls back to the country-
	// aware rule engine.
	if country := resolveCountryName(ctx, survey.CountryID); country != "" {
		filter = bson.M{"$and": []bson.M{{"_id": bson.M{"$in": lookups}}, countryFilter(country)}}
	}
	docs, err := fetchCandidates(ctx, filter, int64(len(ids)))
	if err != nil {
		return nil, err
	}
	byID := make(map[string]shortlistCandidate, len(docs))
	for _, c := range docs {
		byID[idString(c.doc["_id"])] = c
	}

	order := append([]string{}, ids...)
	for _, id := range rec.TopCollegeIDs {
		order = append(order, id)
	}
	seen := map[string]bool{}
	ordered := make([]shortlistCandidate, 0, len(order))
	for _, id := range order {
		if seen[id] {
			continue
		}
		c, ok := byID[id]
		if !ok {
			continue
		}
		seen[id] = true
		ordered = append(ordered, c)
	}
	if len(ordered) == 0 {
		return nil, fmt.Errorf("stored recommendation references missing colleges")
	}

	built := buildShortlistRows(ctx, ordered, survey, rec.Reasons)
	limit := len(ids)
	if limit > len(built.rows) {
		limit = len(built.rows)
	}
	topLimit := len(rec.TopCollegeIDs)
	if topLimit == 0 || topLimit > len(built.rows) {
		topLimit = len(built.rows)
	}

	res := &ShortlistResult{
		Universities: built.rows[:limit],
		Chart:        built.chart,
		RankNote:     rec.Note,
		Tier:         rec.Tier,
		Note:         rec.Note,
		TopColleges:  built.rows[:topLimit],
	}
	glances := buildGlances(ctx, candidateDocs(ordered[:limit]), built.rows[:limit])
	if len(glances) > 0 {
		res.Glances = glances
		if glances[0].Chart != nil {
			res.Chart = glances[0].Chart
		}
		res.Highlights = glances[0].Highlights
		res.HighlightsFor = glances[0].CollegeName
	} else if len(ordered) > 0 {
		attachHighlights(ctx, res, ordered[0].doc)
	}
	return res, nil
}

// mergeCandidates unions two candidate lists, keeping the first occurrence of
// each college and capping the total handed to the model.
func mergeCandidates(primary, extra []shortlistCandidate, cap int) []shortlistCandidate {
	seen := make(map[string]bool, len(primary)+len(extra))
	out := make([]shortlistCandidate, 0, len(primary)+len(extra))
	add := func(list []shortlistCandidate) {
		for _, c := range list {
			if cap > 0 && len(out) >= cap {
				return
			}
			id := idString(c.doc["_id"])
			if id == "" || seen[id] {
				continue
			}
			seen[id] = true
			out = append(out, c)
		}
	}
	add(primary)
	add(extra)
	return out
}

// SaveRecommendation persists what the AI tier produced so history renders the
// same shortlist without another model call.
func SaveRecommendation(surveyID, userID string, rec *models.StoredRecommendation) error {
	if surveyID == "" || rec == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err := config.StudentSurveysCollection.UpdateOne(ctx,
		bson.M{"_id": surveyID, "user_id": userID},
		bson.M{"$set": bson.M{"recommendation": rec}})
	return err
}

func truncateText(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// rerankCandidates controls how many colleges the model sees. More context
// costs tokens and latency; 20 is the default, 40 the ceiling.
func rerankCandidates() int {
	raw := strings.TrimSpace(os.Getenv("RAG_RERANK_CANDIDATES"))
	if raw == "" {
		return 20
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 5 {
		return 20
	}
	if n > 40 {
		return 40
	}
	return n
}

// formatGPA renders the academic score for the model prompt ("7.8/10").
func formatGPA(a *models.AcademicBackground) string {
	if a == nil || a.GPAScore <= 0 || a.GPAScale <= 0 {
		return ""
	}
	return fmt.Sprintf("%.2f/%g", a.GPAScore, a.GPAScale)
}

// budgetFromAnswers pulls the free-text budget answer, if the student gave one.
func budgetFromAnswers(answers map[string]map[string]string) string {
	for _, block := range answers {
		for question, value := range block {
			if strings.Contains(strings.ToLower(question), "budget") && strings.TrimSpace(value) != "" {
				return strings.TrimSpace(value)
			}
		}
	}
	return ""
}

func joinNotes(parts ...string) string {
	kept := make([]string, 0, len(parts))
	for _, p := range parts {
		if strings.TrimSpace(p) != "" {
			kept = append(kept, strings.TrimSpace(p))
		}
	}
	return strings.Join(kept, " ")
}
