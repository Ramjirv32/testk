package studentsvc

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"gobackend/config"
	"gobackend/models"
	billingsvc "gobackend/services/billing"

	"go.mongodb.org/mongo-driver/bson"
)

func refundTestSetup(t *testing.T) (context.Context, string) {
	t.Helper()
	if os.Getenv("TRU_TEST_MONGO") != "1" {
		t.Skip("set TRU_TEST_MONGO=1 to run the MongoDB integration test")
	}
	if err := config.ConnectDatabase(); err != nil {
		t.Fatalf("connect mongo: %v", err)
	}
	t.Cleanup(config.DisconnectDatabase)
	userID := "audit-refund-" + time.Now().UTC().Format("20060102150405.000000000")
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = config.SubscriptionOrdersCollection.DeleteMany(ctx, bson.M{"user_id": userID})
		_, _ = config.InvoicesCollection.DeleteMany(ctx, bson.M{"user_id": userID})
		_, _ = config.CreditNotesCollection.DeleteMany(ctx, bson.M{"user_id": userID})
		_, _ = config.UserSubscriptionsCollection.DeleteMany(ctx, bson.M{"user_id": userID})
	})
	return context.Background(), userID
}

func insertOrder(t *testing.T, ctx context.Context, userID, id, status string, amount float64) {
	t.Helper()
	now := time.Now().UTC()
	order := models.SubscriptionOrder{
		ID:            id,
		UserID:        userID,
		UserEmail:     userID + "@example.com",
		UserName:      "Audit Refund",
		PlanID:        "1",
		PlanName:      "Free Plan",
		ChangeType:    "new",
		Amount:        amount,
		Currency:      "INR",
		Status:        status,
		PaymentMethod: "manual",
		CreatedAt:     now,
		PaidAt:        now,
		EffectiveAt:   now,
	}
	if _, err := config.SubscriptionOrdersCollection.InsertOne(ctx, order); err != nil {
		t.Fatalf("insert order: %v", err)
	}
}

func TestRefundRejectsInvalidAndSupportsPartial(t *testing.T) {
	ctx, userID := refundTestSetup(t)
	orderID := "audit-order-" + time.Now().UTC().Format("150405.000000000")
	insertOrder(t, ctx, userID, orderID, "paid", 100)

	now := time.Now().UTC()
	if _, err := config.UserSubscriptionsCollection.InsertOne(ctx, models.UserSubscription{
		ID: "audit-sub-" + now.Format("150405.000000000"), UserID: userID, SubscriptionID: "1",
		PlanStartDate: now, PlanEndDate: now.AddDate(1, 0, 0), Status: "active",
		PaymentMethod: "manual", CreatedAt: now,
	}); err != nil {
		t.Fatalf("insert subscription: %v", err)
	}

	// An admin typo must never become a full refund.
	for _, bad := range []float64{0, -50, 150} {
		if _, err := AdminRefundPayment(orderID, bad, "typo", "audit"); !errors.Is(err, ErrInvalidRefund) {
			t.Fatalf("amount %v: err = %v, want ErrInvalidRefund", bad, err)
		}
	}
	stored, err := AdminGetPayment(orderID)
	if err != nil || stored.Status != "paid" || stored.RefundAmount != 0 {
		t.Fatalf("invalid refunds mutated the order: %+v err=%v", stored, err)
	}

	// Partial refund: money recorded, plan still active.
	partial, err := AdminRefundPayment(orderID, 40, "partial", "audit")
	if err != nil {
		t.Fatalf("partial refund: %v", err)
	}
	if partial.Status != "partially_refunded" || partial.RefundAmount != 40 {
		t.Fatalf("partial state = %q / %.2f, want partially_refunded / 40", partial.Status, partial.RefundAmount)
	}
	// The refund flow must have produced an invoice even for a legacy paid
	// order that predates invoicing, and it must show the partial state.
	inv, err := billingsvc.GetByOrderID(orderID)
	if err != nil {
		t.Fatalf("partial refund did not create a referenceable invoice: %v", err)
	}
	if inv.Status != "partially_refunded" || inv.RefundedAmount != 40 {
		t.Fatalf("invoice state = %q / %.2f, want partially_refunded / 40", inv.Status, inv.RefundedAmount)
	}
	var active models.UserSubscription
	if err := config.UserSubscriptionsCollection.FindOne(ctx, bson.M{"user_id": userID, "status": "active"}).Decode(&active); err != nil {
		t.Fatalf("partial refund revoked the plan: %v", err)
	}

	// Two concurrent refunds for the remaining 60: exactly one may win.
	var wg sync.WaitGroup
	var successes, failures int
	var mu sync.Mutex
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := AdminRefundPayment(orderID, 60, "concurrent", "audit")
			mu.Lock()
			defer mu.Unlock()
			if err == nil {
				successes++
			} else {
				failures++
			}
		}()
	}
	wg.Wait()
	if successes != 1 || failures != 1 {
		t.Fatalf("concurrent refunds: %d succeeded, %d failed; want exactly 1/1", successes, failures)
	}

	final, err := AdminGetPayment(orderID)
	if err != nil {
		t.Fatalf("get final order: %v", err)
	}
	if final.Status != "refunded" || final.RefundAmount != 100 {
		t.Fatalf("final state = %q / %.2f, want refunded / 100", final.Status, final.RefundAmount)
	}
}

func TestPaymentStatusCannotRegress(t *testing.T) {
	ctx, userID := refundTestSetup(t)
	paidID := "audit-paid-" + time.Now().UTC().Format("150405.000000000")
	insertOrder(t, ctx, userID, paidID, "paid", 50)

	if err := AdminSetPaymentStatus(paidID, "failed"); !errors.Is(err, ErrOrderStatus) {
		t.Fatalf("paid -> failed err = %v, want ErrOrderStatus", err)
	}
	stored, err := AdminGetPayment(paidID)
	if err != nil || stored.Status != "paid" {
		t.Fatalf("paid order regressed: %+v err=%v", stored, err)
	}

	failedID := "audit-failed-" + time.Now().UTC().Format("150405.000000001")
	insertOrder(t, ctx, userID, failedID, "failed", 50)
	if err := AdminSetPaymentStatus(failedID, "paid"); !errors.Is(err, ErrOrderNotPending) {
		t.Fatalf("failed -> paid err = %v, want ErrOrderNotPending", err)
	}

	// A paid claim whose plan cannot be applied must be released back to
	// pending, never left as "paid" with no access.
	brokenID := "audit-broken-" + time.Now().UTC().Format("150405.000000002")
	now := time.Now().UTC()
	if _, err := config.SubscriptionOrdersCollection.InsertOne(ctx, models.SubscriptionOrder{
		ID: brokenID, UserID: userID, UserEmail: userID + "@example.com", UserName: "Broken",
		PlanID: "plan-does-not-exist", PlanName: "Gone", ChangeType: "new",
		Amount: 10, Currency: "INR", Status: "pending", PaymentMethod: "manual",
		CreatedAt: now, EffectiveAt: now,
	}); err != nil {
		t.Fatalf("insert broken order: %v", err)
	}
	if err := AdminSetPaymentStatus(brokenID, "paid"); !errors.Is(err, ErrPlanNotFound) {
		t.Fatalf("broken plan mark-paid err = %v, want ErrPlanNotFound", err)
	}
	released, err := AdminGetPayment(brokenID)
	if err != nil || released.Status != "pending" || !released.PaidAt.IsZero() {
		t.Fatalf("failed activation left the order paid: %+v err=%v", released, err)
	}
}
