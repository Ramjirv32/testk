package authsvc

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"gobackend/config"
	"gobackend/models"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var (
	ErrInvalidResetToken = errors.New("invalid or expired password reset token")
	ErrWeakPassword      = errors.New("password must be at least 8 characters")
	ErrInactiveAdmin     = errors.New("administrator account is inactive")
)

const passwordResetLifetime = time.Hour

func HashOneTimeToken(token string) string {
	return hashResetToken(token)
}

func (a *AuthService) ForgotPassword(email string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return nil
	}
	if config.UserCollection == nil {
		return errors.New("user store unavailable")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var user models.User
	err := config.UserCollection.FindOne(ctx, bson.M{"email": email}, options.FindOne().SetCollation(&options.Collation{Locale: "en", Strength: 2})).Decode(&user)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("find account for password reset: %w", err)
	}
	if user.Role == "admin" && !user.IsActive {
		return nil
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
	if len(newPassword) < 8 {
		return ErrWeakPassword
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
	return nil
}
