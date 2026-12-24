package admin

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"

	collegesvc "gobackend/services/college"
	"gobackend/services/messaging"
	"gobackend/utils"

	"github.com/gorilla/mux"
)

// AdminListUniversities — GET /api/admin/universities
func AdminListUniversities(w http.ResponseWriter, r *http.Request) {
	p := utils.ParsePageParams(r, 20, 100)
	q := r.URL.Query()
	rows, total, err := collegesvc.AdminListUniversities(p.Query, strings.TrimSpace(q.Get("status")),
		strings.TrimSpace(q.Get("country")), p.Page, p.Limit)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not load universities"})
		return
	}
	payload := map[string]interface{}{"count": len(rows), "universities": utils.JSONSafe(rows)}
	// The filter dropdown is static per page, so only compute the distinct
	// country list when the client asks for it.
	if q.Get("with_countries") == "1" {
		if countries, err := collegesvc.AdminUniversityCountries(strings.TrimSpace(q.Get("status"))); err == nil {
			payload["countries"] = countries
		}
	}
	utils.RespondJSON(w, http.StatusOK, utils.WithPageMetadata(payload, total, p))
}

// AdminGetUniversity — GET /api/admin/universities/{id}
func AdminGetUniversity(w http.ResponseWriter, r *http.Request) {
	doc, err := collegesvc.AdminGetUniversity(mux.Vars(r)["id"])
	if err != nil {
		respondUniversityError(w, err)
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"university": utils.JSONSafe(doc)})
}

// AdminCreateUniversity — POST /api/admin/universities
func AdminCreateUniversity(w http.ResponseWriter, r *http.Request) {
	var payload map[string]interface{}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
		return
	}
	doc, err := collegesvc.AdminCreateUniversity(payload)
	if err != nil {
		respondUniversityError(w, err)
		return
	}
	if strings.EqualFold(strings.TrimSpace(ragV2Status(doc)), "approved") {
		enqueueRAGV2Outbox(docCollegeID(doc), ragV2ActionUpsert)
	}
	utils.RespondJSON(w, http.StatusCreated, map[string]interface{}{"message": "University created.", "university": utils.JSONSafe(doc)})
}

// AdminUpdateUniversity — PUT /api/admin/universities/{id}
func AdminUpdateUniversity(w http.ResponseWriter, r *http.Request) {
	var payload map[string]interface{}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
		return
	}
	doc, err := collegesvc.AdminUpdateUniversity(mux.Vars(r)["id"], payload)
	if err != nil {
		respondUniversityError(w, err)
		return
	}
	invalidateUniversityCache(doc["college_name"])
	// Approved edits upsert the new content; anything not approved is pruned.
	action := ragV2ActionUpsert
	if !strings.EqualFold(strings.TrimSpace(ragV2Status(doc)), "approved") {
		action = ragV2ActionDelete
	}
	enqueueRAGV2Outbox(docCollegeID(doc), action)
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"message": "University updated.", "university": utils.JSONSafe(doc)})
}

// AdminDeleteUniversity — DELETE /api/admin/universities/{id}
func AdminDeleteUniversity(w http.ResponseWriter, r *http.Request) {
	id := mux.Vars(r)["id"]
	// Read the name and canonical ID before deleting so the Redis key and the
	// Qdrant v2 index can be pruned immediately.
	name := ""
	collegeID := ""
	if doc, err := collegesvc.AdminGetUniversity(id); err == nil {
		if s, ok := doc["college_name"].(string); ok {
			name = s
		}
		collegeID = docCollegeID(doc)
	}
	if err := collegesvc.AdminDeleteUniversity(id); err != nil {
		respondUniversityError(w, err)
		return
	}
	invalidateUniversityCache(name)
	if collegeID == "" {
		collegeID = strings.TrimSpace(id)
	}
	enqueueRAGV2Outbox(collegeID, ragV2ActionDelete)
	utils.RespondJSON(w, http.StatusOK, map[string]string{"message": "University deleted."})
}

// AdminSetUniversityStatus — PATCH /api/admin/universities/{id}/status
func AdminSetUniversityStatus(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Status string `json:"status"`
		Reason string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
		return
	}
	id := mux.Vars(r)["id"]
	if err := collegesvc.AdminSetUniversityStatus(id, req.Status, req.Reason, r.Header.Get("X-User-Email")); err != nil {
		respondUniversityError(w, err)
		return
	}
	collegeID := strings.TrimSpace(id)
	if doc, err := collegesvc.AdminGetUniversity(id); err == nil {
		invalidateUniversityCache(doc["college_name"])
		if hexID := docCollegeID(doc); hexID != "" {
			collegeID = hexID
		}
	}
	// Approve -> index; unapprove/reject -> prune stale vectors immediately.
	action := ragV2ActionDelete
	if strings.EqualFold(strings.TrimSpace(req.Status), "approved") {
		action = ragV2ActionUpsert
	}
	enqueueRAGV2Outbox(collegeID, action)
	utils.RespondJSON(w, http.StatusOK, map[string]string{"message": "Status updated."})
}

// invalidateUniversityCache flushes the Redis copy and asks the cache worker to
// refresh/remove it, so an admin approve/reject/edit is visible to the public
// college page immediately instead of after the 24h cache TTL.
func invalidateUniversityCache(name interface{}) {
	s, _ := name.(string)
	s = strings.TrimSpace(s)
	if s == "" {
		return
	}
	if err := redisService.DeleteCollegeFromRedis(s); err != nil {
		log.Printf(" Failed to flush Redis cache for %s: %v", s, err)
	}
	if err := messaging.PublishCollegeUpdated(s); err != nil {
		log.Printf(" Failed to publish cache event for %s: %v", s, err)
	}
}

// ragV2Status extracts approval_status from a university document map.
func ragV2Status(doc map[string]interface{}) string {
	if doc == nil {
		return ""
	}
	if s, ok := doc["approval_status"].(string); ok {
		return s
	}
	return ""
}

func respondUniversityError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, collegesvc.ErrUniversityNotFound):
		utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
	case errors.Is(err, collegesvc.ErrUniversityExists):
		utils.RespondJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	case errors.Is(err, collegesvc.ErrUniversityName),
		errors.Is(err, collegesvc.ErrUniversityStatus):
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	default:
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not save the university"})
	}
}
