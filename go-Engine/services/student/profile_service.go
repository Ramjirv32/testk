package studentsvc

import (
	"context"
	"errors"
	"strings"
	"time"

	"gobackend/config"
	"gobackend/models"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var (
	ErrNoUser        = errors.New("user not found")
	ErrNameRequired  = errors.New("name is required")
	ErrEmailRequired = errors.New("a valid email is required")
)

// GetProfile merges the user account with the student_profiles document so the
// dashboard can render every field the Blade template showed. A missing profile
// document is not an error: the account fields simply win.
func GetProfile(userID string) (*models.DashboardProfile, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var user models.User
	if err := config.UserCollection.FindOne(ctx, bson.M{"_id": userID}).Decode(&user); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, ErrNoUser
		}
		return nil, err
	}

	profile := &models.DashboardProfile{
		Name:      user.Name,
		Email:     user.Email,
		PhoneNo:   user.Phone,
		Country:   countryRef(user.Country),
		CreatedAt: user.CreatedAt,
	}

	var stored models.StudentProfile
	err := config.StudentProfilesCollection.FindOne(ctx, bson.M{"user_id": userID}).Decode(&stored)
	if err == nil {
		if stored.FullName != "" {
			profile.Name = stored.FullName
		}
		if stored.Email != "" {
			profile.Email = stored.Email
		}
		if stored.PhoneNumber != "" {
			profile.PhoneNo = stored.PhoneNumber
		}
		profile.Academic = stored.Academic
		profile.Gender = stored.Gender
		profile.Address = stored.Address
		profile.City = stored.City
		profile.State = stored.State
		profile.Pincode = stored.PostalCode
		if stored.Country != "" {
			profile.Country = countryRef(stored.Country)
		}
		if !stored.CreatedAt.IsZero() {
			profile.CreatedAt = stored.CreatedAt
		}
	} else if !errors.Is(err, mongo.ErrNoDocuments) {
		return nil, err
	}

	return profile, nil
}

// UpdateProfile upserts the student_profiles document and mirrors the identity
// fields onto the account so /api/auth/me and the sidebar stay in sync.
func UpdateProfile(userID string, req models.StudentProfileUpdate) (*models.DashboardProfile, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if strings.TrimSpace(req.Name) == "" {
		return nil, ErrNameRequired
	}
	if strings.TrimSpace(req.Email) == "" || !strings.Contains(req.Email, "@") {
		return nil, ErrEmailRequired
	}

	now := time.Now().UTC()

	// Self-service email changes are not verified yet, so the account address
	// stays authoritative. Writing a different address into student_profiles
	// made the dashboard show one email while login still used another.
	var accountEmail string
	var account struct {
		Email string `bson:"email"`
	}
	if err := config.UserCollection.FindOne(ctx, bson.M{"_id": userID}).Decode(&account); err == nil && strings.TrimSpace(account.Email) != "" {
		accountEmail = strings.TrimSpace(strings.ToLower(account.Email))
	}
	if accountEmail == "" {
		accountEmail = strings.TrimSpace(strings.ToLower(req.Email))
	}

	set := bson.M{
		"user_id":    userID,
		"full_name":  strings.TrimSpace(req.Name),
		"email":      accountEmail,
		"updated_at": now,
	}
	// Only write fields the caller actually supplied. An unconditional $set
	// blanked columns whenever a partial body arrived (mobile, retry, future
	// form), silently deleting the student's address and location.
	if v := strings.TrimSpace(req.PhoneNo); v != "" {
		set["phone_number"] = v
	}
	if v := strings.TrimSpace(req.Gender); v != "" {
		set["gender"] = v
	}
	if v := strings.TrimSpace(req.Address); v != "" {
		set["address"] = v
	}
	if v := strings.TrimSpace(req.City); v != "" {
		set["city"] = v
	}
	if v := strings.TrimSpace(req.State); v != "" {
		set["state"] = v
	}
	if v := strings.TrimSpace(req.Country); v != "" {
		set["country"] = v
	}
	if v := strings.TrimSpace(req.Pincode); v != "" {
		set["postal_code"] = v
	}
	if req.Academic != nil {
		if academic := NormalizeAcademic(req.Academic); academic != nil {
			set["academic"] = academic
		}
	}

	update := bson.M{
		"$set":         set,
		"$setOnInsert": bson.M{"created_at": now},
	}
	if _, err := config.StudentProfilesCollection.UpdateOne(ctx,
		bson.M{"user_id": userID}, update, options.Update().SetUpsert(true)); err != nil {
		return nil, err
	}

	// Mirror identity fields onto the account document.
	userSet := bson.M{"name": strings.TrimSpace(req.Name), "updated_at": now}
	if strings.TrimSpace(req.PhoneNo) != "" {
		userSet["phone"] = strings.TrimSpace(req.PhoneNo)
	}
	if strings.TrimSpace(req.Country) != "" {
		userSet["country"] = strings.TrimSpace(req.Country)
	}
	if _, err := config.UserCollection.UpdateOne(ctx, bson.M{"_id": userID}, bson.M{"$set": userSet}); err != nil {
		return nil, err
	}

	return GetProfile(userID)
}

func countryRef(name string) *models.CountryRef {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil
	}
	return &models.CountryRef{ID: name, Name: name}
}

// AcademicDefaults returns the saved academic block so the survey can prefill
// it. A missing profile is not an error.
func AcademicDefaults(userID string) *models.AcademicBackground {
	if strings.TrimSpace(userID) == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var stored models.StudentProfile
	if err := config.StudentProfilesCollection.FindOne(ctx, bson.M{"user_id": userID}).Decode(&stored); err != nil {
		return nil
	}
	return stored.Academic
}

// SaveAcademic stores the academic block from a survey submission so the next
// survey prefills it. Only the academic field is touched.
func SaveAcademic(userID string, academic *models.AcademicBackground) error {
	academic = NormalizeAcademic(academic)
	if strings.TrimSpace(userID) == "" || academic == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err := config.StudentProfilesCollection.UpdateOne(ctx,
		bson.M{"user_id": userID},
		bson.M{
			"$set":         bson.M{"academic": academic, "updated_at": time.Now().UTC()},
			"$setOnInsert": bson.M{"created_at": time.Now().UTC()},
		},
		options.Update().SetUpsert(true))
	return err
}
