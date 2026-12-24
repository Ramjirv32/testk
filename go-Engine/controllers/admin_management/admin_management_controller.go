package admin_management

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"gobackend/config"
	"gobackend/middleware"
	"gobackend/models"
	authsvc "gobackend/services/auth"
	"gobackend/services/authstate"
	"gobackend/services/messaging"
	"gobackend/utils"

	"github.com/gorilla/mux"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

const invitationLifetime = 24 * time.Hour

var caseInsensitiveCollation = &options.Collation{Locale: "en", Strength: 2}

type createAdminRequest struct {
	Name           string                  `json:"name"`
	Email          string                  `json:"email"`
	AdminType      models.AdminType        `json:"adminType"`
	PlatformAccess models.PlatformAccess   `json:"platformAccess"`
	Permissions    models.AdminPermissions `json:"permissions"`
	IsActive       *bool                   `json:"isActive"`
}

type patchAdminRequest struct {
	Name           *string                  `json:"name"`
	Email          *string                  `json:"email"`
	AdminType      *models.AdminType        `json:"adminType"`
	PlatformAccess *models.PlatformAccess   `json:"platformAccess"`
	Permissions    *models.AdminPermissions `json:"permissions"`
}

type adminStatusRequest struct {
	IsActive *bool `json:"isActive"`
}

func ListAdmins(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	cursor, err := config.UserCollection.Find(ctx, bson.M{"role": "admin"})
	if err != nil {
		respondInternalError(w, "Failed to fetch administrators", err)
		return
	}
	defer cursor.Close(ctx)

	admins := make([]models.User, 0)
	if err := cursor.All(ctx, &admins); err != nil {
		respondInternalError(w, "Failed to decode administrators", err)
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"count": len(admins), "admins": admins})
}

func CreateAdmin(w http.ResponseWriter, r *http.Request) {
	var req createAdminRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
		return
	}
	name := strings.TrimSpace(req.Name)
	email, ok := normalizeEmail(req.Email)
	if name == "" || !ok || !validAdminType(req.AdminType) {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Name, valid email, and valid adminType are required"})
		return
	}
	if req.AdminType == models.AdminTypeSuperAdmin {
		utils.RespondJSON(w, http.StatusForbidden, map[string]string{"error": "The Super Admin account is fixed and cannot be created from Admin Management"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	var existing models.User
	err := config.UserCollection.FindOne(ctx, bson.M{"email": email}, options.FindOne().SetCollation(caseInsensitiveCollation)).Decode(&existing)
	if err == nil {
		utils.RespondJSON(w, http.StatusConflict, map[string]string{"error": "An account with this email already exists"})
		return
	}
	if !errors.Is(err, mongo.ErrNoDocuments) {
		respondInternalError(w, "Failed to check email availability", err)
		return
	}

	temporaryPassword, err := randomTemporaryPassword()
	if err != nil {
		respondInternalError(w, "Failed to generate administrator credentials", err)
		return
	}
	passwordHash, err := authsvc.HashPassword(temporaryPassword)
	if err != nil {
		respondInternalError(w, "Failed to secure administrator credentials", err)
		return
	}
	// Do not retain the temporary password after producing its bcrypt hash.
	temporaryPassword = ""

	rawToken, err := authsvc.GenerateToken()
	if err != nil {
		respondInternalError(w, "Failed to generate activation token", err)
		return
	}
	now := time.Now().UTC()
	active := true
	if req.IsActive != nil {
		active = *req.IsActive
	}
	actorID, _ := r.Context().Value(middleware.UserIDKey).(string)
	admin := models.User{
		ID:                   primitive.NewObjectID().Hex(),
		Name:                 name,
		Email:                email,
		Password:             passwordHash,
		Role:                 "admin",
		AdminType:            req.AdminType,
		PlatformAccess:       req.PlatformAccess,
		Permissions:          models.AdminPermissions{},
		IsActive:             active,
		RequirePasswordReset: true,
		ResetToken:           hashOneTimeToken(rawToken),
		ResetTokenExpiry:     now.Add(invitationLifetime),
		CreatedBy:            actorID,
		UpdatedBy:            actorID,
		CreatedAt:            now,
		UpdatedAt:            now,
	}
	if _, err := config.UserCollection.InsertOne(ctx, admin); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			utils.RespondJSON(w, http.StatusConflict, map[string]string{"error": "An account with this email already exists"})
			return
		}
		respondInternalError(w, "Failed to create administrator", err)
		return
	}

	if err := authsvc.SyncManagedAdminToGREDB(ctx, &admin); err != nil {
		respondInternalError(w, "Administrator created but GRE account sync failed", err)
		return
	}
	if err := messaging.NewEmailService().SendAdminActivationEmail(admin.Email, rawToken); err != nil {
		respondInternalError(w, "Administrator created but invitation email failed; resend the invitation after checking mail configuration", err)
		return
	}

	utils.RespondJSON(w, http.StatusCreated, admin)
}

func GetAdmin(w http.ResponseWriter, r *http.Request) {
	admin, _ := findAdmin(w, r)
	if admin == nil {
		return
	}
	utils.RespondJSON(w, http.StatusOK, admin)
}

func PatchAdmin(w http.ResponseWriter, r *http.Request) {
	admin, _ := findAdmin(w, r)
	if admin == nil {
		return
	}
	if reason := superAdminMutationRejectionReason(*admin); reason != "" {
		utils.RespondJSON(w, http.StatusForbidden, map[string]string{"error": reason})
		return
	}
	var req patchAdminRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
		return
	}
	updates := bson.M{}
	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name == "" {
			utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Name cannot be empty"})
			return
		}
		updates["name"] = name
	}
	if req.Email != nil {
		email, ok := normalizeEmail(*req.Email)
		if !ok {
			utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Valid email is required"})
			return
		}
		var existing models.User
		err := config.UserCollection.FindOne(r.Context(), bson.M{"email": email, "_id": bson.M{"$ne": admin.ID}}, options.FindOne().SetCollation(caseInsensitiveCollation)).Decode(&existing)
		if err == nil {
			utils.RespondJSON(w, http.StatusConflict, map[string]string{"error": "An account with this email already exists"})
			return
		}
		if !errors.Is(err, mongo.ErrNoDocuments) {
			respondInternalError(w, "Failed to check email availability", err)
			return
		}
		updates["email"] = email
	}
	if req.AdminType != nil {
		if !validAdminType(*req.AdminType) {
			utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid adminType"})
			return
		}
		if admin.ID == actorID(r) && *req.AdminType != models.AdminTypeSuperAdmin {
			utils.RespondJSON(w, http.StatusConflict, map[string]string{"error": "You cannot remove your own Super Admin access"})
			return
		}
		updates["adminType"] = *req.AdminType
	}
	if req.PlatformAccess != nil {
		updates["platformAccess"] = req.PlatformAccess
	}
	if req.Permissions != nil {
		updates["permissions"] = models.AdminPermissions{}
	}
	if len(updates) == 0 {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "At least one supported field is required"})
		return
	}
	updates["updatedBy"] = actorID(r)
	updates["updatedAt"] = time.Now().UTC()

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	_, err := config.UserCollection.UpdateOne(ctx, bson.M{"_id": admin.ID, "role": "admin"}, bson.M{"$set": updates, "$inc": bson.M{"authVersion": 1}})
	if err == nil {
		authstate.Invalidate(ctx, admin.ID)
	}
	if err != nil {
		if mongo.IsDuplicateKeyError(err) {
			utils.RespondJSON(w, http.StatusConflict, map[string]string{"error": "An account with this email already exists"})
			return
		}
		respondInternalError(w, "Failed to update administrator", err)
		return
	}
	admin, _ = findAdmin(w, r)
	if admin == nil {
		return
	}
	if err := authsvc.SyncManagedAdminToGREDB(ctx, admin); err != nil {
		respondInternalError(w, "Failed to sync administrator", err)
		return
	}
	utils.RespondJSON(w, http.StatusOK, admin)
}

func PatchAdminStatus(w http.ResponseWriter, r *http.Request) {
	admin, _ := findAdmin(w, r)
	if admin == nil {
		return
	}
	if reason := superAdminMutationRejectionReason(*admin); reason != "" {
		utils.RespondJSON(w, http.StatusForbidden, map[string]string{"error": reason})
		return
	}
	var req adminStatusRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.IsActive == nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "isActive is required"})
		return
	}
	if admin.ID == actorID(r) && !*req.IsActive {
		utils.RespondJSON(w, http.StatusConflict, map[string]string{"error": "You cannot deactivate your own account"})
		return
	}
	if err := updateAdmin(w, r, admin.ID, bson.M{"isActive": *req.IsActive}); err != nil {
		return
	}
	admin, _ = findAdmin(w, r)
	if admin == nil {
		return
	}
	if err := authsvc.SyncManagedAdminToGREDB(r.Context(), admin); err != nil {
		respondInternalError(w, "Failed to sync administrator status", err)
		return
	}
	utils.RespondJSON(w, http.StatusOK, admin)
}

func DeleteAdmin(w http.ResponseWriter, r *http.Request) {
	admin, _ := findAdmin(w, r)
	if admin == nil {
		return
	}
	if reason := adminDeleteRejectionReason(*admin, actorID(r)); reason != "" {
		utils.RespondJSON(w, http.StatusConflict, map[string]string{"error": reason})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	if err := authsvc.DeleteManagedAdminFromGREDB(ctx, admin.Email); err != nil {
		respondInternalError(w, "Failed to delete administrator mirror", err)
		return
	}
	result, err := config.UserCollection.DeleteOne(ctx, bson.M{"_id": admin.ID, "role": "admin"})
	if err != nil {
		respondInternalError(w, "Failed to delete administrator", err)
		return
	}
	if result.DeletedCount == 0 {
		utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": "Administrator not found"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]string{"message": "Administrator deleted successfully"})
}

func ResendAdminInvite(w http.ResponseWriter, r *http.Request) {
	admin, _ := findAdmin(w, r)
	if admin == nil {
		return
	}
	if reason := superAdminMutationRejectionReason(*admin); reason != "" {
		utils.RespondJSON(w, http.StatusForbidden, map[string]string{"error": reason})
		return
	}
	rawToken, err := authsvc.GenerateToken()
	if err != nil {
		respondInternalError(w, "Failed to generate activation token", err)
		return
	}
	updates := bson.M{
		"reset_token":          hashOneTimeToken(rawToken),
		"reset_token_expiry":   time.Now().UTC().Add(invitationLifetime),
		"requirePasswordReset": true,
		"updatedBy":            actorID(r),
		"updatedAt":            time.Now().UTC(),
	}
	if err := updateAdmin(w, r, admin.ID, updates); err != nil {
		return
	}
	admin, _ = findAdmin(w, r)
	if admin == nil {
		return
	}
	if err := authsvc.SyncManagedAdminToGREDB(r.Context(), admin); err != nil {
		respondInternalError(w, "Failed to sync administrator invitation", err)
		return
	}
	if err := messaging.NewEmailService().SendAdminActivationEmail(admin.Email, rawToken); err != nil {
		respondInternalError(w, "Failed to send administrator invitation", err)
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]string{"message": "Administrator invitation sent"})
}

func findAdmin(w http.ResponseWriter, r *http.Request) (*models.User, int) {
	id := strings.TrimSpace(mux.Vars(r)["id"])
	if id == "" {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Administrator id is required"})
		return nil, http.StatusBadRequest
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	var admin models.User
	err := config.UserCollection.FindOne(ctx, bson.M{"_id": id, "role": "admin"}).Decode(&admin)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": "Administrator not found"})
			return nil, http.StatusNotFound
		}
		respondInternalError(w, "Failed to fetch administrator", err)
		return nil, http.StatusInternalServerError
	}
	return &admin, http.StatusOK
}

func updateAdmin(w http.ResponseWriter, r *http.Request, id string, fields bson.M) error {
	fields["updatedBy"] = actorID(r)
	fields["updatedAt"] = time.Now().UTC()
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	result, err := config.UserCollection.UpdateOne(ctx, bson.M{"_id": id, "role": "admin"}, bson.M{"$set": fields, "$inc": bson.M{"authVersion": 1}})
	if err == nil {
		authstate.Invalidate(ctx, id)
	}
	if err != nil {
		respondInternalError(w, "Failed to update administrator", err)
		return err
	}
	if result.MatchedCount == 0 {
		utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": "Administrator not found"})
		return mongo.ErrNoDocuments
	}
	return nil
}

func actorID(r *http.Request) string {
	id, _ := r.Context().Value(middleware.UserIDKey).(string)
	return id
}

func normalizeEmail(email string) (string, bool) {
	email = strings.ToLower(strings.TrimSpace(email))
	parsed, err := mail.ParseAddress(email)
	if err != nil || parsed.Address != email || !strings.Contains(email, "@") {
		return "", false
	}
	return email, true
}

func adminDeleteRejectionReason(admin models.User, currentAdminID string) string {
	if reason := superAdminMutationRejectionReason(admin); reason != "" {
		return reason
	}
	if admin.ID == currentAdminID {
		return "You cannot delete your own account"
	}
	if strings.EqualFold(strings.TrimSpace(admin.Email), "admin@gre.com") {
		return "The bootstrap admin account cannot be deleted"
	}
	if strings.TrimSpace(admin.CreatedBy) == "" {
		return "Legacy administrators cannot be deleted; disable the account instead"
	}
	return ""
}

// The single Super Admin is provisioned by the protected migration/bootstrap
// path. Admin Management must never be able to alter, disable, invite, or
// delete that account, including through direct API calls.
func superAdminMutationRejectionReason(admin models.User) string {
	if admin.AdminType == models.AdminTypeSuperAdmin {
		return "The Super Admin account is fixed and cannot be changed"
	}
	return ""
}

func validAdminType(adminType models.AdminType) bool {
	switch adminType {
	case models.AdminTypeSuperAdmin, models.AdminTypeGRETrainingAdmin, models.AdminTypeTestTrainingAdmin:
		return true
	default:
		return false
	}
}

func randomTemporaryPassword() (string, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", fmt.Errorf("generate random password: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(bytes), nil
}

func hashOneTimeToken(token string) string {
	return authsvc.HashOneTimeToken(token)
}

func respondInternalError(w http.ResponseWriter, message string, err error) {
	log.Printf("%s: %v", message, err)
	utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": message})
}
