package authsvc

import (
	"errors"
	"testing"
	"time"

	"gobackend/models"
)

func TestManagedAdminMirrorFields(t *testing.T) {
	admin := &models.User{
		Name:                 "Managed Admin",
		Email:                "ADMIN@example.com",
		Password:             "$2a$test-hash",
		Role:                 "admin",
		AdminType:            models.AdminTypeTestTrainingAdmin,
		PlatformAccess:       models.PlatformAccess{TestTraining: true},
		Permissions:          models.AdminPermissions{StorageManagement: true},
		IsActive:             false,
		RequirePasswordReset: true,
		CreatedBy:            "creator-id",
		UpdatedBy:            "updater-id",
		ResetToken:           "sha256-token-digest",
		ResetTokenExpiry:     time.Unix(100, 0).UTC(),
	}
	set, unset := managedAdminMirrorFields(admin, "admin@example.com", "admin", time.Unix(1, 0), time.Unix(2, 0))
	if set["role"] != "admin" || set["adminType"] != models.AdminTypeTestTrainingAdmin || set["isActive"] != false {
		t.Fatalf("admin identity/status not mirrored: %#v", set)
	}
	if set["password"] != admin.Password || set["reset_token"] != admin.ResetToken || set["createdBy"] != admin.CreatedBy || set["updatedBy"] != admin.UpdatedBy {
		t.Fatalf("admin credentials/metadata not mirrored: %#v", set)
	}
	if _, ok := set["gre_access"]; ok {
		t.Fatal("admin mirror changed a student GRE access flag")
	}
	if _, ok := set["ielts_access"]; ok {
		t.Fatal("admin mirror changed a student IELTS access flag")
	}
	if len(unset) != 0 {
		t.Fatalf("unexpected fields unset when token is present: %#v", unset)
	}

	admin.ResetToken = ""
	_, unset = managedAdminMirrorFields(admin, "admin@example.com", "admin", time.Time{}, time.Time{})
	if _, ok := unset["reset_token"]; !ok {
		t.Fatal("reset token was not scheduled for clearing")
	}
	if _, ok := unset["reset_token_expiry"]; !ok {
		t.Fatal("reset expiry was not scheduled for clearing")
	}
}

func TestStudentMirrorUpdateDoesNotChangeStudentAccessFlags(t *testing.T) {
	fields := existingStudentMirrorFields(&models.User{Name: "Student", Password: "bcrypt-hash", Country: "US", Phone: "555"}, "student@example.com", time.Unix(200, 0))
	if _, ok := fields["gre_access"]; ok {
		t.Fatal("student update changed gre_access")
	}
	if _, ok := fields["ielts_access"]; ok {
		t.Fatal("student update changed ielts_access")
	}
}

func TestStudentSyncRoleErrorDoesNotConvertAdmins(t *testing.T) {
	if err := studentSyncRoleError("admin", true); err != nil {
		t.Fatalf("active admin should be preserved: %v", err)
	}
	if err := studentSyncRoleError("admin", false); !errors.Is(err, ErrInactiveAdmin) {
		t.Fatalf("inactive admin error = %v, want ErrInactiveAdmin", err)
	}
	if err := studentSyncRoleError("student", false); err != nil {
		t.Fatalf("student should be updatable: %v", err)
	}
	if err := studentSyncRoleError("supervisor", true); !errors.Is(err, ErrAccountTypeConflict) {
		t.Fatalf("unexpected role error = %v, want ErrAccountTypeConflict", err)
	}
}

func TestSignupCannotProvisionOverGREAdmins(t *testing.T) {
	if err := studentSignupRoleError("admin", true); !errors.Is(err, ErrAccountTypeConflict) {
		t.Fatalf("active admin signup error = %v, want ErrAccountTypeConflict", err)
	}
	if err := studentSignupRoleError("admin", false); !errors.Is(err, ErrInactiveAdmin) {
		t.Fatalf("inactive admin signup error = %v, want ErrInactiveAdmin", err)
	}
	if err := studentSignupRoleError("student", true); err != nil {
		t.Fatalf("student signup was rejected: %v", err)
	}
}

func TestAdminLoginRequiresActiveStatus(t *testing.T) {
	if adminMayAuthenticate(&models.User{Role: "admin", IsActive: false}) {
		t.Fatal("inactive admin was allowed to authenticate")
	}
	if !adminMayAuthenticate(&models.User{Role: "admin", IsActive: true}) {
		t.Fatal("active admin was denied authentication")
	}
	if !adminMayAuthenticate(&models.User{Role: "user", IsActive: false}) {
		t.Fatal("legacy student role semantics were changed")
	}
}

func TestHashOneTimeTokenUsesSHA256Digest(t *testing.T) {
	const raw = "raw-reset-token"
	hash := HashOneTimeToken(raw)
	if hash == raw || len(hash) != 64 || hash != HashOneTimeToken(raw) {
		t.Fatalf("unexpected one-time token hash: %q", hash)
	}
}

func TestAdminPanelLoginError(t *testing.T) {
	superAdmin := &models.User{Role: "admin", IsActive: true, AdminType: models.AdminTypeSuperAdmin}
	if err := adminPanelLoginError(superAdmin); err != nil {
		t.Fatalf("super admin was denied panel login: %v", err)
	}

	testTraining := &models.User{Role: "admin", IsActive: true, AdminType: models.AdminTypeTestTrainingAdmin, PlatformAccess: models.PlatformAccess{TestTraining: true}}
	if err := adminPanelLoginError(testTraining); err != nil {
		t.Fatalf("test-training admin was denied panel login: %v", err)
	}

	testTrainingDisabled := &models.User{Role: "admin", IsActive: true, AdminType: models.AdminTypeTestTrainingAdmin, PlatformAccess: models.PlatformAccess{TestTraining: false}}
	if err := adminPanelLoginError(testTrainingDisabled); !errors.Is(err, ErrGREAdminMustUseGREPanel) {
		t.Fatalf("test-training admin without access = %v, want ErrGREAdminMustUseGREPanel", err)
	}

	greAdmin := &models.User{Role: "admin", IsActive: true, AdminType: models.AdminTypeGRETrainingAdmin}
	if err := adminPanelLoginError(greAdmin); !errors.Is(err, ErrGREAdminMustUseGREPanel) {
		t.Fatalf("GRE admin = %v, want ErrGREAdminMustUseGREPanel", err)
	}

	inactive := &models.User{Role: "admin", IsActive: false, AdminType: models.AdminTypeSuperAdmin}
	if err := adminPanelLoginError(inactive); !errors.Is(err, ErrInactiveAdmin) {
		t.Fatalf("inactive admin = %v, want ErrInactiveAdmin", err)
	}

	student := &models.User{Role: "user"}
	if err := adminPanelLoginError(student); err != nil {
		t.Fatalf("student was blocked by the admin panel gate: %v", err)
	}
}
