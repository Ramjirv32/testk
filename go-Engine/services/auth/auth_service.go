package authsvc

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"os"
	"regexp"
	"strings"
	"time"

	"gobackend/config"
	"gobackend/models"

	"gobackend/services/messaging"

	"github.com/golang-jwt/jwt/v5"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrEmailAlreadyExists = errors.New("an account already exists for this email")
	ErrAccountNotFound    = errors.New("no account exists for this email")
	ErrIncorrectPassword  = errors.New("the password is incorrect")
	ErrEmailNotVerified   = errors.New("please verify your email address before signing in")
	ErrAgeTooYoung        = errors.New("you must be at least 5 years old to create an account")
	ErrInvalidDOB         = errors.New("date of birth must use the YYYY-MM-DD format")
)

// ValidatePasswordStrength enforces the shared password policy (signup + reset).
// Returns a user-facing message, or "" when the password is acceptable.
func ValidatePasswordStrength(password string) string {
	if len(password) < 8 {
		return "Password must be at least 8 characters long."
	}
	var hasUpper, hasLower, hasDigit bool
	for _, c := range password {
		switch {
		case c >= 'A' && c <= 'Z':
			hasUpper = true
		case c >= 'a' && c <= 'z':
			hasLower = true
		case c >= '0' && c <= '9':
			hasDigit = true
		}
	}
	if !hasUpper || !hasLower || !hasDigit {
		return "Password must include an uppercase letter, a lowercase letter, and a number."
	}
	return ""
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

type AuthService struct {
	emailService *messaging.EmailService
}

func NewAuthService() *AuthService {
	return &AuthService{
		emailService: messaging.NewEmailService(),
	}
}

func GenerateToken() (string, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil
}

func HashPassword(password string) (string, error) {
	bytes, err := bcrypt.GenerateFromPassword([]byte(password), 10)
	return string(bytes), err
}

func CheckPasswordHash(password, hash string) bool {
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	return err == nil
}

func GenerateJWT(user *models.User) (string, error) {
	secret := os.Getenv("JWT_SECRET")
	if secret == "" {
		return "", errors.New("JWT_SECRET not set")
	}

	claims := jwt.MapClaims{
		"user_id":              user.ID,
		"email":                user.Email,
		"role":                 user.Role,
		"adminType":            user.AdminType,
		"platformAccess":       user.PlatformAccess,
		"permissions":          user.Permissions,
		"isActive":             user.IsActive,
		"authVersion":          user.AuthVersion,
		"requirePasswordReset": user.RequirePasswordReset,
		"exp":                  time.Now().Add(24 * time.Hour).Unix(),
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(secret))
}

func ValidateJWT(tokenString string) (*jwt.MapClaims, error) {
	secret := os.Getenv("JWT_SECRET")
	if secret == "" {
		return nil, errors.New("JWT_SECRET not set")
	}

	token, err := jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return []byte(secret), nil
	})

	if err != nil {
		return nil, err
	}

	if claims, ok := token.Claims.(jwt.MapClaims); ok && token.Valid {
		return &claims, nil
	}

	return nil, errors.New("invalid token")
}

func (a *AuthService) Signup(name, email, password, dateOfBirth, country, phone string, greAccess, ieltsAccess, toeflAccess bool) (*models.User, error) {
	email = normalizeEmail(email)
	if config.UserCollection == nil {
		return nil, errors.New("user store unavailable")
	}
	var existingUser models.User
	err := config.UserCollection.FindOne(
		context.TODO(),
		bson.M{"email": email},
		options.FindOne().SetCollation(&options.Collation{Locale: "en", Strength: 2}),
	).Decode(&existingUser)
	if err == nil {
		return nil, ErrEmailAlreadyExists
	}
	if !errors.Is(err, mongo.ErrNoDocuments) {
		// If we cannot check for duplicates, signup must fail loudly as a server
		// error rather than blindly insert or mislabel the failure as user input.
		return nil, fmt.Errorf("check existing account: %w", err)
	}
	preflightCtx, preflightCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer preflightCancel()
	if err := CheckSignupAgainstGREDBAdmin(preflightCtx, email); err != nil {
		return nil, err
	}

	dob, err := time.Parse("2006-01-02", dateOfBirth)
	if err != nil {
		return nil, ErrInvalidDOB
	}

	now := time.Now()
	age := now.Year() - dob.Year()
	if now.Month() < dob.Month() || (now.Month() == dob.Month() && now.Day() < dob.Day()) {
		age--
	}

	if age < 5 {
		return nil, ErrAgeTooYoung
	}

	studentType := "major"
	if age < 18 {
		studentType = "minor"
	}

	hashedPassword, err := HashPassword(password)
	if err != nil {
		return nil, fmt.Errorf("failed to hash password: %w", err)
	}

	verificationToken, err := GenerateToken()
	if err != nil {
		return nil, fmt.Errorf("failed to generate token: %w", err)
	}

	userID := primitive.NewObjectID().Hex()
	user := &models.User{
		ID:                      userID,
		Name:                    name,
		Email:                   email,
		Password:                hashedPassword,
		Role:                    "user",
		DateOfBirth:             dob,
		Age:                     age,
		StudentType:             studentType,
		Country:                 country,
		Phone:                   phone,
		GREAccess:               greAccess,
		IELTSAccess:             ieltsAccess,
		ToeflAccess:             toeflAccess,
		IsVerified:              false,
		VerificationToken:       verificationToken,
		VerificationTokenExpiry: time.Now().Add(48 * time.Hour),
		CreatedAt:               time.Now(),
		UpdatedAt:               time.Now(),
	}

	_, err = config.UserCollection.InsertOne(context.TODO(), user)
	if err != nil {
		return nil, fmt.Errorf("failed to create user: %w", err)
	}

	// Email verification is enforced at login, so the link must actually go out.
	go func() {
		if err := a.emailService.SendVerificationEmail(email, verificationToken); err != nil {
			log.Printf("verification email failed for %s: %v", email, err)
		}
	}()

	studentDetails := &models.StudentDetails{
		ID:          primitive.NewObjectID().Hex(),
		UserID:      userID,
		Email:       email,
		DateOfBirth: dob,
		Age:         age,
		StudentType: studentType,
		Country:     country,
		Phone:       phone,
		GREAccess:   greAccess,
		IELTSAccess: ieltsAccess,
		ToeflAccess: toeflAccess,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}

	if studentType == "minor" {
		_, err = config.MinorStudentsCollection.InsertOne(context.TODO(), studentDetails)
		if err != nil {
			log.Printf(" Failed to insert into minor_students collection: %v", err)
		} else {
			log.Printf(" Minor student record created for: %s (Age: %d)", email, age)
		}
	} else {
		_, err = config.MajorStudentsCollection.InsertOne(context.TODO(), studentDetails)
		if err != nil {
			log.Printf(" Failed to insert into major_students collection: %v", err)
		} else {
			log.Printf(" Major student record created for: %s (Age: %d)", email, age)
		}
	}

	// Every new student starts on the default free plan, exactly like the
	// Laravel signup (UserSubscription::create with subscription_id 1).
	if err := assignDefaultSubscription(userID); err != nil {
		log.Printf(" Default subscription skipped for %s: %v", email, err)
	}

	log.Printf(" User created: %s (Age: %d, Type: %s)", email, age, studentType)

	// Keep the GRE mirror update asynchronous so student signup latency is unchanged.
	go func() {
		ctxTimeout, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := SyncStudentToGREDB(ctxTimeout, user); err != nil {
			log.Printf("GRE student account sync skipped for %s: %v", email, err)
		}
	}()

	return user, nil
}

// defaultPlanID mirrors the Laravel subscription_details row 1 used as the
// free plan at signup.
const defaultPlanID = "1"

// assignDefaultSubscription makes sure the free plan exists and attaches it to
// the freshly created student. Failure is logged, never fatal: the account is
// still usable and the dashboard degrades to "N/A".
func assignDefaultSubscription(userID string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	start := time.Now().UTC()
	_, err := config.SubscriptionDetailsCollection.UpdateOne(ctx,
		bson.M{"_id": defaultPlanID},
		bson.M{"$setOnInsert": bson.M{
			"plan_name":               "Free Plan",
			"plan_amount":             0,
			"plan_details":            "Default plan assigned at signup",
			"plan_status":             "active",
			"plan_duration":           12,
			"duration_type":           "months",
			"discount_percent":        0,
			"find_your_fit_limit":     3,
			"search_university_limit": 10,
		}},
		options.Update().SetUpsert(true),
	)
	if err != nil {
		return err
	}

	sub := models.UserSubscription{
		ID:             primitive.NewObjectID().Hex(),
		UserID:         userID,
		SubscriptionID: defaultPlanID,
		PlanStartDate:  start,
		PlanEndDate:    start.AddDate(1, 0, 0),
		Status:         "active",
		PaymentMethod:  "none",
		CreatedAt:      start,
	}
	_, err = config.UserSubscriptionsCollection.InsertOne(ctx, sub)
	return err
}

func (a *AuthService) Login(email, password string) (*models.User, string, error) {
	email = normalizeEmail(email)
	if config.UserCollection == nil {
		return nil, "", errors.New("user store unavailable")
	}
	var document bson.M
	err := config.UserCollection.FindOne(
		context.TODO(),
		bson.M{"email": email},
		options.FindOne().SetCollation(&options.Collation{Locale: "en", Strength: 2}),
	).Decode(&document)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, "", ErrAccountNotFound
		}
		// A database failure must never be reported as "account does not exist".
		return nil, "", fmt.Errorf("lookup account for login: %w", err)
	}
	encoded, err := bson.Marshal(document)
	if err != nil {
		return nil, "", errors.New("invalid credentials")
	}
	var user models.User
	if err := bson.Unmarshal(encoded, &user); err != nil {
		return nil, "", errors.New("invalid credentials")
	}
	if user.Role == "admin" {
		_, hasActive := document["isActive"]
		_, hasLegacyActive := document["is_active"]
		_, hasAdminType := document["adminType"]
		if !hasActive && !hasLegacyActive && !hasAdminType {
			user.IsActive = true
		}
	}

	if !CheckPasswordHash(password, user.Password) {
		return nil, "", ErrIncorrectPassword
	}
	// Students must confirm their email before signing in. Administrators are
	// provisioned by the team and are exempt.
	if user.Role != "admin" && !user.IsVerified {
		return nil, "", ErrEmailNotVerified
	}
	if user.Disabled {
		return nil, "", ErrInactiveAdmin
	}
	if !adminMayAuthenticate(&user) {
		return nil, "", ErrInactiveAdmin
	}
	// Reject administrators who are not eligible for the TRU admin panel (e.g.
	// gre_training_admin) before any session token is issued, so no cookie is set.
	if err := adminPanelLoginError(&user); err != nil {
		return nil, "", err
	}

	config.UserCollection.UpdateOne(
		context.TODO(),
		bson.M{"email": email},
		bson.M{"$set": bson.M{"last_login": time.Now()}},
	)

	token, err := GenerateJWT(&user)
	if err != nil {
		return nil, "", fmt.Errorf("failed to generate token: %w", err)
	}

	log.Printf(" User logged in: %s", email)
	return &user, token, nil
}

func (a *AuthService) VerifyEmail(token string) error {
	var user models.User
	err := config.UserCollection.FindOne(context.TODO(), bson.M{
		"verification_token": token,
	}).Decode(&user)
	if err != nil {
		return errors.New("invalid verification token")
	}
	if !user.IsVerified && !user.VerificationTokenExpiry.IsZero() && time.Now().After(user.VerificationTokenExpiry) {
		return errors.New("verification link expired")
	}

	_, err = config.UserCollection.UpdateOne(
		context.TODO(),
		bson.M{"_id": user.ID, "verification_token": token},
		bson.M{
			"$set": bson.M{
				"is_verified":        true,
				"verification_token": "",
				"updated_at":         time.Now(),
			},
			"$unset": bson.M{"verification_token_expiry": ""},
		},
	)
	if err != nil {
		return fmt.Errorf("failed to verify email: %w", err)
	}

	log.Printf(" Email verified: %s", user.Email)
	go func() {
		if err := a.emailService.SendWelcomeEmail(user.Email, user.Name); err != nil {
			log.Printf("welcome email failed: %v", err)
		}
	}()
	return nil
}

func (a *AuthService) ResendVerification(email string) error {
	var user models.User
	err := config.UserCollection.FindOne(context.TODO(), bson.M{"email": email}).Decode(&user)
	if err != nil {
		return errors.New("user not found")
	}

	if user.IsVerified {
		return errors.New("email already verified")
	}

	verificationToken, err := GenerateToken()
	if err != nil {
		return fmt.Errorf("failed to generate token: %w", err)
	}

	_, err = config.UserCollection.UpdateOne(
		context.TODO(),
		bson.M{"email": email},
		bson.M{"$set": bson.M{
			"verification_token":        verificationToken,
			"verification_token_expiry": time.Now().Add(48 * time.Hour),
		}},
	)
	if err != nil {
		return fmt.Errorf("failed to update token: %w", err)
	}

	err = a.emailService.SendVerificationEmail(email, verificationToken)
	if err != nil {
		return fmt.Errorf("failed to send email: %w", err)
	}

	log.Printf(" Verification email resent: %s", email)
	return nil
}

func GetUserByID(id string) (*models.User, error) {
	var user models.User
	err := config.UserCollection.FindOne(context.TODO(), bson.M{"_id": id}).Decode(&user)
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func CreateAdminUser() error {
	adminEmail := strings.ToLower(strings.TrimSpace(os.Getenv("ADMIN_EMAIL")))
	adminPassword := os.Getenv("ADMIN_PASSWORD")

	allowedBootstrapAdmins := map[string]bool{
		"admin@gre.com":        true,
		"itzrvm2337@gmail.com": true,
	}
	if !allowedBootstrapAdmins[adminEmail] {
		return fmt.Errorf("bootstrap admin email %q is not in the allowed bootstrap admin list", adminEmail)
	}
	if adminPassword == "" {
		return errors.New("ADMIN_PASSWORD not set")
	}
	if config.UserCollection == nil {
		return errors.New("user store unavailable")
	}

	var existingAdmin models.User
	err := config.UserCollection.FindOne(context.TODO(), bson.M{"email": adminEmail}).Decode(&existingAdmin)
	if err == nil {
		if existingAdmin.Role != "admin" {
			return fmt.Errorf("%s already exists with a non-admin role; refusing to change it", adminEmail)
		}
		// Startup bootstrap is create-only: it must never reactivate an account or
		// silently restore Super Admin grants after an explicit administrative change.
		log.Printf("Bootstrap admin already exists; leaving its status and permissions unchanged: %s", adminEmail)
		return nil
	}
	if !errors.Is(err, mongo.ErrNoDocuments) {
		return fmt.Errorf("failed to find bootstrap admin: %w", err)
	}

	hashedPassword, err := HashPassword(adminPassword)
	if err != nil {
		return fmt.Errorf("failed to hash admin password: %w", err)
	}
	now := time.Now().UTC()
	admin := &models.User{
		ID:             primitive.NewObjectID().Hex(),
		Email:          adminEmail,
		Password:       hashedPassword,
		Role:           "admin",
		AdminType:      models.AdminTypeSuperAdmin,
		PlatformAccess: models.PlatformAccess{GRE: true, TestTraining: true},
		Permissions:    models.AdminPermissions{StorageManagement: true},
		IsActive:       true,
		IsVerified:     true,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if _, err := config.UserCollection.InsertOne(context.TODO(), admin); err != nil {
		return fmt.Errorf("failed to create admin user: %w", err)
	}
	if err := SyncManagedAdminToGREDB(context.Background(), admin); err != nil {
		return fmt.Errorf("failed to sync bootstrap Super Admin: %w", err)
	}
	log.Printf("Bootstrap Super Admin created: %s", adminEmail)
	return nil
}

// GetUsersPage returns one page of users with an optional free-text search
// (name/email), a role filter and a verified filter, plus the total count.
func GetUsersPage(query, role, verified string, page, limit int) ([]models.User, int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	// Archived students live in Students → Archived; keep them out of the
	// general Users list so the two screens agree.
	filter := bson.M{"deleted_at": bson.M{"$exists": false}}
	if term := strings.TrimSpace(query); term != "" {
		rx := bson.M{"$regex": regexp.QuoteMeta(term), "$options": "i"}
		filter["$or"] = []bson.M{{"name": rx}, {"email": rx}, {"phone": rx}}
	}
	if role != "" && role != "All" {
		filter["role"] = role
	}
	switch verified {
	case "true", "Verified":
		filter["is_verified"] = true
	case "false", "Unverified":
		filter["is_verified"] = bson.M{"$ne": true}
	}

	total, err := config.UserCollection.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 500
	}

	cur, err := config.UserCollection.Find(ctx, filter,
		options.Find().
			SetSort(bson.D{{Key: "created_at", Value: -1}}).
			SetSkip(int64((page-1)*limit)).
			SetLimit(int64(limit)))
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)

	users := make([]models.User, 0)
	if err := cur.All(ctx, &users); err != nil {
		return nil, 0, err
	}
	return users, total, nil
}

var ErrUserNotFound = errors.New("user not found")

func DeleteUser(email string) error {
	result, err := config.UserCollection.DeleteOne(context.TODO(), bson.M{"email": email})
	if err != nil {
		return fmt.Errorf("failed to delete user: %w", err)
	}

	if result.DeletedCount == 0 {
		return ErrUserNotFound
	}

	log.Printf(" User deleted: %s", email)
	return nil
}

// EffectiveAge derives the student's current age from their date of birth so
// eligibility rules stay correct as students get older. Falls back to the
// signup-time age only when no DOB is on record.
func EffectiveAge(u *models.User) int {
	if u == nil {
		return 0
	}
	if u.DateOfBirth.IsZero() {
		return u.Age
	}
	now := time.Now()
	dob := u.DateOfBirth
	age := now.Year() - dob.Year()
	if now.Month() < dob.Month() || (now.Month() == dob.Month() && now.Day() < dob.Day()) {
		age--
	}
	if age < 0 {
		age = 0
	}
	return age
}
