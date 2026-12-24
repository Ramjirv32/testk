package authsvc

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"log"
	"strings"
	"time"

	"gobackend/config"
	"gobackend/models"
	"gobackend/services/authstate"
	"gobackend/services/messaging"
	"gobackend/services/realtime"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

var (
	ErrManagedUserNotFound = errors.New("user not found")
	ErrManagedEmailTaken   = errors.New("another account already uses that email")
)

// AdminUserUpdate is the editable subset of any account from the Users page.
type AdminUserUpdate struct {
	Name      string `json:"name"`
	Email     string `json:"email"`
	Role      string `json:"role"`
	IsActive  *bool  `json:"is_active"`
	Verified  *bool  `json:"verified"`
	AdminType string `json:"admin_type"`
}

// AdminUpdateUser edits an account by its current email. Changing the email
// rewrites the lookup key and broadcasts the change so open admin tabs refresh.
func AdminUpdateUser(currentEmail string, req AdminUserUpdate) (*models.User, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	var u models.User
	if err := config.UserCollection.FindOne(ctx, bson.M{"email": strings.ToLower(strings.TrimSpace(currentEmail))}).Decode(&u); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, ErrManagedUserNotFound
		}
		return nil, err
	}

	set := bson.M{"updated_at": time.Now().UTC()}
	name := strings.TrimSpace(req.Name)
	if name != "" {
		set["name"] = name
	}
	newEmail := strings.ToLower(strings.TrimSpace(req.Email))
	if newEmail != "" && !strings.EqualFold(newEmail, u.Email) {
		if !strings.Contains(newEmail, "@") {
			return nil, ErrManagedEmailTaken
		}
		n, err := config.UserCollection.CountDocuments(ctx, bson.M{"email": newEmail, "_id": bson.M{"$ne": u.ID}})
		if err != nil {
			return nil, err
		}
		if n > 0 {
			return nil, ErrManagedEmailTaken
		}
		set["email"] = newEmail
	}
	switch strings.ToLower(strings.TrimSpace(req.Role)) {
	case "user", "admin":
		set["role"] = strings.ToLower(strings.TrimSpace(req.Role))
	}
	if req.IsActive != nil {
		set["isActive"] = *req.IsActive
		if !*req.IsActive {
			set["authVersion"] = u.AuthVersion + 1
		}
	}
	if req.Verified != nil {
		set["is_verified"] = *req.Verified
	}
	if req.AdminType != "" {
		set["adminType"] = req.AdminType
	}

	if _, err := config.UserCollection.UpdateOne(ctx, bson.M{"_id": u.ID}, bson.M{"$set": set}); err != nil {
		return nil, err
	}
	authstate.Invalidate(ctx, u.ID)
	if newEmail != "" && !strings.EqualFold(newEmail, u.Email) {
		realtime.BroadcastUserDeleted(u.Email)
		realtime.BroadcastUserCreated(newEmail, u.Role)
	}

	var updated models.User
	if err := config.UserCollection.FindOne(ctx, bson.M{"_id": u.ID}).Decode(&updated); err != nil {
		return nil, err
	}
	return &updated, nil
}

// AdminSetUserVerified flips the email-verification flag.
func AdminSetUserVerified(email string, verified bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	res, err := config.UserCollection.UpdateOne(ctx,
		bson.M{"email": strings.ToLower(strings.TrimSpace(email))},
		bson.M{"$set": bson.M{"is_verified": verified, "updated_at": time.Now().UTC()}})
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return ErrManagedUserNotFound
	}
	return nil
}

// AdminSetUserDisabled suspends or re-enables an account and bumps authVersion
// so the student's current session is invalidated immediately.
func AdminSetUserDisabled(email string, disabled bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	update := bson.M{
		"$set": bson.M{"is_disabled": disabled, "updated_at": time.Now().UTC()},
	}
	if disabled {
		update["$inc"] = bson.M{"authVersion": 1}
	}
	res, err := config.UserCollection.UpdateOne(ctx,
		bson.M{"email": strings.ToLower(strings.TrimSpace(email))}, update)
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return ErrManagedUserNotFound
	}
	if u, findErr := managedUserIDByEmail(ctx, email); findErr == nil {
		authstate.Invalidate(ctx, u)
	}
	return nil
}

// AdminResetUserPassword sets a temporary password, emails it to the user, and
// returns it once. emailSent reports whether delivery succeeded.
func AdminResetUserPassword(email string) (string, bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var u models.User
	if err := config.UserCollection.FindOne(ctx, bson.M{"email": strings.ToLower(strings.TrimSpace(email))}).Decode(&u); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return "", false, ErrManagedUserNotFound
		}
		return "", false, err
	}

	raw := make([]byte, 9)
	if _, err := rand.Read(raw); err != nil {
		return "", false, err
	}
	temp := "Tru" + base64.RawURLEncoding.EncodeToString(raw) + "1a"
	hash, err := HashPassword(temp)
	if err != nil {
		return "", false, err
	}
	_, err = config.UserCollection.UpdateOne(ctx, bson.M{"_id": u.ID}, bson.M{
		"$set": bson.M{"password": hash, "updated_at": time.Now().UTC(), "requirePasswordReset": true},
		"$inc": bson.M{"authVersion": 1},
	})
	if err != nil {
		return "", false, err
	}
	authstate.Invalidate(ctx, u.ID)

	// Email the password. A mail failure must not fail the reset: the admin
	// still sees the password once and can share it manually.
	emailSent := false
	if strings.TrimSpace(u.Email) != "" {
		if mailErr := messaging.NewEmailService().SendTemporaryPasswordEmail(u.Email, u.Name, temp); mailErr != nil {
			log.Printf("Temporary password email failed for %s: %v", u.Email, mailErr)
		} else {
			emailSent = true
		}
	}
	return temp, emailSent, nil
}

// AdminGetUser fetches one account by email for the edit modal.
func AdminGetUser(email string) (*models.User, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var u models.User
	if err := config.UserCollection.FindOne(ctx,
		bson.M{"email": strings.ToLower(strings.TrimSpace(email))}).Decode(&u); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, ErrManagedUserNotFound
		}
		return nil, err
	}
	return &u, nil
}

// managedUserIDByEmail returns the _id for a normalised email, used to clear
// the short-lived auth-state cache after a state change.
func managedUserIDByEmail(ctx context.Context, email string) (string, error) {
	var row struct {
		ID string `bson:"_id"`
	}
	err := config.UserCollection.FindOne(ctx, bson.M{"email": strings.ToLower(strings.TrimSpace(email))}).Decode(&row)
	return row.ID, err
}
