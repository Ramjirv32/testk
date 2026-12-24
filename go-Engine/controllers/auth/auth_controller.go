package auth

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"gobackend/config"
	"gobackend/middleware"
	"gobackend/models"
	authsvc "gobackend/services/auth"
	"gobackend/services/authstate"
	"gobackend/utils"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

var authService = authsvc.NewAuthService()

func Signup(w http.ResponseWriter, r *http.Request) {
	var req models.SignupRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{
			"error": "Invalid request body",
		})
		return
	}

	name := strings.TrimSpace(req.Name)
	email := strings.TrimSpace(req.Email)
	if name == "" || email == "" || req.Password == "" || strings.TrimSpace(req.DateOfBirth) == "" {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{
			"error": "Name, email, password, and date of birth are required",
		})
		return
	}
	if len(name) < 3 || len(name) > 100 {
		utils.RespondError(w, http.StatusBadRequest, utils.CodeValidationFailed,
			"Full name must be between 3 and 100 characters long.")
		return
	}
	if !utils.IsValidEmailAddress(email) {
		utils.RespondError(w, http.StatusBadRequest, utils.CodeValidationFailed,
			"Please enter a valid email address.")
		return
	}
	if strings.TrimSpace(req.Country) == "" {
		utils.RespondError(w, http.StatusBadRequest, utils.CodeValidationFailed,
			"Please select your country.")
		return
	}
	if !utils.IsValidPhoneNumber(req.Phone) {
		utils.RespondError(w, http.StatusBadRequest, utils.CodeValidationFailed,
			"Please enter a valid phone number.")
		return
	}

	if errMsg := authsvc.ValidatePasswordStrength(req.Password); errMsg != "" {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": errMsg})
		return
	}

	user, err := authService.Signup(req.Name, req.Email, req.Password, req.DateOfBirth, req.Country, req.Phone, req.GREAccess, req.IELTSAccess, req.ToeflAccess)
	if err != nil {
		log.Printf(" Signup error for %s: %v", req.Email, err)
		switch {
		case errors.Is(err, authsvc.ErrEmailAlreadyExists):
			utils.RespondJSON(w, http.StatusConflict, map[string]string{
				"error": "An account already exists for this email. Please log in instead.",
				"code":  "account_exists",
			})
		case errors.Is(err, authsvc.ErrAccountTypeConflict):
			utils.RespondJSON(w, http.StatusConflict, map[string]string{
				"error": "This email is registered on the GRE platform with a different account type. Please sign in there.",
				"code":  "account_conflict",
			})
		case errors.Is(err, authsvc.ErrEmailNotVerified):
			utils.RespondJSON(w, http.StatusForbidden, map[string]string{
				"error": "Please verify your email address before signing in. Check your inbox for the verification link (and spam folder), or request a new link.",
				"code":  "email_not_verified",
			})
		case errors.Is(err, authsvc.ErrInactiveAdmin):
			utils.RespondJSON(w, http.StatusForbidden, map[string]string{
				"error": "This account is inactive. Please contact an administrator.",
				"code":  "account_inactive",
			})
		case errors.Is(err, authsvc.ErrAgeTooYoung):
			utils.RespondError(w, http.StatusBadRequest, utils.CodeValidationFailed,
				"You must be at least 5 years old to create an account.")
		case errors.Is(err, authsvc.ErrInvalidDOB):
			utils.RespondError(w, http.StatusBadRequest, utils.CodeValidationFailed,
				"Please enter your date of birth in the YYYY-MM-DD format.")
		default:
			// Anything else (DB insert failure, hashing/token generation) is a
			// server problem — never mislabel it as the user's bad input.
			utils.RespondError(w, http.StatusInternalServerError, utils.CodeSignupFailed,
				"We couldn't create your account right now. Please try again in a few minutes.")
		}
		return
	}

	utils.RespondJSON(w, http.StatusCreated, map[string]interface{}{
		"message": "User created successfully. You can now login.",
		"user": map[string]interface{}{
			"id":           user.ID,
			"name":         user.Name,
			"email":        user.Email,
			"role":         user.Role,
			"age":          user.Age,
			"student_type": user.StudentType,
			"country":      user.Country,
			"phone":        user.Phone,
			"gre_access":   user.GREAccess,
			"ielts_access": user.IELTSAccess,
			"toefl_access": user.ToeflAccess,
		},
	})
}

func Login(w http.ResponseWriter, r *http.Request) {
	var req models.LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{
			"error": "Invalid request body",
		})
		return
	}
	if strings.TrimSpace(req.Email) == "" || req.Password == "" {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{
			"error": "Email and password are required.",
			"code":  "missing_credentials",
		})
		return
	}
	if !utils.IsValidEmailAddress(req.Email) {
		utils.RespondError(w, http.StatusBadRequest, utils.CodeValidationFailed,
			"Please enter a valid email address.")
		return
	}

	user, token, err := authService.Login(req.Email, req.Password)
	if err != nil {
		log.Printf(" Login error for %s: %v", req.Email, err)
		switch {
		case errors.Is(err, authsvc.ErrAccountNotFound):
			utils.RespondJSON(w, http.StatusNotFound, map[string]string{
				"error": "No account found for this email. Please create an account first.",
				"code":  "account_not_found",
			})
		case errors.Is(err, authsvc.ErrIncorrectPassword):
			utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{
				"error": "Incorrect password. Please try again or reset your password.",
				"code":  "incorrect_password",
			})
		case errors.Is(err, authsvc.ErrEmailNotVerified):
			utils.RespondJSON(w, http.StatusForbidden, map[string]string{
				"error": "Please verify your email address before signing in. Check your inbox for the verification link (and spam folder), or request a new link.",
				"code":  "email_not_verified",
			})
		case errors.Is(err, authsvc.ErrInactiveAdmin):
			utils.RespondJSON(w, http.StatusForbidden, map[string]string{
				"error": "This account is inactive. Please contact an administrator.",
				"code":  "account_inactive",
			})
		case errors.Is(err, authsvc.ErrGREAdminMustUseGREPanel):
			utils.RespondJSON(w, http.StatusForbidden, map[string]string{
				"error": "This account uses the GRE Training panel. Please sign in through the GRE Learning Hub.",
				"code":  "use_gre_panel",
			})
		default:
			// Anything else is a server-side failure (JWT generation, corrupt
			// user document, DB error) — never mislabel it as the user's mistake.
			utils.RespondError(w, http.StatusInternalServerError, utils.CodeLoginFailed,
				"We couldn't sign you in right now. Please try again in a few minutes.")
		}
		return
	}

	// HttpOnly cookie keeps the session token out of JavaScript-readable storage.
	// `Secure` is added automatically when the request is over HTTPS.
	setAuthCookie(w, r, token)
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"message": "Login successful",
		"token":   token,
		"user": map[string]interface{}{
			"id":                   user.ID,
			"name":                 user.Name,
			"email":                user.Email,
			"role":                 user.Role,
			"adminType":            user.AdminType,
			"platformAccess":       user.PlatformAccess,
			"permissions":          user.Permissions,
			"isActive":             user.IsActive,
			"requirePasswordReset": user.RequirePasswordReset,
			"age":                  user.Age,
			"student_type":         user.StudentType,
		},
	})
}

func VerifyEmail(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	if token == "" {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{
			"error": "Verification token required",
		})
		return
	}

	err := authService.VerifyEmail(token)
	if err != nil {
		log.Printf(" Email verification error: %v", err)
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{
			"error": "This verification link is invalid or expired. Request a new link and try again.",
		})
		return
	}

	utils.RespondJSON(w, http.StatusOK, map[string]string{
		"message": "Email verified successfully. You can now login.",
	})
}

func ResendVerification(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email string `json:"email"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{
			"error": "Invalid request body",
		})
		return
	}

	err := authService.ResendVerification(req.Email)
	if err != nil {
		log.Printf(" Resend verification error: %v", err)
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{
			"error": "Unable to send a verification email right now. Please try again later.",
		})
		return
	}

	utils.RespondJSON(w, http.StatusOK, map[string]string{
		"message": "Verification email sent successfully",
	})
}

func ForgotPassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email string `json:"email"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
		return
	}
	if strings.TrimSpace(req.Email) == "" {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{
			"error": "Email address is required.",
			"code":  "missing_email",
		})
		return
	}
	if !utils.IsValidEmailAddress(req.Email) {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{
			"error": "Please enter a valid email address.",
			"code":  "invalid_email",
		})
		return
	}
	// The response must tell the truth about what happened: a reset link is
	// generated only for a real account. A success message here must mean the
	// email was actually handed to the mail server, otherwise the user waits
	// for a message that never exists.
	if err := authService.ForgotPassword(req.Email); err != nil {
		log.Printf(" Password reset request failed for %s: %v", req.Email, err)
		switch {
		case errors.Is(err, authsvc.ErrAccountNotFound), errors.Is(err, authsvc.ErrInactiveAdmin):
			// Anti-enumeration: an unknown or inactive account gets the same
			// success response as a real one. The difference is only visible
			// in the server log above.
			utils.RespondJSON(w, http.StatusOK, map[string]string{
				"message": "Password reset instructions have been sent to your email address.",
			})
		default:
			utils.RespondJSON(w, http.StatusBadGateway, map[string]string{
				"error": "The password reset email could not be sent right now. Please try again in a few minutes.",
				"code":  "email_send_failed",
			})
		}
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]string{
		"message": "Password reset instructions have been sent to your email address.",
	})
}

func ResetPassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token       string `json:"token"`
		Password    string `json:"password"`
		NewPassword string `json:"newPassword"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
		return
	}
	password := req.NewPassword
	if password == "" {
		password = req.Password
	}
	if err := authService.ResetPassword(req.Token, password); err != nil {
		if errors.Is(err, authsvc.ErrInvalidResetToken) {
			utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "This password reset link is invalid or has expired. Request a new link."})
			return
		}
		if errors.Is(err, authsvc.ErrWeakPassword) {
			utils.RespondJSON(w, http.StatusBadRequest, map[string]string{
				"error": "Password must be at least 8 characters long and include an uppercase letter, a lowercase letter, and a number.",
				"code":  "weak_password",
			})
			return
		}
		log.Printf(" Password reset failed: %v", err)
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to reset password"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]string{"message": "Password set successfully. You may now sign in."})
}

func GetCurrentUser(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if userID == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{
			"error": "Unauthorized",
		})
		return
	}

	user, err := authsvc.GetUserByID(userID)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			utils.RespondError(w, http.StatusNotFound, utils.CodeNotFound,
				"We couldn't find your account. Please log in again.")
			return
		}
		// A DB failure is not a missing user — never tell the user their account vanished.
		utils.RespondInternalError(w, "GetCurrentUser lookup", err)
		return
	}
	if user.Disabled {
		utils.RespondJSON(w, http.StatusForbidden, map[string]string{
			"error": "This account has been disabled. Please contact an administrator.",
			"code":  "account_disabled",
		})
		return
	}

	// Issue a fresh Bearer so a cookie-authenticated session can restore an
	// in-memory token after a page reload without re-login. If signing fails,
	// return an explicit error instead of a 200 with an empty token the client
	// cannot distinguish from success.
	fresh, err := authsvc.GenerateJWT(user)
	if err != nil {
		utils.RespondInternalError(w, "GetCurrentUser token refresh", err)
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"token": fresh,
		"user": map[string]interface{}{
			"id":                   user.ID,
			"name":                 user.Name,
			"email":                user.Email,
			"role":                 user.Role,
			"adminType":            user.AdminType,
			"platformAccess":       user.PlatformAccess,
			"permissions":          user.Permissions,
			"isActive":             user.IsActive,
			"requirePasswordReset": user.RequirePasswordReset,
			"is_verified":          user.IsVerified,
			"age":                  user.Age,
			"student_type":         user.StudentType,
			"phone":                user.Phone,
			"country":              user.Country,
			"created_at":           user.CreatedAt,
			"last_login":           user.LastLogin,
		},
	})
}

// setAuthCookie writes the session JWT as an HttpOnly cookie so it is never
// readable by client-side JavaScript. `Secure` is set when the request arrives
// over HTTPS (directly or via a trusted proxy header).
// ChangePassword — POST /api/auth/change-password (authenticated)
func ChangePassword(w http.ResponseWriter, r *http.Request) {
	userID, _ := r.Context().Value(middleware.UserIDKey).(string)
	if userID == "" {
		utils.RespondError(w, http.StatusUnauthorized, utils.CodeSessionExpired, "Please sign in again.")
		return
	}
	var req struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondError(w, http.StatusBadRequest, utils.CodeInvalidRequest, "Invalid request body.")
		return
	}
	token, err := authsvc.ChangePassword(userID, req.CurrentPassword, req.NewPassword)
	if err != nil {
		switch {
		case errors.Is(err, authsvc.ErrCurrentPassword):
			utils.RespondError(w, http.StatusBadRequest, utils.CodeValidationFailed, "Your current password is incorrect.")
		case errors.Is(err, authsvc.ErrWeakPassword):
			utils.RespondError(w, http.StatusBadRequest, utils.CodeValidationFailed, err.Error())
		case errors.Is(err, authsvc.ErrSamePassword):
			utils.RespondError(w, http.StatusBadRequest, utils.CodeValidationFailed, err.Error())
		default:
			utils.RespondError(w, http.StatusInternalServerError, utils.CodeInternalError, "Could not change your password right now.")
		}
		return
	}
	setAuthCookie(w, r, token)
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"message": "Password updated.",
		"token":   token,
	})
}

// sessionSameSite returns the cookie policy for the API/site split. In
// production the frontend is on another registrable domain, so fetch() only
// carries the session when the cookie is None+Secure.
func sessionSameSite(r *http.Request) http.SameSite {
	secure := r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
	if secure && strings.EqualFold(strings.TrimSpace(os.Getenv("ENVIRONMENT")), "production") {
		return http.SameSiteNoneMode
	}
	return http.SameSiteLaxMode
}

func setAuthCookie(w http.ResponseWriter, r *http.Request, token string) {
	secure := r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
	// The site and the API are different registrable domains in production
	// (toprankinguniversity.com -> api.cloudlab.works), so a Lax cookie is not
	// sent on fetch(). None+Secure keeps the session working cross-site; it is
	// only applied over HTTPS.
	http.SetCookie(w, &http.Cookie{
		Name:     "bos_jwt",
		Value:    token,
		Path:     "/",
		MaxAge:   86400,
		HttpOnly: true,
		Secure:   secure,
		SameSite: sessionSameSite(r),
	})
}

// Logout clears the session cookie AND revokes the presented token server-side.
// Clearing a cookie alone does not stop a copied JWT from being replayed until
// it expires; bumping authVersion makes every token issued for the account
// fail the middleware's live-state check.
func Logout(w http.ResponseWriter, r *http.Request) {
	token := ""
	if authHeader := r.Header.Get("Authorization"); authHeader != "" {
		parts := strings.Split(authHeader, " ")
		if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
			token = parts[1]
		}
	}
	if token == "" {
		if cookie, err := r.Cookie("bos_jwt"); err == nil {
			token = cookie.Value
		}
	}

	if token != "" {
		if claims, err := authsvc.ValidateJWT(token); err == nil && claims != nil {
			userID, _ := (*claims)["user_id"].(string)
			if userID != "" {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				if _, err := config.UserCollection.UpdateOne(ctx, bson.M{"_id": userID},
					bson.M{"$inc": bson.M{"authVersion": 1}}); err != nil {
					log.Printf(" Logout: could not revoke session for %s: %v", userID, err)
				}
				authstate.Invalidate(ctx, userID)
				cancel()
			}
		}
	}

	secure := r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
	http.SetCookie(w, &http.Cookie{
		Name:     "bos_jwt",
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   secure,
		SameSite: sessionSameSite(r),
	})
	utils.RespondJSON(w, http.StatusOK, map[string]string{"message": "Logged out"})
}
