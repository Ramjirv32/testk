package student

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"gobackend/config"
	"gobackend/models"
	authsvc "gobackend/services/auth"
	"gobackend/services/authstate"
	"gobackend/utils"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// ExportAccount — GET /api/account/export
// Returns every record we hold about the signed-in student as a JSON download
// (DPDP/GDPR data portability).
func ExportAccount(w http.ResponseWriter, r *http.Request) {
	uid := userID(r)
	if uid == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	out := map[string]interface{}{"exported_at": time.Now().UTC(), "user_id": uid}

	var user models.User
	if err := config.UserCollection.FindOne(ctx, bson.M{"_id": uid}).Decode(&user); err == nil {
		user.Password = ""
		user.VerificationToken = ""
		user.ResetToken = ""
		out["account"] = user
	}

	collect := func(key, coll string, projection bson.M) {
		opts := options.Find().
			SetSort(bson.D{{Key: "created_at", Value: -1}}).
			SetLimit(2000)
		if projection != nil {
			opts = opts.SetProjection(projection)
		}
		cur, err := config.TruDB.Collection(coll).Find(ctx, bson.M{"user_id": uid}, opts)
		if err != nil {
			return
		}
		defer cur.Close(ctx)
		rows := make([]bson.M, 0)
		_ = cur.All(ctx, &rows)
		out[key] = rows
	}

	// PDF blobs are derived documents, not account data; embedding them made a
	// normal export tens of megabytes. The user can still download them from
	// the billing/certificate pages.
	noPDF := bson.M{"invoice_pdf": 0, "receipt_pdf": 0}

	collect("profile", "student_profiles", nil)
	collect("subscriptions", "user_subscriptions", nil)
	collect("orders", "subscription_orders", nil)
	collect("invoices", "invoices", noPDF)
	collect("surveys", "student_surveys", nil)
	collect("career_surveys", "career_survey_responses", nil)
	collect("enquiries", "enquiries", nil)
	collect("certificates", "certificates", bson.M{"pdf": 0})
	collect("mbti_results", "mbti_results", nil)
	collect("cognitive_results", "cognitive_results", nil)
	collect("psychometric_results", "psychometric_results", nil)
	collect("pescio_results", "pescio_results", nil)
	collect("behavioral_results", "behavioral_test_results", nil)
	collect("notes_about_you", "student_notes", nil)

	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not build your export"})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="tru-account-export.json"`)
	w.Header().Set("Cache-Control", "private, no-store")
	_, _ = w.Write(data)
}

// Archives the account (records kept for legal/accounting reasons but the
// login is disabled), matching the admin archive behaviour.
func DeleteAccount(w http.ResponseWriter, r *http.Request) {
	uid := userID(r)
	if uid == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}
	var req struct {
		Password string `json:"password"`
		Confirm  string `json:"confirm"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
		return
	}
	if req.Confirm != "DELETE" {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Type DELETE to confirm"})
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var user models.User
	if err := config.UserCollection.FindOne(ctx, bson.M{"_id": uid}).Decode(&user); err != nil {
		utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": "Account not found"})
		return
	}
	if !authsvc.CheckPasswordHash(req.Password, user.Password) {
		utils.RespondJSON(w, http.StatusForbidden, map[string]string{"error": "Password is incorrect"})
		return
	}

	now := time.Now().UTC()
	_, err := config.UserCollection.UpdateOne(ctx, bson.M{"_id": uid}, bson.M{
		"$set": bson.M{
			"deleted_at":     now,
			"is_disabled":    true,
			"deleted_reason": "user_request",
			"updated_at":     now,
		},
		"$inc": bson.M{"authVersion": 1},
	})
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not delete the account"})
		return
	}
	authstate.Invalidate(ctx, uid)

	// Clear the session cookie. Mirror the Secure flag used when it was set,
	// otherwise a browser on HTTPS can keep the original (secure) cookie.
	secure := r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
	http.SetCookie(w, &http.Cookie{
		Name:     "bos_jwt",
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   secure,
		SameSite: func() http.SameSite {
			if secure && strings.EqualFold(strings.TrimSpace(os.Getenv("ENVIRONMENT")), "production") {
				return http.SameSiteNoneMode
			}
			return http.SameSiteLaxMode
		}(),
	})
	utils.RespondJSON(w, http.StatusOK, map[string]string{
		"message": fmt.Sprintf("Your account has been scheduled for deletion. We kept your payment records as required by law."),
	})
}
