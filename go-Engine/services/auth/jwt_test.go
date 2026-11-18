package authsvc

import (
	"testing"

	"gobackend/models"
)

func TestGenerateJWTIncludesAdminAuthorizationContract(t *testing.T) {
	t.Setenv("JWT_SECRET", "test-jwt-secret")
	user := &models.User{
		ID:                   "admin-id",
		Email:                "admin@example.com",
		Role:                 "admin",
		AdminType:            models.AdminTypeTestTrainingAdmin,
		PlatformAccess:       models.PlatformAccess{TestTraining: true},
		Permissions:          models.AdminPermissions{StorageManagement: true},
		IsActive:             true,
		RequirePasswordReset: false,
		AuthVersion:          7,
		Password:             "must-not-appear",
		ResetToken:           "must-not-appear",
	}
	token, err := GenerateJWT(user)
	if err != nil {
		t.Fatalf("GenerateJWT() error = %v", err)
	}
	claims, err := ValidateJWT(token)
	if err != nil {
		t.Fatalf("ValidateJWT() error = %v", err)
	}
	for _, key := range []string{"adminType", "platformAccess", "permissions", "isActive", "authVersion", "requirePasswordReset"} {
		if _, ok := (*claims)[key]; !ok {
			t.Errorf("JWT claims missing %q", key)
		}
	}
	if (*claims)["authVersion"] != float64(7) {
		t.Fatalf("authVersion claim = %#v, want 7", (*claims)["authVersion"])
	}
	if _, ok := (*claims)["password"]; ok {
		t.Fatal("JWT exposed password")
	}
	if _, ok := (*claims)["reset_token"]; ok {
		t.Fatal("JWT exposed reset token")
	}
}
