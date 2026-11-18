package middleware

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"gobackend/config"
	"gobackend/models"
	authsvc "gobackend/services/auth"
	"gobackend/utils"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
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

		authHeader := r.Header.Get("Authorization")
		if authHeader == "" {
			utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{
				"error": "Authorization header required",
			})
			return
		}

		parts := strings.Split(authHeader, " ")
		if len(parts) != 2 || parts[0] != "Bearer" {
			utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{
				"error": "Invalid authorization format",
			})
			return
		}

		token := parts[1]

		claims, err := authsvc.ValidateJWT(token)
		if err != nil {
			utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{
				"error": "Invalid or expired token",
			})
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

		ctx := context.WithValue(r.Context(), UserIDKey, userID)
		ctx = context.WithValue(ctx, UserEmailKey, email)
		ctx = context.WithValue(ctx, UserRoleKey, role)
		ctx = context.WithValue(ctx, AuthVersionKey, jwtAuthVersion((*claims)["authVersion"]))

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
			utils.RespondJSON(w, http.StatusForbidden, map[string]string{"error": "Admin access required"})
			return
		}
		if config.UserCollection == nil {
			utils.RespondJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "User store unavailable"})
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		var document bson.M
		err := config.UserCollection.FindOne(ctx, bson.M{"_id": userID}).Decode(&document)
		if err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				utils.RespondJSON(w, http.StatusForbidden, map[string]string{"error": "Admin access required"})
			} else {
				utils.RespondJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Unable to verify administrator"})
			}
			return
		}
		encoded, err := bson.Marshal(document)
		if err != nil {
			utils.RespondJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Unable to verify administrator"})
			return
		}
		var current models.User
		if err := bson.Unmarshal(encoded, &current); err != nil {
			utils.RespondJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Unable to verify administrator"})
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
			utils.RespondJSON(w, http.StatusForbidden, map[string]string{"error": "Admin access required"})
			return
		}
		if tokenVersion, ok := r.Context().Value(AuthVersionKey).(int64); ok && tokenVersion != current.AuthVersion {
			utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Session expired. Please sign in again."})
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
			utils.RespondJSON(w, http.StatusForbidden, map[string]string{"error": "Super Admin access required"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func TestTrainingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, ok := r.Context().Value(CurrentAdminKey).(models.User)
		if !ok || !isActiveTestTrainingAdmin(user) {
			utils.RespondJSON(w, http.StatusForbidden, map[string]string{"error": "Test Training access required"})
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
