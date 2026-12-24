package studentsvc

import (
	"context"
	"errors"
	"math"
	"strings"
	"time"

	"gobackend/config"
	"gobackend/models"
	"gobackend/services/messaging"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// CurrentSubscription returns the newest plan attached to the user, or nil
// when there is none (the dashboard then shows N/A exactly like the Blade
// view). A scheduled downgrade is applied lazily: once its effective date has
// passed, the current row is closed and the pending plan becomes active.
func CurrentSubscription(userID string, surveysUsed int64) (*models.SubscriptionView, error) {
	_, _ = ExpireLapsedSubscriptions()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var sub models.UserSubscription
	// Prefer the active subscription; a cancelled or expired row must never be
	// presented as the student's current plan (nor feed its limits to the UI).
	err := config.UserSubscriptionsCollection.FindOne(ctx,
		bson.M{"user_id": userID, "status": "active"},
		options.FindOne().SetSort(bson.D{{Key: "created_at", Value: -1}})).Decode(&sub)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return freePlanView(ctx, userID, surveysUsed)
		}
		return nil, err
	}

	if applied, err := applyPendingSubscription(ctx, sub); err != nil {
		return nil, err
	} else if applied != nil {
		sub = *applied
	}

	var plan models.SubscriptionDetail
	planErr := config.SubscriptionDetailsCollection.FindOne(ctx, bson.M{"_id": sub.SubscriptionID}).Decode(&plan)
	if planErr != nil && !errors.Is(planErr, mongo.ErrNoDocuments) {
		return nil, planErr
	}

	planMissing := errors.Is(planErr, mongo.ErrNoDocuments)
	planInactive := !planMissing && plan.PlanStatus != "" && !strings.EqualFold(plan.PlanStatus, "active")

	view := &models.SubscriptionView{
		PlanID:            sub.SubscriptionID,
		PlanName:          plan.PlanName,
		PlanAmount:        plan.PlanAmount,
		PlanDetails:       plan.PlanDetails,
		PlanStartDate:     formatDate(sub.PlanStartDate),
		PlanEndDate:       formatDate(sub.PlanEndDate),
		PlanDuration:      plan.PlanDuration,
		DurationType:      plan.DurationType,
		DiscountPercent:   plan.DiscountPercent,
		Status:            sub.Status,
		PaymentMethod:     sub.PaymentMethod,
		CancelAtPeriodEnd: sub.CancelAtPeriodEnd,
		SurveysUsed:       int(surveysUsed),
	}
	if planMissing || planInactive {
		// The plan was deleted or deactivated while the student still has a
		// paid period. Never render a blank ₹0 plan card: surface the state
		// and keep access until the paid end date.
		view.Discontinued = true
		view.PlanName = "Plan discontinued"
		view.PlanAmount = 0
		view.PlanDetails = "This plan was discontinued by the administrator. You keep access until the end date shown below."
		view.Status = "discontinued"
		view.FindYourFitLimit = freePlanLimit(ctx)
		if view.FindYourFitLimit > 0 {
			view.PercentUsed = percentUsed(surveysUsed, view.FindYourFitLimit)
		}
		return view, nil
	}
	if view.PlanName == "" {
		view.PlanName = "Subscription"
	}
	if plan.FindYourFitLimit > 0 {
		view.FindYourFitLimit = plan.FindYourFitLimit
		view.PercentUsed = percentUsed(surveysUsed, plan.FindYourFitLimit)
	}
	if sub.Status == "active" && sub.PendingPlanID != "" {
		view.PendingPlanID = sub.PendingPlanID
		view.PendingPlanName = sub.PendingPlanName
		view.PendingEffectiveAt = formatDate(sub.PendingEffectiveAt)
		view.ActiveUntil = formatDate(sub.PlanEndDate)
	}
	return view, nil
}

// percentUsed caps at 100: a student over a free-plan quota has used the whole
// allowance, not "166.7%" of it.
func percentUsed(used int64, limit int) float64 {
	if limit <= 0 {
		return 0
	}
	p := round1(float64(used) / float64(limit) * 100)
	if p > 100 {
		return 100
	}
	return p
}

// freePlan resolves the free plan deterministically (lowest _id among active
// zero-amount plans). Both the quota fallback and the free-plan view use it so
// the dashboard quota and the enforced quota can never disagree.
func freePlan(ctx context.Context) *models.SubscriptionDetail {
	var free models.SubscriptionDetail
	if err := config.SubscriptionDetailsCollection.FindOne(ctx,
		bson.M{"plan_amount": 0, "plan_status": "active"},
		options.FindOne().SetSort(bson.D{{Key: "_id", Value: 1}})).Decode(&free); err == nil {
		return &free
	}
	// Legacy databases keyed the free plan as _id "1".
	var legacy models.SubscriptionDetail
	if err := config.SubscriptionDetailsCollection.FindOne(ctx, bson.M{"_id": "1"}).Decode(&legacy); err == nil {
		return &legacy
	}
	return nil
}

// freePlanLimit is the quota the account falls back to when a plan disappears.
func freePlanLimit(ctx context.Context) int {
	if free := freePlan(ctx); free != nil {
		return free.FindYourFitLimit
	}
	return 3
}

// applyPendingSubscription promotes a scheduled downgrade when its date has
// arrived. It returns the new subscription row, or nil when nothing changed.
func applyPendingSubscription(ctx context.Context, sub models.UserSubscription) (*models.UserSubscription, error) {
	if sub.Status != "active" || sub.PendingPlanID == "" || sub.PendingEffectiveAt.IsZero() {
		return nil, nil
	}
	if sub.PendingEffectiveAt.After(time.Now().UTC()) {
		return nil, nil
	}

	var plan models.SubscriptionDetail
	if err := config.SubscriptionDetailsCollection.FindOne(ctx, bson.M{"_id": sub.PendingPlanID}).Decode(&plan); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			// The pending plan was deleted; drop the schedule rather than fail.
			_, _ = config.UserSubscriptionsCollection.UpdateOne(ctx, bson.M{"_id": sub.ID},
				bson.M{"$unset": bson.M{
					"pending_plan_id": "", "pending_plan_name": "",
					"pending_effective_at": "", "pending_order_id": "",
				}})
			return nil, nil
		}
		return nil, err
	}

	now := time.Now().UTC()
	// Claim the promotion atomically. Two concurrent readers (dashboard +
	// admin list) must not both promote the same paid downgrade.
	claim, err := config.UserSubscriptionsCollection.UpdateOne(ctx,
		bson.M{"_id": sub.ID, "status": "active", "pending_plan_id": sub.PendingPlanID},
		bson.M{
			"$set": bson.M{"status": "cancelled", "canceled_at": now},
			"$unset": bson.M{
				"pending_plan_id": "", "pending_plan_name": "",
				"pending_effective_at": "", "pending_order_id": "",
			},
		})
	if err != nil {
		return nil, err
	}
	if claim.MatchedCount == 0 {
		return nil, nil // another caller already promoted it
	}

	next := models.UserSubscription{
		ID:              newID(),
		UserID:          sub.UserID,
		SubscriptionID:  plan.ID,
		PlanStartDate:   now,
		PlanEndDate:     addPlanDuration(now, plan.PlanDuration, plan.DurationType),
		Status:          "active",
		PaymentMethod:   "scheduled",
		NextBillingDate: addPlanDuration(now, plan.PlanDuration, plan.DurationType),
		CreatedAt:       now,
	}
	if _, err := config.UserSubscriptionsCollection.InsertOne(ctx, next); err != nil {
		// Never lose a paid downgrade because the insert failed: restore the
		// old active row and its schedule so the next sweep retries it.
		_, _ = config.UserSubscriptionsCollection.UpdateOne(ctx, bson.M{"_id": sub.ID},
			bson.M{
				"$set": bson.M{
					"status":               "active",
					"pending_plan_id":      sub.PendingPlanID,
					"pending_plan_name":    sub.PendingPlanName,
					"pending_effective_at": sub.PendingEffectiveAt,
					"pending_order_id":     sub.PendingOrderID,
				},
				"$unset": bson.M{"canceled_at": ""},
			})
		return nil, err
	}
	return &next, nil
}

func formatDate(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format("2 Jan 2006")
}

func round1(f float64) float64 {
	return float64(int(f*10+0.5)) / 10
}

// PromoteDuePendingSubscriptions activates scheduled downgrades whose effective
// date has arrived. It MUST run before ExpireLapsedSubscriptions: otherwise an
// active row past its plan_end_date is flipped to "expired" while it still
// carries a paid pending downgrade, and the student silently drops to the Free
// Plan instead of moving to the plan they paid for.
func PromoteDuePendingSubscriptions() (int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	now := time.Now().UTC()
	cur, err := config.UserSubscriptionsCollection.Find(ctx, bson.M{
		"status":               "active",
		"pending_plan_id":      bson.M{"$nin": bson.A{nil, ""}},
		"pending_effective_at": bson.M{"$gt": time.Time{}, "$lte": now},
	})
	if err != nil {
		return 0, err
	}
	var subs []models.UserSubscription
	if err := cur.All(ctx, &subs); err != nil {
		cur.Close(ctx)
		return 0, err
	}
	cur.Close(ctx)

	var promoted int64
	for i := range subs {
		applied, applyErr := applyPendingSubscription(ctx, subs[i])
		if applyErr != nil || applied == nil {
			continue
		}
		promoted++
	}
	return promoted, nil
}

// ExpireLapsedSubscriptions moves active plans whose end date has passed to
// "expired". It is called before admin subscriber reads and student plan reads
// so no background worker is required, and the update is idempotent.
//
// Scheduled downgrades are excluded: any row that is due is promoted first, so
// a paid pending plan is never expired along with the plan it replaces.
func ExpireLapsedSubscriptions() (int64, error) {
	_, _ = PromoteDuePendingSubscriptions()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	now := time.Now().UTC()
	res, err := config.UserSubscriptionsCollection.UpdateMany(ctx,
		bson.M{
			"status":        "active",
			"plan_end_date": bson.M{"$gt": time.Time{}, "$lt": now},
			// Never expire a row that still has a scheduled plan; the sweep
			// above promotes those first, and this guard closes the race where
			// a schedule is written between promotion and expiry.
			"pending_plan_id": bson.M{"$in": bson.A{nil, ""}},
		},
		bson.M{"$set": bson.M{"status": "expired"}})
	if err != nil {
		return 0, err
	}
	return res.ModifiedCount, nil
}

// freePlanView is shown when a student has no active subscription (for example
// after a refund). Falling back to the free plan keeps the UI honest instead of
// showing the cancelled paid plan and its limits.
func freePlanView(ctx context.Context, userID string, surveysUsed int64) (*models.SubscriptionView, error) {
	free := freePlan(ctx)
	if free == nil {
		return nil, nil
	}
	plan := *free
	view := &models.SubscriptionView{
		PlanID:          plan.ID,
		PlanName:        plan.PlanName,
		PlanAmount:      plan.PlanAmount,
		PlanDetails:     plan.PlanDetails,
		PlanDuration:    plan.PlanDuration,
		DurationType:    plan.DurationType,
		DiscountPercent: plan.DiscountPercent,
		Status:          "active",
		PaymentMethod:   "",
		SurveysUsed:     int(surveysUsed),
	}
	if view.PlanName == "" {
		view.PlanName = "Free Plan"
	}
	if plan.FindYourFitLimit > 0 {
		view.FindYourFitLimit = plan.FindYourFitLimit
		view.PercentUsed = percentUsed(surveysUsed, plan.FindYourFitLimit)
		view.ActiveUntil = ""
	}
	return view, nil
}

// NotifyExpiringSubscriptions emails a reminder once when a paid plan is within
// three days of its end date. A dedupe marker keeps the six-hourly job from
// spamming the student.
func NotifyExpiringSubscriptions() {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	now := time.Now().UTC()
	cur, err := config.UserSubscriptionsCollection.Find(ctx, bson.M{
		"status":         "active",
		"plan_end_date":  bson.M{"$gt": now, "$lte": now.Add(72 * time.Hour)},
		"reminder_3d_at": bson.M{"$exists": false},
	}, options.Find().SetLimit(200))
	if err != nil {
		return
	}
	defer cur.Close(ctx)

	for cur.Next(ctx) {
		var sub models.UserSubscription
		if cur.Decode(&sub) != nil {
			continue
		}
		var plan models.SubscriptionDetail
		_ = config.SubscriptionDetailsCollection.FindOne(ctx, bson.M{"_id": sub.SubscriptionID}).Decode(&plan)
		var user models.User
		if err := config.UserCollection.FindOne(ctx, bson.M{"_id": sub.UserID}).Decode(&user); err != nil || user.Email == "" {
			continue
		}
		days := int(math.Ceil(time.Until(sub.PlanEndDate).Hours() / 24))
		if days < 1 {
			days = 1
		}
		svc := messaging.NewEmailService()
		if err := svc.SendExpiryReminderEmail(user.Email, user.Name, plan.PlanName, sub.PlanEndDate.Format("January 2, 2006"), days); err != nil {
			// Leave reminder_3d_at unset so the next run retries instead of
			// recording a reminder that was never delivered.
			continue
		}
		_, _ = config.UserSubscriptionsCollection.UpdateOne(ctx, bson.M{"_id": sub.ID},
			bson.M{"$set": bson.M{"reminder_3d_at": now}})
	}
}

// NotifyExpiredSubscriptions sends the "your plan expired" notice once, after
// ExpireLapsedSubscriptions has flipped the row.
func NotifyExpiredSubscriptions() {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	now := time.Now().UTC()
	cur, err := config.UserSubscriptionsCollection.Find(ctx, bson.M{
		"status":           "expired",
		"plan_end_date":    bson.M{"$gte": now.Add(-7 * 24 * time.Hour)},
		"expiry_notice_at": bson.M{"$exists": false},
	}, options.Find().SetLimit(200))
	if err != nil {
		return
	}
	defer cur.Close(ctx)

	for cur.Next(ctx) {
		var sub models.UserSubscription
		if cur.Decode(&sub) != nil {
			continue
		}
		var plan models.SubscriptionDetail
		_ = config.SubscriptionDetailsCollection.FindOne(ctx, bson.M{"_id": sub.SubscriptionID}).Decode(&plan)
		var user models.User
		if err := config.UserCollection.FindOne(ctx, bson.M{"_id": sub.UserID}).Decode(&user); err != nil || user.Email == "" {
			continue
		}
		svc := messaging.NewEmailService()
		if err := svc.SendExpiryReminderEmail(user.Email, user.Name, plan.PlanName, sub.PlanEndDate.Format("January 2, 2006"), 0); err != nil {
			continue
		}
		_, _ = config.UserSubscriptionsCollection.UpdateOne(ctx, bson.M{"_id": sub.ID},
			bson.M{"$set": bson.M{"expiry_notice_at": now}})
	}
}
