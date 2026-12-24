package studentsvc

import (
	"context"
	"errors"
	"regexp"
	"sort"
	"strings"
	"time"

	"gobackend/config"
	"gobackend/models"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var ErrSurveyAdminNotFound = errors.New("survey not found")

// AdminListSurveys returns one page of Find Your Fit submissions with the
// student identity, resolved country/discipline names and the student's rating.
// AdminSurveyFilters carries every filter the admin survey table accepts.
type AdminSurveyFilters struct {
	Query      string
	Country    string // country_id stored on the survey (country name, "all", "")
	Discipline string // discipline slug
	Intake     string // exact intake_targeting value
	Year       string // 4-digit intake year
	From       string // YYYY-MM-DD submission date lower bound
	To         string // YYYY-MM-DD submission date upper bound (inclusive)
}

func surveyUserIDsMatching(ctx context.Context, rx bson.M) []string {
	uc, err := config.UserCollection.Find(ctx, bson.M{"$or": []bson.M{{"name": rx}, {"email": rx}}},
		options.Find().SetProjection(bson.M{"_id": 1}).SetLimit(2000))
	if err != nil {
		return nil
	}
	defer uc.Close(ctx)
	ids := make([]string, 0)
	for uc.Next(ctx) {
		var u struct {
			ID string `bson:"_id"`
		}
		if uc.Decode(&u) == nil && u.ID != "" {
			ids = append(ids, u.ID)
		}
	}
	return ids
}

func AdminListSurveys(f AdminSurveyFilters, page, limit int) ([]models.AdminSurveyListRow, int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	filter := bson.M{}
	and := make([]bson.M, 0, 6)
	if term := strings.TrimSpace(f.Query); term != "" {
		rx := bson.M{"$regex": regexp.QuoteMeta(term), "$options": "i"}
		or := []bson.M{{"intake_targeting": rx}, {"country_id": rx}}
		// Student name/email match.
		if ids := surveyUserIDsMatching(ctx, rx); len(ids) > 0 {
			or = append(or, bson.M{"user_id": bson.M{"$in": ids}})
		}
		// Discipline display names ("Business, Management & Logistics") do not
		// match their slug (business-management) as text, so resolve them.
		if slugs := disciplineSlugsMatching(ctx, rx); len(slugs) > 0 {
			or = append(or, bson.M{"discipline_id": bson.M{"$in": slugs}})
		}
		and = append(and, bson.M{"$or": or})
	}
	if c := strings.TrimSpace(f.Country); c != "" && !strings.EqualFold(c, "all-countries") {
		and = append(and, bson.M{"country_id": c})
	}
	if d := strings.TrimSpace(f.Discipline); d != "" && !strings.EqualFold(d, "all") {
		and = append(and, bson.M{"discipline_id": d})
	}
	if i := strings.TrimSpace(f.Intake); i != "" && !strings.EqualFold(i, "all") {
		and = append(and, bson.M{"intake_targeting": i})
	}
	if y := strings.TrimSpace(f.Year); y != "" {
		and = append(and, bson.M{"intake_targeting": bson.M{"$regex": regexp.QuoteMeta(y)}})
	}
	if from, ok := parseSurveyDay(f.From, false); ok {
		and = append(and, bson.M{"created_at": bson.M{"$gte": from}})
	}
	if to, ok := parseSurveyDay(f.To, true); ok {
		and = append(and, bson.M{"created_at": bson.M{"$lte": to}})
	}
	if len(and) > 0 {
		filter["$and"] = and
	}

	total, err := config.StudentSurveysCollection.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 20
	}

	cur, err := config.StudentSurveysCollection.Find(ctx, filter,
		options.Find().
			SetSort(bson.D{{Key: "created_at", Value: -1}}).
			SetSkip(int64((page-1)*limit)).
			SetLimit(int64(limit)))
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)

	surveys := make([]models.StudentSurvey, 0)
	if err := cur.All(ctx, &surveys); err != nil {
		return nil, 0, err
	}

	userIDs := make([]string, 0, len(surveys))
	surveyIDs := make([]string, 0, len(surveys))
	for _, s := range surveys {
		userIDs = append(userIDs, s.UserID)
		surveyIDs = append(surveyIDs, s.ID)
	}

	users := map[string]models.User{}
	if len(userIDs) > 0 {
		uc, err := config.UserCollection.Find(ctx, bson.M{"_id": bson.M{"$in": userIDs}})
		if err == nil {
			for uc.Next(ctx) {
				var u models.User
				if uc.Decode(&u) == nil {
					users[u.ID] = u
				}
			}
			uc.Close(ctx)
		}
	}

	ratings := map[string]models.SurveyRating{}
	if len(surveyIDs) > 0 {
		rc, err := config.SurveyRatingsCollection.Find(ctx, bson.M{"survey_id": bson.M{"$in": surveyIDs}})
		if err == nil {
			for rc.Next(ctx) {
				var r models.SurveyRating
				if rc.Decode(&r) == nil {
					ratings[r.SurveyID] = r
				}
			}
			rc.Close(ctx)
		}
	}

	discNames := map[string]string{}
	countryNames := map[string]string{}
	rows := make([]models.AdminSurveyListRow, 0, len(surveys))
	for _, s := range surveys {
		name := discNames[s.DisciplineID]
		if name == "" {
			var d models.Discipline
			if config.DisciplinesCollection.FindOne(ctx, bson.M{"_id": s.DisciplineID}).Decode(&d) == nil {
				name = d.Name
			}
			discNames[s.DisciplineID] = name
		}
		cname := countryNames[s.CountryID]
		if cname == "" {
			cname = surveyCountryName(ctx, s.CountryID)
			countryNames[s.CountryID] = cname
		}
		u := users[s.UserID]
		studentName := u.Name
		if studentName == "" {
			studentName = u.Email
		}
		rating := ratings[s.ID]
		rows = append(rows, models.AdminSurveyListRow{
			ID: s.ID, UserID: s.UserID,
			StudentName: studentName, StudentEmail: u.Email,
			Country: cname, Discipline: name, Intake: s.IntakeTargeting,
			Priorities: s.Priorities, Rating: rating.Rating, RatingComment: rating.Comment,
			CreatedAt: s.CreatedAt,
		})
	}
	return rows, total, nil
}

// AdminSurveyDetail returns one submission with answers, shortlist, chart,
// rating and the student identity. It is not scoped to a user so admins can
// open any student's survey.
func AdminSurveyDetail(id string) (map[string]interface{}, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	var survey models.StudentSurvey
	err := config.StudentSurveysCollection.FindOne(ctx, bson.M{"_id": id}).Decode(&survey)
	if errors.Is(err, mongo.ErrNoDocuments) {
		if oid, convErr := primitive.ObjectIDFromHex(id); convErr == nil {
			err = config.StudentSurveysCollection.FindOne(ctx, bson.M{"_id": oid}).Decode(&survey)
		}
	}
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, ErrSurveyAdminNotFound
		}
		return nil, err
	}

	var user models.User
	_ = config.UserCollection.FindOne(ctx, bson.M{"_id": survey.UserID}).Decode(&user)

	var rating models.SurveyRating
	ratingErr := config.SurveyRatingsCollection.FindOne(ctx,
		bson.M{"survey_id": survey.ID, "user_id": survey.UserID}).Decode(&rating)
	if ratingErr != nil && !errors.Is(ratingErr, mongo.ErrNoDocuments) {
		return nil, ratingErr
	}

	shortlist, chart, _ := ShortlistFor(&survey)

	discipline := ""
	var d models.Discipline
	if config.DisciplinesCollection.FindOne(ctx, bson.M{"_id": survey.DisciplineID}).Decode(&d) == nil {
		discipline = d.Name
	}

	out := map[string]interface{}{
		"id":            survey.ID,
		"user_id":       survey.UserID,
		"student_name":  user.Name,
		"student_email": user.Email,
		"country":       surveyCountryName(ctx, survey.CountryID),
		"discipline":    discipline,
		"intake":        survey.IntakeTargeting,
		"priorities":    survey.Priorities,
		"answers":       survey.Answers,
		"shortlist":     shortlist,
		"chart":         chart,
		"created_at":    survey.CreatedAt,
	}
	if ratingErr == nil {
		out["rating"] = rating
	}
	return out, nil
}

// AdminListCareerSurveys returns one page of career-interest submissions.
// status may be "unread" (never opened) or "read".
func AdminListCareerSurveys(query, status string, page, limit int) ([]models.AdminCareerSurveyRow, int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	filter := bson.M{}
	if term := strings.TrimSpace(query); term != "" {
		rx := bson.M{"$regex": regexp.QuoteMeta(term), "$options": "i"}
		filter["user_id"] = bson.M{"$in": surveyUserIDsMatching(ctx, rx)}
	}
	if st := strings.ToLower(strings.TrimSpace(status)); st == "unread" {
		filter["$or"] = []bson.M{{"viewed_at": bson.M{"$exists": false}}, {"viewed_at": nil}}
	} else if st == "read" {
		filter["viewed_at"] = bson.M{"$ne": nil}
	}

	total, err := config.CareerSurveyCollection.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 20
	}

	cur, err := config.CareerSurveyCollection.Find(ctx, filter,
		options.Find().
			SetSort(bson.D{{Key: "created_at", Value: -1}}).
			SetSkip(int64((page-1)*limit)).
			SetLimit(int64(limit)))
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)

	responses := make([]models.CareerSurveyResponse, 0)
	if err := cur.All(ctx, &responses); err != nil {
		return nil, 0, err
	}

	userIDs := make([]string, 0, len(responses))
	for _, r := range responses {
		userIDs = append(userIDs, r.UserID)
	}
	users := map[string]models.User{}
	if len(userIDs) > 0 {
		uc, err := config.UserCollection.Find(ctx, bson.M{"_id": bson.M{"$in": userIDs}})
		if err == nil {
			for uc.Next(ctx) {
				var u models.User
				if uc.Decode(&u) == nil {
					users[u.ID] = u
				}
			}
			uc.Close(ctx)
		}
	}

	rows := make([]models.AdminCareerSurveyRow, 0, len(responses))
	for _, r := range responses {
		u := users[r.UserID]
		name := u.Name
		if name == "" {
			name = u.Email
		}
		top := ""
		if len(r.TopCategories) > 0 {
			top = r.TopCategories[0].Code
		}
		rows = append(rows, models.AdminCareerSurveyRow{
			ID: r.ID, UserID: r.UserID, StudentName: name, StudentEmail: u.Email,
			Answered: len(r.Answers), TopCategory: top, CreatedAt: r.CreatedAt,
			ViewedAt: r.ViewedAt, ViewedBy: r.ViewedBy,
		})
	}
	return rows, total, nil
}

// AdminCareerSurveyDetail returns the full result document plus student identity.
func AdminCareerSurveyDetail(id string) (map[string]interface{}, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	var resp models.CareerSurveyResponse
	err := config.CareerSurveyCollection.FindOne(ctx, bson.M{"_id": id}).Decode(&resp)
	if errors.Is(err, mongo.ErrNoDocuments) {
		if oid, convErr := primitive.ObjectIDFromHex(id); convErr == nil {
			err = config.CareerSurveyCollection.FindOne(ctx, bson.M{"_id": oid}).Decode(&resp)
		}
	}
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, ErrSurveyAdminNotFound
		}
		return nil, err
	}

	var user models.User
	_ = config.UserCollection.FindOne(ctx, bson.M{"_id": resp.UserID}).Decode(&user)

	return map[string]interface{}{
		"id":             resp.ID,
		"user_id":        resp.UserID,
		"student_name":   user.Name,
		"student_email":  user.Email,
		"answers":        resp.Answers,
		"results":        resp.Results,
		"top_categories": resp.TopCategories,
		"created_at":     resp.CreatedAt,
	}, nil
}

// parseSurveyDay parses a YYYY-MM-DD filter. The upper bound is inclusive.
func parseSurveyDay(v string, endOfDay bool) (time.Time, bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return time.Time{}, false
	}
	t, err := time.Parse("2006-01-02", v)
	if err != nil {
		return time.Time{}, false
	}
	if endOfDay {
		t = t.Add(24*time.Hour - time.Nanosecond)
	}
	return t.UTC(), true
}

// disciplineSlugsMatching resolves discipline display names to their slugs for
// the global survey search.
func disciplineSlugsMatching(ctx context.Context, rx bson.M) []string {
	cur, err := config.DisciplinesCollection.Find(ctx, bson.M{"name": rx},
		options.Find().SetProjection(bson.M{"_id": 1}).SetLimit(500))
	if err != nil {
		return nil
	}
	defer cur.Close(ctx)
	out := make([]string, 0)
	for cur.Next(ctx) {
		var d struct {
			ID string `bson:"_id"`
		}
		if cur.Decode(&d) == nil && d.ID != "" {
			out = append(out, d.ID)
		}
	}
	return out
}

// AdminSurveyFacets returns the dropdown values for the survey filters.
func AdminSurveyFacets() (map[string]interface{}, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	distinctStrings := func(field string) []string {
		raw, err := config.StudentSurveysCollection.Distinct(ctx, field, bson.M{})
		if err != nil {
			return nil
		}
		out := make([]string, 0, len(raw))
		for _, v := range raw {
			if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, s)
			}
		}
		sort.Strings(out)
		return out
	}

	countries := distinctStrings("country_id")
	intakes := distinctStrings("intake_targeting")
	discIDs := distinctStrings("discipline_id")

	disciplines := make([]map[string]string, 0, len(discIDs))
	if len(discIDs) > 0 {
		cur, err := config.DisciplinesCollection.Find(ctx,
			bson.M{"_id": bson.M{"$in": discIDs}}, options.Find().SetProjection(bson.M{"name": 1}))
		if err == nil {
			for cur.Next(ctx) {
				var d struct {
					ID   string `bson:"_id"`
					Name string `bson:"name"`
				}
				if cur.Decode(&d) == nil {
					disciplines = append(disciplines, map[string]string{"id": d.ID, "name": d.Name})
				}
			}
			cur.Close(ctx)
		}
		sort.Slice(disciplines, func(i, j int) bool { return disciplines[i]["name"] < disciplines[j]["name"] })
	}

	yearSet := map[string]struct{}{}
	yearRe := regexp.MustCompile(`\b(20[0-9]{2})\b`)
	for _, in := range intakes {
		if m := yearRe.FindStringSubmatch(in); len(m) == 2 {
			yearSet[m[1]] = struct{}{}
		}
	}
	years := make([]string, 0, len(yearSet))
	for y := range yearSet {
		years = append(years, y)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(years)))

	return map[string]interface{}{
		"countries":   countries,
		"disciplines": disciplines,
		"intakes":     intakes,
		"years":       years,
	}, nil
}

// MarkCareerSurveyViewed records the first admin open so the list can show an
// unread/read filter.
func MarkCareerSurveyViewed(id, by string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	set := bson.M{"viewed_at": time.Now().UTC(), "viewed_by": by}
	res, err := config.CareerSurveyCollection.UpdateOne(ctx, bson.M{"_id": id}, bson.M{"$set": set})
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		if oid, convErr := primitive.ObjectIDFromHex(id); convErr == nil {
			_, err = config.CareerSurveyCollection.UpdateOne(ctx, bson.M{"_id": oid}, bson.M{"$set": set})
		}
	}
	return err
}
