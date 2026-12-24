package authsvc

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"gobackend/config"
	"gobackend/models"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var ErrAccountTypeConflict = errors.New("GRE account has a conflicting role")

// ErrGREAdminMustUseGREPanel is returned when a GRE Training administrator
// (an adminType not eligible for the TRU admin panel) attempts to authenticate
// here. Such accounts belong on the GRE Learning Hub.
var ErrGREAdminMustUseGREPanel = errors.New("this administrator must sign in through the GRE Learning Hub")

func hashResetToken(token string) string {
	digest := sha256.Sum256([]byte(token))
	return hex.EncodeToString(digest[:])
}

// SyncManagedAdminToGREDB mirrors only administrator identity and authorization
// fields. Student GRE/IELTS flags are intentionally not included in this update.
func SyncManagedAdminToGREDB(ctx context.Context, user *models.User) error {
	if user == nil || user.Role != "admin" {
		return errors.New("only admin users can be mirrored as managed admins")
	}
	if config.Client == nil {
		return errors.New("MongoDB client unavailable")
	}

	email := strings.ToLower(strings.TrimSpace(user.Email))
	if email == "" {
		return errors.New("administrator email is required for sync")
	}
	username := userUsername(email)
	collection := config.Client.Database("gre_db").Collection("users")
	var usernameOwner bson.M
	err := collection.FindOne(ctx, bson.M{"username": username}).Decode(&usernameOwner)
	if err == nil {
		ownerEmail, _ := usernameOwner["email"].(string)
		if !strings.EqualFold(ownerEmail, email) {
			username = email
		}
	} else if !errors.Is(err, mongo.ErrNoDocuments) {
		return fmt.Errorf("check GRE username availability: %w", err)
	}
	now := time.Now().UTC()
	updatedAt := user.UpdatedAt
	if updatedAt.IsZero() {
		updatedAt = now
	}
	createdAt := user.CreatedAt
	if createdAt.IsZero() {
		createdAt = now
	}
	set, unset := managedAdminMirrorFields(user, email, username, createdAt, updatedAt)

	var existing bson.M
	err = collection.FindOne(
		ctx,
		bson.M{"email": email},
		options.FindOne().SetCollation(&options.Collation{Locale: "en", Strength: 2}),
	).Decode(&existing)
	if err == nil {
		role, _ := existing["role"].(string)
		if !strings.EqualFold(role, "admin") {
			return ErrAccountTypeConflict
		}
		_, err = collection.UpdateOne(
			ctx,
			bson.M{"_id": existing["_id"], "role": "admin"},
			adminMirrorUpdate(set, unset),
		)
	} else if errors.Is(err, mongo.ErrNoDocuments) {
		document := bson.M{"_id": primitive.NewObjectID()}
		for key, value := range set {
			document[key] = value
		}
		_, err = collection.InsertOne(ctx, document)
	} else {
		return fmt.Errorf("find GRE administrator before sync: %w", err)
	}
	if err != nil {
		return fmt.Errorf("sync GRE administrator: %w", err)
	}
	return nil
}

func adminMirrorUpdate(set, unset bson.M) bson.M {
	update := bson.M{
		"$set":         set,
		"$setOnInsert": bson.M{"_id": primitive.NewObjectID()},
	}
	if len(unset) != 0 {
		update["$unset"] = unset
	}
	return update
}

func CheckSignupAgainstGREDBAdmin(ctx context.Context, email string) error {
	if config.Client == nil {
		return nil
	}
	var existing bson.M
	err := config.Client.Database("gre_db").Collection("users").FindOne(
		ctx,
		bson.M{"email": strings.ToLower(strings.TrimSpace(email))},
		options.FindOne().SetCollation(&options.Collation{Locale: "en", Strength: 2}),
	).Decode(&existing)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("check GRE account before signup: %w", err)
	}
	role, _ := existing["role"].(string)
	return studentSignupRoleError(role, existing["isActive"])
}

func DeleteManagedAdminFromGREDB(ctx context.Context, email string) error {
	if config.Client == nil {
		return errors.New("MongoDB client unavailable")
	}
	_, err := config.Client.Database("gre_db").Collection("users").DeleteOne(
		ctx,
		bson.M{"email": strings.ToLower(strings.TrimSpace(email)), "role": "admin"},
		options.Delete().SetCollation(&options.Collation{Locale: "en", Strength: 2}),
	)
	if err != nil {
		return fmt.Errorf("delete GRE administrator mirror: %w", err)
	}
	return nil
}

// SyncStudentToGREDB leaves an existing admin untouched and only updates
// student profile fields on existing student documents. Access flags are set
// only for new student documents, never changed by a sync update.
func SyncStudentToGREDB(ctx context.Context, user *models.User) error {
	if user == nil || user.Role != "user" {
		return errors.New("student user is required")
	}
	if config.Client == nil {
		return errors.New("MongoDB client unavailable")
	}
	email := strings.ToLower(strings.TrimSpace(user.Email))
	collection := config.Client.Database("gre_db").Collection("users")
	var existing bson.M
	err := collection.FindOne(ctx, bson.M{"email": email}, options.FindOne().SetCollation(&options.Collation{Locale: "en", Strength: 2})).Decode(&existing)
	if err == nil {
		role, _ := existing["role"].(string)
		if err := studentSyncRoleError(role, existing["isActive"]); err != nil {
			return err
		}
		if role == "admin" {
			return nil
		}
		_, err = collection.UpdateOne(
			ctx,
			bson.M{"email": email, "role": "student"},
			bson.M{"$set": existingStudentMirrorFields(user, email, time.Now().UTC())},
			options.Update().SetCollation(&options.Collation{Locale: "en", Strength: 2}),
		)
		if err != nil {
			return fmt.Errorf("update GRE student: %w", err)
		}
		return nil
	}
	if !errors.Is(err, mongo.ErrNoDocuments) {
		return fmt.Errorf("find GRE account before student sync: %w", err)
	}

	now := time.Now().UTC()
	_, err = collection.InsertOne(ctx, bson.M{
		"_id":      primitive.NewObjectID(),
		"email":    email,
		"username": userUsername(email),
		"name":     user.Name,
		"password": user.Password,
		"country":  user.Country,
		"phone":    user.Phone,
		"role":     "student",
		// Login treats a missing isActive as active, and the admin panel reads
		// the field directly. Write it explicitly so a new signup is not shown
		// as "Disabled" or rejected by allocation checks.
		"isActive":             true,
		"gre_access":           user.GREAccess,
		"ielts_access":         user.IELTSAccess,
		"toefl_access":         user.ToeflAccess,
		"request_status":       "NONE",
		"requirePasswordReset": false,
		"createdAt":            now,
		"updatedAt":            now,
	})
	if err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return nil
		}
		return fmt.Errorf("insert GRE student: %w", err)
	}
	return nil
}

func existingStudentMirrorFields(user *models.User, email string, updatedAt time.Time) bson.M {
	return bson.M{
		"username":  userUsername(email),
		"name":      user.Name,
		"password":  user.Password,
		"country":   user.Country,
		"phone":     user.Phone,
		"updatedAt": updatedAt,
	}
}

func managedAdminMirrorFields(user *models.User, email, username string, createdAt, updatedAt time.Time) (bson.M, bson.M) {
	set := bson.M{
		"email":                email,
		"username":             username,
		"name":                 user.Name,
		"password":             user.Password,
		"role":                 "admin",
		"adminType":            user.AdminType,
		"platformAccess":       user.PlatformAccess,
		"permissions":          user.Permissions,
		"isActive":             user.IsActive,
		"authVersion":          user.AuthVersion,
		"requirePasswordReset": user.RequirePasswordReset,
		"createdBy":            user.CreatedBy,
		"updatedBy":            user.UpdatedBy,
		"createdAt":            createdAt,
		"updatedAt":            updatedAt,
	}
	unset := bson.M{}
	if user.ResetToken == "" {
		unset["reset_token"] = ""
		unset["reset_token_expiry"] = ""
	} else {
		set["reset_token"] = user.ResetToken
		set["reset_token_expiry"] = user.ResetTokenExpiry
	}
	return set, unset
}

func studentSignupRoleError(role string, activeValue interface{}) error {
	if role != "admin" {
		return nil
	}
	active, _ := activeValue.(bool)
	if !active {
		return ErrInactiveAdmin
	}
	return ErrAccountTypeConflict
}

func adminMayAuthenticate(user *models.User) bool {
	return user != nil && (user.Role != "admin" || user.IsActive)
}

// adminPanelLoginError returns ErrInactiveAdmin for a disabled administrator and
// ErrGREAdminMustUseGREPanel for an administrator whose adminType is not eligible
// for the TRU admin panel (e.g. gre_training_admin). Students always pass.
func adminPanelLoginError(user *models.User) error {
	if user == nil || user.Role != "admin" {
		return nil
	}
	if !user.IsActive {
		return ErrInactiveAdmin
	}
	if user.AdminType == models.AdminTypeSuperAdmin {
		return nil
	}
	if user.AdminType == models.AdminTypeTestTrainingAdmin && user.PlatformAccess.TestTraining {
		return nil
	}
	return ErrGREAdminMustUseGREPanel
}

func studentSyncRoleError(role string, activeValue interface{}) error {
	if role == "admin" {
		active, _ := activeValue.(bool)
		if !active {
			return ErrInactiveAdmin
		}
		return nil
	}
	if role != "student" {
		return ErrAccountTypeConflict
	}
	return nil
}

func userUsername(email string) string {
	if at := strings.IndexByte(email, '@'); at > 0 {
		return email[:at]
	}
	return email
}
