package certificate

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"gobackend/config"

	"go.mongodb.org/mongo-driver/bson"
)

// TestTerminatedAndRevokedCertificates covers two rules that only regressions
// can break silently:
//   - a terminated (malpractice) attempt must never receive a certificate even
//     though its scored result says is_completed=true;
//   - a revoked certificate must not be downloadable by the student, while the
//     admin audit path can still retrieve it.
//
// Opt-in because it uses a real MongoDB.
func TestTerminatedAndRevokedCertificates(t *testing.T) {
	if os.Getenv("TRU_TEST_MONGO") != "1" {
		t.Skip("set TRU_TEST_MONGO=1 to run the MongoDB integration test")
	}
	if err := config.ConnectDatabase(); err != nil {
		t.Fatalf("connect mongo: %v", err)
	}
	// Registered first so LIFO cleanup runs it last, after the fixture delete.
	t.Cleanup(config.DisconnectDatabase)

	ctx := context.Background()
	stamp := time.Now().UTC().Format("20060102150405.000000000")
	userID := "audit-cert-user-" + stamp
	regID := "audit-cert-reg-" + stamp
	resultID := "audit-cert-result-" + stamp
	t.Cleanup(func() {
		_, _ = config.CertificatesCollection.DeleteMany(ctx, bson.M{"result_id": resultID})
		_, _ = config.TruDB.Collection("mbti_results").DeleteMany(ctx, bson.M{"_id": resultID})
		_, _ = config.TruDB.Collection("mbti_registrations").DeleteMany(ctx, bson.M{"_id": regID})
	})

	now := time.Now().UTC()
	if _, err := config.TruDB.Collection("mbti_results").InsertOne(ctx, bson.M{
		"_id": resultID, "user_id": userID, "attempt_id": regID, "email": userID + "@example.com",
		"name": "Audit Student", "mbti_type": "INTJ", "is_completed": true,
		"completed_at": now, "created_at": now,
	}); err != nil {
		t.Fatalf("insert result: %v", err)
	}
	reg := bson.M{"_id": regID, "user_id": userID, "status": "terminated"}
	if _, err := config.TruDB.Collection("mbti_registrations").InsertOne(ctx, reg); err != nil {
		t.Fatalf("insert registration: %v", err)
	}

	if _, err := Issue(userID, "mbti", resultID); !errors.Is(err, ErrNotEligible) {
		t.Fatalf("terminated attempt: err = %v, want ErrNotEligible", err)
	}

	// Completing the registration makes it eligible.
	if _, err := config.TruDB.Collection("mbti_registrations").UpdateOne(ctx,
		bson.M{"_id": regID}, bson.M{"$set": bson.M{"status": "completed"}}); err != nil {
		t.Fatalf("complete registration: %v", err)
	}
	cert, err := Issue(userID, "mbti", resultID)
	if err != nil {
		t.Fatalf("issue completed certificate: %v", err)
	}
	if cert.Outcome != "Personality type: INTJ" {
		t.Fatalf("outcome = %q, want the MBTI type", cert.Outcome)
	}

	if err := Revoke(cert.CertNo, true); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	if _, err := GetPDF(userID, "mbti", resultID); !errors.Is(err, ErrCertRevoked) {
		t.Fatalf("revoked download: err = %v, want ErrCertRevoked", err)
	}
	if _, err := GetPDFForAdmin("mbti", resultID); err != nil {
		t.Fatalf("admin audit download of revoked certificate: %v", err)
	}
}
