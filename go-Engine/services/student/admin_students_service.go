package studentsvc

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"gobackend/config"
	"gobackend/models"
	authsvc "gobackend/services/auth"
	"gobackend/services/authstate"
	billingsvc "gobackend/services/billing"
	"gobackend/services/messaging"
	"gobackend/utils"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var (
	ErrStudentNotFound = errors.New("student not found")
	ErrStudentPlan     = errors.New("please choose a valid plan")
)

// AdminListStudents returns one page of student users with their latest plan,
// plus the total match count. Search/status/plan filtering and paging all run
// in MongoDB so the admin table stays fast as the user base grows.
func AdminListStudents(search, status, planID, verified string, page, limit int) ([]models.AdminStudentRow, int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	filter := bson.M{"role": "user"}
	if term := strings.TrimSpace(search); term != "" {
		rx := bson.M{"$regex": regexp.QuoteMeta(term), "$options": "i"}
		filter["$or"] = []bson.M{
			{"name": rx}, {"email": rx}, {"phone": rx}, {"country": rx},
		}
	}
	switch status {
	case "active":
		filter["is_disabled"] = bson.M{"$ne": true}
		filter["deleted_at"] = bson.M{"$exists": false}
	case "disabled":
		filter["is_disabled"] = true
		filter["deleted_at"] = bson.M{"$exists": false}
	case "deleted":
		filter["deleted_at"] = bson.M{"$exists": true}
	default:
		filter["deleted_at"] = bson.M{"$exists": false}
	}
	switch verified {
	case "true", "verified":
		filter["is_verified"] = true
	case "false", "unverified":
		filter["is_verified"] = bson.M{"$ne": true}
	}
	if planID != "" {
		// Match the plan shown in the table: a student's LATEST subscription.
		// Distinct("user_id") returned everyone who ever held the plan, so the
		// filter and the visible column contradicted each other.
		cur, err := config.UserSubscriptionsCollection.Aggregate(ctx, mongo.Pipeline{
			{{Key: "$sort", Value: bson.D{{Key: "created_at", Value: -1}}}},
			{{Key: "$group", Value: bson.M{
				"_id":  "$user_id",
				"plan": bson.M{"$first": "$subscription_id"},
			}}},
			{{Key: "$match", Value: bson.M{"plan": planID}}},
		})
		if err != nil {
			return nil, 0, err
		}
		strIDs := make([]string, 0)
		for cur.Next(ctx) {
			var row struct {
				ID string `bson:"_id"`
			}
			if cur.Decode(&row) == nil && row.ID != "" {
				strIDs = append(strIDs, row.ID)
			}
		}
		cur.Close(ctx)
		if len(strIDs) == 0 {
			return []models.AdminStudentRow{}, 0, nil
		}
		filter["_id"] = bson.M{"$in": strIDs}
	}

	total, err := config.UserCollection.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 100
	}

	cur, err := config.UserCollection.Find(ctx, filter,
		options.Find().
			SetSort(bson.D{{Key: "created_at", Value: -1}}).
			SetSkip(int64((page-1)*limit)).
			SetLimit(int64(limit)))
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)

	users := make([]models.User, 0)
	if err := cur.All(ctx, &users); err != nil {
		return nil, 0, err
	}

	// Batch the latest subscription + plan for the whole page. The old loop ran
	// up to three queries per student (subscription, plan, raw user doc), which
	// made a 500-row admin page issue ~1500 round trips.
	userIDs := make([]string, 0, len(users))
	for _, u := range users {
		userIDs = append(userIDs, u.ID)
	}
	latestSub := map[string]models.UserSubscription{}
	plans := map[string]models.SubscriptionDetail{}
	if len(userIDs) > 0 {
		subCur, subErr := config.UserSubscriptionsCollection.Find(ctx,
			bson.M{"user_id": bson.M{"$in": userIDs}},
			options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}}))
		if subErr == nil {
			var subs []models.UserSubscription
			if err := subCur.All(ctx, &subs); err == nil {
				planIDs := make([]string, 0)
				seenPlan := map[string]bool{}
				for _, s := range subs {
					if _, ok := latestSub[s.UserID]; !ok {
						latestSub[s.UserID] = s
					}
					if s.SubscriptionID != "" && !seenPlan[s.SubscriptionID] {
						seenPlan[s.SubscriptionID] = true
						planIDs = append(planIDs, s.SubscriptionID)
					}
				}
				if len(planIDs) > 0 {
					planCur, planErr := config.SubscriptionDetailsCollection.Find(ctx, bson.M{"_id": bson.M{"$in": planIDs}})
					if planErr == nil {
						var details []models.SubscriptionDetail
						if err := planCur.All(ctx, &details); err == nil {
							for _, p := range details {
								plans[p.ID] = p
							}
						}
					}
				}
			}
			subCur.Close(ctx)
		}
	}

	rows := make([]models.AdminStudentRow, 0, len(users))
	for _, u := range users {
		sub := latestSub[u.ID]
		plan := plans[sub.SubscriptionID]

		disabled := u.Disabled
		deleted := u.DeletedAt != nil
		var deletedAt time.Time
		if u.DeletedAt != nil {
			deletedAt = *u.DeletedAt
		}

		rows = append(rows, models.AdminStudentRow{
			ID:          u.ID,
			Name:        u.Name,
			Email:       u.Email,
			Phone:       u.Phone,
			Country:     u.Country,
			StudentType: u.StudentType,
			Age:         u.Age,
			Verified:    u.IsVerified,
			Disabled:    disabled,
			Deleted:     deleted,
			DeletedAt:   deletedAt,
			PlanID:      sub.SubscriptionID,
			PlanName:    plan.PlanName,
			PlanEnd:     formatDate(sub.PlanEndDate),
			CreatedAt:   u.CreatedAt,
			LastLogin:   u.LastLogin,
		})
	}
	return rows, total, nil
}

func AdminStudentDetailByID(id string) (*models.AdminStudentDetail, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	u, err := findUserByID(ctx, id)
	if err != nil {
		return nil, err
	}

	profile := map[string]interface{}{}
	var profileDoc bson.M
	if config.StudentProfilesCollection.FindOne(ctx, bson.M{"user_id": u.ID}).Decode(&profileDoc) == nil {
		if normalized, ok := utils.JSONSafe(profileDoc).(map[string]interface{}); ok {
			profile = normalized
		} else {
			profile = profileDoc
		}
	}

	used, _ := config.StudentSurveysCollection.CountDocuments(ctx, bson.M{"user_id": u.ID})
	sub, _ := CurrentSubscription(u.ID, used)

	// Latest plan row for the row summary.
	var subRow models.UserSubscription
	_ = config.UserSubscriptionsCollection.FindOne(ctx, bson.M{"user_id": u.ID},
		options.FindOne().SetSort(bson.D{{Key: "created_at", Value: -1}})).Decode(&subRow)
	var plan models.SubscriptionDetail
	if subRow.SubscriptionID != "" {
		_ = config.SubscriptionDetailsCollection.FindOne(ctx, bson.M{"_id": subRow.SubscriptionID}).Decode(&plan)
	}
	disabled := u.Disabled
	deleted := u.DeletedAt != nil
	var deletedAt time.Time
	if u.DeletedAt != nil {
		deletedAt = *u.DeletedAt
	}

	row := &models.AdminStudentRow{
		ID: u.ID, Name: u.Name, Email: u.Email, Phone: u.Phone, Country: u.Country,
		StudentType: u.StudentType, Age: u.Age, Verified: u.IsVerified, Disabled: disabled,
		Deleted: deleted, DeletedAt: deletedAt,
		PlanID: subRow.SubscriptionID, PlanName: plan.PlanName, PlanEnd: formatDate(subRow.PlanEndDate),
		CreatedAt: u.CreatedAt, LastLogin: u.LastLogin,
	}

	return &models.AdminStudentDetail{
		Student:       row,
		Profile:       profile,
		Subscription:  sub,
		Surveys:       adminSurveyRows(ctx, u.ID),
		CareerSurveys: adminCareerSurveyRows(ctx, u.ID),
		Tests:         adminTestRows(ctx, u.ID, 50),
		Enquiries:     adminEnquiryRows(ctx, u.ID),
		Orders:        adminOrderRows(ctx, u.ID),
	}, nil
}

func AdminSetStudentDisabled(id string, disabled bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	u, err := findUserByID(ctx, id)
	if err != nil {
		return err
	}
	update := bson.M{"$set": bson.M{
		"is_disabled": disabled,
		"updated_at":  time.Now().UTC(),
	}}
	if disabled {
		update["$inc"] = bson.M{"authVersion": 1}
	}
	_, err = config.UserCollection.UpdateOne(ctx, bson.M{"_id": u.ID}, update)
	if err == nil {
		authstate.Invalidate(ctx, u.ID)
	}
	return err
}

// AdminAssignPlan is the manual override used by super admins. It records a
// paid order for audit and activates the plan immediately.
func AdminAssignPlan(id, planID, method string) (*models.SubscriptionView, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	u, err := findUserByID(ctx, id)
	if err != nil {
		return nil, err
	}

	var plan models.SubscriptionDetail
	if err := config.SubscriptionDetailsCollection.FindOne(ctx, bson.M{"_id": planID}).Decode(&plan); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, ErrStudentPlan
		}
		return nil, err
	}

	now := time.Now().UTC()
	var current models.UserSubscription
	_ = config.UserSubscriptionsCollection.FindOne(ctx, bson.M{"user_id": u.ID, "status": "active"},
		options.FindOne().SetSort(bson.D{{Key: "created_at", Value: -1}})).Decode(&current)

	// Reserve the order number before touching access. If numbering fails the
	// student keeps their current plan and nothing is half-applied.
	orderNo, err := billingsvc.NextOrderNo(now)
	if err != nil {
		return nil, err
	}

	sub := models.UserSubscription{
		ID: newID(), UserID: u.ID, SubscriptionID: plan.ID,
		PlanStartDate: now, PlanEndDate: addPlanDuration(now, plan.PlanDuration, plan.DurationType),
		Status: "active", PaymentMethod: method,
		NextBillingDate: addPlanDuration(now, plan.PlanDuration, plan.DurationType),
		CreatedAt:       now,
	}
	if method == "" {
		sub.PaymentMethod = "admin"
	}
	// Insert the replacement FIRST; only then cancel the old rows. A failed
	// insert used to leave the student with no active plan at all.
	if _, err := config.UserSubscriptionsCollection.InsertOne(ctx, sub); err != nil {
		return nil, err
	}
	_, _ = config.UserSubscriptionsCollection.UpdateMany(ctx,
		bson.M{"user_id": u.ID, "status": "active", "_id": bson.M{"$ne": sub.ID}},
		bson.M{"$set": bson.M{"status": "cancelled", "canceled_at": now}})

	orderType := "change"
	if current.SubscriptionID == "" {
		orderType = "new"
	}
	if _, err := config.SubscriptionOrdersCollection.InsertOne(ctx, models.SubscriptionOrder{
		ID: newID(), OrderNo: orderNo, UserID: u.ID, UserEmail: u.Email, UserName: u.Name,
		PlanID: plan.ID, PlanName: plan.PlanName,
		FromPlanID: current.SubscriptionID, ChangeType: orderType,
		Amount: round2(plan.PlanAmount * (1 - plan.DiscountPercent/100)), Currency: "INR",
		Status: "paid", PaymentMethod: sub.PaymentMethod,
		CreatedAt: now, PaidAt: now, EffectiveAt: now,
	}); err != nil {
		return nil, err
	}

	used, _ := config.StudentSurveysCollection.CountDocuments(ctx, bson.M{"user_id": u.ID})
	return CurrentSubscription(u.ID, used)
}

// AdminResetStudentPassword sets a temporary password and returns it once.
func AdminResetStudentPassword(id string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	u, err := findUserByID(ctx, id)
	if err != nil {
		return "", err
	}

	raw := make([]byte, 9)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	temp := "Tru" + base64.RawURLEncoding.EncodeToString(raw) + "1a"
	hash, err := authsvc.HashPassword(temp)
	if err != nil {
		return "", err
	}

	_, err = config.UserCollection.UpdateOne(ctx, bson.M{"_id": u.ID}, bson.M{
		"$set": bson.M{"password": hash, "updated_at": time.Now().UTC(), "requirePasswordReset": true},
		"$inc": bson.M{"authVersion": 1},
	})
	if err != nil {
		return "", err
	}
	authstate.Invalidate(ctx, u.ID)
	// Best-effort delivery: the admin no longer has to read the password out
	// loud, and the student gets it in their own inbox.
	if strings.TrimSpace(u.Email) != "" {
		body := fmt.Sprintf("Hello %s,\n\nAn administrator reset your TRU password.\n\nTemporary password: %s\n\nSign in and change it immediately.", u.Name, temp)
		go func(to, name, msg string) {
			_ = messaging.NewEmailService().SendCustomStudentEmail(to, name, "Your temporary TRU password", msg)
		}(u.Email, u.Name, body)
	}
	return temp, nil
}

func findUserByID(ctx context.Context, id string) (*models.User, error) {
	var u models.User
	err := config.UserCollection.FindOne(ctx, bson.M{"_id": id}).Decode(&u)
	if err == nil {
		return &u, nil
	}
	if errors.Is(err, mongo.ErrNoDocuments) {
		if oid, convErr := primitive.ObjectIDFromHex(id); convErr == nil {
			if err2 := config.UserCollection.FindOne(ctx, bson.M{"_id": oid}).Decode(&u); err2 == nil {
				return &u, nil
			}
		}
		return nil, ErrStudentNotFound
	}
	return nil, err
}

func adminSurveyRows(ctx context.Context, userID string) []models.AdminSurveyRow {
	cur, err := config.StudentSurveysCollection.Find(ctx, bson.M{"user_id": userID},
		options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}}))
	if err != nil {
		return []models.AdminSurveyRow{}
	}
	defer cur.Close(ctx)

	surveys := make([]models.StudentSurvey, 0)
	_ = cur.All(ctx, &surveys)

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

	out := make([]models.AdminSurveyRow, 0, len(surveys))
	for _, s := range surveys {
		out = append(out, models.AdminSurveyRow{
			ID: s.ID, Country: s.CountryID, Discipline: s.DisciplineID,
			Intake: s.IntakeTargeting, Priorities: s.Priorities,
			Rating: ratings[s.ID].Rating, CreatedAt: s.CreatedAt,
		})
	}
	return out
}

// adminTestKinds maps each test slug to its registration + result collections.
var adminTestKinds = []struct {
	slug, label, collection, results string
}{
	{"mbti", "MBTI", "mbti_registrations", "mbti_results"},
	{"cognitive", "Cognitive", "cognitive_registrations", "cognitive_results"},
	{"psychometric", "Psychometric", "psychometric_registrations", "psychometric_results"},
	{"pescio", "PESCIO", "pescio_registrations", "pescio_results"},
	{"behavioral", "Behavioral", "behavioral_registrations", "behavioral_test_results"},
}

// adminTestRowsAll returns every registration for the student across all tests,
// newest first, enriched with result score + integrity/termination details.
func adminTestRowsAll(ctx context.Context, userID string, perCollection int) []models.AdminTestRow {
	if perCollection < 1 || perCollection > 500 {
		perCollection = 500
	}
	out := make([]models.AdminTestRow, 0)
	for _, k := range adminTestKinds {
		cur, err := config.TruDB.Collection(k.collection).Find(ctx, bson.M{"user_id": userID},
			options.Find().
				SetSort(bson.D{{Key: "created_at", Value: -1}}).
				SetLimit(int64(perCollection)))
		if err != nil {
			continue
		}
		for cur.Next(ctx) {
			var doc bson.M
			if cur.Decode(&doc) != nil {
				continue
			}
			row := models.AdminTestRow{
				ID:                bsonString(doc["_id"]),
				Slug:              k.slug,
				Label:             k.label,
				Status:            bsonString(doc["status"]),
				CreatedAt:         bsonTime(doc["created_at"]),
				ResultID:          bsonString(doc["result_id"]),
				AttemptID:         bsonString(doc["attempt_id"]),
				TerminationReason: bsonString(doc["termination_reason"]),
				TerminatedAt:      bsonTime(doc["terminated_at"]),
				ViolationCount:    int(bsonFloat(doc["violation_count"])),
				TabSwitches:       int(bsonFloat(doc["tab_switches"])),
			}
			row.Terminated = !row.TerminatedAt.IsZero() || row.Status == "terminated" ||
				row.TerminationReason != ""

			// Attach the result summary. Prefer result_id, then attempt_id.
			res := bson.M{}
			found := false
			if row.ResultID != "" {
				found = config.TruDB.Collection(k.results).FindOne(ctx, bson.M{"_id": row.ResultID}).Decode(&res) == nil
			}
			if !found && row.AttemptID != "" {
				found = config.TruDB.Collection(k.results).FindOne(ctx, bson.M{"attempt_id": row.AttemptID}).Decode(&res) == nil
			}
			if found {
				if row.ResultID == "" {
					row.ResultID = bsonString(res["_id"])
				}
				row.Score = int(bsonFloat(res["total_score"]))
				row.MaxScore = int(bsonFloat(res["max_score"]))
				row.Percentage = bsonFloat(res["percentage"])
				switch k.slug {
				case "mbti":
					row.Outcome = bsonString(res["mbti_type"])
				case "pescio":
					row.Outcome = bsonString(res["top_category"])
				}
			}
			out = append(out, row)
		}
		cur.Close(ctx)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}

func adminTestRows(ctx context.Context, userID string, limit int) []models.AdminTestRow {
	rows := adminTestRowsAll(ctx, userID, limit)
	if limit > 0 && len(rows) > limit {
		rows = rows[:limit]
	}
	return rows
}

// adminTestCount is the true total across the five registration collections,
// independent of how many rows a single page loads.
func adminTestCount(ctx context.Context, userID string) int64 {
	var total int64
	for _, k := range adminTestKinds {
		n, err := config.TruDB.Collection(k.collection).CountDocuments(ctx, bson.M{"user_id": userID})
		if err == nil {
			total += n
		}
	}
	return total
}

// AdminStudentTests returns one page of the student's full test history.
func AdminStudentTests(id string, page, limit int) ([]models.AdminTestRow, int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	u, err := findUserByID(ctx, id)
	if err != nil {
		return nil, 0, err
	}
	rows := adminTestRowsAll(ctx, u.ID, page*limit)
	total := adminTestCount(ctx, u.ID)
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 20
	}
	start := (page - 1) * limit
	if start >= len(rows) {
		return []models.AdminTestRow{}, total, nil
	}
	end := start + limit
	if end > len(rows) {
		end = len(rows)
	}
	return rows[start:end], total, nil
}

// AdminStudentUpdate is the editable subset of a student's profile.
type AdminStudentUpdate struct {
	Name        string `json:"name"`
	Email       string `json:"email"`
	Phone       string `json:"phone"`
	Country     string `json:"country"`
	StudentType string `json:"student_type"`
	Age         int    `json:"age"`
	Gender      string `json:"gender"`
	Address     string `json:"address"`
	City        string `json:"city"`
	State       string `json:"state"`
	Pincode     string `json:"pincode"`
}

var ErrStudentEmailTaken = errors.New("another account already uses that email")
var ErrStudentEmailInvalid = errors.New("enter a valid email address")
var ErrStudentNotArchived = errors.New("this student is not archived")

// AdminUpdateStudent edits the account + profile documents together so the
// student's dashboard, admin tables and email login all stay consistent.
func AdminUpdateStudent(id string, req AdminStudentUpdate) (*models.AdminStudentDetail, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	u, err := findUserByID(ctx, id)
	if err != nil {
		return nil, err
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = u.Name
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if email == "" {
		email = u.Email
	}
	if !strings.Contains(email, "@") {
		return nil, ErrStudentEmailInvalid
	}
	emailChanged := !strings.EqualFold(email, u.Email)
	if emailChanged {
		n, err := config.UserCollection.CountDocuments(ctx, bson.M{"email": email, "_id": bson.M{"$ne": u.ID}})
		if err != nil {
			return nil, err
		}
		if n > 0 {
			return nil, ErrStudentEmailTaken
		}
	}

	phone := strings.TrimSpace(req.Phone)
	if phone == "" {
		phone = u.Phone
	}
	country := strings.TrimSpace(req.Country)
	if country == "" {
		country = u.Country
	}
	age := req.Age
	if age <= 0 {
		age = u.Age
	}
	studentType := strings.TrimSpace(req.StudentType)
	if studentType == "" {
		studentType = u.StudentType
	}

	now := time.Now().UTC()
	userSet := bson.M{
		"name":         name,
		"email":        email,
		"phone":        phone,
		"country":      country,
		"student_type": studentType,
		"updated_at":   now,
	}
	if age > 0 {
		userSet["age"] = age
	}
	userUpdate := bson.M{"$set": userSet}
	if emailChanged {
		// A new address is unproven: force re-verification and invalidate the
		// tokens that still carry the old email.
		userSet["is_verified"] = false
		userUpdate["$inc"] = bson.M{"authVersion": 1}
	}
	if _, err := config.UserCollection.UpdateOne(ctx, bson.M{"_id": u.ID}, userUpdate); err != nil {
		return nil, err
	}
	if emailChanged {
		authstate.Invalidate(ctx, u.ID)
		_ = ResendVerification(u.ID)
	}

	profileSet := bson.M{
		"user_id":      u.ID,
		"email":        email,
		"full_name":    name,
		"phone_number": phone,
		"country":      country,
		"student_type": studentType,
		"updated_at":   now,
	}
	if age > 0 {
		profileSet["age"] = age
	}
	if req.Gender != "" {
		profileSet["gender"] = req.Gender
	}
	if req.Address != "" {
		profileSet["address"] = req.Address
	}
	if req.City != "" {
		profileSet["city"] = req.City
	}
	if req.State != "" {
		profileSet["state"] = req.State
	}
	if req.Pincode != "" {
		profileSet["postal_code"] = req.Pincode
	}
	_, _ = config.StudentProfilesCollection.UpdateOne(ctx, bson.M{"user_id": u.ID},
		bson.M{"$set": profileSet, "$setOnInsert": bson.M{"created_at": now}},
		options.Update().SetUpsert(true))

	// Keep the legacy student_details mirror in sync when it exists.
	_, _ = config.TruDB.Collection("student_details").UpdateOne(ctx, bson.M{"user_id": u.ID},
		bson.M{"$set": bson.M{
			"email": email, "phone": phone, "country": country,
			"age": age, "student_type": studentType, "updated_at": now,
		}})

	if emailChanged {
		moveStudentMirrorEmail(ctx, u.Email, email, now)
	}

	return AdminStudentDetailByID(u.ID)
}

// moveStudentMirrorEmail keeps the GRE mirror in step when an admin changes a
// student's login address. Without it the old address stayed on the mirror and
// the new one was never linked.
func moveStudentMirrorEmail(ctx context.Context, oldEmail, newEmail string, now time.Time) {
	if config.Client == nil || strings.TrimSpace(oldEmail) == "" || strings.TrimSpace(newEmail) == "" {
		return
	}
	_, _ = config.Client.Database("gre_db").Collection("users").UpdateOne(ctx,
		bson.M{"email": strings.ToLower(strings.TrimSpace(oldEmail)), "role": "student"},
		bson.M{"$set": bson.M{"email": newEmail, "updatedAt": now}},
		options.Update().SetCollation(&options.Collation{Locale: "en", Strength: 2}))
}

// AdminSetStudentVerified flips the manual email-verification flag.
func AdminSetStudentVerified(id string, verified bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	u, err := findUserByID(ctx, id)
	if err != nil {
		return err
	}
	_, err = config.UserCollection.UpdateOne(ctx, bson.M{"_id": u.ID}, bson.M{"$set": bson.M{
		"is_verified": verified,
		"updated_at":  time.Now().UTC(),
	}})
	return err
}

// AdminSoftDeleteStudent archives the account: it is hidden from lists, cannot
// log in, and every session is invalidated. The documents are kept so orders,
// test results and enquiries stay intact and the account can be restored.
func AdminSoftDeleteStudent(id string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	u, err := findUserByID(ctx, id)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	_, err = config.UserCollection.UpdateOne(ctx, bson.M{"_id": u.ID}, bson.M{
		"$set": bson.M{"deleted_at": now, "is_disabled": true, "updated_at": now},
		"$inc": bson.M{"authVersion": 1},
	})
	if err == nil {
		authstate.Invalidate(ctx, u.ID)
	}
	return err
}

// AdminRestoreStudent reverses AdminSoftDeleteStudent. Only an archived
// account can be restored: a plain "enable" must not silently undo a disable
// that was applied for abuse.
func AdminRestoreStudent(id string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	u, err := findUserByID(ctx, id)
	if err != nil {
		return err
	}
	if u.DeletedAt == nil {
		return ErrStudentNotArchived
	}
	res, err := config.UserCollection.UpdateOne(ctx,
		bson.M{"_id": u.ID, "deleted_at": bson.M{"$exists": true, "$ne": nil}},
		bson.M{
			"$unset": bson.M{"deleted_at": ""},
			"$set":   bson.M{"is_disabled": false, "updated_at": time.Now().UTC()},
		})
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return ErrStudentNotArchived
	}
	authstate.Invalidate(ctx, u.ID)
	return nil
}

// --- small bson helpers -------------------------------------------------

func bsonString(v interface{}) string {
	switch t := v.(type) {
	case string:
		return t
	case primitive.ObjectID:
		return t.Hex()
	default:
		return ""
	}
}

func bsonFloat(v interface{}) float64 {
	switch t := v.(type) {
	case int:
		return float64(t)
	case int32:
		return float64(t)
	case int64:
		return float64(t)
	case float64:
		return t
	case float32:
		return float64(t)
	default:
		return 0
	}
}

func bsonTime(v interface{}) time.Time {
	switch t := v.(type) {
	case time.Time:
		return t
	case primitive.DateTime:
		return t.Time()
	default:
		return time.Time{}
	}
}

func adminEnquiryRows(ctx context.Context, userID string) []models.AdminEnquiryRow {
	cur, err := config.EnquiriesCollection.Find(ctx, bson.M{"user_id": userID},
		options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}}))
	if err != nil {
		return []models.AdminEnquiryRow{}
	}
	defer cur.Close(ctx)

	enquiries := make([]models.Enquiry, 0)
	_ = cur.All(ctx, &enquiries)
	out := make([]models.AdminEnquiryRow, 0, len(enquiries))
	for _, e := range enquiries {
		out = append(out, models.AdminEnquiryRow{
			ID: e.ID, Name: e.Name, Email: e.Email, PhoneNumber: e.PhoneNumber,
			Subject: e.Subject, Message: e.Message, EnquireAbout: e.EnquireAbout,
			Status: e.Status, UniversityID: e.UniversityID, CreatedAt: e.CreatedAt,
		})
	}
	return out
}

func adminOrderRows(ctx context.Context, userID string) []models.SubscriptionOrder {
	cur, err := config.SubscriptionOrdersCollection.Find(ctx, bson.M{"user_id": userID},
		options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}}))
	if err != nil {
		return []models.SubscriptionOrder{}
	}
	defer cur.Close(ctx)
	out := make([]models.SubscriptionOrder, 0)
	_ = cur.All(ctx, &out)
	return out
}

func adminCareerSurveyRows(ctx context.Context, userID string) []models.AdminCareerSurveyRow {
	cur, err := config.CareerSurveyCollection.Find(ctx, bson.M{"user_id": userID},
		options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}}))
	if err != nil {
		return []models.AdminCareerSurveyRow{}
	}
	defer cur.Close(ctx)

	var user models.User
	_ = config.UserCollection.FindOne(ctx, bson.M{"_id": userID}).Decode(&user)

	responses := make([]models.CareerSurveyResponse, 0)
	_ = cur.All(ctx, &responses)
	out := make([]models.AdminCareerSurveyRow, 0, len(responses))
	for _, r := range responses {
		top := ""
		if len(r.TopCategories) > 0 {
			top = r.TopCategories[0].Code
		}
		out = append(out, models.AdminCareerSurveyRow{
			ID: r.ID, UserID: r.UserID, StudentName: user.Name, StudentEmail: user.Email,
			Answered: len(r.Answers), TopCategory: top, CreatedAt: r.CreatedAt,
		})
	}
	return out
}
