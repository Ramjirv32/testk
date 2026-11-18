package middleware

import (
	"testing"

	"gobackend/models"
)

func TestJWTAuthVersionDecodesCurrentAndLegacyClaims(t *testing.T) {
	if got := jwtAuthVersion(float64(3)); got != 3 {
		t.Fatalf("jwtAuthVersion(float64(3)) = %d, want 3", got)
	}
	if got := jwtAuthVersion(nil); got != 0 {
		t.Fatalf("jwtAuthVersion(nil) = %d, want 0 for legacy tokens", got)
	}
}

func TestAdminPanelEligibility(t *testing.T) {
	allowed := []models.User{
		{Role: "admin", AdminType: models.AdminTypeSuperAdmin, IsActive: true},
		{Role: "admin", AdminType: models.AdminTypeTestTrainingAdmin, PlatformAccess: models.PlatformAccess{TestTraining: true}, IsActive: true},
	}
	for _, user := range allowed {
		if !isAdminPanelEligible(user) {
			t.Errorf("eligible admin was rejected: %+v", user)
		}
	}
	denied := []models.User{
		{Role: "user", AdminType: models.AdminTypeSuperAdmin, IsActive: true},
		{Role: "admin", AdminType: models.AdminTypeGRETrainingAdmin, IsActive: true},
		{Role: "admin", AdminType: models.AdminTypeTestTrainingAdmin, PlatformAccess: models.PlatformAccess{TestTraining: true}, IsActive: false},
		{Role: "admin", AdminType: models.AdminTypeTestTrainingAdmin, IsActive: true},
	}
	for _, user := range denied {
		if isAdminPanelEligible(user) {
			t.Errorf("ineligible admin was accepted: %+v", user)
		}
	}
}

func TestTestTrainingAdminAccessIncludesAllAssessmentGroups(t *testing.T) {
	eligible := []models.User{
		{Role: "admin", AdminType: models.AdminTypeTestTrainingAdmin, PlatformAccess: models.PlatformAccess{TestTraining: true}, IsActive: true},
		{Role: "admin", AdminType: models.AdminTypeSuperAdmin, IsActive: true},
	}
	for _, user := range eligible {
		if !isActiveTestTrainingAdmin(user) {
			t.Errorf("eligible Test Training administrator was rejected: %+v", user)
		}
	}

	denied := []models.User{
		{Role: "admin", AdminType: models.AdminTypeGRETrainingAdmin, PlatformAccess: models.PlatformAccess{GRE: true}, IsActive: true},
		{Role: "admin", AdminType: models.AdminTypeTestTrainingAdmin, IsActive: true},
		{Role: "admin", AdminType: models.AdminTypeTestTrainingAdmin, PlatformAccess: models.PlatformAccess{TestTraining: true}, IsActive: false},
	}
	for _, user := range denied {
		if isActiveTestTrainingAdmin(user) {
			t.Errorf("ineligible administrator received Test Training access: %+v", user)
		}
	}
}

func TestIsActiveSuperAdmin(t *testing.T) {
	eligible := models.User{
		Role:      "admin",
		AdminType: models.AdminTypeSuperAdmin,
		IsActive:  true,
	}
	if !isActiveSuperAdmin(eligible) {
		t.Fatal("active Super Admin was rejected")
	}

	ineligible := []models.User{
		{Role: "user", AdminType: models.AdminTypeSuperAdmin, IsActive: true},
		{Role: "admin", AdminType: models.AdminTypeGRETrainingAdmin, IsActive: true},
		{Role: "admin", AdminType: models.AdminTypeSuperAdmin, IsActive: false},
	}
	for _, user := range ineligible {
		if isActiveSuperAdmin(user) {
			t.Errorf("ineligible user passed: %+v", user)
		}
	}
}
