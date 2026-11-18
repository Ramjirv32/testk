package admin_management

import (
	"testing"

	"gobackend/models"
	authsvc "gobackend/services/auth"

	"golang.org/x/crypto/bcrypt"
)

func TestNormalizeEmail(t *testing.T) {
	got, ok := normalizeEmail("  ADMIN.Example@Example.COM  ")
	if !ok || got != "admin.example@example.com" {
		t.Fatalf("normalizeEmail() = (%q, %v), want lowercase normalized address", got, ok)
	}
	if _, ok := normalizeEmail("Not an email"); ok {
		t.Fatal("normalizeEmail accepted an invalid address")
	}
	if _, ok := normalizeEmail("Admin <admin@example.com>"); ok {
		t.Fatal("normalizeEmail accepted a display-name address")
	}
}

func TestAdminDeleteSafetyRules(t *testing.T) {
	if reason := adminDeleteRejectionReason(models.User{ID: "super", Email: "admin@gre.com", AdminType: models.AdminTypeSuperAdmin, CreatedBy: "seed"}, "actor"); reason == "" {
		t.Fatal("Super Admin deletion was not rejected")
	}
	if reason := adminDeleteRejectionReason(models.User{ID: "self", Email: "self@example.com", CreatedBy: "creator"}, "self"); reason == "" {
		t.Fatal("self-delete was not rejected")
	}
	if reason := adminDeleteRejectionReason(models.User{ID: "bootstrap", Email: "ADMIN@GRE.COM", CreatedBy: "creator"}, "actor"); reason == "" {
		t.Fatal("bootstrap admin deletion was not rejected")
	}
	if reason := adminDeleteRejectionReason(models.User{ID: "legacy", Email: "legacy@example.com"}, "actor"); reason == "" {
		t.Fatal("legacy admin deletion without createdBy was not rejected")
	}
	if reason := adminDeleteRejectionReason(models.User{ID: "managed", Email: "managed@example.com", CreatedBy: "actor"}, "actor"); reason != "" {
		t.Fatalf("managed admin should be deletable, got rejection: %s", reason)
	}
}

func TestSuperAdminMutationSafetyRule(t *testing.T) {
	if reason := superAdminMutationRejectionReason(models.User{AdminType: models.AdminTypeSuperAdmin}); reason == "" {
		t.Fatal("Super Admin mutation was not rejected")
	}
	if reason := superAdminMutationRejectionReason(models.User{AdminType: models.AdminTypeGRETrainingAdmin}); reason != "" {
		t.Fatalf("GRE Training Admin mutation unexpectedly rejected: %s", reason)
	}
}

func TestValidAdminType(t *testing.T) {
	for _, adminType := range []models.AdminType{
		models.AdminTypeSuperAdmin,
		models.AdminTypeGRETrainingAdmin,
		models.AdminTypeTestTrainingAdmin,
	} {
		if !validAdminType(adminType) {
			t.Errorf("validAdminType(%q) = false", adminType)
		}
	}
	if validAdminType("student") {
		t.Fatal("validAdminType accepted an unsupported type")
	}
}

func TestInvitationCredentialPrimitives(t *testing.T) {
	password, err := randomTemporaryPassword()
	if err != nil {
		t.Fatalf("randomTemporaryPassword() error = %v", err)
	}
	if len(password) < 32 {
		t.Fatalf("temporary password length = %d, want at least 32", len(password))
	}
	hash, err := authsvc.HashPassword(password)
	if err != nil {
		t.Fatalf("HashPassword() error = %v", err)
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		t.Fatal("bcrypt hash does not verify against generated password")
	}
	if hash == password {
		t.Fatal("temporary password was not hashed")
	}

	const rawToken = "single-use-invitation-token"
	tokenHash := hashOneTimeToken(rawToken)
	if tokenHash == rawToken || tokenHash != hashOneTimeToken(rawToken) {
		t.Fatal("one-time token hash is not a deterministic digest")
	}
}
