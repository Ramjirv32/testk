package admin

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"gobackend/config"
	"gobackend/models"
	"gobackend/services/messaging"
	"gobackend/services/realtime"
	"gobackend/utils"

	"github.com/gorilla/mux"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type bulkTestMeta struct {
	collection string
	label      string
}

var bulkTests = map[string]bulkTestMeta{
	"mbti":         {"mbti_registrations", "MBTI Test"},
	"cognitive":    {"cognitive_registrations", "Cognitive Test"},
	"psychometric": {"psychometric_registrations", "Psychometric Test"},
	"pescio":       {"pescio_registrations", "PESCIO Test"},
	"behavioral":   {"behavioral_registrations", "Behavioral Test"},
}

// AdminBulkTestDecision — POST /api/admin/test-registrations/{slug}/bulk
// Body: {"action":"approve"|"reject","reason":"..."}
func AdminBulkTestDecision(w http.ResponseWriter, r *http.Request) {
	slug := strings.ToLower(mux.Vars(r)["slug"])
	meta, ok := bulkTests[slug]
	if !ok {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Unknown test type"})
		return
	}
	var req struct {
		Action       string   `json:"action"`
		Reason       string   `json:"reason"`
		IDs          []string `json:"ids"`
		ConfirmCount int      `json:"confirm_count"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
		return
	}
	req.Action = strings.ToLower(strings.TrimSpace(req.Action))
	if req.Action != "approve" && req.Action != "reject" {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Action must be approve or reject"})
		return
	}

	ctx, cancel := contextWithTimeout(r, 30*time.Second)
	defer cancel()
	coll := config.TruDB.Collection(meta.collection)
	filter := bson.M{"status": "pending"}
	if len(req.IDs) > 0 {
		// With an explicit selection only those rows are touched; without it
		// the legacy "all pending" behaviour stays for existing callers.
		filter["_id"] = bson.M{"$in": req.IDs}
	} else {
		// "All pending" is destructive: the caller must confirm the exact
		// server-side count it saw. A stale count is rejected instead of
		// silently approving rows that appeared after the page loaded.
		actual, cerr := coll.CountDocuments(ctx, filter)
		if cerr != nil {
			utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not count pending requests"})
			return
		}
		if req.ConfirmCount != int(actual) {
			utils.RespondJSON(w, http.StatusConflict, map[string]interface{}{
				"error": "The number of pending requests changed. Refresh the list and try again.",
				"code":  "pending_count_changed",
				"count": actual,
			})
			return
		}
	}
	cur, err := coll.Find(ctx, filter, options.Find().SetLimit(500))
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not load pending requests"})
		return
	}
	defer cur.Close(ctx)

	now := time.Now().UTC()
	by := r.Header.Get("X-User-Email")
	handled := 0
	for cur.Next(ctx) {
		var doc bson.M
		if cur.Decode(&doc) != nil {
			continue
		}
		id := doc["_id"]
		set := bson.M{"status": "approved", "approved_at": now, "approved_by": by, "updated_at": now}
		if req.Action == "reject" {
			set = bson.M{
				"status": "rejected", "reason": strings.TrimSpace(req.Reason),
				"rejected_at": now, "rejected_by": by, "updated_at": now,
			}
		}
		if _, err := coll.UpdateOne(ctx, bson.M{"_id": id}, bson.M{"$set": set}); err != nil {
			continue
		}
		handled++
		userID, _ := doc["user_id"].(string)
		email, _ := doc["email"].(string)
		name, _ := doc["name"].(string)
		if userID != "" && req.Action == "approve" {
			switch slug {
			case "mbti":
				realtime.BroadcastMBTIApproval(userID)
			case "cognitive":
				realtime.BroadcastCognitiveApproval(userID)
			case "psychometric":
				realtime.BroadcastPsychometricApproval(userID)
			case "pescio":
				realtime.BroadcastPESCIOApproval(userID)
			case "behavioral":
				realtime.BroadcastBehavioralApproval(userID)
			}
		}
		if email != "" {
			approved := req.Action == "approve"
			go func(to, nm string) {
				svc := messaging.NewEmailService()
				_ = svc.SendTestDecisionEmail(to, nm, meta.label, approved, req.Reason)
			}(email, name)
		}
	}
	if err := cur.Err(); err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not process every request"})
		return
	}

	verb := "approved"
	if req.Action == "reject" {
		verb = "rejected"
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"message":   strings.Title(verb) + " " + itoa(handled) + " pending request(s).",
		"processed": handled,
	})
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}

var _ = models.User{}
