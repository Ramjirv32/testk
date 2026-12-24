package studentsvc

import (
	"context"
	"errors"
	"log"
	"regexp"
	"strings"
	"time"

	"gobackend/config"
	"gobackend/models"
	billingsvc "gobackend/services/billing"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var (
	ErrAlreadyOnPlan      = errors.New("you are already on this plan")
	ErrOrderNotFound      = errors.New("order not found")
	ErrOrderNotPending    = errors.New("this order is no longer pending")
	ErrPendingOrderExists = errors.New("you already have a pending order — confirm or cancel it before starting a new one")
	ErrOrderStale         = errors.New("this order no longer matches your current plan and cannot be applied")
	ErrInvalidRefund      = errors.New("refund amount must be greater than zero and no more than the amount still refundable")
)

// CheckoutPlan creates a pending order and returns the summary to display.
// Nothing is activated until ConfirmOrder runs (mock payment for now).
func CheckoutPlan(userID, userEmail, userName, planID string) (*models.CheckoutSummary, error) {
	planID = strings.TrimSpace(planID)
	if planID == "" {
		return nil, ErrPlanNotFound
	}

	ExpireStalePendingOrders()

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

	var current models.UserSubscription
	currentErr := config.UserSubscriptionsCollection.FindOne(ctx,
		bson.M{"user_id": userID, "status": "active"},
		options.FindOne().SetSort(bson.D{{Key: "created_at", Value: -1}})).Decode(&current)

	var currentPlan models.SubscriptionDetail
	if currentErr == nil {
		_ = config.SubscriptionDetailsCollection.FindOne(ctx, bson.M{"_id": current.SubscriptionID}).Decode(&currentPlan)
	} else if !errors.Is(currentErr, mongo.ErrNoDocuments) {
		return nil, currentErr
	}

	// A second checkout while one is still pending lets the two orders race:
	// confirming them in either order cancels or overwrites each other's
	// scheduled plan changes. Refuse until the first is confirmed or cancelled.
	pendingCount, err := config.SubscriptionOrdersCollection.CountDocuments(ctx,
		bson.M{"user_id": userID, "status": "pending"})
	if err != nil {
		return nil, err
	}
	if pendingCount > 0 {
		return nil, ErrPendingOrderExists
	}

	// Same-plan guard must apply even while a downgrade is scheduled: re-buying
	// the current plan would confirm-cancel the active subscription and silently
	// destroy the pending downgrade row.
	if currentErr == nil && current.SubscriptionID == plan.ID {
		return nil, ErrAlreadyOnPlan
	}

	now := time.Now().UTC()
	changeType := "new"
	effectiveAt := now
	if currentErr == nil {
		switch {
		case plan.PlanAmount > currentPlan.PlanAmount:
			changeType = "upgrade"
		case plan.PlanAmount < currentPlan.PlanAmount:
			changeType = "downgrade"
		default:
			changeType = "change"
		}
		if changeType == "downgrade" && !current.PlanEndDate.IsZero() && current.PlanEndDate.After(now) {
			effectiveAt = current.PlanEndDate
		}
	}

	orderNo, orderNoErr := billingsvc.NextOrderNo(now)
	if orderNoErr != nil {
		return nil, orderNoErr
	}
	order := &models.SubscriptionOrder{
		ID:            newID(),
		OrderNo:       orderNo,
		UserID:        userID,
		UserEmail:     userEmail,
		UserName:      userName,
		PlanID:        plan.ID,
		PlanName:      plan.PlanName,
		FromPlanID:    current.SubscriptionID,
		FromPlanName:  currentPlan.PlanName,
		ChangeType:    changeType,
		Amount:        round2(plan.PlanAmount * (1 - plan.DiscountPercent/100)),
		Currency:      "INR",
		Status:        "pending",
		PaymentMethod: "offline",
		CreatedAt:     now,
		EffectiveAt:   effectiveAt,
	}
	if _, err := config.SubscriptionOrdersCollection.InsertOne(ctx, order); err != nil {
		return nil, err
	}

	used, _ := config.StudentSurveysCollection.CountDocuments(ctx, bson.M{"user_id": userID})
	currentView, _ := CurrentSubscription(userID, used)

	return &models.CheckoutSummary{
		Order:       order,
		CurrentPlan: currentView,
		Plan: &models.PlanOption{
			ID:                    plan.ID,
			PlanName:              plan.PlanName,
			PlanAmount:            plan.PlanAmount,
			FinalAmount:           order.Amount,
			PlanDetails:           plan.PlanDetails,
			PlanStatus:            plan.PlanStatus,
			PlanDuration:          plan.PlanDuration,
			DurationType:          plan.DurationType,
			DiscountPercent:       plan.DiscountPercent,
			FindYourFitLimit:      plan.FindYourFitLimit,
			SearchUniversityLimit: plan.SearchUniversityLimit,
			Features:              plan.Features,
		},
	}, nil
}

// ConfirmOrder marks the mock payment as paid and applies the change.
func ConfirmOrder(userID, orderID string) (*models.SubscriptionView, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Atomically claim the order pending -> paid BEFORE reading anything else.
	// A concurrent confirm/cancel can win at most one of the two transitions,
	// so double-activation (or confirm-after-cancel) becomes impossible even
	// across multiple backend instances.
	now := time.Now().UTC()
	claim := config.SubscriptionOrdersCollection.FindOneAndUpdate(ctx,
		bson.M{"_id": orderID, "user_id": userID, "status": "pending"},
		bson.M{"$set": bson.M{"status": "paid", "paid_at": now}},
		options.FindOneAndUpdate().SetReturnDocument(options.After))
	var order models.SubscriptionOrder
	if err := claim.Decode(&order); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			// Either the order does not exist for this user, or it was already
			// claimed. Distinguish for an accurate error.
			var existing models.SubscriptionOrder
			lookupErr := config.SubscriptionOrdersCollection.FindOne(ctx, bson.M{"_id": orderID, "user_id": userID}).Decode(&existing)
			if errors.Is(lookupErr, mongo.ErrNoDocuments) {
				return nil, ErrOrderNotFound
			}
			if lookupErr != nil {
				return nil, lookupErr
			}
			return nil, ErrOrderNotPending
		}
		return nil, err
	}

	if err := applyPaidOrder(ctx, &order); err != nil {
		// The order was claimed as paid before the plan could be applied. If
		// activation fails, release the claim so the student is not stuck with
		// a "paid" order that grants no access, and can retry checkout.
		if !errors.Is(err, ErrOrderStale) {
			_, _ = config.SubscriptionOrdersCollection.UpdateOne(ctx,
				bson.M{"_id": order.ID, "status": "paid"},
				bson.M{"$set": bson.M{"status": "pending"}, "$unset": bson.M{"paid_at": ""}})
		}
		return nil, err
	}

	// Issue invoice + receipt. A document failure must never roll back a plan
	// that is already active — the admin can re-issue from the Invoices page.
	if _, err := billingsvc.IssueForOrder(&order); err != nil {
		log.Printf("invoice issue failed for order %s: %v", order.ID, err)
	}

	used, _ := config.StudentSurveysCollection.CountDocuments(ctx, bson.M{"user_id": userID})
	return CurrentSubscription(userID, used)
}

// applyPaidOrder mutates subscription state for an order that has already been
// claimed as paid. Shared by the student confirm flow and the admin "mark paid"
// action so an offline settlement activates the plan exactly like a checkout.
func applyPaidOrder(ctx context.Context, order *models.SubscriptionOrder) error {
	now := time.Now().UTC()

	var plan models.SubscriptionDetail
	if err := config.SubscriptionDetailsCollection.FindOne(ctx, bson.M{"_id": order.PlanID}).Decode(&plan); err != nil {
		return ErrPlanNotFound
	}
	// The plan may have been deactivated between checkout and settlement; never
	// activate a discontinued plan from a stale order.
	if strings.EqualFold(strings.TrimSpace(plan.PlanStatus), "inactive") {
		return ErrPlanInactive
	}

	var current models.UserSubscription
	currentErr := config.UserSubscriptionsCollection.FindOne(ctx,
		bson.M{"user_id": order.UserID, "status": "active"},
		options.FindOne().SetSort(bson.D{{Key: "created_at", Value: -1}})).Decode(&current)

	if order.ChangeType == "downgrade" && currentErr == nil && current.SubscriptionID != order.FromPlanID {
		// The plan this downgrade was scheduled from is no longer active — the
		// student changed plans after ordering. Applying it now would overwrite
		// the new subscription with a stale pending plan.
		_, _ = config.SubscriptionOrdersCollection.UpdateOne(ctx, bson.M{"_id": order.ID},
			bson.M{"$set": bson.M{"status": "expired"}})
		return ErrOrderStale
	}
	if order.ChangeType == "downgrade" && currentErr == nil {
		// Keep the current plan until its cycle ends; schedule the new one.
		_, err := config.UserSubscriptionsCollection.UpdateOne(ctx, bson.M{"_id": current.ID},
			bson.M{"$set": bson.M{
				"pending_plan_id":      plan.ID,
				"pending_plan_name":    plan.PlanName,
				"pending_effective_at": order.EffectiveAt,
				"pending_order_id":     order.ID,
			}})
		return err
	}

	// Insert the replacement plan FIRST, then cancel the old rows. The old
	// order cancelled first, so a failed insert left the student with no plan
	// at all. If the cancel step below fails, CurrentSubscription still picks
	// the newest active row, so access is never lost.
	sub := models.UserSubscription{
		ID:              newID(),
		UserID:          order.UserID,
		SubscriptionID:  plan.ID,
		PlanStartDate:   now,
		PlanEndDate:     addPlanDuration(now, plan.PlanDuration, plan.DurationType),
		Status:          "active",
		PaymentMethod:   "offline",
		NextBillingDate: addPlanDuration(now, plan.PlanDuration, plan.DurationType),
		CreatedAt:       now,
	}
	if _, err := config.UserSubscriptionsCollection.InsertOne(ctx, sub); err != nil {
		return err
	}
	_, _ = config.UserSubscriptionsCollection.UpdateMany(ctx,
		bson.M{"user_id": order.UserID, "status": "active", "_id": bson.M{"$ne": sub.ID}},
		bson.M{"$set": bson.M{"status": "cancelled", "canceled_at": now}})
	return nil
}

func ListOrders(userID string) ([]models.SubscriptionOrder, error) {
	ExpireStalePendingOrders()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	cur, err := config.SubscriptionOrdersCollection.Find(ctx, bson.M{"user_id": userID},
		options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)

	out := make([]models.SubscriptionOrder, 0)
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func GetOrder(userID, id string) (*models.SubscriptionOrder, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var order models.SubscriptionOrder
	if err := config.SubscriptionOrdersCollection.FindOne(ctx, bson.M{"_id": id, "user_id": userID}).Decode(&order); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, ErrOrderNotFound
		}
		return nil, err
	}
	return &order, nil
}

func AdminListPayments(query, status, from, to string, page, limit int) ([]models.SubscriptionOrder, int64, error) {
	// Keep the admin view honest: abandoned checkouts must not look like live
	// pending payments just because only the student reads expire them.
	ExpireStalePendingOrders()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	filter := bson.M{}
	if status != "" {
		filter["status"] = status
	}
	if rng := dateRange(from, to); rng != nil {
		filter["created_at"] = rng
	}
	if term := strings.TrimSpace(query); term != "" {
		rx := bson.M{"$regex": regexp.QuoteMeta(term), "$options": "i"}
		filter["$or"] = []bson.M{
			{"user_email": rx}, {"user_name": rx}, {"plan_name": rx}, {"status": rx}, {"_id": rx},
		}
	}

	total, err := config.SubscriptionOrdersCollection.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 100
	}

	cur, err := config.SubscriptionOrdersCollection.Find(ctx, filter,
		options.Find().
			SetSort(bson.D{{Key: "created_at", Value: -1}}).
			SetSkip(int64((page-1)*limit)).
			SetLimit(int64(limit)))
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)

	out := make([]models.SubscriptionOrder, 0)
	if err := cur.All(ctx, &out); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

// AdminPaymentsPaidTotal sums net order value (amount minus refunds) using the
// same filter as the table, so the header total follows the status filter.
func AdminPaymentsPaidTotal(query, status, from, to string) float64 {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	filter := bson.M{}
	if status != "" {
		filter["status"] = status
	} else {
		filter["status"] = bson.M{"$in": bson.A{"paid", "partially_refunded"}}
	}
	if rng := dateRange(from, to); rng != nil {
		filter["created_at"] = rng
	}
	if term := strings.TrimSpace(query); term != "" {
		rx := bson.M{"$regex": regexp.QuoteMeta(term), "$options": "i"}
		filter["$or"] = []bson.M{
			{"user_email": rx}, {"user_name": rx}, {"plan_name": rx}, {"_id": rx},
		}
	}
	cur, err := config.SubscriptionOrdersCollection.Aggregate(ctx, mongo.Pipeline{
		{{Key: "$match", Value: filter}},
		{{Key: "$group", Value: bson.M{"_id": nil, "sum": bson.M{"$sum": bson.M{
			"$subtract": bson.A{"$amount", bson.M{"$ifNull": bson.A{"$refund_amount", 0}}},
		}}}}},
	})
	if err != nil {
		return 0
	}
	defer cur.Close(ctx)
	var out struct {
		Sum float64 `bson:"sum"`
	}
	if cur.Next(ctx) {
		_ = cur.Decode(&out)
	}
	return round2(out.Sum)
}

func AdminListSubscribers(status, query string, page, limit int) ([]models.AdminSubscriberRow, int64, error) {
	_, _ = ExpireLapsedSubscriptions()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	filter := bson.M{}
	if status != "" {
		filter["status"] = status
	}
	if term := strings.TrimSpace(query); term != "" {
		// Subscriptions do not carry the identity fields, so resolve matching
		// users first and constrain the page to those ids.
		rx := bson.M{"$regex": regexp.QuoteMeta(term), "$options": "i"}
		uc, err := config.UserCollection.Find(ctx, bson.M{"$or": []bson.M{{"name": rx}, {"email": rx}}},
			options.Find().SetProjection(bson.M{"_id": 1}))
		if err != nil {
			return nil, 0, err
		}
		ids := make([]string, 0)
		for uc.Next(ctx) {
			var u struct {
				ID string `bson:"_id"`
			}
			if uc.Decode(&u) == nil && u.ID != "" {
				ids = append(ids, u.ID)
			}
		}
		uc.Close(ctx)
		if len(ids) == 0 {
			return []models.AdminSubscriberRow{}, 0, nil
		}
		filter["user_id"] = bson.M{"$in": ids}
	}

	total, err := config.UserSubscriptionsCollection.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 100
	}

	cur, err := config.UserSubscriptionsCollection.Find(ctx, filter,
		options.Find().
			SetSort(bson.D{{Key: "created_at", Value: -1}}).
			SetSkip(int64((page-1)*limit)).
			SetLimit(int64(limit)))
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)

	subs := make([]models.UserSubscription, 0)
	if err := cur.All(ctx, &subs); err != nil {
		return nil, 0, err
	}

	userIDs := make([]string, 0, len(subs))
	for _, s := range subs {
		userIDs = append(userIDs, s.UserID)
	}
	users := map[string]models.User{}
	if len(userIDs) > 0 {
		uc, err := config.UserCollection.Find(ctx, bson.M{"_id": bson.M{"$in": userIDs}})
		if err == nil {
			defer uc.Close(ctx)
			for uc.Next(ctx) {
				var u models.User
				if uc.Decode(&u) == nil {
					users[u.ID] = u
				}
			}
		}
	}

	plans := map[string]models.SubscriptionDetail{}
	out := make([]models.AdminSubscriberRow, 0, len(subs))
	for _, s := range subs {
		plan, ok := plans[s.SubscriptionID]
		if !ok {
			_ = config.SubscriptionDetailsCollection.FindOne(ctx, bson.M{"_id": s.SubscriptionID}).Decode(&plan)
			plans[s.SubscriptionID] = plan
		}
		u := users[s.UserID]
		name := u.Name
		if name == "" {
			name = u.Email
		}
		out = append(out, models.AdminSubscriberRow{
			ID:            s.ID,
			UserID:        s.UserID,
			Name:          name,
			Email:         u.Email,
			PlanID:        s.SubscriptionID,
			PlanName:      plan.PlanName,
			Amount:        plan.PlanAmount,
			StartDate:     formatDate(s.PlanStartDate),
			EndDate:       formatDate(s.PlanEndDate),
			Status:        s.Status,
			PaymentMethod: s.PaymentMethod,
		})
	}
	return out, total, nil
}

// CancelOrder cancels a pending checkout. Paid orders cannot be cancelled here
// (refunds are out of scope); admins can still reassign a plan.
func CancelOrder(userID, orderID string, admin bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Atomically transition pending -> cancelled. This races correctly with
	// ConfirmOrder's pending -> paid claim: exactly one of them can win.
	filter := bson.M{"_id": orderID, "status": "pending"}
	if !admin {
		filter["user_id"] = userID
	}
	result, err := config.SubscriptionOrdersCollection.UpdateOne(ctx, filter,
		bson.M{"$set": bson.M{"status": "cancelled"}})
	if err != nil {
		return err
	}
	if result.ModifiedCount == 0 {
		var order models.SubscriptionOrder
		lookupFilter := bson.M{"_id": orderID}
		if !admin {
			lookupFilter["user_id"] = userID
		}
		if lookupErr := config.SubscriptionOrdersCollection.FindOne(ctx, lookupFilter).Decode(&order); errors.Is(lookupErr, mongo.ErrNoDocuments) {
			return ErrOrderNotFound
		}
		return ErrOrderNotPending
	}
	return nil
}

// ---------------------------------------------------------------------------
// Admin subscription + payment operations
// ---------------------------------------------------------------------------

var (
	ErrSubscriptionNotFound  = errors.New("subscription not found")
	ErrSubscriptionNotActive = errors.New("this subscription is not active")
	ErrOrderNotRefundable    = errors.New("this order is not in a refundable state")
	ErrOrderStatus           = errors.New("invalid payment status")
	ErrExtensionDays         = errors.New("extension days must be between 1 and 365")
)

// AdminCancelSubscription schedules the plan to end on its paid end date.
// The student keeps the access they paid for; ExpireLapsedSubscriptions flips
// the row once plan_end_date passes. Money is only returned through the refund
// path, never as a side effect of cancellation.
func AdminCancelSubscription(subID string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	now := time.Now().UTC()
	res, err := config.UserSubscriptionsCollection.UpdateOne(ctx,
		bson.M{"_id": subID, "status": "active"},
		bson.M{
			"$set": bson.M{
				"cancel_at_period_end": true,
				"canceled_at":          now,
				"cancel_reason":        "admin_cancel",
			},
			"$unset": bson.M{
				"pending_plan_id": "", "pending_plan_name": "",
				"pending_effective_at": "", "pending_order_id": "",
			},
		})
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		var existing models.UserSubscription
		if lookupErr := config.UserSubscriptionsCollection.FindOne(ctx, bson.M{"_id": subID}).Decode(&existing); errors.Is(lookupErr, mongo.ErrNoDocuments) {
			return ErrSubscriptionNotFound
		} else if lookupErr != nil {
			return lookupErr
		}
		return ErrSubscriptionNotActive
	}
	return nil
}

// AdminExtendSubscription adds days to the current end date (or from now when
// the plan already lapsed) and re-activates it.
func AdminExtendSubscription(subID string, days int) (*models.UserSubscription, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if days < 1 || days > 365 {
		// A typo used to grant 30 days for free (and 100000 days was accepted).
		return nil, ErrExtensionDays
	}
	var sub models.UserSubscription
	if err := config.UserSubscriptionsCollection.FindOne(ctx, bson.M{"_id": subID}).Decode(&sub); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, ErrSubscriptionNotFound
		}
		return nil, err
	}

	base := sub.PlanEndDate
	if base.IsZero() || base.Before(time.Now().UTC()) {
		base = time.Now().UTC()
	}
	newEnd := base.AddDate(0, 0, days)
	_, err := config.UserSubscriptionsCollection.UpdateOne(ctx, bson.M{"_id": subID}, bson.M{
		"$set": bson.M{"plan_end_date": newEnd, "status": "active", "next_billing_date": newEnd},
	})
	if err != nil {
		return nil, err
	}
	sub.PlanEndDate = newEnd
	sub.Status = "active"
	sub.NextBillingDate = newEnd

	// Record the grant so it appears in the student's payment history and the
	// revenue/audit trail instead of silently extending access.
	var plan models.SubscriptionDetail
	_ = config.SubscriptionDetailsCollection.FindOne(ctx, bson.M{"_id": sub.SubscriptionID}).Decode(&plan)
	var user models.User
	_ = config.UserCollection.FindOne(ctx, bson.M{"_id": sub.UserID}).Decode(&user)
	now := time.Now().UTC()
	if orderNo, err := billingsvc.NextOrderNo(now); err == nil {
		_, _ = config.SubscriptionOrdersCollection.InsertOne(ctx, models.SubscriptionOrder{
			ID: newID(), OrderNo: orderNo, UserID: sub.UserID,
			UserEmail: user.Email, UserName: user.Name,
			PlanID: sub.SubscriptionID, PlanName: plan.PlanName,
			ChangeType: "extension", Amount: 0, Currency: "INR",
			Status: "paid", PaymentMethod: "admin_extension",
			CreatedAt: now, PaidAt: now, EffectiveAt: now,
		})
	}
	return &sub, nil
}

// AdminChangeSubscriptionPlan moves a subscriber onto another plan and records
// an audit order, keeping the original start date.
func AdminChangeSubscriptionPlan(subID, planID, method string) (*models.UserSubscription, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	var sub models.UserSubscription
	if err := config.UserSubscriptionsCollection.FindOne(ctx, bson.M{"_id": subID}).Decode(&sub); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, ErrSubscriptionNotFound
		}
		return nil, err
	}
	var plan models.SubscriptionDetail
	if err := config.SubscriptionDetailsCollection.FindOne(ctx, bson.M{"_id": planID}).Decode(&plan); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, ErrPlanNotFound
		}
		return nil, err
	}

	start := sub.PlanStartDate
	if start.IsZero() {
		start = time.Now().UTC()
	}
	now := time.Now().UTC()
	// A mid-cycle change must not delete paid time. Never move the end date
	// earlier than what the student already bought.
	newEnd := addPlanDuration(now, plan.PlanDuration, plan.DurationType)
	if sub.PlanEndDate.After(newEnd) {
		newEnd = sub.PlanEndDate
	}
	set := bson.M{
		"subscription_id":   plan.ID,
		"plan_start_date":   start,
		"plan_end_date":     newEnd,
		"status":            "active",
		"next_billing_date": newEnd,
	}
	if strings.TrimSpace(method) != "" {
		// Only overwrite when the caller supplied a method; an omitted field
		// used to erase the recorded payment method with "".
		set["payment_method"] = method
	}
	_, err := config.UserSubscriptionsCollection.UpdateOne(ctx, bson.M{"_id": subID}, bson.M{"$set": set})
	if err != nil {
		return nil, err
	}

	var u models.User
	_ = config.UserCollection.FindOne(ctx, bson.M{"_id": sub.UserID}).Decode(&u)
	orderNo, _ := billingsvc.NextOrderNo(now)
	_, _ = config.SubscriptionOrdersCollection.InsertOne(ctx, models.SubscriptionOrder{
		ID: newID(), OrderNo: orderNo, UserID: sub.UserID, UserEmail: u.Email, UserName: u.Name,
		PlanID: plan.ID, PlanName: plan.PlanName, FromPlanID: sub.SubscriptionID,
		ChangeType: "change", Amount: round2(plan.PlanAmount * (1 - plan.DiscountPercent/100)),
		Currency: "INR", Status: "paid", PaymentMethod: method,
		CreatedAt: now, PaidAt: now, EffectiveAt: now,
	})

	sub.SubscriptionID = plan.ID
	sub.PlanEndDate = newEnd
	sub.Status = "active"
	return &sub, nil
}

// AdminGetPayment returns one order for the detail modal.
func AdminGetPayment(id string) (*models.SubscriptionOrder, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var order models.SubscriptionOrder
	if err := config.SubscriptionOrdersCollection.FindOne(ctx, bson.M{"_id": id}).Decode(&order); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, ErrOrderNotFound
		}
		return nil, err
	}
	return &order, nil
}

// AdminRefundPayment records a (status-only) refund. No gateway call is made.
// Partial refunds accumulate: the order becomes "partially_refunded" until the
// sum reaches the amount paid, then "refunded". The plan is revoked only when
// the order has been refunded in full.
func AdminRefundPayment(id string, amount float64, reason, by string) (*models.SubscriptionOrder, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()

	amount = round2(amount)
	if amount <= 0 {
		return nil, ErrInvalidRefund
	}
	now := time.Now().UTC()

	// Atomic read-check-write: the filter re-checks the status and that the new
	// cumulative refund does not exceed the amount paid. Two admins clicking
	// Refund at the same time can never issue two full refunds or over-refund.
	var order models.SubscriptionOrder
	err := config.SubscriptionOrdersCollection.FindOneAndUpdate(ctx,
		bson.M{
			"_id":    id,
			"status": bson.M{"$in": bson.A{"paid", "partially_refunded"}},
			"$expr": bson.M{"$lte": bson.A{
				bson.M{"$add": bson.A{bson.M{"$ifNull": bson.A{"$refund_amount", 0}}, amount}},
				"$amount",
			}},
		},
		mongo.Pipeline{
			{{Key: "$set", Value: bson.M{
				"refund_amount": bson.M{"$add": bson.A{bson.M{"$ifNull": bson.A{"$refund_amount", 0}}, amount}},
				"refunded_at":   now,
				"refund_reason": strings.TrimSpace(reason),
				"refunded_by":   by,
			}}},
			{{Key: "$set", Value: bson.M{
				"status": bson.M{"$cond": bson.A{
					bson.M{"$gte": bson.A{"$refund_amount", "$amount"}},
					"refunded",
					"partially_refunded",
				}},
			}}},
		},
		options.FindOneAndUpdate().SetReturnDocument(options.After)).Decode(&order)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			// Distinguish "wrong state" from "bad amount" for an accurate error.
			var existing models.SubscriptionOrder
			if lookupErr := config.SubscriptionOrdersCollection.FindOne(ctx, bson.M{"_id": id}).Decode(&existing); errors.Is(lookupErr, mongo.ErrNoDocuments) {
				return nil, ErrOrderNotFound
			} else if lookupErr != nil {
				return nil, lookupErr
			}
			if existing.Status != "paid" && existing.Status != "partially_refunded" {
				return nil, ErrOrderNotRefundable
			}
			return nil, ErrInvalidRefund
		}
		return nil, err
	}

	// Legacy paid orders may predate invoice issuance; create the documents so
	// the credit note has an invoice to reference.
	_, _ = billingsvc.EnsureForOrder(order.ID)

	// Issue the credit note (bookkeeping + PDF). A document failure is logged,
	// not fatal: the refund itself is already recorded.
	if _, err := billingsvc.Refund(order.ID, amount, reason, by); err != nil {
		log.Printf("credit note issue failed for order %s: %v", order.ID, err)
	}

	// Only a fully refunded order removes access to the plan that was paid for.
	// Only the subscription this order bought is revoked, so refunding an old
	// upgrade never cancels a newer plan the student bought afterwards.
	if round2(order.RefundAmount) >= round2(order.Amount) {
		// A downgrade order never creates an active row with its plan id; the
		// target lives in pending_plan_* on the currently active subscription.
		// Refunding it must unschedule the downgrade, otherwise the student
		// gets the money back AND still drops plan at cycle end.
		if order.ChangeType == "downgrade" {
			_, _ = config.UserSubscriptionsCollection.UpdateMany(ctx,
				bson.M{"user_id": order.UserID, "status": "active"},
				bson.M{"$unset": bson.M{
					"pending_plan_id":      "",
					"pending_plan_name":    "",
					"pending_effective_at": "",
					"pending_order_id":     "",
				}})
		} else {
			// Defensive: clear a schedule that points at this order even when
			// the change_type was not recorded correctly.
			_, _ = config.UserSubscriptionsCollection.UpdateMany(ctx,
				bson.M{"user_id": order.UserID, "status": "active", "pending_order_id": order.ID},
				bson.M{"$unset": bson.M{
					"pending_plan_id":      "",
					"pending_plan_name":    "",
					"pending_effective_at": "",
					"pending_order_id":     "",
				}})
		}
		_, _ = config.UserSubscriptionsCollection.UpdateMany(ctx,
			bson.M{"user_id": order.UserID, "status": "active", "subscription_id": order.PlanID},
			bson.M{"$set": bson.M{
				"status":        "cancelled",
				"canceled_at":   now,
				"cancel_reason": "refund",
			}})
	}
	return &order, nil
}

// AdminSetPaymentStatus lets an admin mark a pending order paid (offline
// settlement) or failed. Marking paid activates the plan and issues the
// invoice/receipt exactly like a student checkout confirmation.
func AdminSetPaymentStatus(id, status string) error {
	status = strings.ToLower(strings.TrimSpace(status))
	switch status {
	case "pending", "paid", "failed", "cancelled":
	default:
		return ErrOrderStatus
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()

	if status != "paid" {
		// Only a pending order may move to failed/cancelled/pending. Allowing
		// paid -> pending (or failed -> paid via this branch) let an admin
		// silently revoke a live plan while keeping the invoice and access
		// untouched — a status regression, not a real refund/cancel.
		if status == "pending" {
			return ErrOrderStatus
		}
		res, err := config.SubscriptionOrdersCollection.UpdateOne(ctx,
			bson.M{"_id": id, "status": "pending"},
			bson.M{"$set": bson.M{"status": status}})
		if err != nil {
			return err
		}
		if res.MatchedCount == 0 {
			var existing models.SubscriptionOrder
			if lookupErr := config.SubscriptionOrdersCollection.FindOne(ctx, bson.M{"_id": id}).Decode(&existing); errors.Is(lookupErr, mongo.ErrNoDocuments) {
				return ErrOrderNotFound
			} else if lookupErr != nil {
				return lookupErr
			}
			return ErrOrderStatus
		}
		return nil
	}

	// Claim pending -> paid atomically so a double click cannot activate twice.
	now := time.Now().UTC()
	var order models.SubscriptionOrder
	err := config.SubscriptionOrdersCollection.FindOneAndUpdate(ctx,
		bson.M{"_id": id, "status": "pending"},
		bson.M{"$set": bson.M{"status": "paid", "paid_at": now}},
		options.FindOneAndUpdate().SetReturnDocument(options.After)).Decode(&order)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			var existing models.SubscriptionOrder
			if lookupErr := config.SubscriptionOrdersCollection.FindOne(ctx, bson.M{"_id": id}).Decode(&existing); errors.Is(lookupErr, mongo.ErrNoDocuments) {
				return ErrOrderNotFound
			} else if lookupErr != nil {
				return lookupErr
			}
			return ErrOrderNotPending
		}
		return err
	}
	if err := applyPaidOrder(ctx, &order); err != nil {
		// Release the paid claim so the admin can retry instead of being left
		// with a paid order that granted no plan. ErrOrderStale already marked
		// the order expired, so it is not reverted.
		if !errors.Is(err, ErrOrderStale) {
			_, _ = config.SubscriptionOrdersCollection.UpdateOne(ctx,
				bson.M{"_id": order.ID, "status": "paid"},
				bson.M{"$set": bson.M{"status": "pending"}, "$unset": bson.M{"paid_at": ""}})
		}
		return err
	}
	if _, err := billingsvc.IssueForOrder(&order); err != nil {
		log.Printf("invoice issue failed for order %s: %v", order.ID, err)
	}
	return nil
}

// ExpireStalePendingOrders closes abandoned checkouts. Without this a student
// who starts checkout and walks away is blocked from starting a new one forever
// by ErrPendingOrderExists. Runs lazily on checkout/order reads.
func ExpireStalePendingOrders() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, _ = config.SubscriptionOrdersCollection.UpdateMany(ctx,
		bson.M{"status": "pending", "created_at": bson.M{"$lt": time.Now().UTC().Add(-45 * time.Minute)}},
		bson.M{"$set": bson.M{"status": "expired", "expired_at": time.Now().UTC()}})
}

// dateRange turns YYYY-MM-DD bounds into a created_at range. An empty or
// unparseable bound is ignored so a partial filter still works.
func dateRange(from, to string) bson.M {
	rng := bson.M{}
	if t, err := time.Parse("2006-01-02", strings.TrimSpace(from)); err == nil {
		rng["$gte"] = t
	}
	if t, err := time.Parse("2006-01-02", strings.TrimSpace(to)); err == nil {
		rng["$lt"] = t.AddDate(0, 0, 1)
	}
	if len(rng) == 0 {
		return nil
	}
	return rng
}
