package authsvc

import (
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/bson"
)

func TestPasswordResetLinkExpiresAfterTenMinutes(t *testing.T) {
	if passwordResetLifetime != 10*time.Minute {
		t.Fatalf("reset link lifetime = %s, want 10m", passwordResetLifetime)
	}
}

func TestPasswordResetUpdateConsumesTokenWithoutChangingActiveStatus(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	filter := passwordResetFilter("sha256-digest", now)
	if filter["reset_token"] != "sha256-digest" {
		t.Fatalf("reset filter token = %#v", filter["reset_token"])
	}
	expiry, ok := filter["reset_token_expiry"].(bson.M)
	if !ok || expiry["$gt"] != now {
		t.Fatalf("reset filter expiry = %#v", filter["reset_token_expiry"])
	}

	update := passwordResetUpdate("bcrypt-hash", now)
	set := update["$set"].(bson.M)
	unset := update["$unset"].(bson.M)
	if set["password"] != "bcrypt-hash" || set["requirePasswordReset"] != false {
		t.Fatalf("unexpected reset fields: %#v", set)
	}
	if _, ok := set["isActive"]; ok {
		t.Fatal("password activation must preserve the existing isActive value")
	}
	if _, ok := unset["reset_token"]; !ok {
		t.Fatal("reset token is not cleared on consumption")
	}
	if _, ok := unset["reset_token_expiry"]; !ok {
		t.Fatal("reset token expiry is not cleared on consumption")
	}
}
