package studentsvc

import (
	"context"
	"errors"
	"math"
	"regexp"
	"strings"
	"time"

	"gobackend/config"
	"gobackend/models"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var (
	ErrPlanNotFound = errors.New("plan not found")
	ErrPlanInactive = errors.New("this plan is not available")
	ErrPlanName     = errors.New("please enter a plan name")
	ErrPlanAmount   = errors.New("plan amount must be zero or more")
	ErrPlanDuration = errors.New("plan duration must be greater than zero")
	ErrPlanExists   = errors.New("a plan with this name already exists")
	ErrPlanStatus   = errors.New("plan status must be active or inactive")
)

// AdminListPlans returns every plan, cheapest first — the same unordered list
// the Blade admin table rendered.
func AdminListPlans(query string, page, limit int) ([]models.SubscriptionDetail, int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	filter := bson.M{}
	if term := strings.TrimSpace(query); term != "" {
		filter["plan_name"] = bson.M{"$regex": regexp.QuoteMeta(term), "$options": "i"}
	}

	total, err := config.SubscriptionDetailsCollection.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 500
	}

	cur, err := config.SubscriptionDetailsCollection.Find(ctx, filter,
		options.Find().
			SetSort(bson.D{{Key: "plan_amount", Value: 1}, {Key: "plan_name", Value: 1}}).
			SetSkip(int64((page-1)*limit)).
			SetLimit(int64(limit)))
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)

	plans := make([]models.SubscriptionDetail, 0)
	if err := cur.All(ctx, &plans); err != nil {
		return nil, 0, err
	}
	for i := range plans {
		n, _ := config.UserSubscriptionsCollection.CountDocuments(ctx, bson.M{"subscription_id": plans[i].ID})
		plans[i].SubscriberCount = n
	}
	return plans, total, nil
}

func CreatePlan(req models.PlanUpsertRequest) (*models.SubscriptionDetail, error) {
	name, err := validatePlan(req)
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	exists, err := planNameExists(ctx, name, "")
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, ErrPlanExists
	}

	status := normalisePlanStatus(req.PlanStatus)
	plan := &models.SubscriptionDetail{
		ID:                    newID(),
		PlanName:              name,
		PlanAmount:            req.PlanAmount,
		PlanDetails:           strings.TrimSpace(req.PlanDetails),
		PlanStatus:            status,
		PlanDuration:          req.PlanDuration,
		DurationType:          strings.TrimSpace(req.DurationType),
		DiscountPercent:       req.DiscountPercent,
		FindYourFitLimit:      req.FindYourFitLimit,
		SearchUniversityLimit: req.SearchUniversityLimit,
		Features:              req.Features,
	}
	if plan.DurationType == "" {
		plan.DurationType = "months"
	}
	if _, err := config.SubscriptionDetailsCollection.InsertOne(ctx, plan); err != nil {
		return nil, err
	}
	return plan, nil
}

func UpdatePlan(id string, req models.PlanUpsertRequest) (*models.SubscriptionDetail, error) {
	name, err := validatePlan(req)
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var plan models.SubscriptionDetail
	if err := config.SubscriptionDetailsCollection.FindOne(ctx, bson.M{"_id": id}).Decode(&plan); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, ErrPlanNotFound
		}
		return nil, err
	}

	exists, err := planNameExists(ctx, name, id)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, ErrPlanExists
	}

	plan.PlanName = name
	plan.PlanAmount = req.PlanAmount
	plan.PlanDetails = strings.TrimSpace(req.PlanDetails)
	plan.PlanStatus = normalisePlanStatus(req.PlanStatus)
	plan.PlanDuration = req.PlanDuration
	plan.DurationType = strings.TrimSpace(req.DurationType)
	if plan.DurationType == "" {
		plan.DurationType = "months"
	}
	plan.DiscountPercent = req.DiscountPercent
	plan.FindYourFitLimit = req.FindYourFitLimit
	plan.SearchUniversityLimit = req.SearchUniversityLimit
	plan.Features = req.Features

	if _, err := config.SubscriptionDetailsCollection.UpdateOne(ctx, bson.M{"_id": id}, bson.M{"$set": plan}); err != nil {
		return nil, err
	}
	return &plan, nil
}

func SetPlanStatus(id, status string) error {
	// An explicit toggle must not silently turn a typo into "active".
	normalised := strings.ToLower(strings.TrimSpace(status))
	if normalised != "active" && normalised != "inactive" {
		return ErrPlanStatus
	}
	status = normalised

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	res, err := config.SubscriptionDetailsCollection.UpdateOne(ctx, bson.M{"_id": id}, bson.M{"$set": bson.M{"plan_status": status}})
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return ErrPlanNotFound
	}
	return nil
}

// DeletePlan mirrors Laravel's cascade: removing a plan also removes the
// subscriptions that pointed at it.
var ErrPlanInUse = errors.New("this plan has subscribers; deactivate it instead")

func DeletePlan(id string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if n, err := config.UserSubscriptionsCollection.CountDocuments(ctx, bson.M{"subscription_id": id}); err == nil && n > 0 {
		return ErrPlanInUse
	}

	res, err := config.SubscriptionDetailsCollection.DeleteOne(ctx, bson.M{"_id": id})
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
		return ErrPlanNotFound
	}
	if _, err := config.UserSubscriptionsCollection.DeleteMany(ctx, bson.M{"subscription_id": id}); err != nil {
		return err
	}
	return nil
}

// ListPlansForStudent returns the plan cards: every active plan plus the
// student's current plan (even when it has since been deactivated).
func ListPlansForStudent(userID string) ([]models.PlanOption, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	currentID := ""
	var sub models.UserSubscription
	err := config.UserSubscriptionsCollection.FindOne(ctx, bson.M{"user_id": userID},
		options.FindOne().SetSort(bson.D{{Key: "created_at", Value: -1}})).Decode(&sub)
	if err == nil {
		currentID = sub.SubscriptionID
	} else if !errors.Is(err, mongo.ErrNoDocuments) {
		return nil, err
	}

	filter := bson.M{"plan_status": bson.M{"$ne": "inactive"}}
	if currentID != "" {
		filter = bson.M{"$or": []bson.M{
			{"plan_status": bson.M{"$ne": "inactive"}},
			{"_id": currentID},
		}}
	}

	cur, err := config.SubscriptionDetailsCollection.Find(ctx, filter,
		options.Find().SetSort(bson.D{{Key: "plan_amount", Value: 1}, {Key: "plan_name", Value: 1}}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)

	plans := make([]models.SubscriptionDetail, 0)
	if err := cur.All(ctx, &plans); err != nil {
		return nil, err
	}

	out := make([]models.PlanOption, 0, len(plans))
	for _, p := range plans {
		out = append(out, models.PlanOption{
			ID:                    p.ID,
			PlanName:              p.PlanName,
			PlanAmount:            p.PlanAmount,
			FinalAmount:           round2(p.PlanAmount * (1 - p.DiscountPercent/100)),
			PlanDetails:           p.PlanDetails,
			PlanStatus:            p.PlanStatus,
			PlanDuration:          p.PlanDuration,
			DurationType:          p.DurationType,
			DiscountPercent:       p.DiscountPercent,
			FindYourFitLimit:      p.FindYourFitLimit,
			SearchUniversityLimit: p.SearchUniversityLimit,
			Features:              p.Features,
			IsCurrent:             p.ID == currentID,
		})
	}
	return out, nil
}

// ChangePlan records a plan switch. The old Laravel app had no payment gateway
// (the pricing buttons were inert), so billing here is recorded honestly with
// the payment method supplied by the caller — no fake "paid" state.
func ChangePlan(userID string, req models.PlanChangeRequest) (*models.SubscriptionView, error) {
	planID := strings.TrimSpace(req.PlanID)
	if planID == "" {
		return nil, ErrPlanNotFound
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var plan models.SubscriptionDetail
	if err := config.SubscriptionDetailsCollection.FindOne(ctx, bson.M{"_id": planID}).Decode(&plan); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, ErrPlanNotFound
		}
		return nil, err
	}
	if strings.EqualFold(plan.PlanStatus, "inactive") {
		return nil, ErrPlanInactive
	}

	now := time.Now().UTC()
	if _, err := config.UserSubscriptionsCollection.UpdateMany(ctx,
		bson.M{"user_id": userID, "status": "active"},
		bson.M{"$set": bson.M{"status": "cancelled", "canceled_at": now}},
	); err != nil {
		return nil, err
	}

	method := strings.TrimSpace(req.PaymentMethod)
	if method == "" {
		method = "offline"
	}

	sub := models.UserSubscription{
		ID:              newID(),
		UserID:          userID,
		SubscriptionID:  plan.ID,
		PlanStartDate:   now,
		PlanEndDate:     addPlanDuration(now, plan.PlanDuration, plan.DurationType),
		Status:          "active",
		PaymentMethod:   method,
		NextBillingDate: addPlanDuration(now, plan.PlanDuration, plan.DurationType),
		CreatedAt:       now,
	}
	if _, err := config.UserSubscriptionsCollection.InsertOne(ctx, sub); err != nil {
		return nil, err
	}

	surveysUsed, _ := config.StudentSurveysCollection.CountDocuments(ctx, bson.M{"user_id": userID})
	return CurrentSubscription(userID, surveysUsed)
}

func SubscriptionHistory(userID string) ([]models.SubscriptionHistoryRow, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	cur, err := config.UserSubscriptionsCollection.Find(ctx, bson.M{"user_id": userID},
		options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)

	subs := make([]models.UserSubscription, 0)
	if err := cur.All(ctx, &subs); err != nil {
		return nil, err
	}

	rows := make([]models.SubscriptionHistoryRow, 0, len(subs))
	for _, s := range subs {
		var plan models.SubscriptionDetail
		_ = config.SubscriptionDetailsCollection.FindOne(ctx, bson.M{"_id": s.SubscriptionID}).Decode(&plan)
		rows = append(rows, models.SubscriptionHistoryRow{
			ID:            s.ID,
			PlanID:        s.SubscriptionID,
			PlanName:      plan.PlanName,
			PlanAmount:    plan.PlanAmount,
			DurationType:  plan.DurationType,
			PlanDuration:  plan.PlanDuration,
			StartDate:     formatDate(s.PlanStartDate),
			EndDate:       formatDate(s.PlanEndDate),
			Status:        s.Status,
			PaymentMethod: s.PaymentMethod,
			CreatedAt:     formatDate(s.CreatedAt),
		})
	}
	return rows, nil
}

func validatePlan(req models.PlanUpsertRequest) (string, error) {
	name := strings.TrimSpace(req.PlanName)
	if name == "" {
		return "", ErrPlanName
	}
	if req.PlanAmount < 0 {
		return "", ErrPlanAmount
	}
	if req.PlanDuration <= 0 {
		return "", ErrPlanDuration
	}
	return name, nil
}

func planNameExists(ctx context.Context, name, exceptID string) (bool, error) {
	filter := bson.M{"plan_name": bson.M{"$regex": "^" + regexpQuote(name) + "$", "$options": "i"}}
	if exceptID != "" {
		filter["_id"] = bson.M{"$ne": exceptID}
	}
	n, err := config.SubscriptionDetailsCollection.CountDocuments(ctx, filter)
	return n > 0, err
}

func normalisePlanStatus(status string) string {
	if strings.EqualFold(strings.TrimSpace(status), "inactive") {
		return "inactive"
	}
	return "active"
}

func addPlanDuration(start time.Time, amount int, unit string) time.Time {
	if amount <= 0 {
		return time.Time{}
	}
	switch u := strings.ToLower(strings.TrimSpace(unit)); {
	case strings.Contains(u, "year"):
		return start.AddDate(amount, 0, 0)
	case strings.Contains(u, "month"):
		return start.AddDate(0, amount, 0)
	case strings.Contains(u, "week"):
		return start.AddDate(0, 0, amount*7)
	case strings.Contains(u, "day"):
		return start.AddDate(0, 0, amount)
	default:
		return start.AddDate(0, amount, 0)
	}
}

func round2(f float64) float64 {
	return math.Round(f*100) / 100
}
