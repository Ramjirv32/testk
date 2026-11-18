package middleware

import (
	"context"
	"errors"
	"net/http"
	"time"

	"gobackend/config"
	"gobackend/models"
	"gobackend/utils"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

// ActiveSuperAdminMiddleware checks the caller's current account in MongoDB;
// JWT role and admin-type claims are deliberately not used for authorization.
func ActiveSuperAdminMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userID, ok := r.Context().Value(UserIDKey).(string)
		if !ok || userID == "" {
			utils.RespondJSON(w, http.StatusForbidden, map[string]string{"error": "Active Super Admin access required"})
			return
		}
		if config.UserCollection == nil {
			utils.RespondJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "User store unavailable"})
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		var current models.User
		err := config.UserCollection.FindOne(ctx, bson.M{"_id": userID}).Decode(&current)
		if err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				utils.RespondJSON(w, http.StatusForbidden, map[string]string{"error": "Active Super Admin access required"})
			} else {
				utils.RespondJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Unable to verify administrator"})
			}
			return
		}
		if !isActiveSuperAdmin(current) {
			utils.RespondJSON(w, http.StatusForbidden, map[string]string{"error": "Active Super Admin access required"})
			return
		}

		ctx = context.WithValue(r.Context(), UserIDKey, current.ID)
		ctx = context.WithValue(ctx, UserEmailKey, current.Email)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func isActiveSuperAdmin(user models.User) bool {
	return user.Role == "admin" && user.AdminType == models.AdminTypeSuperAdmin && user.IsActive
}
