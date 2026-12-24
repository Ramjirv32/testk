package authsvc

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"gobackend/config"
	"gobackend/models"
	"gobackend/services/authstate"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var (
	ErrInvalidResetToken = errors.New("invalid or expired password reset token")
	ErrWeakPassword      = errors.New("password must be at least 8 characters")
	ErrInactiveAdmin     = errors.New("administrator account is inactive")
	ErrCurrentPassword   = errors.New("current password is incorrect")
	ErrSamePassword      = errors.New("the new password must be different from the current one")
)

const passwordResetLifetime = 10 * time.Minute

func HashOneTimeToken(token string) string {
	return hashResetToken(token)
}

// ChangePassword verifies the current password and sets a new one. It clears
// requirePasswordReset, bumps authVersion (invalidating every existing token)
// and returns a fresh JWT so the caller can stay signed in.
func ChangePassword(userID, currentPassword, newPassword string) (string, error) {
	if strings.TrimSpace(userID) == "" {
		return "", errors.New("user is required")
	}
	if len(newPassword) < 8 {
		return "", ErrWeakPassword
	}
	if currentPassword == newPassword {
		return "", ErrSamePassword
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var user models.User
	if err := config.UserCollection.FindOne(ctx, bson.M{"_id": userID}).Decode(&user); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return "", errors.New("user not found")
		}
		return "", err
	}
	if !CheckPasswordHash(currentPassword, user.Password) {
		return "", ErrCurrentPassword
	}

	hash, err := HashPassword(newPassword)
	if err != nil {
		return "", err
	}
	if _, err := config.UserCollection.UpdateOne(ctx, bson.M{"_id": userID}, bson.M{
		"$set": bson.M{
			"password":             hash,
			"requirePasswordReset": false,
			"updated_at":           time.Now().UTC(),
		},
		"$inc": bson.M{"authVersion": 1},
	}); err != nil {
		return "", err
	}
	authstate.Invalidate(ctx, userID)

	user.Password = hash
	user.RequirePasswordReset = false
	user.AuthVersion++
	return GenerateJWT(&user)
}

func (a *AuthService) ForgotPassword(email string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return errors.New("email is required")
	}
	if config.UserCollection == nil {
		return errors.New("user store unavailable")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var user models.User
	err := config.UserCollection.FindOne(ctx, bson.M{"email": email}, options.FindOne().SetCollation(&options.Collation{Locale: "en", Strength: 2})).Decode(&user)
	if errors.Is(err, mongo.ErrNoDocuments) {
		// No account means no reset link is ever generated. The caller must be
		// told explicitly so the UI never claims a link was sent.
		return ErrAccountNotFound
	}
	if err != nil {
		return fmt.Errorf("find account for password reset: %w", err)
	}
	if user.Role == "admin" && !user.IsActive {
		return ErrInactiveAdmin
	}

	rawToken, err := GenerateToken()
	if err != nil {
		return fmt.Errorf("generate reset token: %w", err)
	}
	now := time.Now().UTC()
	tokenHash := HashOneTimeToken(rawToken)
	_, err = config.UserCollection.UpdateOne(ctx, bson.M{"_id": user.ID}, bson.M{"$set": bson.M{
		"reset_token":        tokenHash,
		"reset_token_expiry": now.Add(passwordResetLifetime),
		"updated_at":         now,
	}})
	if err != nil {
		return fmt.Errorf("store reset token: %w", err)
	}
	user.ResetToken = tokenHash
	user.ResetTokenExpiry = now.Add(passwordResetLifetime)
	user.UpdatedAt = now
	if user.Role == "admin" {
		if err := SyncManagedAdminToGREDB(ctx, &user); err != nil {
			_, clearErr := config.UserCollection.UpdateOne(ctx, bson.M{"_id": user.ID, "reset_token": tokenHash}, bson.M{"$unset": bson.M{"reset_token": "", "reset_token_expiry": ""}})
			if clearErr == nil {
				user.ResetToken = ""
				user.ResetTokenExpiry = time.Time{}
				_ = SyncManagedAdminToGREDB(ctx, &user)
			}
			return fmt.Errorf("sync administrator reset token: %w", err)
		}
	}
	if err := a.emailService.SendPasswordResetEmail(user.Email, rawToken); err != nil {
		_, clearErr := config.UserCollection.UpdateOne(ctx, bson.M{"_id": user.ID, "reset_token": tokenHash}, bson.M{"$unset": bson.M{"reset_token": "", "reset_token_expiry": ""}})
		if clearErr == nil && user.Role == "admin" {
			user.ResetToken = ""
			user.ResetTokenExpiry = time.Time{}
			clearErr = SyncManagedAdminToGREDB(ctx, &user)
		}
		if clearErr != nil {
			return fmt.Errorf("send reset email: %v; clear undelivered token: %w", err, clearErr)
		}
		return fmt.Errorf("send reset email: %w", err)
	}
	return nil
}

func passwordResetFilter(tokenHash string, now time.Time) bson.M {
	return bson.M{
		"reset_token":        tokenHash,
		"reset_token_expiry": bson.M{"$gt": now},
	}
}

func passwordResetUpdate(passwordHash string, now time.Time) bson.M {
	return bson.M{
		"$set": bson.M{
			"password":             passwordHash,
			"requirePasswordReset": false,
			"updated_at":           now,
		},
		"$unset": bson.M{
			"reset_token":        "",
			"reset_token_expiry": "",
		},
	}
}

func (a *AuthService) ResetPassword(rawToken, newPassword string) error {
	rawToken = strings.TrimSpace(rawToken)
	if errMsg := ValidatePasswordStrength(newPassword); errMsg != "" {
		return fmt.Errorf("%w: %s", ErrWeakPassword, errMsg)
	}
	if rawToken == "" || config.UserCollection == nil {
		return ErrInvalidResetToken
	}
	passwordHash, err := HashPassword(newPassword)
	if err != nil {
		return fmt.Errorf("hash new password: %w", err)
	}

	now := time.Now().UTC()
	tokenHash := HashOneTimeToken(rawToken)
	filter := passwordResetFilter(tokenHash, now)
	filter["$or"] = bson.A{
		bson.M{"reset_token_processing_until": bson.M{"$exists": false}},
		bson.M{"reset_token_processing_until": bson.M{"$lte": now}},
	}
	var user models.User
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err = config.UserCollection.FindOneAndUpdate(
		ctx,
		filter,
		bson.M{"$set": bson.M{"reset_token_processing_until": now.Add(2 * time.Minute)}},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&user)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return ErrInvalidResetToken
	}
	if err != nil {
		return fmt.Errorf("claim password reset token: %w", err)
	}
	releaseClaim := func() {
		_, _ = config.UserCollection.UpdateOne(ctx, bson.M{"_id": user.ID, "reset_token": tokenHash}, bson.M{"$unset": bson.M{"reset_token_processing_until": ""}})
	}
	if user.Role == "admin" && !user.IsActive {
		releaseClaim()
		return ErrInactiveAdmin
	}

	// Update both account stores before consuming the token. If either store is
	// temporarily unavailable, the same token remains usable for a retry.
	updateResult, err := config.UserCollection.UpdateOne(
		ctx,
		bson.M{"_id": user.ID, "reset_token": tokenHash, "reset_token_expiry": bson.M{"$gt": now}, "reset_token_processing_until": bson.M{"$gt": time.Now().UTC()}},
		bson.M{"$set": bson.M{
			"password":             passwordHash,
			"requirePasswordReset": false,
			"updated_at":           now,
		}, "$inc": bson.M{"authVersion": 1}},
	)
	if err != nil || updateResult.MatchedCount == 0 {
		releaseClaim()
		if err != nil {
			return fmt.Errorf("update password: %w", err)
		}
		return ErrInvalidResetToken
	}
	authstate.Invalidate(ctx, user.ID)
	user.Password = passwordHash
	user.RequirePasswordReset = false
	user.AuthVersion++
	user.UpdatedAt = now
	if user.Role == "admin" {
		if err := SyncManagedAdminToGREDB(ctx, &user); err != nil {
			releaseClaim()
			return fmt.Errorf("sync administrator password: %w", err)
		}
		// Clear the mirrored token before consuming the primary token. If this
		// sync fails, the primary token is still available for a safe retry.
		user.ResetToken = ""
		user.ResetTokenExpiry = time.Time{}
		if err := SyncManagedAdminToGREDB(ctx, &user); err != nil {
			releaseClaim()
			return fmt.Errorf("clear mirrored administrator reset token: %w", err)
		}
	}

	consumeFilter := bson.M{"_id": user.ID, "reset_token": tokenHash, "reset_token_expiry": bson.M{"$gt": time.Now().UTC()}, "reset_token_processing_until": bson.M{"$gt": time.Now().UTC()}}
	consumeResult, err := config.UserCollection.UpdateOne(ctx, consumeFilter, bson.M{"$unset": bson.M{
		"reset_token": "", "reset_token_expiry": "", "reset_token_processing_until": "",
	}})
	if err != nil || consumeResult.MatchedCount == 0 {
		return fmt.Errorf("finalize password reset: %w", errors.New("token remains available for retry"))
	}
	go func() {
		if err := a.emailService.SendPasswordChangedEmail(user.Email, user.Name); err != nil {
			log.Printf("password-changed email failed: %v", err)
		}
	}()
	return nil
}
