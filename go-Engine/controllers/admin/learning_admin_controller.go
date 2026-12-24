package admin

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"gobackend/config"
	"gobackend/utils"

	"github.com/gorilla/mux"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

var testResultCollections = map[string]string{
	"mbti":         "mbti_results",
	"cognitive":    "cognitive_results",
	"psychometric": "psychometric_results",
	"pescio":       "pescio_results",
	"behavioral":   "behavioral_test_results",
}

var testRegistrationCollections = map[string]string{
	"mbti":         "mbti_registrations",
	"cognitive":    "cognitive_registrations",
	"psychometric": "psychometric_registrations",
	"pescio":       "pescio_registrations",
	"behavioral":   "behavioral_registrations",
}

// AdminDeleteTestResult — DELETE /api/admin/test-results/{slug}/{id}
func AdminDeleteTestResult(w http.ResponseWriter, r *http.Request) {
	slug := mux.Vars(r)["slug"]
	id := mux.Vars(r)["id"]
	coll, ok := testResultCollections[slug]
	if !ok {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Unknown test type"})
		return
	}

	ctx, cancel := contextWithTimeout(r, 15*time.Second)
	defer cancel()

	db := config.TruDB.Collection(coll)
	res, err := db.DeleteOne(ctx, bson.M{"_id": id})
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not delete the result"})
		return
	}
	if res.DeletedCount == 0 {
		if oid, convErr := primitive.ObjectIDFromHex(id); convErr == nil {
			res, err = db.DeleteOne(ctx, bson.M{"_id": oid})
			if err != nil {
				utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not delete the result"})
				return
			}
		}
	}
	if res.DeletedCount == 0 {
		utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": "Result not found"})
		return
	}

	// Unlink the registration so the admin can see it no longer has a result.
	if regColl, ok := testRegistrationCollections[slug]; ok {
		_, _ = config.TruDB.Collection(regColl).UpdateMany(ctx,
			bson.M{"result_id": id}, bson.M{"$unset": bson.M{"result_id": ""}})
	}
	utils.RespondJSON(w, http.StatusOK, map[string]string{"message": "Result deleted."})
}

// AdminRevokeRegistration — POST /api/admin/test-registrations/{slug}/{id}/revoke
func AdminRevokeRegistration(w http.ResponseWriter, r *http.Request) {
	slug := mux.Vars(r)["slug"]
	coll, ok := testRegistrationCollections[slug]
	if !ok {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Unknown test type"})
		return
	}
	ctx, cancel := contextWithTimeout(r, 15*time.Second)
	defer cancel()

	update := bson.M{
		"$set": bson.M{"status": "pending", "updated_at": time.Now().UTC()},
		"$unset": bson.M{
			"approved_at": "", "approved_by": "", "started_at": "",
			"expires_at": "", "terminated_at": "", "termination_reason": "",
		},
	}
	res, err := config.TruDB.Collection(coll).UpdateOne(ctx, bson.M{"_id": mux.Vars(r)["id"], "status": "approved"}, update)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not revoke the approval"})
		return
	}
	if res.MatchedCount == 0 {
		utils.RespondJSON(w, http.StatusConflict, map[string]string{"error": "Only approved registrations can be revoked."})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]string{"message": "Approval revoked. The registration is pending again."})
}

// AdminExtendRegistration — POST /api/admin/test-registrations/{slug}/{id}/extend
func AdminExtendRegistration(w http.ResponseWriter, r *http.Request) {
	slug := mux.Vars(r)["slug"]
	coll, ok := testRegistrationCollections[slug]
	if !ok {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Unknown test type"})
		return
	}
	var req struct {
		Days int `json:"days"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if req.Days <= 0 {
		req.Days = 3
	}

	ctx, cancel := contextWithTimeout(r, 15*time.Second)
	defer cancel()

	var reg struct {
		ExpiresAt time.Time `bson:"expires_at"`
	}
	err := config.TruDB.Collection(coll).FindOne(ctx, bson.M{"_id": mux.Vars(r)["id"]}).Decode(&reg)
	if errors.Is(err, mongo.ErrNoDocuments) {
		utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": "Registration not found"})
		return
	}
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not load the registration"})
		return
	}

	base := reg.ExpiresAt
	if base.IsZero() || base.Before(time.Now().UTC()) {
		base = time.Now().UTC()
	}
	newEnd := base.AddDate(0, 0, req.Days)
	_, err = config.TruDB.Collection(coll).UpdateOne(ctx, bson.M{"_id": mux.Vars(r)["id"]}, bson.M{
		"$set": bson.M{"expires_at": newEnd, "status": "approved", "updated_at": time.Now().UTC()},
	})
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not extend the window"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"message": "Start window extended.", "expires_at": newEnd})
}
