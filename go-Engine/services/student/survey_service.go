package studentsvc

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"gobackend/config"
	"gobackend/models"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var (
	ErrCountryRequired    = errors.New("please select a country")
	ErrDisciplineRequired = errors.New("please select a course or discipline")
	ErrIntakeRequired     = errors.New("please select the intake you are targeting")
	ErrNoPriorities       = errors.New("please select at least one priority")
	ErrSurveyLimit        = errors.New("you have used every Find Your Fit survey included in your plan")
)

// SurveyAllowance reports the Find Your Fit quota for a student.
// limit == 0 means there is no plan on record and the survey is not capped
// (legacy accounts). triesLeft == -1 means unlimited.
func SurveyAllowance(userID string) (limit, used, triesLeft int) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	used64, err := config.StudentSurveysCollection.CountDocuments(ctx, bson.M{"user_id": userID})
	if err == nil {
		used = int(used64)
	}

	// Only an ACTIVE subscription grants its quota. Cancelled/expired/refunded
	// subscriptions must not keep paying-plan limits — that would let a refunded
	// student keep using the plan they were refunded for.
	var sub models.UserSubscription
	err = config.UserSubscriptionsCollection.FindOne(ctx,
		bson.M{"user_id": userID, "status": "active"},
		options.FindOne().SetSort(bson.D{{Key: "created_at", Value: -1}})).Decode(&sub)
	if err != nil {
		// No active plan: fall back to the free plan's allowance when one exists.
		var free models.SubscriptionDetail
		if freeErr := config.SubscriptionDetailsCollection.FindOne(ctx,
			bson.M{"plan_amount": 0, "plan_status": "active"}).Decode(&free); freeErr == nil && free.FindYourFitLimit > 0 {
			left := free.FindYourFitLimit - used
			if left < 0 {
				left = 0
			}
			return free.FindYourFitLimit, used, left
		}
		return 0, used, -1
	}

	var plan models.SubscriptionDetail
	if err := config.SubscriptionDetailsCollection.FindOne(ctx, bson.M{"_id": sub.SubscriptionID}).Decode(&plan); err != nil {
		return 0, used, -1
	}
	if plan.FindYourFitLimit <= 0 {
		return 0, used, -1
	}

	left := plan.FindYourFitLimit - used
	if left < 0 {
		left = 0
	}
	return plan.FindYourFitLimit, used, left
}

// SubmitSurvey stores one Find Your Fit submission.
func SubmitSurvey(userID string, req models.SurveySubmitRequest) (*models.StudentSurvey, error) {
	req.CountryID = strings.TrimSpace(req.CountryID)
	req.IntakeTargeting = strings.TrimSpace(req.IntakeTargeting)

	// Multi-select: merge the legacy single value with the new list; the first
	// entry stays in discipline_id so older readers keep working.
	req.DisciplineIDs = normalizeDisciplineIDs(req.DisciplineID, req.DisciplineIDs)
	req.DisciplineID = ""
	if len(req.DisciplineIDs) > 0 {
		req.DisciplineID = req.DisciplineIDs[0]
	}
	if req.CountryID == "" {
		return nil, ErrCountryRequired
	}
	if len(req.DisciplineIDs) == 0 {
		return nil, ErrDisciplineRequired
	}
	if req.IntakeTargeting == "" {
		return nil, ErrIntakeRequired
	}
	if len(req.Priorities) == 0 {
		return nil, ErrNoPriorities
	}

	req.Academic = NormalizeAcademic(req.Academic)

	// The wizard has always asked for a ranking band ("Top 500") but the answer
	// was only ever stored as free text. Promote it to a first-class filter.
	rankFilter := normalizeRankFilter(req.RankFilter)
	if rankFilter == nil {
		rankFilter = rankFilterFromAnswers(req.Answers)
	}
	// Serialize the quota check + insert per user: without this, two parallel
	// submissions both pass the allowance check and overdraw the plan. (The
	// backend runs as a single instance; a Mongo counter would be needed for
	// multi-instance correctness.)
	unlock := lockUser(userID)
	defer unlock()

	if limit, _, left := SurveyAllowance(userID); limit > 0 && left <= 0 {
		return nil, ErrSurveyLimit
	}

	answers := req.Answers
	if answers == nil {
		answers = map[string]map[string]string{}
	}

	// Snapshot the scores that were on screen when the survey was submitted, so
	// a later retake does not rewrite history. Server-side lookup only — the
	// client never sends scores. A failed lookup must be visible, never a
	// silent "no scores" submission.
	var scoreSnapshot *models.TestScores
	scoresError := ""
	if !req.SkipScores {
		snapshot, err := scoresForUser(userID)
		if err != nil {
			scoresError = "We could not check your test scores when this survey was submitted. Your matches do not include them."
		} else {
			scoreSnapshot = snapshot
		}
	}

	survey := &models.StudentSurvey{
		ID:              newID(),
		UserID:          userID,
		CountryID:       req.CountryID,
		DisciplineID:    req.DisciplineID,
		DisciplineIDs:   req.DisciplineIDs,
		IntakeTargeting: req.IntakeTargeting,
		RankFilter:      rankFilter,
		Scores:          scoreSnapshot,
		ScoresError:     scoresError,
		Academic:        req.Academic,
		Priorities:      req.Priorities,
		Answers:         answers,
		CreatedAt:       time.Now().UTC(),
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if _, err := config.StudentSurveysCollection.InsertOne(ctx, survey); err != nil {
		return nil, err
	}
	// Remember the academic block across surveys so it only has to be entered
	// once. Best-effort: a profile write must never lose a submitted survey.
	if survey.Academic != nil {
		_ = SaveAcademic(userID, survey.Academic)
	}
	return survey, nil
}

func CountSurveys(userID string) (int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return config.StudentSurveysCollection.CountDocuments(ctx, bson.M{"user_id": userID})
}

// LatestSurvey returns the newest submission in dashboard shape.
func LatestSurvey(userID string) (*models.SurveyView, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	var survey models.StudentSurvey
	err := config.StudentSurveysCollection.FindOne(ctx, bson.M{"user_id": userID},
		options.FindOne().SetSort(bson.D{{Key: "created_at", Value: -1}})).Decode(&survey)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, nil
		}
		return nil, err
	}

	return surveyViewFrom(ctx, &survey), nil
}

// surveyViewFrom is the single place a stored survey becomes the shape the
// dashboard and the detail page both render (country name, discipline names,
// resolved rank filter).
func surveyViewFrom(ctx context.Context, survey *models.StudentSurvey) *models.SurveyView {
	view := &models.SurveyView{
		ID:              survey.ID,
		CountryID:       survey.CountryID,
		DisciplineID:    survey.DisciplineID,
		DisciplineIDs:   surveyDisciplineIDs(survey),
		IntakeTargeting: survey.IntakeTargeting,
		RankFilter:      survey.RankFilter,
		Scores:          survey.Scores,
		ScoresError:     survey.ScoresError,
		Academic:        survey.Academic,
		Recommendation:  survey.Recommendation,
		Priorities:      survey.Priorities,
		Answers:         survey.Answers,
		Country:         countryRef(survey.CountryID),
		CreatedAt:       survey.CreatedAt,
	}
	if view.RankFilter == nil {
		// Older rows only stored the answer text.
		view.RankFilter = rankFilterFromAnswers(survey.Answers)
	}

	for _, id := range view.DisciplineIDs {
		name, _ := disciplineKeywords(ctx, id)
		if strings.TrimSpace(name) == "" {
			name = id
		}
		ref := models.NameRef{ID: id, Name: name}
		view.Disciplines = append(view.Disciplines, ref)
		if view.Discipline == nil {
			view.Discipline = &models.NameRef{ID: id, Name: name}
		}
	}
	return view
}

type shortlistCandidate struct {
	doc      map[string]interface{}
	name     string
	world    int
	national int
	matches  int
	fit      string
}

// score keeps world rankings ahead of country-only rankings so a "#19 QS" and
// a "national #10" are never compared as if they were the same scale. Each
// extra selected discipline the college serves is worth a small boost (25
// places) — enough to break ties, never enough to hide a much better ranking.
func effectiveRank(c shortlistCandidate) int {
	if c.world > 0 {
		return c.world
	}
	if c.national > 0 {
		return 5000 + c.national
	}
	return 5000
}

func (c shortlistCandidate) score() int {
	base := 5000
	switch {
	case c.world > 0:
		base = c.world
	case c.national > 0:
		base = 1000 + c.national
	}
	if c.matches > 0 {
		base -= c.matches * 50
		if base < 1 {
			base = 1
		}
	}
	return base
}

// ShortlistResult is the shortlist plus the context the UI needs to explain
// what it is showing.
type ShortlistResult struct {
	Universities []models.ShortlistUniversity
	Chart        *models.DashboardChart
	// RankNote explains a widened band, e.g. "Only 1 college here is QS Top 50
	// — showing the closest ranked matches (Top 200)."
	RankNote string
	// RankApplied is the band actually used; empty when no filter applied.
	RankApplied string
	// Tier is "rag" when the AI ordered the shortlist, "rules" otherwise.
	Tier string
	// Note explains a fallback or a discarded AI suggestion.
	Note string
	// TopColleges is the wider list (up to 10) behind the 5-row shortlist.
	TopColleges []models.ShortlistUniversity
	// Highlights are up to five facts about the top shortlisted college.
	Highlights    []models.CollegeHighlight
	HighlightsFor string
	// Glances carry the same pie/legend data for every shortlisted college so
	// the survey page can switch colleges without another API round trip.
	Glances []models.CollegeGlance
}

// attachHighlights fills the "at a glance" panel from the first shortlisted
// college, which is the one the student is being pointed at.
//
// The matcher's projection is deliberately lean, so the placement block is
// fetched for this single college here instead of loading it for every
// candidate.
func attachHighlights(ctx context.Context, res *ShortlistResult, doc map[string]interface{}) {
	if res == nil || doc == nil {
		return
	}
	if extra, err := fetchCollegeExtras(ctx, idString(doc["_id"])); err == nil && len(extra) > 0 {
		merged := make(map[string]interface{}, len(doc)+len(extra))
		for k, v := range doc {
			merged[k] = v
		}
		for k, v := range extra {
			merged[k] = v
		}
		doc = merged
	}
	res.Highlights = highlightsFor(doc)
	res.HighlightsFor = str(doc["college_name"])
}

// fetchCollegeExtras loads the statistics/placement fields the highlights need.
func fetchCollegeExtras(ctx context.Context, collegeID string) (map[string]interface{}, error) {
	if strings.TrimSpace(collegeID) == "" {
		return nil, nil
	}
	id, err := primitive.ObjectIDFromHex(collegeID)
	if err != nil {
		return nil, err
	}
	projection := bson.M{
		"placements.placement_rate_percent":      1,
		"placements.employment_rate_percent":     1,
		"placements.average_package":             1,
		"placements.average_starting_salary":     1,
		"placements.placement_season":            1,
		"placements.latest_year":                 1,
		"placements.companies_visited":           1,
		"placements.total_companies_visited":     1,
		"placements.top_employers":               1,
		"placements.top_recruiters":              1,
		"placements.employment_statistics_3year": 1,
		"placements.placement_statistics_3year":  1,
		"placements.salary_comparison":           1,
		"placements.sector_breakdown":            1,
		"placements.gender_based_placements":     1,
		"top_recruiters":                         1,
		"placement_comparison_last_3_years":      1,
		"sector_wise_placement_last_3_years":     1,
		"gender_based_placement_last_3_years":    1,
	}
	var doc map[string]interface{}
	if err := config.CollegeCollection.FindOne(ctx, bson.M{"_id": id},
		options.FindOne().SetProjection(projection)).Decode(&doc); err != nil {
		return nil, err
	}
	return doc, nil
}

// ShortlistFor returns the five best universities for a submitted survey plus
// the pie-chart metrics taken from the top match.
func ShortlistFor(survey *models.StudentSurvey) ([]models.ShortlistUniversity, *models.DashboardChart, error) {
	res, err := ShortlistForSurvey(survey)
	if err != nil {
		return nil, nil, err
	}
	return res.Universities, res.Chart, nil
}

// surveyCandidates applies the country + discipline filters with the two
// graceful fallbacks: a country-only pass, then a worldwide discipline pass.
// It is shared by the rule engine and the AI tier so both start from the same
// database-verified set.
// maxSurveyCandidates bounds how many colleges the matcher loads before ranking.
// It is configurable because a real catalogue is much larger than the seed data;
// the recommender still shows only the top few.
func maxSurveyCandidates() int64 {
	if raw := strings.TrimSpace(os.Getenv("MAX_SURVEY_CANDIDATES")); raw != "" {
		if n, err := strconv.ParseInt(raw, 10, 64); err == nil && n >= 10 && n <= 5000 {
			return n
		}
	}
	return 500
}

func surveyCandidates(ctx context.Context, country string, disciplineIDs []string, level string) ([]shortlistCandidate, string, error) {
	sets := disciplineKeywordSets(ctx, disciplineIDs)
	keywords := make([]string, 0)
	for _, set := range sets {
		keywords = append(keywords, set.Keywords...)
	}

	// Scalable path: ask the index first. Any failure falls through to the
	// database scan below, so this can only make the shortlist better.
	if prefilterEnabled() {
		if indexed, widenNote, err := qdrantCandidates(ctx, country, disciplineIDs); err == nil && len(indexed) > 0 {
			indexed, levelNote := preferLevel(indexed, level, keywords)
			indexed, disciplineNote := preferDiscipline(indexed, sets)
			indexed = rankCandidatesByQS(ctx, indexed, maxSurveyCandidates())
			return indexed, joinNotes(widenNote, levelNote, disciplineNote), nil
		}
	}

	// The catalog registry (my_colleges) has no programme text for most rows,
	// so a keyword filter would silently drop 3,700+ universities. Query the
	// country and let the discipline match be a preference after ranking.
	limit := maxSurveyCandidates()
	candidates, err := fetchCandidates(ctx, countryFilter(country), fetchPoolSize(limit))
	if err != nil {
		return nil, "", err
	}

	countryNote := ""
	if len(candidates) == 0 && len(keywords) > 0 {
		// The catalogue may not cover this country at all; show the best
		// course matches worldwide with an explicit note.
		candidates, err = fetchCandidates(ctx, bson.M{"$or": keywordOrs(keywords)}, fetchPoolSize(limit))
		if err != nil {
			return nil, "", err
		}
		if len(candidates) > 0 {
			countryNote = fmt.Sprintf("We have no colleges listed in %s yet, so these are the best matches for your courses worldwide.", country)
		}
	}

	// Level is a preference, not a wall: colleges that teach the requested
	// level in the chosen field win, and if none do we keep the list and say so.
	candidates, levelNote := preferLevel(candidates, level, keywords)
	candidates, disciplineNote := preferDiscipline(candidates, sets)
	countryNote = joinNotes(countryNote, levelNote, disciplineNote)

	// Rank before trimming: taking the first 500 rows in collection order can
	// omit every highly ranked university in a large catalogue.
	candidates = rankCandidatesByQS(ctx, candidates, limit)
	return candidates, countryNote, nil
}

// preferDiscipline keeps the programme-matched subset when there are enough
// matches to fill a shortlist. For the registry rows that have no programme
// data yet, it keeps the country/QS list and says so instead of returning an
// empty page.
func preferDiscipline(candidates []shortlistCandidate, sets []DisciplineKeywords) ([]shortlistCandidate, string) {
	if len(sets) == 0 || len(candidates) == 0 {
		return candidates, ""
	}
	matched := make([]shortlistCandidate, 0, len(candidates))
	for i := range candidates {
		candidates[i].matches = countDisciplineMatches(candidates[i].doc, sets)
		if candidates[i].matches > 0 {
			matched = append(matched, candidates[i])
		}
	}
	if len(matched) == 0 {
		return candidates, "Programme-level matching is still being enriched for these universities, so this list is ranked by country and QS rather than exact programme."
	}
	if len(matched) >= 5 {
		return matched, ""
	}
	// A handful of matches is too thin to hide the rest; keep the full list so
	// the student still sees a usable shortlist, with matches ranked first.
	return candidates, ""
}

// fetchPoolSize widens the database scan so ranking can choose from the best
// candidates rather than an arbitrary slice.
func fetchPoolSize(limit int64) int64 {
	pool := limit * 3
	if pool > 2000 {
		pool = 2000
	}
	if pool < limit {
		return limit
	}
	return pool
}

// rankCandidatesByQS orders a candidate pool by QS rank (national rank as the
// fallback for unranked colleges) and trims it to the configured maximum.
func rankCandidatesByQS(ctx context.Context, candidates []shortlistCandidate, limit int64) []shortlistCandidate {
	if len(candidates) == 0 {
		return candidates
	}
	index := qsRankIndex(ctx)
	for i := range candidates {
		candidates[i].world = worldRankOf(candidates[i].doc, index)
	}
	effective := func(c shortlistCandidate) int {
		if c.world > 0 {
			return c.world
		}
		if c.national > 0 {
			return 5000 + c.national
		}
		return 5000
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		a, b := candidates[i], candidates[j]
		as, bs := effective(a), effective(b)
		if as != bs {
			return as < bs
		}
		return strings.ToLower(a.name) < strings.ToLower(b.name)
	})
	if limit > 0 && int64(len(candidates)) > limit {
		candidates = candidates[:limit]
	}
	return candidates
}

// ShortlistForSurvey builds the shortlist and reports which ranking band was
// actually used, so a widened filter is never silently applied.
func ShortlistForSurvey(survey *models.StudentSurvey) (*ShortlistResult, error) {
	if survey == nil {
		return &ShortlistResult{Universities: []models.ShortlistUniversity{}}, nil
	}

	// A stored AI recommendation is authoritative for this survey: it is what
	// the student saw. Rendering it again is free and cannot drift.
	if survey.Recommendation != nil && len(survey.Recommendation.CollegeIDs) > 0 {
		if res, err := shortlistFromStored(survey); err == nil && len(res.Universities) > 0 {
			return res, nil
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	disciplineIDs := surveyDisciplineIDs(survey)
	sets := disciplineKeywordSets(ctx, disciplineIDs)
	country := resolveCountryName(ctx, survey.CountryID)

	level := ""
	if survey.Academic != nil {
		level = survey.Academic.Level
	}
	candidates, countryNote, err := surveyCandidates(ctx, country, disciplineIDs, level)
	if err != nil {
		return nil, err
	}

	// Ranking band: the stored filter wins; older rows only have the free-text
	// answer, so recover it here instead of ignoring what the student chose.
	band := normalizeRankFilter(survey.RankFilter)
	if band == nil {
		band = rankFilterFromAnswers(survey.Answers)
	}
	if band != nil && band.Mode == "ai" {
		// "Decide by AI" applies no ranking restriction: the recommender picks
		// from every candidate. If the AI tier is unavailable this leaves the
		// full candidate set for the rule engine instead of an empty result.
		band = nil
	}

	qsIndex := qsRankIndex(ctx)
	for i := range candidates {
		candidates[i].world = worldRankOf(candidates[i].doc, qsIndex)
	}

	selected, applied := selectByRank(candidates, band)
	note := ""
	// applied == nil with a band means nothing matched it and we fell back to
	// all colleges, which is the only time this needs explaining.
	if band != nil && applied == nil {
		note = fmt.Sprintf("No college in our catalogue is ranked %s, so these are the best matches for %s and the courses you picked — including colleges outside that band.", band.Label(), country)
	}

	// A country note wins over a ranking note: it explains the bigger gap.
	if countryNote != "" {
		note = countryNote
	}

	// Count multi-discipline overlap and compute the deterministic score fit.
	// Eligibility is ordered before rank: a university whose published English
	// requirement the student does not meet must not outrank one they qualify
	// for simply because it is higher ranked.
	for i := range selected {
		selected[i].matches = countDisciplineMatches(selected[i].doc, sets)
		selected[i].fit, _ = scoreFitFor(selected[i].doc, survey.Scores)
	}

	sort.SliceStable(selected, func(i, j int) bool {
		a, b := selected[i], selected[j]
		aFit, bFit := displayFitRank(a.fit), displayFitRank(b.fit)
		if aFit != bFit {
			return aFit < bFit
		}
		aRank, bRank := effectiveRank(a), effectiveRank(b)
		if aRank != bRank {
			return aRank < bRank
		}
		// Discipline is a tie-break only: it must not let a #300 university
		// outrank a #20 one just because it lists more programme keywords.
		if a.matches != b.matches {
			return a.matches > b.matches
		}
		return strings.ToLower(a.name) < strings.ToLower(b.name)
	})

	// Build the wider list first: the shortlist is the top five, but the result
	// screen also shows "Top colleges" (up to ten) for every tier, not only AI.
	limit := 5
	if len(selected) < limit {
		limit = len(selected)
	}
	topLimit := 10
	if len(selected) < topLimit {
		topLimit = len(selected)
	}

	// Attendance labels come from the admin-maintained college mapping (the
	// Mongo equivalent of Laravel's university_attendances pivot).
	attendanceIDs := make([]string, 0, topLimit)
	for _, c := range selected[:topLimit] {
		if id := idString(c.doc["_id"]); id != "" {
			attendanceIDs = append(attendanceIDs, id)
		}
	}
	mappedAttendance := attendanceNamesForCollegeIDs(ctx, attendanceIDs)

	out := make([]models.ShortlistUniversity, 0, topLimit)
	for _, c := range selected[:topLimit] {
		row := shortlistRow(c.doc, qsIndex, qsRankYearNow())
		if names := mappedAttendance[row.ID]; len(names) > 0 {
			row.Attendances = names
		}
		row.ScoreFit, row.ScoreNote = scoreFitFor(c.doc, survey.Scores)
		if survey.Academic != nil {
			row.LevelNote = levelNote(c.doc, survey.Academic.Level)
		}
		out = append(out, row)
	}

	// Chart metrics come from the best-documented match among the top results:
	// the university that reports the most of the four series.
	var chart *models.DashboardChart
	best := 0
	scan := len(selected)
	if scan > 10 {
		scan = 10
	}
	for _, c := range selected[:scan] {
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

	res := &ShortlistResult{
		Universities: out[:limit],
		TopColleges:  out[:topLimit],
		Chart:        chart,
		RankNote:     note,
		RankApplied:  applied.Label(),
		Tier:         "rules",
	}
	// Build the per-college panel from the shortlisted rows. The first row is
	// the college the student is pointed at, so its metrics become the default
	// chart and legend; the other rows power the on-page dropdown.
	glances := buildGlances(ctx, candidateDocs(selected[:limit]), out[:limit])
	if len(glances) > 0 {
		res.Glances = glances
		if glances[0].Chart != nil {
			res.Chart = glances[0].Chart
		}
		res.Highlights = glances[0].Highlights
		res.HighlightsFor = glances[0].CollegeName
	} else if len(selected) > 0 {
		attachHighlights(ctx, res, selected[0].doc)
	}
	return res, nil
}

// countryFilter matches the resolved country name plus its known aliases so
// "USA" and "United States" cannot silently produce an empty shortlist.
func countryFilter(country string) bson.M {
	names := append([]string{country}, countryAliases(country)...)
	ors := make([]bson.M, 0, len(names))
	for _, n := range names {
		if strings.TrimSpace(n) == "" {
			continue
		}
		ors = append(ors, bson.M{"country": bson.M{"$regex": "^" + regexpQuote(n) + "$", "$options": "i"}})
	}
	switch len(ors) {
	case 0:
		return bson.M{}
	case 1:
		return ors[0]
	}
	return bson.M{"$or": ors}
}

func keywordOrs(keywords []string) []bson.M {
	ors := make([]bson.M, 0, len(keywords)*4)
	for _, kw := range keywords {
		rx := bson.M{"$regex": regexpQuote(kw), "$options": "i"}
		ors = append(ors,
			bson.M{"college_name": rx},
			bson.M{"disciplines": rx},
			bson.M{"departments": rx},
			bson.M{"ug_programs": rx},
			bson.M{"pg_programs": rx},
		)
	}
	return ors
}

// selectByRank applies the requested ranking band. If the band contains at
// least one college it is honoured strictly — "Top 50" must not quietly show a
// #239 university. Only when the band is empty does the shortlist fall back to
// every candidate (ranked or not), which is the "use all colleges" rule.
// The band actually used is returned so the UI can explain the fallback.
func selectByRank(candidates []shortlistCandidate, band *models.RankFilter) ([]shortlistCandidate, *models.RankFilter) {
	if band == nil {
		return candidates, nil
	}
	if kept := filterByRank(candidates, band); len(kept) > 0 {
		return kept, band
	}
	return candidates, nil
}

// filterByRank keeps only colleges inside the band. Unranked colleges are
// dropped: "Top 500" must mean something.
func filterByRank(candidates []shortlistCandidate, band *models.RankFilter) []shortlistCandidate {
	if band == nil {
		return candidates
	}
	out := make([]shortlistCandidate, 0, len(candidates))
	for _, c := range candidates {
		if containsRank(band, c.world) {
			out = append(out, c)
		}
	}
	return out
}

func fetchCandidates(ctx context.Context, filter bson.M, limit int64) ([]shortlistCandidate, error) {
	coll := config.FindFitCollection
	if coll == nil {
		coll = config.CollegeCollection
	}
	cur, err := coll.Find(ctx, filter, options.Find().
		SetProjection(bson.M{
			"college_name":              1,
			"location":                  1,
			"country":                   1,
			"college_slug":              1,
			"qs_key":                    1,
			"qs_rank_order":             1,
			"qs_year":                   1,
			"logo_path":                 1,
			"logo_url":                  1,
			"disciplines":               1,
			"rankings":                  1,
			"global_ranking":            1,
			"global_ranking_legacy":     1,
			"student_statistics_detail": 1,
			"faculty_staff_detail":      1,
			// International share lives in the detailed statistics block for
			// some colleges; only the tiny state_diversity subdocument is
			// pulled in, never the full statistics payload.
			"student_statistics.data.student_demographics.state_diversity": 1,
			"admissions.english_proficiency":                               1,
			"admissions.english_proficiency_requirements":                  1,
			// Text used to count how many of the selected disciplines a single
			// college serves (multi-select tie-break).
			"departments": 1,
			"ug_programs": 1,
			"pg_programs": 1,
		}).
		SetLimit(limit))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)

	candidates := make([]shortlistCandidate, 0, limit)
	for cur.Next(ctx) {
		var doc map[string]interface{}
		if err := cur.Decode(&doc); err != nil {
			continue
		}

		name := str(doc["college_name"])
		if name == "" {
			continue
		}

		world, national := bestRank(doc)
		candidates = append(candidates, shortlistCandidate{doc: doc, name: name, world: world, national: national})
	}
	return candidates, cur.Err()
}

// bestRank separates global and in-country rankings. Global rank drives the
// shortlist order; a national rank is only a fallback.
func bestRank(doc map[string]interface{}) (world, national int) {
	worldPaths := []string{
		"rankings.qs_world_rank",
		"rankings.the_world_rank",
		"rankings.us_news_global_rank",
		"rankings.arwu_shanghai_rank",
		"rankings.qs_asia_rank",
		"global_ranking",
		"global_ranking_legacy",
	}
	for _, p := range worldPaths {
		if r, ok := rankFromValue(nested(doc, p)); ok {
			world = r
			break
		}
	}

	nationalPaths := []string{"rankings.national_rank", "rankings.nirf_rank"}
	for _, p := range nationalPaths {
		if r, ok := rankFromValue(nested(doc, p)); ok {
			national = r
			break
		}
	}
	return world, national
}

// shortlistRanking returns a compact ranking label, preferring a global rank
// and falling back to the in-country rank.
func shortlistRanking(doc map[string]interface{}, qsIndex map[string]int, year int) interface{} {
	// Prefer the current QS edition over the rank text embedded in the college
	// document, which may be several editions old.
	if rank, ok := qsIndex[foldUniversityName(str(doc["college_name"]))]; ok && rank > 0 {
		if year > 0 {
			return fmt.Sprintf("#%d (QS %d)", rank, year)
		}
		return fmt.Sprintf("#%d", rank)
	}
	if r := num(nested(doc, "qs_rank_order")); r > 0 {
		if y := num(nested(doc, "qs_year")); y > 0 {
			return fmt.Sprintf("#%d (QS %d)", r, y)
		}
		return fmt.Sprintf("#%d (QS)", r)
	}
	for _, p := range []string{"rankings.qs_world_rank", "rankings.the_world_rank", "rankings.us_news_global_rank", "rankings.arwu_shanghai_rank", "global_ranking"} {
		if v := nested(doc, p); v != nil && str(v) != "" {
			return displayRank(v)
		}
	}
	for _, p := range []string{"rankings.national_rank", "rankings.nirf_rank"} {
		if r, ok := rankFromValue(nested(doc, p)); ok {
			return fmt.Sprintf("#%d (national)", r)
		}
	}
	return nil
}

func shortlistRow(doc map[string]interface{}, qsIndex map[string]int, year int) models.ShortlistUniversity {
	name := str(doc["college_name"])
	country := str(doc["country"])
	address := str(doc["location"])
	if address == "" {
		address = country
	}

	ranking := shortlistRanking(doc, qsIndex, year)

	attendances := make([]string, 0, 2)
	fullTime := nestedInt(doc, "student_statistics_detail.full_time_students")
	partTime := nestedInt(doc, "student_statistics_detail.part_time_students")
	if fullTime > 0 {
		attendances = append(attendances, "Full Time")
	}
	if partTime > 0 {
		attendances = append(attendances, "Part Time")
	}

	var logo *string
	if u := str(doc["logo_url"]); u != "" {
		logo = &u
	} else if p := str(doc["logo_path"]); p != "" {
		logo = &p
	}
	return models.ShortlistUniversity{
		ID:            idString(doc["_id"]),
		Name:          name,
		Logo:          logo,
		Address:       address,
		CountryName:   country,
		Attendances:   attendances,
		GlobalRanking: ranking,
		URL:           "/college-details/" + url.PathEscape(name),
	}
}

// chartFor mirrors the Blade Dashboard Metrics pie: academic staff, students,
// international students and female students.
func chartFor(doc map[string]interface{}) *models.DashboardChart {
	total := nestedInt(doc,
		"student_statistics_detail.total_students",
		"student_statistics_detail.total_enrollment",
	)
	if total == 0 {
		total = nestedInt(doc, "student_statistics_detail.undergraduate_students") +
			nestedInt(doc, "student_statistics_detail.postgraduate_students")
	}

	staff := nestedInt(doc, "faculty_staff_detail.total_faculty", "faculty_staff")
	international := nestedInt(doc,
		"student_statistics_detail.state_diversity.international",
		"student_statistics_detail.international_students",
		"international_students",
	)

	// The catalogue stores the female share directly as female_percent (the
	// older gender_ratio object is mostly empty).
	female := nestedInt(doc, "student_statistics_detail.gender_ratio.total_female")
	if female == 0 {
		pct := nestedInt(doc,
			"student_statistics_detail.female_percent",
			"student_statistics_detail.gender_ratio.female_percent",
		)
		if pct > 0 && total > 0 {
			female = total * pct / 100
		}
	}

	data := []int{staff, total, international, female}
	nonZero := false
	for _, v := range data {
		if v > 0 {
			nonZero = true
			break
		}
	}
	if !nonZero {
		return nil
	}

	return &models.DashboardChart{
		Labels: []string{"Academic Staff", "Students", "Int'l Students", "Female Students"},
		Data:   data,
	}
}

// LatestCareerSurvey points the dashboard's PDF download at the newest PESCIO
// (RIASEC) result belonging to the user.
func LatestCareerSurvey(userID string) *models.CareerSurveyRef {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var row struct {
		ID          interface{} `bson:"_id"`
		IsCompleted bool        `bson:"is_completed"`
	}
	err := config.TruDB.Collection("pescio_results").FindOne(ctx,
		bson.M{"user_id": userID},
		options.FindOne().SetSort(bson.D{{Key: "created_at", Value: -1}}),
	).Decode(&row)
	if err != nil {
		return nil
	}

	id := idString(row.ID)
	if id == "" {
		return nil
	}
	return &models.CareerSurveyRef{ID: id, HasResults: row.IsCompleted}
}
