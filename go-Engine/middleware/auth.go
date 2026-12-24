package middleware

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"gobackend/config"
	"gobackend/models"
	authsvc "gobackend/services/auth"
	"gobackend/utils"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"gobackend/services/authstate"
)

type contextKey string

const (
	UserIDKey       contextKey = "user_id"
	UserEmailKey    contextKey = "email"
	UserRoleKey     contextKey = "role"
	CurrentAdminKey contextKey = "current_admin"
	AuthVersionKey  contextKey = "auth_version"
)

func AuthMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Clean incoming header values to prevent external header spoofing
		r.Header.Del("X-User-ID")
		r.Header.Del("X-User-Email")
		r.Header.Del("X-User-Role")

		token := ""
		if authHeader := r.Header.Get("Authorization"); authHeader != "" {
			parts := strings.Split(authHeader, " ")
			if len(parts) != 2 || parts[0] != "Bearer" {
				utils.RespondError(w, http.StatusUnauthorized, utils.CodeInvalidToken,
					"Your session could not be read. Please sign in again.")
				return
			}
			token = parts[1]
		} else if cookie, err := r.Cookie("bos_jwt"); err == nil && cookie.Value != "" {
			// HttpOnly cookie auth — token never exposed to JavaScript.
			token = cookie.Value
		}

		if token == "" {
			utils.RespondError(w, http.StatusUnauthorized, utils.CodeInvalidToken,
				"Please sign in to continue.")
			return
		}

		claims, err := authsvc.ValidateJWT(token)
		if err != nil {
			// Expired tokens get their own code so the frontend can say
			// "session expired" instead of a generic sign-in failure.
			if errors.Is(err, jwt.ErrTokenExpired) {
				utils.RespondError(w, http.StatusUnauthorized, utils.CodeSessionExpired,
					"Your session has expired. Please sign in again.")
				return
			}
			utils.RespondError(w, http.StatusUnauthorized, utils.CodeInvalidToken,
				"Your session is no longer valid. Please sign in again.")
			return
		}

		var userID, email, role string
		if val, ok := (*claims)["user_id"].(string); ok {
			userID = val
		} else if val, ok := (*claims)["id"].(string); ok {
			userID = val
		}
		if val, ok := (*claims)["email"].(string); ok {
			email = val
		}
		if val, ok := (*claims)["role"].(string); ok {
			role = val
		}

		// A validly-signed token with no user identity is not a session. Without
		// this guard the authstate lookup is skipped and every handler receives
		// an empty user id, which can match unscoped or empty-user_id documents.
		if strings.TrimSpace(userID) == "" {
			utils.RespondError(w, http.StatusUnauthorized, utils.CodeInvalidToken,
				"Your session is no longer valid. Please sign in again.")
			return
		}

		// Session invalidation: a password reset, disable or archive bumps
		// authVersion in Mongo. The JWT alone cannot be trusted for its full
		// lifetime, so verify the live account state on every request (cached
		// for a few seconds in Redis).
		tokenVersion := jwtAuthVersion((*claims)["authVersion"])
		if userID != "" {
			stateCtx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
			state, stateErr := authstate.Load(stateCtx, userID)
			cancel()
			if stateErr != nil {
				if errors.Is(stateErr, authstate.ErrInvalidSession) {
					utils.RespondError(w, http.StatusUnauthorized, utils.CodeSessionInvalidated,
						"Your session has ended. Please sign in again.")
				} else {
					utils.RespondError(w, http.StatusServiceUnavailable, utils.CodeServiceUnavailable,
						"We couldn't verify your session right now. Please try again in a few minutes.")
				}
				return
			}
			if err := state.Check(tokenVersion); err != nil {
				utils.RespondError(w, http.StatusUnauthorized, utils.CodeSessionInvalidated,
					"Your session has ended. Please sign in again.")
				return
			}
		}

		ctx := context.WithValue(r.Context(), UserIDKey, userID)
		ctx = context.WithValue(ctx, UserEmailKey, email)
		ctx = context.WithValue(ctx, UserRoleKey, role)
		ctx = context.WithValue(ctx, AuthVersionKey, tokenVersion)

		r.Header.Set("X-User-ID", userID)
		r.Header.Set("X-User-Email", email)
		r.Header.Set("X-User-Role", role)

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func AdminMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userID, ok := r.Context().Value(UserIDKey).(string)
		if !ok || userID == "" {
			utils.RespondError(w, http.StatusForbidden, utils.CodeForbidden, "Administrator access is required for this page.")
			return
		}
		if config.UserCollection == nil {
			utils.RespondError(w, http.StatusServiceUnavailable, utils.CodeServiceUnavailable, "The service is temporarily unavailable. Please try again in a few minutes.")
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		var document bson.M
		err := config.UserCollection.FindOne(ctx, bson.M{"_id": userID}).Decode(&document)
		if err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				utils.RespondError(w, http.StatusForbidden, utils.CodeForbidden, "Administrator access is required for this page.")
			} else {
				utils.RespondError(w, http.StatusServiceUnavailable, utils.CodeServiceUnavailable, "We couldn't verify your access right now. Please try again in a few minutes.")
			}
			return
		}
		encoded, err := bson.Marshal(document)
		if err != nil {
			utils.RespondError(w, http.StatusServiceUnavailable, utils.CodeServiceUnavailable, "We couldn't verify your access right now. Please try again in a few minutes.")
			return
		}
		var current models.User
		if err := bson.Unmarshal(encoded, &current); err != nil {
			utils.RespondError(w, http.StatusServiceUnavailable, utils.CodeServiceUnavailable, "We couldn't verify your access right now. Please try again in a few minutes.")
			return
		}
		if _, hasActive := document["isActive"]; !hasActive {
			if _, hasLegacyActive := document["is_active"]; !hasLegacyActive {
				if _, hasAdminType := document["adminType"]; !hasAdminType {
					current.IsActive = true
				}
			}
		}
		if !isAdminPanelEligible(current) {
			utils.RespondError(w, http.StatusForbidden, utils.CodeForbidden, "Administrator access is required for this page.")
			return
		}
		if tokenVersion, ok := r.Context().Value(AuthVersionKey).(int64); ok && tokenVersion != current.AuthVersion {
			utils.RespondError(w, http.StatusUnauthorized, utils.CodeSessionExpired, "Your session has expired. Please sign in again.")
			return
		}

		ctx = context.WithValue(r.Context(), UserIDKey, current.ID)
		ctx = context.WithValue(ctx, UserEmailKey, current.Email)
		ctx = context.WithValue(ctx, CurrentAdminKey, current)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func SuperAdminMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, ok := r.Context().Value(CurrentAdminKey).(models.User)
		if !ok || !isActiveSuperAdmin(user) {
			utils.RespondError(w, http.StatusForbidden, utils.CodeForbidden, "Super Admin access is required for this page.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func TestTrainingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, ok := r.Context().Value(CurrentAdminKey).(models.User)
		if !ok || !isActiveTestTrainingAdmin(user) {
			utils.RespondError(w, http.StatusForbidden, utils.CodeForbidden, "Test Training admin access is required for this page.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func jwtAuthVersion(value interface{}) int64 {
	switch version := value.(type) {
	case float64:
		return int64(version)
	case int64:
		return version
	case int:
		return int64(version)
	default:
		return 0
	}
}

func isActiveTestTrainingAdmin(user models.User) bool {
	return user.Role == "admin" && user.IsActive &&
		(user.AdminType == models.AdminTypeSuperAdmin ||
			(user.AdminType == models.AdminTypeTestTrainingAdmin && user.PlatformAccess.TestTraining))
}

func isAdminPanelEligible(user models.User) bool {
	if user.Role != "admin" || !user.IsActive {
		return false
	}
	if user.AdminType == models.AdminTypeSuperAdmin {
		return true
	}
	return user.AdminType == models.AdminTypeTestTrainingAdmin && user.PlatformAccess.TestTraining
}
