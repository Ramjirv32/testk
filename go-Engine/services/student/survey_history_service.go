package studentsvc

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"gobackend/config"
	"gobackend/models"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var ErrSurveyRating = errors.New("rating must be between 1 and 5")

var ErrSurveyNotFound = errors.New("survey not found")

// SurveyHistory returns the student's surveys with rating feedback and a
// shortlist count, newest first.
func SurveyHistory(userID string) ([]models.SurveyHistoryRow, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	cur, err := config.StudentSurveysCollection.Find(ctx, bson.M{"user_id": userID},
		options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)

	surveys := make([]models.StudentSurvey, 0)
	if err := cur.All(ctx, &surveys); err != nil {
		return nil, err
	}

	ratings := map[string]models.SurveyRating{}
	rc, err := config.SurveyRatingsCollection.Find(ctx, bson.M{"user_id": userID})
	if err == nil {
		defer rc.Close(ctx)
		for rc.Next(ctx) {
			var r models.SurveyRating
			if rc.Decode(&r) == nil {
				ratings[r.SurveyID] = r
			}
		}
	}

	disciplineNames := map[string]string{}
	out := make([]models.SurveyHistoryRow, 0, len(surveys))
	for _, s := range surveys {
		ids := surveyDisciplineIDs(&s)
		names := make([]string, 0, len(ids))
		for _, id := range ids {
			name, ok := disciplineNames[id]
			if !ok {
				var d models.Discipline
				if config.DisciplinesCollection.FindOne(ctx, bson.M{"_id": id}).Decode(&d) == nil {
					name = d.Name
				}
				disciplineNames[id] = name
			}
			if strings.TrimSpace(name) != "" {
				names = append(names, name)
			}
		}

		rank := normalizeRankFilter(s.RankFilter)
		if rank == nil {
			rank = rankFilterFromAnswers(s.Answers)
		}

		shortlist, _, _ := ShortlistFor(&s)
		out = append(out, models.SurveyHistoryRow{
			ID: s.ID, CountryID: s.CountryID, CountryName: surveyCountryName(ctx, s.CountryID),
			DisciplineID: s.DisciplineID, Discipline: strings.Join(names, ", "), Disciplines: names,
			RankTarget: rank.Label(),
			Intake:     s.IntakeTargeting, Priorities: s.Priorities,
			Shortlist: len(shortlist), Rating: ratings[s.ID].Rating,
			Comment: ratings[s.ID].Comment, CreatedAt: s.CreatedAt,
		})
	}
	return out, nil
}

func SurveyDetail(userID, surveyID string) (*models.SurveyView, *ShortlistResult, *models.SurveyRating, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	var survey models.StudentSurvey
	if err := config.StudentSurveysCollection.FindOne(ctx, bson.M{"_id": surveyID, "user_id": userID}).Decode(&survey); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, nil, nil, ErrSurveyNotFound
		}
		return nil, nil, nil, err
	}

	var rating models.SurveyRating
	ratingErr := config.SurveyRatingsCollection.FindOne(ctx, bson.M{"survey_id": surveyID, "user_id": userID}).Decode(&rating)
	if ratingErr != nil && !errors.Is(ratingErr, mongo.ErrNoDocuments) {
		return nil, nil, nil, ratingErr
	}

	view := surveyViewFrom(ctx, &survey)

	result, err := ShortlistForSurvey(&survey)
	if err != nil {
		return view, nil, nil, nil
	}
	ratingOut := &rating
	if ratingErr != nil {
		ratingOut = nil
	}
	return view, result, ratingOut, nil
}

func RateSurvey(userID, surveyID string, rating int, comment string) (*models.SurveyRating, error) {
	if rating < 1 || rating > 5 {
		return nil, ErrSurveyRating
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var survey models.StudentSurvey
	if err := config.StudentSurveysCollection.FindOne(ctx, bson.M{"_id": surveyID, "user_id": userID}, options.FindOne().SetProjection(bson.M{"_id": 1})).Decode(&survey); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, ErrSurveyNotFound
		}
		return nil, err
	}

	now := time.Now().UTC()
	var existing models.SurveyRating
	err := config.SurveyRatingsCollection.FindOne(ctx, bson.M{"survey_id": surveyID, "user_id": userID}).Decode(&existing)
	if err == nil {
		existing.Rating = rating
		existing.Comment = comment
		existing.UpdatedAt = now
		if _, err := config.SurveyRatingsCollection.UpdateOne(ctx, bson.M{"_id": existing.ID}, bson.M{"$set": existing}); err != nil {
			return nil, err
		}
		return &existing, nil
	}
	if !errors.Is(err, mongo.ErrNoDocuments) {
		return nil, err
	}

	row := &models.SurveyRating{
		ID: newID(), SurveyID: surveyID, UserID: userID,
		Rating: rating, Comment: comment, CreatedAt: now, UpdatedAt: now,
	}
	if _, err := config.SurveyRatingsCollection.InsertOne(ctx, row); err != nil {
		return nil, err
	}
	return row, nil
}

// AdminDashboardAggregates powers the admin KPI cards, chart and recent lists.
// surveyCountryName resolves the country a survey was submitted for.
//
// It used to query college_details by the value as if it were a college _id,
// which matched nothing (surveys store the country NAME), so "My Surveys" showed
// "—" for every row. Resolve through the countries master first, then the label
// on the college catalogue, and only then treat the value as a legacy college id.
func surveyCountryName(ctx context.Context, id string) string {
	if name := resolveCountryName(ctx, id); name != "" {
		return name
	}
	if isAllCountries(id) {
		return "All countries"
	}
	return ""
}

func AdminDashboardAggregates() (map[string]interface{}, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	now := time.Now().UTC()
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	lastMonthStart := monthStart.AddDate(0, -1, 0)

	// incomplete tracks query failures so the dashboard can render an
	// "incomplete data" badge instead of presenting confident zeros.
	incomplete := false
	count := func(coll *mongo.Collection, filter bson.M) int64 {
		n, err := coll.CountDocuments(ctx, filter)
		if err != nil {
			incomplete = true
			return 0
		}
		return n
	}

	// Archived and disabled accounts are hidden from the students list, so the
	// dashboard total uses the same filter — otherwise the two totals disagree.
	liveUser := bson.M{"role": "user", "deleted_at": bson.M{"$exists": false}}
	totalStudents := count(config.UserCollection, liveUser)
	studentsThisMonth := count(config.UserCollection, bson.M{"role": "user", "deleted_at": bson.M{"$exists": false}, "created_at": bson.M{"$gte": monthStart}})
	studentsLastMonth := count(config.UserCollection, bson.M{"role": "user", "deleted_at": bson.M{"$exists": false}, "created_at": bson.M{"$gte": lastMonthStart, "$lt": monthStart}})
	totalSurveys := count(config.StudentSurveysCollection, bson.M{})
	surveysThisMonth := count(config.StudentSurveysCollection, bson.M{"created_at": bson.M{"$gte": monthStart}})
	totalEnquiries := count(config.EnquiriesCollection, bson.M{})
	newEnquiries := count(config.EnquiriesCollection, bson.M{"status": "new"})
	// Expiry is lazy: without the end-date bound a plan that ended last week
	// still counts as active.
	activeSubs := count(config.UserSubscriptionsCollection, bson.M{"status": "active", "plan_end_date": bson.M{"$gte": now}})
	totalPlans := count(config.SubscriptionDetailsCollection, bson.M{})

	// Net revenue: gross paid minus refunded amounts, grouped by currency.
	// Adding different currencies into one number is meaningless, so the
	// headline stays INR and the full breakdown is returned alongside it.
	var paidRevenue float64
	revenueByCurrency := map[string]float64{}
	revenueIncomplete := false
	revCur, revErr := config.SubscriptionOrdersCollection.Find(ctx,
		bson.M{"status": bson.M{"$in": bson.A{"paid", "partially_refunded"}}},
		options.Find().SetProjection(bson.M{"amount": 1, "refund_amount": 1, "currency": 1}))
	if revErr != nil {
		revenueIncomplete = true
	} else {
		var orders []models.SubscriptionOrder
		if err := revCur.All(ctx, &orders); err != nil {
			revenueIncomplete = true
		}
		revCur.Close(ctx)
		for _, o := range orders {
			currency := strings.ToUpper(strings.TrimSpace(o.Currency))
			if currency == "" {
				currency = "INR"
			}
			net := o.Amount - o.RefundAmount
			revenueByCurrency[currency] += net
			if currency == "INR" {
				paidRevenue += net
			}
		}
	}
	if revenueIncomplete {
		incomplete = true
	}
	for k, v := range revenueByCurrency {
		revenueByCurrency[k] = round2(v)
	}

	labels := make([]string, 0, 6)
	studentSeries := make([]int64, 0, 6)
	surveySeries := make([]int64, 0, 6)
	orderSeries := make([]int64, 0, 6)
	for i := 5; i >= 0; i-- {
		start := monthStart.AddDate(0, -i, 0)
		end := start.AddDate(0, 1, 0)
		labels = append(labels, start.Format("Jan"))
		// Keep the monthly bars consistent with the live-student total: archived
		// accounts are hidden from students lists and from total_students.
		studentSeries = append(studentSeries, count(config.UserCollection, bson.M{"role": "user", "deleted_at": bson.M{"$exists": false}, "created_at": bson.M{"$gte": start, "$lt": end}}))
		surveySeries = append(surveySeries, count(config.StudentSurveysCollection, bson.M{"created_at": bson.M{"$gte": start, "$lt": end}}))
		orderSeries = append(orderSeries, count(config.SubscriptionOrdersCollection, bson.M{"status": "paid", "paid_at": bson.M{"$gte": start, "$lt": end}}))
	}

	recentStudents, _, _ := AdminListStudents("", "", "", "", 1, 5)
	if len(recentStudents) > 5 {
		recentStudents = recentStudents[:5]
	}

	recentSurveys := make([]map[string]interface{}, 0, 5)
	sc, err := config.StudentSurveysCollection.Find(ctx, bson.M{},
		options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}}).SetLimit(5))
	if err == nil {
		var surveys []models.StudentSurvey
		_ = sc.All(ctx, &surveys)
		sc.Close(ctx)
		discNames := map[string]string{}
		countryNames := map[string]string{}
		for _, s := range surveys {
			name := discNames[s.DisciplineID]
			if name == "" {
				var d models.Discipline
				if config.DisciplinesCollection.FindOne(ctx, bson.M{"_id": s.DisciplineID}).Decode(&d) == nil {
					name = d.Name
				}
				discNames[s.DisciplineID] = name
			}
			// CountryID is a raw ObjectID — the dashboard used to render it
			// verbatim instead of the country name.
			cname := countryNames[s.CountryID]
			if cname == "" {
				cname = surveyCountryName(ctx, s.CountryID)
				countryNames[s.CountryID] = cname
			}
			recentSurveys = append(recentSurveys, map[string]interface{}{
				"id": s.ID, "user_id": s.UserID, "country": cname,
				"discipline": name, "created_at": s.CreatedAt,
			})
		}
	}

	recentEnquiries := make([]models.AdminEnquiryRow, 0, 5)
	ec, err := config.EnquiriesCollection.Find(ctx, bson.M{},
		options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}}).SetLimit(5))
	if err == nil {
		var enquiries []models.Enquiry
		_ = ec.All(ctx, &enquiries)
		ec.Close(ctx)
		for _, e := range enquiries {
			recentEnquiries = append(recentEnquiries, models.AdminEnquiryRow{
				ID: e.ID, Name: e.Name, Email: e.Email, Subject: e.Subject,
				Status: e.Status, CreatedAt: e.CreatedAt,
			})
		}
	}

	return map[string]interface{}{
		"data_incomplete":      incomplete,
		"total_students":       totalStudents,
		"students_this_month":  studentsThisMonth,
		"students_last_month":  studentsLastMonth,
		"total_surveys":        totalSurveys,
		"surveys_this_month":   surveysThisMonth,
		"total_enquiries":      totalEnquiries,
		"new_enquiries":        newEnquiries,
		"active_subscriptions": activeSubs,
		"total_plans":          totalPlans,
		"revenue_total":        round2(paidRevenue),
		"revenue_currency":     "INR",
		"revenue_by_currency":  revenueByCurrency,
		"series": map[string]interface{}{
			"labels":   labels,
			"students": studentSeries,
			"surveys":  surveySeries,
			"payments": orderSeries,
		},
		"recent_students":  recentStudents,
		"recent_surveys":   recentSurveys,
		"recent_enquiries": recentEnquiries,
	}, nil
}

// SurveyHistoryPaged returns one page of the student's surveys plus the total
// that match the filters, so the table can paginate and search server-side.
func SurveyHistoryPaged(userID string, q ListQuery) ([]models.SurveyHistoryRow, int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	filter := bson.M{"user_id": userID}
	if clause := q.createdAtClause(); clause != nil {
		filter["created_at"] = clause
	}
	if q.Intake != "" {
		filter["intake_targeting"] = contains(q.Intake)
	}
	if q.Country != "" {
		filter["country_id"] = contains(q.Country)
	}

	// $and keeps the optional clauses from colliding with each other.
	var and []bson.M
	if q.Discipline != "" {
		// discipline_id is the legacy single value; discipline_ids is the list.
		and = append(and, bson.M{"$or": []bson.M{
			{"discipline_id": q.Discipline},
			{"discipline_ids": q.Discipline},
		}})
	}
	if rank := rankingClause(q.Ranking); rank != nil {
		and = append(and, rank)
	}
	if q.Q != "" {
		rx := contains(q.Q)
		and = append(and, bson.M{"$or": []bson.M{
			{"country_id": rx},
			{"discipline_id": rx},
			{"discipline_ids": rx},
			{"intake_targeting": rx},
			{"priorities": rx},
			{"answers": rx},
		}})
	}
	if len(and) > 0 {
		filter["$and"] = and
	}

	total, err := config.StudentSurveysCollection.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}

	cur, err := config.StudentSurveysCollection.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "created_at", Value: -1}}).
		SetSkip(q.Skip()).
		SetLimit(int64(q.PageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)

	surveys := make([]models.StudentSurvey, 0, q.PageSize)
	if err := cur.All(ctx, &surveys); err != nil {
		return nil, 0, err
	}

	ratings := map[string]models.SurveyRating{}
	if rc, err := config.SurveyRatingsCollection.Find(ctx, bson.M{"user_id": userID}); err == nil {
		defer rc.Close(ctx)
		for rc.Next(ctx) {
			var r models.SurveyRating
			if rc.Decode(&r) == nil {
				ratings[r.SurveyID] = r
			}
		}
	}

	disciplineNames := map[string]string{}
	out := make([]models.SurveyHistoryRow, 0, len(surveys))
	for _, s := range surveys {
		ids := surveyDisciplineIDs(&s)
		names := make([]string, 0, len(ids))
		for _, id := range ids {
			name, ok := disciplineNames[id]
			if !ok {
				var d models.Discipline
				if config.DisciplinesCollection.FindOne(ctx, bson.M{"_id": id}).Decode(&d) == nil {
					name = d.Name
				}
				disciplineNames[id] = name
			}
			if strings.TrimSpace(name) != "" {
				names = append(names, name)
			}
		}

		rank := normalizeRankFilter(s.RankFilter)
		if rank == nil {
			rank = rankFilterFromAnswers(s.Answers)
		}

		shortlist, _, _ := ShortlistFor(&s)
		out = append(out, models.SurveyHistoryRow{
			ID: s.ID, CountryID: s.CountryID, CountryName: surveyCountryName(ctx, s.CountryID),
			DisciplineID: s.DisciplineID, Discipline: strings.Join(names, ", "), Disciplines: names,
			RankTarget: rank.Label(),
			Intake:     s.IntakeTargeting, Priorities: s.Priorities,
			Shortlist: len(shortlist), Rating: ratings[s.ID].Rating,
			Comment: ratings[s.ID].Comment, CreatedAt: s.CreatedAt,
		})
	}
	return out, total, nil
}

// rankingClause maps the table's ranking filter onto the stored rank filter.
// Legacy rows carry only the answer text, so "any" must not exclude them.
func rankingClause(label string) bson.M {
	switch strings.ToLower(strings.TrimSpace(label)) {
	case "":
		return nil
	case "any":
		return bson.M{"$or": []bson.M{
			{"rank_filter": bson.M{"$exists": false}},
			{"rank_filter": nil},
			{"rank_filter.mode": ""},
		}}
	case "ai", "decide by ai":
		return bson.M{"rank_filter.mode": "ai"}
	case "range", "custom range":
		return bson.M{"rank_filter.mode": "range"}
	}
	if strings.HasPrefix(strings.ToLower(label), "top ") {
		var max int
		if _, err := fmt.Sscanf(strings.ToLower(label), "top %d", &max); err == nil && max > 0 {
			return bson.M{"rank_filter.mode": "top", "rank_filter.max": max}
		}
	}
	return nil
}

// SurveyFilterOptions returns the values this student can filter their own
// history by. It is built from their surveys, not the college catalogue: an
// older survey can reference a country that is no longer offered, and the
// filter must still be able to select it.
func SurveyFilterOptions(userID string) (map[string]interface{}, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	rawCountries, err := config.StudentSurveysCollection.Distinct(ctx, "country_id", bson.M{"user_id": userID})
	if err != nil {
		return nil, err
	}
	countries := make([]string, 0, len(rawCountries))
	for _, c := range rawCountries {
		if s := str(c); s != "" {
			countries = append(countries, s)
		}
	}
	sort.Strings(countries)

	rawIntakes, err := config.StudentSurveysCollection.Distinct(ctx, "intake_targeting", bson.M{"user_id": userID})
	if err != nil {
		return nil, err
	}
	intakes := make([]string, 0, len(rawIntakes))
	for _, v := range rawIntakes {
		if s := str(v); s != "" {
			intakes = append(intakes, s)
		}
	}
	sort.Strings(intakes)

	// discipline_ids is the modern field; discipline_id covers older rows.
	ids := map[string]bool{}
	for _, field := range []string{"discipline_ids", "discipline_id"} {
		raw, err := config.StudentSurveysCollection.Distinct(ctx, field, bson.M{"user_id": userID})
		if err != nil {
			continue
		}
		for _, v := range raw {
			if s := str(v); s != "" {
				ids[s] = true
			}
		}
	}

	disciplines := make([]models.Option, 0, len(ids))
	for id := range ids {
		name := id
		var d models.Discipline
		if config.DisciplinesCollection.FindOne(ctx, bson.M{"_id": id}).Decode(&d) == nil && strings.TrimSpace(d.Name) != "" {
			name = d.Name
		}
		disciplines = append(disciplines, models.Option{ID: id, Name: name})
	}
	sort.Slice(disciplines, func(i, j int) bool { return disciplines[i].Name < disciplines[j].Name })

	return map[string]interface{}{
		"countries":   countries,
		"intakes":     intakes,
		"disciplines": disciplines,
	}, nil
}
