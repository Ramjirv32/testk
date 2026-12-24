package qshistory

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"gobackend/config"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"go.mongodb.org/mongo-driver/mongo/readpref"
)

// Repo provides read-only indexed access to immutable QS ranking editions.
type Repo struct {
	col *mongo.Collection
}

func NewRepo(col *mongo.Collection) *Repo {
	if col == nil && config.TruDB != nil {
		col = config.TruDB.Collection("qs_rankings", options.Collection().SetReadPreference(readpref.SecondaryPreferred()))
	}
	return &Repo{col: col}
}

func (r *Repo) ReadPref() *readpref.ReadPref {
	return readpref.SecondaryPreferred()
}

// LatestPublishedYear returns the highest published ranking_year in qs_rankings.
func (r *Repo) LatestPublishedYear(ctx context.Context) (int, error) {
	if r.col == nil {
		return 0, fmt.Errorf("qs_rankings collection not initialized")
	}
	opts := options.FindOne().
		SetSort(bson.D{{Key: "ranking_year", Value: -1}}).
		SetProjection(bson.M{"ranking_year": 1})
	var doc struct {
		RankingYear int `bson:"ranking_year"`
	}
	err := r.col.FindOne(ctx, bson.M{"published": bson.M{"$ne": false}}, opts).Decode(&doc)
	if err != nil {
		return 0, err
	}
	return doc.RankingYear, nil
}

// TopNQuery specifies exact structured filters for QS rankings.
type TopNQuery struct {
	Year           int
	Country        string
	City           string
	Region         string
	RankingType    string
	Limit          int
	GlobalFiltered bool
	// RankFrom/RankTo select an inclusive rank range (e.g. 100–110) instead
	// of the top Limit. Both must be > 0 with RankTo >= RankFrom.
	RankFrom int
	RankTo   int
}

// RegionCountries returns a copy of the country list for a canonical QS region.
func RegionCountries(region string) []string {
	countries, ok := regionCountries[strings.ToLower(strings.TrimSpace(region))]
	if !ok || len(countries) == 0 {
		return nil
	}
	out := make([]string, len(countries))
	copy(out, countries)
	return out
}

var regionCountries = map[string][]string{
	"europe": {
		"United Kingdom", "Germany", "France", "Switzerland", "Netherlands",
		"Italy", "Spain", "Sweden", "Belgium", "Denmark", "Norway", "Finland",
		"Austria", "Ireland", "Portugal", "Poland", "Czech Republic", "Czechia",
		"Russia", "Greece", "Hungary", "Luxembourg", "Iceland", "Romania",
		"Croatia", "Slovenia", "Estonia", "Latvia", "Lithuania", "Slovakia",
		"Bulgaria", "Serbia", "Ukraine",
	},
	"asia": {
		"China", "Japan", "South Korea", "Singapore", "India", "Malaysia",
		"Hong Kong", "Hong Kong SAR", "Taiwan", "Thailand", "Indonesia",
		"Vietnam", "Philippines", "Pakistan", "Bangladesh", "Sri Lanka",
		"Kazakhstan", "Brunei",
	},
	"north america": {
		"United States", "Canada", "Mexico",
	},
	"latin america": {
		"Brazil", "Argentina", "Chile", "Colombia", "Mexico", "Peru",
		"Ecuador", "Uruguay", "Costa Rica", "Venezuela",
	},
	"oceania": {
		"Australia", "New Zealand",
	},
	"africa": {
		"South Africa", "Egypt", "Nigeria", "Kenya", "Morocco", "Ghana",
		"Tunisia", "Ethiopia", "Uganda",
	},
	"middle east": {
		"United Arab Emirates", "Saudi Arabia", "Qatar", "Israel", "Jordan",
		"Oman", "Kuwait", "Bahrain", "Lebanon", "Turkey",
	},
}

// TopNResult holds exact MongoDB QS ranking results and edition metadata.
type TopNResult struct {
	EditionYear int                    `json:"edition_year"`
	Requested   int                    `json:"requested_year,omitempty"`
	MissingYear bool                   `json:"missing_year,omitempty"`
	Records     []RankingEditionRecord `json:"records"`
}

func (r *Repo) yearExists(ctx context.Context, year int) (bool, error) {
	err := r.col.FindOne(
		ctx,
		bson.M{"ranking_year": year, "published": bson.M{"$ne": false}},
		options.FindOne().SetProjection(bson.M{"_id": 1}),
	).Err()
	if err == mongo.ErrNoDocuments {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// TopN queries indexed MongoDB qs_rankings directly without any LLM or embedding call.
func (r *Repo) TopN(ctx context.Context, q TopNQuery) (TopNResult, error) {
	if r.col == nil {
		return TopNResult{}, fmt.Errorf("qs_rankings collection not initialized")
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 10
	}
	if limit > 50 {
		limit = 50
	}
	rangeMode := q.RankFrom > 0 && q.RankTo >= q.RankFrom
	if rangeMode {
		// Global-filter helper drops records with rank > q.Limit; widen it to
		// the range end so only the range+location filtering applies.
		q.Limit = q.RankTo
	}

	year := q.Year
	if year <= 0 {
		latest, err := r.LatestPublishedYear(ctx)
		if err != nil {
			return TopNResult{}, err
		}
		year = latest
	}

	// For "global top N filtered by location", fetch all universities with rank_order <= limit
	// (preserving ties at the boundary rank) and then filter by location.
	if q.GlobalFiltered && (strings.TrimSpace(q.Country) != "" || strings.TrimSpace(q.City) != "" || strings.TrimSpace(q.Region) != "") {
		rankCond := bson.M{"$gt": 0, "$lte": limit}
		if rangeMode {
			rankCond = bson.M{"$gte": q.RankFrom, "$lte": q.RankTo}
		}
		globalFilter := bson.M{
			"ranking_year": year,
			"rank_order":   rankCond,
			"published":    bson.M{"$ne": false},
		}
		if strings.TrimSpace(q.RankingType) != "" {
			globalFilter["ranking_type"] = strings.TrimSpace(q.RankingType)
		}
		opts := options.Find().
			SetSort(bson.D{{Key: "rank_order", Value: 1}, {Key: "name", Value: 1}})
		cur, err := r.col.Find(ctx, globalFilter, opts)
		if err != nil {
			return TopNResult{}, err
		}
		defer cur.Close(ctx)
		var rawAll []bson.M
		if err := cur.All(ctx, &rawAll); err != nil {
			return TopNResult{}, err
		}
		all := make([]RankingEditionRecord, 0, len(rawAll))
		for _, d := range rawAll {
			all = append(all, decodeLegacyQS(d))
		}
		filtered := filterGlobalTopRecords(all, q)
		return TopNResult{
			EditionYear: year,
			Requested:   q.Year,
			MissingYear: len(all) == 0 && q.Year > 0,
			Records:     filtered,
		}, nil
	}

	rankCond := bson.M{"$gt": 0}
	if rangeMode {
		rankCond = bson.M{"$gte": q.RankFrom, "$lte": q.RankTo}
	}
	filter := bson.M{
		"ranking_year": year,
		"rank_order":   rankCond,
		"published":    bson.M{"$ne": false},
	}
	if strings.TrimSpace(q.RankingType) != "" {
		filter["ranking_type"] = strings.TrimSpace(q.RankingType)
	}
	if strings.TrimSpace(q.Country) != "" {
		filter["country"] = bson.M{"$regex": "^" + regexp.QuoteMeta(strings.TrimSpace(q.Country)) + "$", "$options": "i"}
	}
	if strings.TrimSpace(q.City) != "" {
		filter["location"] = bson.M{"$regex": `\b` + regexp.QuoteMeta(strings.TrimSpace(q.City)) + `\b`, "$options": "i"}
	}
	if reg := strings.TrimSpace(q.Region); reg != "" && strings.TrimSpace(q.Country) == "" {
		regRegex := bson.M{"$regex": "^" + regexp.QuoteMeta(reg) + "$", "$options": "i"}
		orClauses := []bson.M{
			{"subject_or_region": regRegex},
			{"region": regRegex},
		}
		if countries, ok := regionCountries[strings.ToLower(reg)]; ok && len(countries) > 0 {
			orClauses = append(orClauses, bson.M{"country": bson.M{"$in": countries}})
		}
		filter["$or"] = orClauses
	}

	fetchLimit := int64(limit)
	if rangeMode {
		// Inclusive range plus ties at the boundaries; generous guard cap.
		fetchLimit = int64(q.RankTo-q.RankFrom) + 100
		if fetchLimit < 200 {
			fetchLimit = 200
		}
	}
	opts := options.Find().
		SetSort(bson.D{{Key: "rank_order", Value: 1}, {Key: "name", Value: 1}}).
		SetLimit(fetchLimit)
	cur, err := r.col.Find(ctx, filter, opts)
	if err != nil {
		return TopNResult{}, err
	}
	defer cur.Close(ctx)
	var rawDocs []bson.M
	if err := cur.All(ctx, &rawDocs); err != nil {
		return TopNResult{}, err
	}
	recs := make([]RankingEditionRecord, 0, len(rawDocs))
	for _, d := range rawDocs {
		recs = append(recs, decodeLegacyQS(d))
	}

	missingYear := false
	if len(recs) == 0 && q.Year > 0 {
		hasFilter := strings.TrimSpace(q.Country) != "" ||
			strings.TrimSpace(q.City) != "" ||
			strings.TrimSpace(q.Region) != "" ||
			strings.TrimSpace(q.RankingType) != ""
		if !hasFilter {
			missingYear = true
		} else {
			exists, yErr := r.yearExists(ctx, year)
			if yErr == nil {
				missingYear = !exists
			}
		}
	}

	return TopNResult{
		EditionYear: year,
		Requested:   q.Year,
		MissingYear: missingYear,
		Records:     recs,
	}, nil
}

func filterGlobalTopRecords(all []RankingEditionRecord, q TopNQuery) []RankingEditionRecord {
	var cityRe *regexp.Regexp
	if city := strings.TrimSpace(q.City); city != "" {
		cityRe = regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(city) + `\b`)
	}
	filtered := make([]RankingEditionRecord, 0, len(all))
	for _, rec := range all {
		if q.Limit > 0 && rec.RankNumeric > q.Limit {
			continue
		}
		if c := strings.TrimSpace(q.Country); c != "" && !strings.EqualFold(rec.Country, c) {
			continue
		}
		if cityRe != nil && !cityRe.MatchString(rec.City) {
			continue
		}
		if reg := strings.TrimSpace(q.Region); reg != "" && !matchesRegion(rec, reg) {
			continue
		}
		filtered = append(filtered, rec)
	}
	return filtered
}

func matchesRegion(rec RankingEditionRecord, region string) bool {
	if strings.EqualFold(rec.SubjectOrRegion, region) {
		return true
	}
	countries, ok := regionCountries[strings.ToLower(strings.TrimSpace(region))]
	if !ok {
		return false
	}
	for _, c := range countries {
		if strings.EqualFold(rec.Country, c) {
			return true
		}
	}
	return false
}

func decodeLegacyQS(d bson.M) RankingEditionRecord {
	str := func(k string) string {
		if v, ok := d[k].(string); ok {
			return strings.TrimSpace(v)
		}
		return ""
	}
	num := func(k string) int {
		switch v := d[k].(type) {
		case int:
			return v
		case int32:
			return int(v)
		case int64:
			return int(v)
		case float64:
			return int(v)
		default:
			return 0
		}
	}
	rankDisp := str("rank_display")
	if rankDisp == "" {
		rankDisp = str("rank")
	}
	instName := str("institution_name")
	if instName == "" {
		instName = str("name")
	}
	instID := str("institution_id")
	if instID == "" {
		instID = str("key")
	}
	editionYear := num("edition_year")
	if editionYear == 0 {
		editionYear = num("ranking_year")
	}
	city := str("city")
	if city == "" {
		city = str("location")
	}
	rankNumeric := num("rank_numeric")
	if rankNumeric == 0 {
		rankNumeric = num("rank_order")
	}
	tied, _ := d["tied"].(bool)
	return RankingEditionRecord{
		EditionYear:     editionYear,
		RankingType:     str("ranking_type"),
		SubjectOrRegion: str("subject_or_region"),
		InstitutionID:   instID,
		InstitutionName: instName,
		Country:         str("country"),
		City:            city,
		RankDisplay:     rankDisp,
		RankNumeric:     rankNumeric,
		Tied:            tied,
		IsBand:          strings.Contains(rankDisp, "-") || strings.Contains(rankDisp, "+"),
		Published:       true,
		Source:          str("source"),
	}
}

// HistoryForInstitution returns immutable historical ranking records across editions.
func (r *Repo) HistoryForInstitution(ctx context.Context, nameQuery string, lastNYears int) ([]RankingEditionRecord, error) {
	if r.col == nil {
		return nil, fmt.Errorf("qs_rankings collection not initialized")
	}
	filter := bson.M{
		"name":      bson.M{"$regex": regexp.QuoteMeta(strings.TrimSpace(nameQuery)), "$options": "i"},
		"published": bson.M{"$ne": false},
	}
	opts := options.Find().SetSort(bson.D{{Key: "ranking_year", Value: -1}})
	if lastNYears > 0 {
		opts.SetLimit(int64(lastNYears))
	}
	cur, err := r.col.Find(ctx, filter, opts)
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var rawDocs []bson.M
	if err := cur.All(ctx, &rawDocs); err != nil {
		return nil, err
	}
	out := make([]RankingEditionRecord, 0, len(rawDocs))
	for _, d := range rawDocs {
		out = append(out, decodeLegacyQS(d))
	}
	return out, nil
}
